//go:build e2e

// Package e2e runs the built binaries against real Postgres, Kafka, Redis
// and Jaeger (testcontainers) and checks what only the wiring in cmd/* can
// break: an order created through the API is confirmed by the worker, in one
// trace; wrong requests, pages, CORS and the shared rate limit
// (guards_test.go); the trace id in an error response opens that request's
// trace in Jaeger; and a job runs once per tick across two scheduler instances.
//
//	make e2e   # go test -tags e2e ./test/e2e/...
package e2e

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	tckafka "github.com/testcontainers/testcontainers-go/modules/kafka"
	tcpostgres "github.com/testcontainers/testcontainers-go/modules/postgres"
	tcredis "github.com/testcontainers/testcontainers-go/modules/redis"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	bin       string   // folder with the built binaries
	env       []string // connection settings shared by all binaries
	jaegerAPI string   // Jaeger query API base URL
)

func TestMain(m *testing.M) { os.Exit(run(m)) }

func run(m *testing.M) int {
	ctx := context.Background()
	dir, err := os.MkdirTemp("", "e2e-bin")
	if err != nil {
		log.Print(err)
		return 1
	}
	defer os.RemoveAll(dir)
	bin = dir
	build := exec.CommandContext(ctx, "go", "build", "-o", bin+string(filepath.Separator), "./cmd/...")
	build.Dir = "../.."
	if out, err := build.CombinedOutput(); err != nil {
		log.Printf("build: %v\n%s", err, out)
		return 1
	}

	var (
		pg                *tcpostgres.PostgresContainer
		kc                *tckafka.KafkaContainer
		rc                *tcredis.RedisContainer
		jc                *testcontainers.DockerContainer
		pgURL, redisURL   string
		otlpURL           string
		brokers           []string
		pgErr, kErr, rErr error
		jErr              error
		wg                sync.WaitGroup
	)
	wg.Go(func() {
		pg, pgErr = tcpostgres.Run(ctx, "postgres:17-alpine", tcpostgres.BasicWaitStrategies())
		if pgErr == nil {
			pgURL, pgErr = pg.ConnectionString(ctx, "sslmode=disable")
		}
	})
	wg.Go(func() {
		kc, kErr = tckafka.Run(ctx, "confluentinc/confluent-local:7.5.0", tckafka.WithClusterID("hex-e2e"))
		if kErr == nil {
			brokers, kErr = kc.Brokers(ctx)
		}
	})
	wg.Go(func() {
		rc, rErr = tcredis.Run(ctx, "redis:7-alpine")
		if rErr == nil {
			redisURL, rErr = rc.ConnectionString(ctx)
		}
	})
	wg.Go(func() {
		jc, jErr = testcontainers.Run(ctx, "jaegertracing/jaeger:2.11.0",
			testcontainers.WithExposedPorts("4318/tcp", "16686/tcp"),
			testcontainers.WithWaitStrategy(wait.ForHTTP("/").WithPort("16686/tcp")))
		if jErr == nil {
			otlpURL, jErr = jc.PortEndpoint(ctx, "4318/tcp", "http")
		}
		if jErr == nil {
			jaegerAPI, jErr = jc.PortEndpoint(ctx, "16686/tcp", "http")
		}
	})
	wg.Wait()
	defer func() {
		for _, c := range []testcontainers.Container{pg, kc, rc, jc} {
			_ = testcontainers.TerminateContainer(c)
		}
	}()
	if pgErr != nil || kErr != nil || rErr != nil || jErr != nil {
		log.Printf("start containers: postgres %v, kafka %v, redis %v, jaeger %v", pgErr, kErr, rErr, jErr)
		return 1
	}
	env = []string{
		"POSTGRES_URL=" + pgURL,
		"KAFKA_BROKERS=" + strings.Join(brokers, ","),
		"KAFKA_AUTO_CREATE_TOPICS=true",
		"REDIS_URL=" + redisURL,
		"CURSOR_SECRET=e2e-cursor-secret",
		"LOG_FORMAT=json",
		"OTEL_TRACES_EXPORTER=otlp",
		"OTEL_EXPORTER_OTLP_ENDPOINT=" + otlpURL,
		"OTEL_METRICS_EXPORTER=none",  // Jaeger takes traces only
		"OTEL_BSP_SCHEDULE_DELAY=200", // send spans within 0.2 s, not 5 s
	}
	migrate := exec.CommandContext(ctx, filepath.Join(bin, "migrate"), "up")
	migrate.Env = append(os.Environ(), env...)
	if out, err := migrate.CombinedOutput(); err != nil {
		log.Printf("migrate: %v\n%s", err, out)
		return 1
	}
	return m.Run()
}

// proc is a running binary whose JSON log lines are kept.
type proc struct {
	cmd  *exec.Cmd
	mu   sync.Mutex
	logs []map[string]any
	done chan error
}

