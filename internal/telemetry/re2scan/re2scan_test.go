package re2scan_test

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/telemetry/re2scan"
)

func TestCatastrophicPatternStaysLinear(t *testing.T) {
	re := regexp.MustCompile(`(a+)+$`)
	evil := strings.Repeat("a", 50_000) + "!"
	start := time.Now()
	if re.MatchString(evil) {
		t.Fatal("should not match")
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("RE2 should be linear, took %v", d)
	}
}

func TestExtractAndLimit(t *testing.T) {
	ex, err := re2scan.New(map[string]string{
		"ipv4": `\b(?:\d{1,3}\.){3}\d{1,3}\b`, // \b is a word boundary in a raw string
		"user": `user=(\S+)`,
	}, 4096)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := ex.Extract(`Nov 25 09:01:02 fw01 deny src=203.0.113.9 dst=10.0.0.5 user=alice`)
	if strings.Join(got["ipv4"], ",") != "203.0.113.9,10.0.0.5" || got["user"][0] != "alice" {
		t.Fatalf("got %v", got)
	}
	if _, err := ex.Extract(strings.Repeat("x", 5000)); !errors.Is(err, re2scan.ErrTooLong) {
		t.Fatal("oversized input must be rejected")
	}
	if _, err := re2scan.New(map[string]string{"bad": `(?<=x)y`}, 10); err == nil {
		t.Fatal("look-behind is not RE2 and must fail to compile")
	}
}

// ExampleExtractor enriches syslog lines in an ingestion pipeline.
func ExampleExtractor() {
	ex, _ := re2scan.New(map[string]string{"src": `src=(\S+)`, "action": `\b(allow|deny)\b`}, 8192)
	f, _ := ex.Extract("fw01 deny src=198.51.100.7 dport=3389")
	fmt.Println(f["action"], f["src"])
	// Output: [deny] [198.51.100.7]
}
