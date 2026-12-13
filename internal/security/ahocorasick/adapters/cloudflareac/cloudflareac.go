// Package cloudflareac adapts github.com/cloudflare/ahocorasick to
// ahocorasick.Scanner.
//
// Verified against commit 054963ec9396 (2024-09-16, the newest; the repo has
// no tags and no go.mod): ahocorasick.go:207 NewStringMatcher(dictionary []string) *Matcher
// and :224 (*Matcher).Match(in []byte) []int, which returns the indices of
// patterns found.
package cloudflareac

import "github.com/cloudflare/ahocorasick"

// Scanner wraps a cloudflare Matcher.
type Scanner struct{ m *ahocorasick.Matcher }

// New compiles patterns.
func New(patterns []string) *Scanner { return &Scanner{m: ahocorasick.NewStringMatcher(patterns)} }

// Scan implements ahocorasick.Scanner.
func (s *Scanner) Scan(text []byte) []int { return s.m.Match(text) }
