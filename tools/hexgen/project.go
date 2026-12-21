package main

import (
	"bytes"
	"embed"
	"errors"
	"fmt"
	"go/ast"
	"go/format"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"text/template"
)

//go:embed templates
var templates embed.FS

// Folders of the template layout (docs/concepts/layout.md), relative to the
// module root.
const (
	dirDomain     = "internal/core/domain"
	dirService    = "internal/core/service"
	dirCoretest   = "internal/core/coretest"
	dirHTTP       = "internal/adapter/inbound/httpapi"
	dirRPC        = "internal/adapter/inbound/rpc"
	dirConsumer   = "internal/adapter/inbound/consumer"
	dirCron       = "internal/adapter/inbound/cron"
	dirPostgres   = "internal/adapter/outbound/postgres"
	dirMigrations = "db/migrations"
	dirQueries    = "db/queries"
	dirProto      = "api/proto"
)

// project is the service being changed: its root folder and module path.
type project struct {
	root   string
	module string
	stdout io.Writer
}

// findProject walks up from dir to the folder holding go.mod.
func findProject(dir string, stdout io.Writer) (*project, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	for {
		b, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err == nil {
			mod := modulePath(b)
			if mod == "" {
				return nil, fmt.Errorf("%s: no module line", filepath.Join(dir, "go.mod"))
			}
			return &project{root: dir, module: mod, stdout: stdout}, nil
		}
		if !errors.Is(err, fs.ErrNotExist) {
			return nil, err
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return nil, errors.New("no go.mod found here or in a parent folder; run hexgen inside the service")
		}
		dir = parent
	}
}

func modulePath(gomod []byte) string {
	for line := range strings.Lines(string(gomod)) {
		if rest, ok := strings.CutPrefix(strings.TrimSpace(line), "module "); ok {
			return strings.Trim(strings.TrimSpace(rest), `"`)
		}
	}
	return ""
}

func (p *project) path(rel string) string { return filepath.Join(p.root, filepath.FromSlash(rel)) }

func (p *project) exists(rel string) bool {
	_, err := os.Stat(p.path(rel))
	return err == nil
}

// plan is what one command creates: new files and the steps left to the
// user (wiring in cmd/*/main.go, make generate, ...).
type plan struct {
	files []file
	next  []string
}

type file struct {
	rel     string // slash-separated, relative to the module root
	content []byte
}

// add renders the template name with data into rel. Go output is cleaned of
// unused imports and gofmt-ed.
func (pl *plan) add(p *project, rel, name string, data any) error {
	b, err := p.render(name, data)
	if err != nil {
		return fmt.Errorf("%s: %w", rel, err)
	}
	pl.files = append(pl.files, file{rel: rel, content: b})
	return nil
}

func (pl *plan) note(format string, args ...any) {
	pl.next = append(pl.next, fmt.Sprintf(format, args...))
}

