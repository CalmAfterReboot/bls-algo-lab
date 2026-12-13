package ctcompare_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/ctcompare"
)

func TestValid(t *testing.T) {
	v, err := ctcompare.NewVerifier("tok-primary", "tok-rotating-in")
	if err != nil {
		t.Fatal(err)
	}
	for tok, want := range map[string]bool{
		"tok-primary":     true,
		"tok-rotating-in": true,
		"tok-primar":      false, // prefix, different length
		"":                false,
	} {
		if got := v.Valid(tok); got != want {
			t.Errorf("Valid(%q)=%v", tok, got)
		}
	}
	if _, err := ctcompare.NewVerifier(); err == nil {
		t.Fatal("empty set must be rejected")
	}
}

// ExampleVerifier_Middleware protects an internal admin endpoint, with two
// tokens accepted during rotation.
func ExampleVerifier_Middleware() {
	v, _ := ctcompare.NewVerifier("old-token", "new-token")
	h := v.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {}))
	for _, tok := range []string{"new-token", "guess"} {
		req := httptest.NewRequest(http.MethodPost, "/admin/flush", nil)
		req.Header.Set("Authorization", "Bearer "+tok)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		fmt.Println(tok, rec.Code)
	}
	// Output:
	// new-token 200
	// guess 401
}
