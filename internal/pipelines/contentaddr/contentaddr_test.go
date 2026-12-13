package contentaddr_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/contentaddr"
)

func TestDigestAndVerify(t *testing.T) {
	d, n, err := contentaddr.FromReader(strings.NewReader("hello"))
	if err != nil || n != 5 || d != "sha256:2cf24dba5fb0a30e26e83b2ac5b9e29e1b161e5c1fa7425e73043362938b9824" {
		t.Fatalf("%s %d %v", d, n, err)
	}
	if err := contentaddr.Verify(strings.NewReader("hellO"), d); !errors.Is(err, contentaddr.ErrMismatch) {
		t.Fatal("tampered artefact must fail")
	}
	if _, err := contentaddr.Parse("sha256:ABC"); !errors.Is(err, contentaddr.ErrFormat) {
		t.Fatal("bad digest accepted")
	}
}

func TestCacheKeyIsOrderIndependent(t *testing.T) {
	in := map[string]contentaddr.Digest{"main.go": contentaddr.Digest("sha256:" + strings.Repeat("a", 64)), "go.sum": contentaddr.Digest("sha256:" + strings.Repeat("b", 64))}
	env := map[string]string{"GOOS": "linux", "GOARCH": "amd64"}
	first := contentaddr.CacheKey("go build", in, env)
	for range 50 { // map iteration order changes run to run; the key must not
		if contentaddr.CacheKey("go build", in, env) != first {
			t.Fatal("non-deterministic cache key")
		}
	}
	env["GOARCH"] = "arm64"
	if contentaddr.CacheKey("go build", in, env) == first {
		t.Fatal("env change must change the key")
	}
}

// ExampleRequirePinned is an admission check in a deploy pipeline.
func ExampleRequirePinned() {
	for _, ref := range []string{
		"registry.local/api:latest",
		"registry.local/api@sha256:" + strings.Repeat("0", 64),
	} {
		fmt.Println(contentaddr.RequirePinned(ref) == nil)
	}
	// Output:
	// false
	// true
}

// FuzzParse: Parse must never panic, and a parsed digest must parse again
// to itself.
func FuzzParse(f *testing.F) {
	f.Add("sha256:" + strings.Repeat("ab", 32))
	f.Add("sha256:XYZ")
	f.Add("md5:00")
	f.Fuzz(func(t *testing.T, s string) {
		d, err := contentaddr.Parse(s)
		if err != nil {
			return
		}
		again, err := contentaddr.Parse(string(d))
		if err != nil || again != d {
			t.Fatalf("Parse(%q) = %q, re-parse %q %v", s, d, again, err)
		}
	})
}
