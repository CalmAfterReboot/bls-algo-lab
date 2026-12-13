package hmacsig_test

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/platform/clock"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/hmacsig"
)

func secret() []byte { return bytes.Repeat([]byte("k"), 32) }

func TestVerify(t *testing.T) {
	clk := clock.NewFake(time.Unix(1_800_000_000, 0))
	v, err := hmacsig.NewVerifier(hmacsig.Config{Secret: secret(), Tolerance: 5 * time.Minute, MaxReplays: 100, MaxBody: 1 << 20}, clk)
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"event":"push"}`)
	h := hmacsig.Sign(secret(), body, clk.Now())
	if err := v.Verify(h, body); err != nil {
		t.Fatal(err)
	}
	cases := map[string]struct {
		header string
		body   []byte
		want   error
	}{
		"replay":   {h, body, hmacsig.ErrReplay},
		"tampered": {hmacsig.Sign(secret(), body, clk.Now().Add(time.Second)), []byte(`{"event":"delete"}`), hmacsig.ErrSignature},
		"stale":    {hmacsig.Sign(secret(), body, clk.Now().Add(-10*time.Minute)), body, hmacsig.ErrStale},
		"garbage":  {"v1=zz", body, hmacsig.ErrHeader},
	}
	for name, c := range cases {
		if err := v.Verify(c.header, c.body); !errors.Is(err, c.want) {
			t.Errorf("%s: got %v want %v", name, err, c.want)
		}
	}
}

// ExampleVerifier_Middleware receives a CI webhook.
func ExampleVerifier_Middleware() {
	clk := clock.NewFake(time.Unix(1_800_000_000, 0))
	v, _ := hmacsig.NewVerifier(hmacsig.Config{Secret: secret(), Tolerance: 5 * time.Minute, MaxReplays: 10_000, MaxBody: 1 << 20}, clk)
	h := v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusAccepted) }), "X-Signature")

	body := `{"pipeline":"deploy","status":"success"}`
	req := httptest.NewRequest(http.MethodPost, "/hooks/ci", strings.NewReader(body))
	req.Header.Set("X-Signature", hmacsig.Sign(secret(), []byte(body), clk.Now()))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	fmt.Println(rec.Code)
	// Output: 202
}
