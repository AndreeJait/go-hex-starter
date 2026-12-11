package httpapi_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/AndreeJait/go-hex-starter/internal/adapter/inbound/httpapi"
	"github.com/AndreeJait/go-hex-starter/internal/core/coretest"
	"github.com/AndreeJait/go-hex-starter/internal/core/service"
)

var t0 = time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)

// The handler runs on the real service with in-memory fakes (ADR 0002), so
// the test also sees the event the service published.
func setup(t *testing.T) (*http.ServeMux, *coretest.Events, *coretest.Orders) {
	t.Helper()
	repo, ev := coretest.NewOrders(), &coretest.Events{}
	svc := service.NewOrders(repo, ev, coretest.Tx{},
		service.WithClock(coretest.NewClock(t0).Now), service.WithIDs(coretest.IDs()))
	mux := http.NewServeMux()
	httpapi.NewHandler(svc).Register(mux)
	return mux, ev, repo
}

func do(t *testing.T, h http.Handler, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, strings.NewReader(body))
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: body %q is not JSON: %v", method, path, rec.Body, err)
	}
	return rec.Code, out
}

func code(body map[string]any) string {
	e, _ := body["error"].(map[string]any)
	s, _ := e["code"].(string)
	return s
}

func TestCreateGetCancel(t *testing.T) {
	mux, ev, _ := setup(t)

	status, body := do(t, mux, "POST", "/v1/orders", `{"customer_id":"c1","amount_cents":1250,"currency":"USD"}`)
	if status != http.StatusCreated || body["id"] != "id-1" || body["status"] != "pending" {
		t.Fatalf("create: %d %v", status, body)
	}
	if len(ev.Created()) != 1 {
		t.Fatalf("events = %v, want one OrderCreated", ev.Created())
	}

	status, body = do(t, mux, "GET", "/v1/orders/id-1", "")
	if status != http.StatusOK || body["amount_cents"] != 1250.0 || body["created_at"] != "2026-01-02T03:04:05Z" {
		t.Fatalf("get: %d %v", status, body)
	}

	status, body = do(t, mux, "POST", "/v1/orders/id-1/cancel", "")
	if status != http.StatusOK || body["status"] != "cancelled" {
		t.Fatalf("cancel: %d %v", status, body)
	}
}

func TestErrors(t *testing.T) {
	mux, _, repo := setup(t)
	if status, _ := do(t, mux, "POST", "/v1/orders", `{"customer_id":"c1","amount_cents":1,"currency":"USD"}`); status != http.StatusCreated {
		t.Fatal(status)
	}
	do(t, mux, "POST", "/v1/orders/id-1/cancel", "")

	cases := []struct {
		name, method, path, body string
		status                   int
		code                     string
	}{
		{"invalid input", "POST", "/v1/orders", `{"customer_id":"c1","amount_cents":0,"currency":"USD"}`, 400, "invalid"},
		{"bad json", "POST", "/v1/orders", `{"customer_id":`, 400, "invalid"},
		{"missing customer", "POST", "/v1/orders", `{"amount_cents":1,"currency":"USD"}`, 400, "invalid"},
		{"not found", "GET", "/v1/orders/nope", "", 404, "not_found"},
		{"cancel twice", "POST", "/v1/orders/id-1/cancel", "", 409, "conflict"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			status, body := do(t, mux, c.method, c.path, c.body)
			if status != c.status || code(body) != c.code {
				t.Fatalf("got %d %v, want %d %s", status, body, c.status, c.code)
			}
		})
	}

	t.Run("internal error hides details", func(t *testing.T) {
		repo.Err = errSecret
		status, body := do(t, mux, "GET", "/v1/orders/id-1", "")
		if status != 500 || strings.Contains(body["error"].(map[string]any)["message"].(string), "secret") {
			t.Fatalf("got %d %v", status, body)
		}
	})
}

var errSecret = &secretErr{}

type secretErr struct{}

func (*secretErr) Error() string { return "secret connection string" }
