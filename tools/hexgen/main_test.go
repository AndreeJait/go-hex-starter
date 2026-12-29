package main

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The full check (every command's output builds, passes lint and its
// tests) is scripts/hexgen-check.sh, run in CI. These tests cover the
// command line and the rules hexgen keeps.

// newProject writes a small service: go.mod, a domain type and a service
// with one use case, one port and its fake.
func newProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/shop\n\ngo 1.26\n",
		"internal/core/domain/item.go": `package domain

import "time"

type Kind string

type Item struct {
	ID        string
	Name      string
	Kind      Kind
	CreatedAt time.Time
}
`,
		"internal/core/service/items.go": `package service

import (
	"context"

	"example.com/shop/internal/core/domain"
)

type Store interface{ Save(ctx context.Context, it domain.Item) error }

type Items struct{ store Store }

func NewItems(store Store) *Items { return &Items{store: store} }

type AddItem struct {
	Name  string
	Kind  domain.Kind
	Tags  []string
	notes string
}

func (s *Items) Add(ctx context.Context, in AddItem) (domain.Item, error) { return domain.Item{}, nil }

func (s *Items) Get(ctx context.Context, id string) (domain.Item, error) { return domain.Item{}, nil }

func (s *Items) Many(ctx context.Context, ids ...string) error { return nil }
`,
		"internal/core/coretest/fakes.go": `package coretest

import "example.com/shop/internal/core/service"

var _ service.Store = (*Store)(nil)

type Store struct{}

func NewStore() *Store { return &Store{} }
`,
		"db/migrations/00007_items.sql": "-- +goose Up\nCREATE TABLE items (id text PRIMARY KEY);\n",
	}
	for rel, content := range files {
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func hexgen(t *testing.T, dir string, args ...string) (string, error) {
	t.Helper()
	var out bytes.Buffer
	err := run(append([]string{"-C", dir}, args...), &out)
	return out.String(), err
}

// read returns the file with runs of spaces and tabs inside lines
// collapsed to one space, so checks do not depend on gofmt's alignment.
func read(t *testing.T, dir, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, rel))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	for i, l := range lines {
		trimmed := strings.TrimLeft(l, "\t ")
		lines[i] = l[:len(l)-len(trimmed)] + strings.Join(strings.Fields(trimmed), " ")
	}
	return strings.Join(lines, "\n")
}

func TestHelp(t *testing.T) {
	var out bytes.Buffer
	if err := run(nil, &out); !errors.Is(err, flag.ErrHelp) || !strings.Contains(out.String(), "hexgen usecase") {
		t.Fatalf("err %v, output %q", err, out.String())
	}
}

func TestUsecaseMethod(t *testing.T) {
	dir := newProject(t)
	out, err := hexgen(t, dir, "usecase", "items.Remove")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"created internal/core/service/items_remove.go", "created internal/core/service/items_remove_test.go", "handler http items.Remove"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	src := read(t, dir, "internal/core/service/items_remove.go")
	if !strings.Contains(src, "func (s *Items) Remove(ctx context.Context, in ItemsRemoveInput) (ItemsRemoveResult, error)") {
		t.Errorf("method:\n%s", src)
	}
	// The test builds the service with the fake of its port.
	if test := read(t, dir, "internal/core/service/items_remove_test.go"); !strings.Contains(test, "service.NewItems(coretest.NewStore())") {
		t.Errorf("test:\n%s", test)
	}

	// Never overwrite, never duplicate.
	if _, err := hexgen(t, dir, "usecase", "items.Remove"); err == nil {
		t.Fatal("second run: want an error")
	}
	if _, err := hexgen(t, dir, "usecase", "items.Add"); err == nil || !strings.Contains(err.Error(), "already has") {
		t.Fatalf("existing method: err = %v", err)
	}
}

func TestUsecaseService(t *testing.T) {
	dir := newProject(t)
	if _, err := hexgen(t, dir, "usecase", "carts", "-ports", "Store"); err != nil {
		t.Fatal(err)
	}
	src := read(t, dir, "internal/core/service/carts.go")
	if !strings.Contains(src, "func NewCarts(store Store) *Carts") {
		t.Errorf("service:\n%s", src)
	}
	if _, err := hexgen(t, dir, "usecase", "carts", "-ports", "Nope"); err == nil {
		t.Fatal("unknown port: want an error")
	}
	if _, err := hexgen(t, dir, "usecase", "items"); err == nil || !strings.Contains(err.Error(), "exists") {
		t.Fatalf("existing service: err = %v", err)
	}
}