// apply writes the files, unless one of them exists: hexgen never
// overwrites or edits a file. With dryRun it only lists them.
func (p *project) apply(pl *plan, dryRun bool) error {
	seen := map[string]bool{}
	for _, f := range pl.files {
		if p.exists(f.rel) {
			return fmt.Errorf("%s exists; hexgen never overwrites files (pick another name, or move the file away)", f.rel)
		}
		if seen[f.rel] {
			return fmt.Errorf("hexgen bug: %s generated twice", f.rel)
		}
		seen[f.rel] = true
	}
	verb := "created"
	if dryRun {
		verb = "would create"
	}
	for _, f := range pl.files {
		if !dryRun {
			if err := os.MkdirAll(filepath.Dir(p.path(f.rel)), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(p.path(f.rel), f.content, 0o644); err != nil { //nolint:gosec // source files are world-readable
				return err
			}
		}
		_, _ = fmt.Fprintf(p.stdout, "%s %s\n", verb, f.rel)
	}
	if len(pl.next) > 0 {
		_, _ = fmt.Fprintln(p.stdout, "\nNext:")
		for _, n := range pl.next {
			_, _ = fmt.Fprintf(p.stdout, "\n%s\n", n)
		}
	}
	return nil
}

var funcs = template.FuncMap{
	"camel": camel, "lowerCamel": lowerCamel, "snake": snake, "kebab": kebab, "spaced": spaced,
	"inc":  func(i int) int { return i + 1 },
	"join": strings.Join,
}

func (p *project) render(name string, data any) ([]byte, error) {
	t, err := template.New(path.Base(name)).Funcs(funcs).ParseFS(templates, "templates/"+name)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := t.Execute(&buf, struct {
		Module string
		D      any
	}{p.module, data}); err != nil {
		return nil, err
	}
	if !strings.HasSuffix(name, ".go.tmpl") {
		return buf.Bytes(), nil
	}
	return tidyGo(buf.Bytes(), p.module)
}

// tidyGo removes the imports src does not use, then formats it. Templates
// import every package they might need; this keeps the ones they did.
func tidyGo(src []byte, module string) ([]byte, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "", src, parser.ParseComments)
	if err != nil {
		return nil, fmt.Errorf("generated code does not parse: %w\n%s", err, numbered(src))
	}
	used := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if sel, ok := n.(*ast.SelectorExpr); ok {
			if id, ok := sel.X.(*ast.Ident); ok {
				used[id.Name] = true
			}
		}
		return true
	})
	var decls []ast.Decl
	for _, d := range f.Decls {
		gd, ok := d.(*ast.GenDecl)
		if !ok || gd.Tok != token.IMPORT {
			decls = append(decls, d)
			continue
		}
		var specs []ast.Spec
		for _, s := range gd.Specs {
			is := s.(*ast.ImportSpec)
			if used[importName(is)] || importName(is) == "_" {
				specs = append(specs, s)
			}
		}
		if len(specs) > 0 {
			gd.Specs = specs
			decls = append(decls, gd)
		}
	}
	f.Decls = decls
	f.Imports = nil
	var buf bytes.Buffer
	if err := format.Node(&buf, fset, f); err != nil {
		return nil, err
	}
	// Removing specs leaves gaps in the import groups: write the block again,
	// grouped as goimports does (std, others, this module).
	out, err := format.Source(regroupImports(buf.Bytes(), module))
	if err != nil {
		return nil, fmt.Errorf("generated code does not format: %w\n%s", err, numbered(buf.Bytes()))
	}
	return out, nil
}

func importName(is *ast.ImportSpec) string {
	if is.Name != nil {
		return is.Name.Name
	}
	p, _ := strconv.Unquote(is.Path.Value)
	parts := strings.Split(p, "/")
	last := parts[len(parts)-1]
	if len(parts) > 1 && len(last) > 1 && last[0] == 'v' && strings.Trim(last[1:], "0123456789") == "" {
		last = parts[len(parts)-2] // github.com/jackc/pgx/v5 -> pgx
	}
	return last
}

// regroupImports rewrites the import block as three groups: standard
// library, other modules, then this module (goimports' local-prefixes).
func regroupImports(src []byte, module string) []byte {
	text := string(src)
	start := strings.Index(text, "\nimport (\n")
	if start < 0 {
		return src
	}
	body := start + len("\nimport (\n")
	end := strings.Index(text[body:], "\n)\n")
	if end < 0 {
		return src
	}
	var groups [3][]string
	for line := range strings.Lines(text[body : body+end+1]) {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		path, _ := strconv.Unquote(fields[len(fields)-1])
		first, _, _ := strings.Cut(path, "/")
		switch {
		case path == module || strings.HasPrefix(path, module+"/"):
			groups[2] = append(groups[2], line)
		case !strings.Contains(first, "."):
			groups[0] = append(groups[0], line)
		default:
			groups[1] = append(groups[1], line)
		}
	}
	var blocks []string
	for _, g := range groups {
		if len(g) > 0 {
			blocks = append(blocks, "\t"+strings.Join(g, "\n\t"))
		}
	}
	return []byte(text[:body] + strings.Join(blocks, "\n\n") + text[body+end:])
}

func numbered(src []byte) string {
	var b strings.Builder
	for i, l := range strings.Split(string(src), "\n") {
		fmt.Fprintf(&b, "%4d  %s\n", i+1, l)
	}
	return b.String()
}
