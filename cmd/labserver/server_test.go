package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/backoff"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/randx"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/hmacsig"
)

const testSecret = "0123456789abcdef0123456789abcdef-test-only"

func epoch() time.Time { return time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC) }

type harness struct {
	h   http.Handler
	clk *clock.Fake
	dir *memDirectory
}

func newHarness(t *testing.T, mutate func(*Config)) harness {
	t.Helper()
	cfg := Config{
		WebhookSecret: []byte(testSecret), RatePerSec: 100, Burst: 1000,
		UpstreamLatency: 20 * time.Millisecond,
	}
	if mutate != nil {
		mutate(&cfg)
	}
	clk := clock.NewFake(epoch())
	rnd := randx.NewDeterministic(1)
	d, dir, err := build(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)), clk, rnd)
	if err != nil {
		t.Fatal(err)
	}
	// Short retries so failure tests run in milliseconds.
	d.Retry = backoff.New(backoff.Policy{Base: time.Millisecond, Cap: 2 * time.Millisecond, MaxAttempts: 2, Jitter: backoff.Full}, rnd, backoff.TimerSleeper{})
	s, err := NewServer(d)
	if err != nil {
		t.Fatal(err)
	}
	return harness{h: s.Handler(), clk: clk, dir: dir}
}

func (h harness) do(method, target, remote string, body []byte, hdr map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, bytes.NewReader(body))
	r.RemoteAddr = remote
	for k, v := range hdr {
		r.Header.Set(k, v)
	}
	w := httptest.NewRecorder()
	h.h.ServeHTTP(w, r)
	return w
}

const client = "203.0.113.10:51000" // TEST-NET-3, not on the demo blocklist

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("status %d body %q: %v", w.Code, w.Body.String(), err)
	}
	return m
}

func TestHealthAndIOC(t *testing.T) {
	h := newHarness(t, nil)
	if w := h.do("GET", "/healthz", client, nil, nil); w.Code != 200 || decode(t, w)["wiring"] != wiring {
		t.Fatalf("healthz %d %s", w.Code, w.Body)
	}
	cases := []struct {
		q    string
		key  string
		want bool
	}{
		{"ip=198.51.100.7", "blocked", true},
		{"ip=2001:db8:bad::1", "blocked", true},
		{"ip=192.0.2.1", "blocked", false},
		{"domain=Malware.Example.", "malicious", true},
		{"domain=intranet.example", "malicious", false},
	}
	for _, c := range cases {
		w := h.do("GET", "/v1/ioc/check?"+c.q, client, nil, nil)
		if w.Code != 200 || decode(t, w)[c.key] != c.want {
			t.Errorf("%s: %d %s", c.q, w.Code, w.Body)
		}
	}
	if w := h.do("GET", "/v1/ioc/check?ip=999.1.1.1", client, nil, nil); w.Code != 400 {
		t.Errorf("bad ip: %d", w.Code)
	}
}

func TestBlockedClientIsRejected(t *testing.T) {
	h := newHarness(t, nil)
	if w := h.do("GET", "/healthz", "198.51.100.9:4444", nil, nil); w.Code != http.StatusForbidden {
		t.Fatalf("got %d", w.Code)
	}
	if w := h.do("GET", "/healthz", "not-an-address", nil, nil); w.Code != http.StatusForbidden {
		t.Fatalf("unparseable RemoteAddr must fail closed, got %d", w.Code)
	}
}

func TestRateLimit(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.RatePerSec, c.Burst = 1, 5 })
	for i := range 5 {
		if w := h.do("GET", "/healthz", client, nil, nil); w.Code != 200 {
			t.Fatalf("request %d: %d", i, w.Code)
		}
	}
	if w := h.do("GET", "/healthz", client, nil, nil); w.Code != http.StatusTooManyRequests {
		t.Fatalf("6th request: %d", w.Code)
	}
	if w := h.do("GET", "/healthz", "203.0.113.11:1", nil, nil); w.Code != 200 {
		t.Fatalf("other client should have its own bucket: %d", w.Code)
	}
	h.clk.Advance(time.Second)
	if w := h.do("GET", "/healthz", client, nil, nil); w.Code != 200 {
		t.Fatalf("after refill: %d", w.Code)
	}
}