func TestDryRunWritesNothing(t *testing.T) {
	dir := newProject(t)
	out, err := hexgen(t, dir, "-dry-run", "usecase", "items.Remove")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "would create internal/core/service/items_remove.go") {
		t.Errorf("output:\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(dir, "internal/core/service/items_remove.go")); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote a file: %v", err)
	}
}

func TestHTTPHandlerMapping(t *testing.T) {
	dir := newProject(t)
	if _, err := hexgen(t, dir, "handler", "http", "items.Add", "-route", "POST /v1/items"); err != nil {
		t.Fatal(err)
	}
	src := read(t, dir, "internal/adapter/inbound/httpapi/items_add.go")
	for _, want := range []string{
		"Name string `json:\"name\"`",                                  // basic field
		"Kind string `json:\"kind\"`",                                  // named type -> its basic type
		"service.AddItem{Name: req.Name, Kind: domain.Kind(req.Kind)}", // converted back
		"// TODO: Tags ([]string)",                                     // not mapped, said so
		"ItemsAddResponse{\n",                                          // more than two fields: one per line
		"Kind: string(out.Kind),",                                      // result mapped
		`v.Check("name", validate.Required(req.Name))`,                 // strings are required
		"if err := req.Validate(); err != nil {",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("handler lacks %q:\n%s", want, src)
		}
	}
	if strings.Contains(src, "notes") {
		t.Errorf("unexported field mapped:\n%s", src)
	}

	if _, err := hexgen(t, dir, "handler", "http", "items.Get", "-route", "GET /v1/items/{id}"); err != nil {
		t.Fatal(err)
	}
	if src := read(t, dir, "internal/adapter/inbound/httpapi/items_get.go"); !strings.Contains(src, `req.ID = r.PathValue("id")`) {
		t.Errorf("path value not read:\n%s", src)
	}
	if _, err := hexgen(t, dir, "handler", "http", "items.Get", "-route", "GET /v1/things/{nope}"); err == nil || !strings.Contains(err.Error(), "{nope}") {
		t.Fatalf("unknown wildcard: err = %v", err)
	}
}

func TestHandlerRejectsUnsupportedShapes(t *testing.T) {
	dir := newProject(t)
	if _, err := hexgen(t, dir, "handler", "consumer", "items.Many"); err == nil || !strings.Contains(err.Error(), "variadic") {
		t.Fatalf("variadic: err = %v", err)
	}
	if _, err := hexgen(t, dir, "handler", "cron", "items.Nope"); err == nil || !strings.Contains(err.Error(), "it has: Add, Get, Many") {
		t.Fatalf("missing method: err = %v", err)
	}
	if _, err := hexgen(t, dir, "handler", "http", "nope.Add"); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Fatalf("missing service: err = %v", err)
	}
	if _, err := hexgen(t, dir, "handler", "smoke", "items.Add"); err == nil {
		t.Fatal("unknown kind: want an error")
	}
	if _, err := hexgen(t, dir, "handler", "rpc", "items", "-route", "x"); err == nil || !strings.Contains(err.Error(), "does not take -route") {
		t.Fatalf("wrong flag: err = %v", err)
	}
}

func TestRepository(t *testing.T) {
	dir := newProject(t)
	if _, err := hexgen(t, dir, "repository", "payment", "-fields", "amount:int64,paid:bool,due:time"); err != nil {
		t.Fatal(err)
	}
	mig := read(t, dir, "db/migrations/00008_payments.sql")
	for _, want := range []string{"id text PRIMARY KEY", "amount bigint NOT NULL", "paid boolean NOT NULL", "due timestamptz NOT NULL", "DROP TABLE payments"} {
		if !strings.Contains(mig, want) {
			t.Errorf("migration lacks %q:\n%s", want, mig)
		}
	}
	q := read(t, dir, "db/queries/payments.sql")
	if !strings.Contains(q, "SET amount = $2, paid = $3, due = $4, updated_at = $5") {
		t.Errorf("update query:\n%s", q)
	}

	// An existing domain type gives the fields; named types are converted.
	if _, err := hexgen(t, dir, "repository", "item", "-table", "shop_items"); err != nil {
		t.Fatal(err)
	}
	pg := read(t, dir, "internal/adapter/outbound/postgres/item.go")
	for _, want := range []string{"Kind: string(item.Kind)", "Kind: domain.Kind(row.Kind)", "CreatedAt: row.CreatedAt.UTC()"} {
		if !strings.Contains(pg, want) {
			t.Errorf("adapter lacks %q:\n%s", want, pg)
		}
	}
	if _, err := hexgen(t, dir, "repository", "item", "-fields", "x:string"); err == nil {
		t.Fatal("-fields with an existing type: want an error")
	}
	if _, err := hexgen(t, dir, "repository", "thing", "-table", "items"); err == nil || !strings.Contains(err.Error(), "already creates items") {
		t.Fatalf("existing table: err = %v", err)
	}
	if _, err := hexgen(t, dir, "repository", "thing", "-fields", "x:decimal"); err == nil {
		t.Fatal("unknown field type: want an error")
	}
}

