package platform_test

import (
	"context"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	otelkit "github.com/AndreeJait/go-corekit/otel"

	"github.com/AndreeJait/go-hex-starter/internal/platform"
)

func freeAddr(t *testing.T) string {
	t.Helper()
	var lc net.ListenConfig
	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()
	return addr
}

func run(t *testing.T, debugAddr string) {
	t.Helper()
	cfg := platform.Config{
		Log:       platform.Log{Format: "json", Level: "info"},
		OTel:      otelkit.Config{ServiceName: "test", TracesExporter: "none", MetricsExporter: "none"},
		DebugAddr: debugAddr,
	}
	ctx, cancel := context.WithCancel(context.Background())
	_, a, err := platform.Start(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- a.Run(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("app: %v", err)
		}
	})
}

func waitGet(t *testing.T, url string) *http.Response {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := http.Get(url) //nolint:noctx // test
		if err == nil {
			return resp
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET %s: %v", url, err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestDebugServerOnWithAddr(t *testing.T) {
	addr := freeAddr(t)
	run(t, addr)

	resp := waitGet(t, "http://"+addr+"/debug/pprof/")
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("pprof = %d", resp.StatusCode)
	}

	req, _ := http.NewRequest(http.MethodPut, "http://"+addr+"/debug/loglevel", strings.NewReader(`{"level":"debug"}`)) //nolint:noctx // test
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK || !strings.Contains(string(b), "DEBUG") {
		t.Fatalf("PUT loglevel = %d %s", resp.StatusCode, b)
	}
}