func TestWebhooks(t *testing.T) {
	h := newHarness(t, nil)
	body := []byte(`{"type":"device.enrolled","id":"evt_1"}`)
	sig := hmacsig.Sign([]byte(testSecret), body, h.clk.Now())
	if w := h.do("POST", "/hooks", client, body, map[string]string{SignatureHeader: sig}); w.Code != http.StatusNoContent {
		t.Fatalf("valid: %d %s", w.Code, w.Body)
	}
	if w := h.do("POST", "/hooks", client, body, map[string]string{SignatureHeader: sig}); w.Code != http.StatusUnauthorized {
		t.Fatalf("replay: %d", w.Code)
	}
	tampered := bytes.Replace(body, []byte("evt_1"), []byte("evt_2"), 1)
	if w := h.do("POST", "/hooks", client, tampered, map[string]string{SignatureHeader: sig}); w.Code != http.StatusUnauthorized {
		t.Fatalf("tampered: %d", w.Code)
	}
	old := hmacsig.Sign([]byte(testSecret), tampered, h.clk.Now().Add(-time.Hour))
	if w := h.do("POST", "/hooks", client, tampered, map[string]string{SignatureHeader: old}); w.Code != http.StatusUnauthorized {
		t.Fatalf("stale: %d", w.Code)
	}
}

func TestProfileStampedeIsCoalescedThenCached(t *testing.T) {
	h := newHarness(t, nil)
	var wg sync.WaitGroup
	codes := make([]int, 50)
	for i := range codes {
		wg.Add(1)
		go func() {
			defer wg.Done()
			codes[i] = h.do("GET", "/v1/profile/jdoe", client, nil, nil).Code
		}()
	}
	wg.Wait()
	for i, c := range codes {
		if c != 200 {
			t.Fatalf("request %d: %d", i, c)
		}
	}
	if n := h.dir.calls.Load(); n != 1 {
		t.Fatalf("upstream called %d times for one cold key", n)
	}
	w := h.do("GET", "/v1/profile/jdoe", client, nil, nil)
	if decode(t, w)["source"] != "cache" {
		t.Fatalf("expected cache hit: %s", w.Body)
	}
	if w := h.do("GET", "/v1/profile/nobody", client, nil, nil); w.Code != http.StatusNotFound {
		t.Fatalf("unknown id: %d", w.Code)
	}
	if w := h.do("GET", "/v1/profile/..%2Fetc", client, nil, nil); w.Code != http.StatusBadRequest {
		t.Fatalf("bad id: %d", w.Code)
	}
}

func TestBreakerOpensWhenUpstreamIsDown(t *testing.T) {
	h := newHarness(t, func(c *Config) { c.UpstreamLatency = 0 })
	h.dir.down.Store(true)
	got503 := false
	for range 5 {
		w := h.do("GET", "/v1/profile/asmith", client, nil, nil)
		if w.Code == http.StatusServiceUnavailable && w.Header().Get("Retry-After") != "" {
			got503 = true
			break
		}
		if w.Code != http.StatusBadGateway {
			t.Fatalf("unexpected %d %s", w.Code, w.Body)
		}
	}
	if !got503 {
		t.Fatal("breaker never opened")
	}
	before := h.dir.calls.Load()
	h.do("GET", "/v1/profile/asmith", client, nil, nil)
	if h.dir.calls.Load() != before {
		t.Fatal("open breaker still called the upstream")
	}
}

func TestRunServesAndShutsDown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan string, 1)
	errc := make(chan error, 1)
	env := func(k string) string {
		if k == "LAB_WEBHOOK_SECRET" {
			return testSecret
		}
		return ""
	}
	go func() { errc <- run(ctx, []string{"-addr", "127.0.0.1:0"}, env, io.Discard, ready) }()
	var addr string
	select {
	case addr = <-ready:
	case err := <-errc:
		t.Fatal(err)
	}
	resp, err := http.Get("http://" + addr + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || !strings.Contains(string(b), `"ok"`) {
		t.Fatalf("%d %s", resp.StatusCode, b)
	}
	cancel()
	if err := <-errc; err != nil {
		t.Fatalf("run returned %v", err)
	}
	if err := run(context.Background(), nil, func(string) string { return "short" }, io.Discard, nil); err == nil {
		t.Fatal("short secret must be refused")
	}
}
