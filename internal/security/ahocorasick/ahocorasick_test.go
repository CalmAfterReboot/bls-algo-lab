package ahocorasick_test

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/ahocorasick"
)

func TestClassicExample(t *testing.T) {
	// Aho & Corasick's example set: overlapping and nested patterns.
	pats := []string{"he", "she", "his", "hers"}
	m, err := ahocorasick.Compile(pats, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	var got []ahocorasick.Match
	_ = m.FindAll(context.Background(), []byte("ushers"), func(x ahocorasick.Match) bool { got = append(got, x); return true })
	want := []ahocorasick.Match{{Pattern: 1, End: 4}, {Pattern: 0, End: 4}, {Pattern: 3, End: 6}}
	if !slices.Equal(got, want) {
		t.Fatalf("got %v want %v", got, want)
	}
}

func FuzzMatchesNaive(f *testing.F) {
	f.Add([]byte("abcabcab"), "ab", "bca")
	f.Fuzz(func(t *testing.T, text []byte, p1, p2 string) {
		if p1 == "" || p2 == "" {
			return
		}
		m, err := ahocorasick.Compile([]string{p1, p2}, 1<<16)
		if err != nil {
			return
		}
		n := 0
		_ = m.FindAll(context.Background(), text, func(ahocorasick.Match) bool { n++; return true })
		naive := 0
		for _, p := range []string{p1, p2} {
			for i := 0; i+len(p) <= len(text); i++ {
				if bytes.Equal(text[i:i+len(p)], []byte(p)) {
					naive++
				}
			}
		}
		if n != naive {
			t.Fatalf("automaton %d naive %d", n, naive)
		}
	})
}

func TestBudget(t *testing.T) {
	if _, err := ahocorasick.Compile([]string{"aaaa"}, 3); err == nil {
		t.Fatal("over budget must fail")
	}
}

// ExampleMatcher is an outbound DLP check on a proxy.
func ExampleMatcher() {
	var dlp ahocorasick.Scanner // or cloudflareac.New(patterns)
	dlp, _ = ahocorasick.Compile([]string{"AKIA", "ghp_", "-----BEGIN PRIVATE KEY-----"}, 1<<20)
	payload := []byte(`{"note":"deploy with ghp_x1y2z3 and AKIAEXAMPLE"}`)
	fmt.Println(dlp.Scan(payload))
	// Output: [1 0]
}
