package gcra_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/gcra"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestBurstAndExactRetryAfter(t *testing.T) {
	clk := clock.NewFake(time.Unix(1000, 0))
	l, err := gcra.New(gcra.Config{Limit: 10, Period: time.Second, Burst: 3, MaxKeys: 10}, clk)
	if err != nil {
		t.Fatal(err)
	}
	wantRemaining := []int{2, 1, 0}
	for i, want := range wantRemaining {
		d := l.Allow("k")
		if !d.Allowed || d.Remaining != want {
			t.Fatalf("req %d: %+v want remaining %d", i, d, want)
		}
	}
	d := l.Allow("k")
	if d.Allowed || d.RetryAfter != 100*time.Millisecond {
		t.Fatalf("4th: %+v, want RetryAfter=100ms (T = 1s/10)", d)
	}
	clk.Advance(d.RetryAfter)
	if !l.Allow("k").Allowed {
		t.Fatal("request after RetryAfter must pass")
	}
}

func TestKeyCapEvictsOnlyRecoveredKeys(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	l, _ := gcra.New(gcra.Config{Limit: 1, Period: time.Second, Burst: 1, MaxKeys: 1}, clk)
	l.Allow("a")
	if l.Allow("b").Allowed {
		t.Fatal("cap reached by an active key must refuse new keys")
	}
	clk.Advance(2 * time.Second)
	if !l.Allow("b").Allowed {
		t.Fatal("recovered key should be evicted to make room")
	}
}

// ExampleLimiter returns a precise Retry-After header from an HTTP handler.
func ExampleLimiter() {
	clk := clock.NewFake(time.Unix(0, 0))
	l, _ := gcra.New(gcra.Config{Limit: 2, Period: time.Second, Burst: 1, MaxKeys: 50_000}, clk)
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d := l.Allow(r.Header.Get("X-Tenant"))
		if !d.Allowed {
			w.Header().Set("Retry-After", strconv.FormatFloat(d.RetryAfter.Seconds(), 'f', 1, 64))
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	for range 2 {
		req := httptest.NewRequest(http.MethodPost, "/v1/sync", nil)
		req.Header.Set("X-Tenant", "school-42")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		fmt.Printf("%d retry-after=%q\n", rec.Code, rec.Header().Get("Retry-After"))
	}
	// Output:
	// 204 retry-after=""
	// 429 retry-after="0.5"
}
