package tokens_test

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/tokens"
)

func TestDeterministicWithInjectedEntropy(t *testing.T) {
	g := tokens.New(bytes.NewReader(bytes.Repeat([]byte{0xAB}, 64)))
	tok, err := g.Token(16)
	if err != nil {
		t.Fatal(err)
	}
	if tok != "q6urq6urq6urq6urq6urqw" {
		t.Fatalf("got %s", tok)
	}
}

func TestErrors(t *testing.T) {
	if _, err := tokens.New(nil).Token(8); !errors.Is(err, tokens.ErrTooShort) {
		t.Fatal("short token must be rejected")
	}
	if _, err := tokens.New(bytes.NewReader(nil)).Token(32); !errors.Is(err, io.EOF) {
		t.Fatalf("exhausted entropy must surface, got %v", err)
	}
}

func TestPKCEShape(t *testing.T) {
	v, c, err := tokens.New(nil).PKCE()
	if err != nil || len(v) != 43 || len(c) != 43 {
		t.Fatalf("verifier=%d challenge=%d err=%v", len(v), len(c), err)
	}
}

// ExampleGenerator issues a session cookie value.
func ExampleGenerator() {
	g := tokens.New(nil) // crypto/rand.Reader
	session, _ := g.Token(32)
	fmt.Println(len(session)) // 256 bits -> 43 base64url characters
	// Output: 43
}