func TestTidyGoDropsUnusedImports(t *testing.T) {
	src := `package x

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"example.com/shop/internal/core/domain"
)

func f(ctx context.Context) error { _ = pgx.ErrNoRows; return ctx.Err() }
`
	out, err := tidyGo([]byte(src), "example.com/shop")
	if err != nil {
		t.Fatal(err)
	}
	s := string(out)
	if strings.Contains(s, `"time"`) || strings.Contains(s, "domain") || !strings.Contains(s, "pgx/v5") {
		t.Fatalf("imports not tidied:\n%s", s)
	}
	if strings.Contains(s, "\n\n\n") || strings.Contains(s, "(\n\n") {
		t.Fatalf("empty lines left in the import block:\n%s", s)
	}
}

// withSpans adds the core's spans type and embeds it in Items, as in the
// template.
func withSpans(t *testing.T, dir string) {
	t.Helper()
	p := filepath.Join(dir, "internal/core/service/items.go")
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	src := strings.Replace(string(b), "type Items struct{ store Store }", "type Items struct {\n\tspans\n\tstore Store\n}", 1)
	src += "\ntype spans struct{}\n"
	if err := os.WriteFile(p, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestUsecaseSpan(t *testing.T) {
	dir := newProject(t)
	withSpans(t, dir)
	out, err := hexgen(t, dir, "usecase", "items.Remove")
	if err != nil {
		t.Fatal(err)
	}
	src := read(t, dir, "internal/core/service/items_remove.go")
	for _, want := range []string{
		"func (s *Items) Remove(ctx context.Context, in ItemsRemoveInput) (_ ItemsRemoveResult, err error) {",
		`ctx, span := s.startSpan(ctx, "Items.Remove")`,
		"defer func() { span.End(err) }()",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("method lacks %q:\n%s", want, src)
		}
	}
	if strings.Contains(out, "does not embed spans") {
		t.Errorf("output:\n%s", out)
	}

	// A new service embeds spans, its first use case starts one, and the
	// wiring note sets the tracer.
	out, err = hexgen(t, dir, "usecase", "carts.Checkout")
	if err != nil {
		t.Fatal(err)
	}
	if svc := read(t, dir, "internal/core/service/carts.go"); !strings.Contains(svc, "\tspans // use-case spans") {
		t.Errorf("service:\n%s", svc)
	}
	if m := read(t, dir, "internal/core/service/carts_checkout.go"); !strings.Contains(m, `s.startSpan(ctx, "Carts.Checkout")`) {
		t.Errorf("method:\n%s", m)
	}
	if !strings.Contains(out, "carts.SetTracer(tracing.New())") {
		t.Errorf("output lacks the SetTracer wiring:\n%s", out)
	}
}

func TestUsecaseNoSpans(t *testing.T) {
	dir := newProject(t) // no spans type: nothing to embed or start
	out, err := hexgen(t, dir, "usecase", "items.Remove")
	if err != nil {
		t.Fatal(err)
	}
	if src := read(t, dir, "internal/core/service/items_remove.go"); strings.Contains(src, "startSpan") {
		t.Errorf("method starts a span without spans:\n%s", src)
	}
	if !strings.Contains(out, "Items does not embed spans") {
		t.Errorf("output lacks the hint:\n%s", out)
	}
	if _, err := hexgen(t, dir, "usecase", "carts"); err != nil {
		t.Fatal(err)
	}
	if svc := read(t, dir, "internal/core/service/carts.go"); strings.Contains(svc, "spans") {
		t.Errorf("service embeds spans that do not exist:\n%s", svc)
	}
}
