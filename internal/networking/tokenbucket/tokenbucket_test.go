package tokenbucket_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/tokenbucket"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
)

func TestBurstThenRefill(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	b, err := tokenbucket.NewBucket(1, 3, clk) // 1 token/s, burst 3
	if err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		if !b.Allow() {
			t.Fatalf("request %d should pass within burst", i)
		}
	}
	if b.Allow() {
		t.Fatal("4th request should be limited")
	}
	clk.Advance(1500 * time.Millisecond)
	if !b.Allow() || b.Allow() {
		t.Fatal("1.5s should refill exactly one whole token")
	}
	clk.Advance(time.Hour)
	if got := b.Tokens(); got != 3 {
		t.Fatalf("tokens capped at burst: got %v", got)
	}
}

func TestRegistryIsBounded(t *testing.T) {
	clk := clock.NewFake(time.Unix(0, 0))
	f := func() tokenbucket.Limiter { b, _ := tokenbucket.NewBucket(10, 10, clk); return b }
	reg, err := tokenbucket.NewRegistry(f, clk, tokenbucket.RegistryConfig{MaxKeys: 2, IdleTTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	reg.Allow("a")
	reg.Allow("b")
	if reg.Allow("c") {
		t.Fatal("full registry of active keys must fail closed")
	}
	clk.Advance(2 * time.Minute)
	if !reg.Allow("c") || reg.Len() != 1 {
		t.Fatalf("idle keys should be evicted, len=%d", reg.Len())
	}
}

func TestConfigValidation(t *testing.T) {
	if _, err := tokenbucket.NewBucket(0, 1, clock.System{}); err == nil {
		t.Fatal("zero rate must be rejected")
	}
}

// ExampleRegistry_Middleware throttles per API key in front of a handler.
func ExampleRegistry_Middleware() {
	clk := clock.NewFake(time.Unix(0, 0))
	perKey := func() tokenbucket.Limiter {
		b, _ := tokenbucket.NewBucket(5, 2, clk) // or xrate.Factory(5, 2, clk)
		return b
	}
	reg, _ := tokenbucket.NewRegistry(perKey, clk, tokenbucket.RegistryConfig{MaxKeys: 10_000, IdleTTL: 10 * time.Minute})
	h := reg.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}),
		func(r *http.Request) string { return r.Header.Get("X-API-Key") })

	for range 3 {
		req := httptest.NewRequest(http.MethodGet, "/v1/items", nil)
		req.Header.Set("X-API-Key", "tenant-a")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		fmt.Println(rec.Code)
	}
	// Output:
	// 200
	// 200
	// 429
}