func start(t *testing.T, name string, extra ...string) *proc {
	t.Helper()
	// Not CommandContext: the cleanup stops it with SIGTERM, to check a clean exit.
	p := &proc{cmd: exec.Command(filepath.Join(bin, name)), done: make(chan error, 1)} //nolint:noctx // see above
	p.cmd.Env = append(append(os.Environ(), env...), extra...)
	out, err := p.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p.cmd.Stderr = p.cmd.Stdout
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	read := make(chan struct{})
	go func() {
		defer close(read)
		sc := bufio.NewScanner(out)
		for sc.Scan() {
			var rec map[string]any
			if json.Unmarshal(sc.Bytes(), &rec) != nil {
				rec = map[string]any{"msg": sc.Text()}
			}
			p.mu.Lock()
			p.logs = append(p.logs, rec)
			p.mu.Unlock()
		}
	}()
	go func() { <-read; p.done <- p.cmd.Wait() }()
	t.Cleanup(func() {
		if err := p.stop(); err != nil {
			t.Errorf("%s: did not stop cleanly: %v", name, err)
		}
		if t.Failed() {
			for _, l := range p.lines() {
				t.Logf("%s: %v", name, l)
			}
		}
	})
	return p
}

// stop sends SIGTERM, like Kubernetes does, and waits for a clean exit.
func (p *proc) stop() error {
	if p.cmd.ProcessState != nil {
		return nil
	}
	_ = p.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case err := <-p.done:
		return err
	case <-time.After(20 * time.Second):
		_ = p.cmd.Process.Kill()
		return fmt.Errorf("no exit 20s after SIGTERM")
	}
}

func (p *proc) lines() []map[string]any {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]map[string]any(nil), p.logs...)
}

// find returns the log records with msg and the given fields.
func (p *proc) find(msg string, fields map[string]string) []map[string]any {
	var out []map[string]any
	for _, l := range p.lines() {
		if l["msg"] != msg {
			continue
		}
		ok := true
		for k, v := range fields {
			if fmt.Sprint(l[k]) != v {
				ok = false
			}
		}
		if ok {
			out = append(out, l)
		}
	}
	return out
}

func freeAddr(t *testing.T) string {
	t.Helper()
	ln, err := new(net.ListenConfig).Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	return ln.Addr().String()
}

