package main

import (
	"slices"
	"testing"
)

func TestWords(t *testing.T) {
	cases := map[string][]string{
		"payment_methods": {"payment", "methods"},
		"payment-methods": {"payment", "methods"},
		"PaymentMethods":  {"payment", "methods"},
		"paymentMethods":  {"payment", "methods"},
		"HTTPServer":      {"http", "server"},
		"CustomerID":      {"customer", "id"},
		"line2Address":    {"line2", "address"},
		"":                nil,
	}
	for in, want := range cases {
		if got := words(in); !slices.Equal(got, want) {
			t.Errorf("words(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestNameStyles(t *testing.T) {
	cases := []struct{ in, camel, lower, snake, kebab, joined string }{
		{"payments", "Payments", "payments", "payments", "payments", "payments"},
		{"payment_id", "PaymentID", "paymentID", "payment_id", "payment-id", "paymentid"},
		{"ExpirePending", "ExpirePending", "expirePending", "expire_pending", "expire-pending", "expirepending"},
		{"api-keys", "APIKeys", "apiKeys", "api_keys", "api-keys", "apikeys"},
		{"ID", "ID", "id", "id", "id", "id"},
	}
	for _, c := range cases {
		got := []string{camel(c.in), lowerCamel(c.in), snake(c.in), kebab(c.in), joined(c.in)}
		want := []string{c.camel, c.lower, c.snake, c.kebab, c.joined}
		if !slices.Equal(got, want) {
			t.Errorf("%q: got %q, want %q", c.in, got, want)
		}
	}
}

func TestSqlcName(t *testing.T) {
	// sqlc only knows the "id" initialism.
	cases := map[string]string{"id": "ID", "customer_id": "CustomerID", "amount_cents": "AmountCents", "api_url": "ApiUrl"}
	for in, want := range cases {
		if got := sqlcName(in); got != want {
			t.Errorf("sqlcName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestProtoGoName(t *testing.T) {
	// As protoc-gen-go names fields.
	cases := map[string]string{"id": "Id", "customer_id": "CustomerId", "line2_text": "Line2Text", "result": "Result"}
	for in, want := range cases {
		if got := protoGoName(in); got != want {
			t.Errorf("protoGoName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSafeIdent(t *testing.T) {
	if got := safeIdent("type", "item"); got != "item" {
		t.Errorf("keyword: got %q", got)
	}
	if got := safeIdent("ctx", "item", "ctx"); got != "item" {
		t.Errorf("taken: got %q", got)
	}
	if got := safeIdent("payment", "item", "ctx"); got != "payment" {
		t.Errorf("free: got %q", got)
	}
}
