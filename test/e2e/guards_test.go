//go:build e2e

package e2e

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// request sends one request and returns the answer with its body read.
func request(t *testing.T, method, url, body string, header ...string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	for i := 0; i < len(header); i += 2 {
		req.Header.Set(header[i], header[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	return resp, string(b)
}

const order = `{"customer_id":"c1","amount_cents":1250,"currency":"USD"}`

// T11.10: wrong fields are listed, the order list has pages, and only the
// configured web origin may call the API.
func TestValidationListAndCORS(t *testing.T) {
	addr := freeAddr(t)
	start(t, "api", "HTTP_ADDR="+addr, "RATE_LIMIT_PER_MINUTE=0", "CORS_ALLOWED_ORIGINS=https://app.example.com")
	waitReady(t, addr)
	orders := "http://" + addr + "/v1/orders"

	resp, body := request(t, "POST", orders, `{"currency":"usd"}`)
	if resp.StatusCode != http.StatusBadRequest || strings.Count(body, `"field"`) != 3 {
		t.Fatalf("invalid order: %d %s, want 400 with 3 fields", resp.StatusCode, body)
	}

	var want []string
	for range 5 {
		resp, body := request(t, "POST", orders, order)
		var o struct{ ID string }
		if resp.StatusCode != http.StatusCreated || json.Unmarshal([]byte(body), &o) != nil {
			t.Fatalf("create: %d %s", resp.StatusCode, body)
		}
		want = append([]string{o.ID}, want...)
	}
	// Other tests create orders too: ours are the newest five.
	var got []string
	cursor := ""
	for len(got) < 5 {
		resp, body := request(t, "GET", orders+"?page_size=2&cursor="+url.QueryEscape(cursor), "")
		var p struct {
			Items      []struct{ ID string }
			NextCursor string `json:"next_cursor"`
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal([]byte(body), &p) != nil || len(p.Items) == 0 {
			t.Fatalf("list: %d %s", resp.StatusCode, body)
		}
		for _, it := range p.Items {
			got = append(got, it.ID)
		}
		cursor = p.NextCursor
		if cursor == "" {
			break
		}
	}
	if len(got) < 5 || !slices.Equal(got[:5], want) {
		t.Fatalf("list = %v, want %v first", got, want)
	}

	for origin, status := range map[string]int{"https://app.example.com": 204, "https://evil.example.com": 403} {
		resp, _ := request(t, "OPTIONS", orders, "", "Origin", origin, "Access-Control-Request-Method", "POST")
		if resp.StatusCode != status {
			t.Errorf("preflight from %s: %d, want %d", origin, resp.StatusCode, status)
		}
	}
}

// T11.10: two instances and both APIs share one limit.
func TestRateLimitIsShared(t *testing.T) {
	const limit = 10
	a, b := freeAddr(t), freeAddr(t)
	for _, addr := range []string{a, b} {
		// Trusting the loopback lets the test choose its client address.
		start(t, "api", "HTTP_ADDR="+addr, "TRUSTED_PROXIES=127.0.0.0/8", "RATE_LIMIT_PER_MINUTE="+strconv.Itoa(limit))
	}
	waitReady(t, a)
	waitReady(t, b)

	client := []string{"X-Forwarded-For", "203.0.113.7"}
	allowed := 0
	var refused *http.Response
	began := time.Now()
	for i := range 3 * limit {
		addr := []string{a, b}[i%2]
		resp, body := request(t, "GET", "http://"+addr+"/v1/orders", "", client...)
		switch resp.StatusCode {
		case http.StatusOK:
			allowed++
		case http.StatusTooManyRequests:
			refused = resp
		default:
			t.Fatalf("got %d %s", resp.StatusCode, body)
		}
	}
	// One request comes back every 6 seconds.
	if back := int(time.Since(began).Seconds()/6) + 1; allowed < limit || allowed > limit+back {
		t.Fatalf("%d of %d requests allowed, want about %d", allowed, 3*limit, limit)
	}
	if s, err := strconv.Atoi(refused.Header.Get("Retry-After")); err != nil || s < 1 || s > 6 {
		t.Fatalf("Retry-After = %q, want 1 to 6 seconds", refused.Header.Get("Retry-After"))
	}

	resp, body := request(t, "POST", "http://"+a+"/orders.v1.OrderService/ListOrders", "{}", client...)
	if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, "resource_exhausted") {
		t.Errorf("Connect: %d %s, want resource_exhausted", resp.StatusCode, body)
	}
	if resp, _ := request(t, "GET", "http://"+a+"/v1/orders", "", "X-Forwarded-For", "203.0.113.8"); resp.StatusCode != http.StatusOK {
		t.Errorf("another client: %d, want 200", resp.StatusCode)
	}
	if resp, _ := request(t, "GET", "http://"+a+"/livez", "", client...); resp.StatusCode != http.StatusOK {
		t.Errorf("livez is limited: %d", resp.StatusCode)
	}
}

// Without Redis the API keeps serving, without a limit and without waiting
// long, both when connections are refused and when nothing answers.
func TestAPIWorksWithoutRedis(t *testing.T) {
	silent, err := new(net.ListenConfig).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer silent.Close() // accepts connections and never replies
	for name, redis := range map[string]string{"refused": freeAddr(t), "silent": silent.Addr().String()} {
		t.Run(name, func(t *testing.T) {
			addr := freeAddr(t)
			start(t, "api", "HTTP_ADDR="+addr, "REDIS_URL=redis://"+redis, "RATE_LIMIT_PER_MINUTE=1")
			waitReady(t, addr)
			for range 5 {
				began := time.Now()
				resp, body := request(t, "GET", "http://"+addr+"/v1/orders", "")
				if resp.StatusCode != http.StatusOK {
					t.Fatalf("got %d %s", resp.StatusCode, body)
				}
				if d := time.Since(began); d > time.Second {
					t.Errorf("request took %v", d)
				}
			}
		})
	}
}