func waitReady(t *testing.T, addr string) {
	t.Helper()
	deadline := time.Now().Add(30 * time.Second)
	for time.Now().Before(deadline) {
		resp, err := get(t, "http://"+addr+"/readyz")
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode == http.StatusOK {
				return
			}
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("%s not ready after 30s", addr)
}

func get(t *testing.T, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	return http.DefaultClient.Do(req)
}

func TestOrderIsConfirmedByWorkerInOneTrace(t *testing.T) {
	apiAddr, workerAddr := freeAddr(t), freeAddr(t)
	api := start(t, "api", "HTTP_ADDR="+apiAddr)
	worker := start(t, "worker", "HEALTH_ADDR="+workerAddr, "LOG_LEVEL=debug")
	waitReady(t, apiAddr)
	waitReady(t, workerAddr)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "http://"+apiAddr+"/v1/orders",
		strings.NewReader(`{"customer_id":"c1","amount_cents":1250,"currency":"USD"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var created struct{ ID, Status string }
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated || json.Unmarshal(body, &created) != nil {
		t.Fatalf("create: %d %s", resp.StatusCode, body)
	}

	status := ""
	for deadline := time.Now().Add(60 * time.Second); time.Now().Before(deadline) && status != "confirmed"; {
		time.Sleep(250 * time.Millisecond)
		resp, err := get(t, "http://"+apiAddr+"/v1/orders/"+created.ID)
		if err != nil {
			t.Fatal(err)
		}
		var o struct{ Status string }
		_ = json.NewDecoder(resp.Body).Decode(&o)
		resp.Body.Close()
		status = o.Status
	}
	if status != "confirmed" {
		t.Fatalf("order %s is %q after 60s, want confirmed by the worker", created.ID, status)
	}

	posts := api.find("http request", map[string]string{"method": "POST", "path": "/v1/orders"})
	handled := worker.find("pubsub: handled", map[string]string{"message_id": "order-created:" + created.ID})
	if len(posts) != 1 || len(handled) != 1 {
		t.Fatalf("found %d API request logs and %d worker logs, want 1 each", len(posts), len(handled))
	}
	apiTrace, workerTrace := posts[0]["trace_id"], handled[0]["trace_id"]
	if apiTrace == nil || apiTrace != workerTrace {
		t.Fatalf("trace ids: api %v, worker %v; want the same trace", apiTrace, workerTrace)
	}
}

// T9.6: the trace id in an error response opens the request's trace in
// Jaeger, with the route-named HTTP span and the use case under it.
func TestErrorTraceIDOpensTraceInJaeger(t *testing.T) {
	apiAddr := freeAddr(t)
	start(t, "api", "HTTP_ADDR="+apiAddr)
	waitReady(t, apiAddr)

	resp, err := get(t, "http://"+apiAddr+"/v1/orders/no-such-order")
	if err != nil {
		t.Fatal(err)
	}
	var body struct {
		Error struct {
			TraceID string `json:"trace_id"`
		}
	}
	_ = json.NewDecoder(resp.Body).Decode(&body)
	resp.Body.Close()
	traceID := body.Error.TraceID
	if resp.StatusCode != http.StatusNotFound || len(traceID) != 32 || resp.Header.Get("X-Trace-ID") != traceID {
		t.Fatalf("got %d, trace_id %q, X-Trace-ID %q; want 404 with the same 32-hex id in both",
			resp.StatusCode, traceID, resp.Header.Get("X-Trace-ID"))
	}

	var spans []string
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline) && !containsAll(spans, "GET /v1/orders/{id}", "Orders.Get"); {
		time.Sleep(250 * time.Millisecond)
		spans = traceSpans(t, traceID)
	}
	if !containsAll(spans, "GET /v1/orders/{id}", "Orders.Get") {
		t.Fatalf("trace %s in Jaeger has spans %v; want the route-named HTTP span and Orders.Get", traceID, spans)
	}
}

// T10.3: DEBUG_ADDR serves pprof on its own port, not on the public one,
// and /debug/loglevel changes the running process's level.
func TestDebugServer(t *testing.T) {
	apiAddr, debugAddr := freeAddr(t), freeAddr(t)
	api := start(t, "api", "HTTP_ADDR="+apiAddr, "DEBUG_ADDR="+debugAddr)
	waitReady(t, apiAddr)

	status := func(method, url, body string) int {
		t.Helper()
		req, err := http.NewRequestWithContext(t.Context(), method, url, strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, resp.Body)
		resp.Body.Close()
		return resp.StatusCode
	}
	if got := status(http.MethodGet, "http://"+debugAddr+"/debug/pprof/heap", ""); got != http.StatusOK {
		t.Fatalf("debug port pprof = %d, want 200", got)
	}
	for _, path := range []string{"/debug/pprof/", "/debug/vars", "/debug/loglevel"} {
		if got := status(http.MethodGet, "http://"+apiAddr+path, ""); got != http.StatusNotFound {
			t.Errorf("public port %s = %d, want 404", path, got)
		}
	}

	accessLogs := func(path string) int {
		n := 0
		for _, l := range api.lines() {
			if l["msg"] == "http request" && l["path"] == path {
				n++
			}
		}
		return n
	}
	if got := status(http.MethodPut, "http://"+debugAddr+"/debug/loglevel", `{"level":"error"}`); got != http.StatusOK {
		t.Fatalf("PUT loglevel = %d", got)
	}
	status(http.MethodGet, "http://"+apiAddr+"/v1/orders/quiet", "") // 404, logged at warn
	if got := status(http.MethodPut, "http://"+debugAddr+"/debug/loglevel", `{"level":"info"}`); got != http.StatusOK {
		t.Fatalf("PUT loglevel = %d", got)
	}
	status(http.MethodGet, "http://"+apiAddr+"/v1/orders/loud", "")
	time.Sleep(300 * time.Millisecond)
	if q, l := accessLogs("/v1/orders/quiet"), accessLogs("/v1/orders/loud"); q != 0 || l != 1 {
		t.Fatalf("access log lines: %d at level error, %d at level info; want 0 and 1", q, l)
	}
}

// traceSpans returns the span names of a trace in Jaeger, or nil until it
// is there.
func traceSpans(t *testing.T, traceID string) []string {
	t.Helper()
	resp, err := get(t, jaegerAPI+"/api/traces/"+traceID)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out struct {
		Data []struct {
			Spans []struct{ OperationName string } `json:"spans"`
		} `json:"data"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&out) != nil || len(out.Data) == 0 {
		return nil
	}
	var names []string
	for _, s := range out.Data[0].Spans {
		names = append(names, s.OperationName)
	}
	return names
}

func containsAll(have []string, want ...string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			found = found || h == w
		}
		if !found {
			return false
		}
	}
	return true
}

func TestJobRunsOncePerTickAcrossInstances(t *testing.T) {
	scheds := []*proc{
		start(t, "scheduler", "HEALTH_ADDR="+freeAddr(t), "EXPIRE_EVERY=1s"),
		start(t, "scheduler", "HEALTH_ADDR="+freeAddr(t), "EXPIRE_EVERY=1s"),
	}
	time.Sleep(6 * time.Second)

	ticks := map[string]int{}
	total := 0
	for _, s := range scheds {
		for _, l := range s.find("expired pending orders", nil) {
			at, err := time.Parse(time.RFC3339Nano, fmt.Sprint(l["time"]))
			if err != nil {
				t.Fatal(err)
			}
			ticks[at.Round(time.Second).Format(time.TimeOnly)]++
			total++
		}
	}
	if total < 3 {
		t.Fatalf("%d runs in 6s, want at least 3", total)
	}
	for tick, n := range ticks {
		if n != 1 {
			t.Errorf("tick %s ran %d times, want once across both instances", tick, n)
		}
	}
	t.Logf("runs per tick: %v", ticks)
}
