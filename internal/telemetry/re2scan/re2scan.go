// Package re2scan extracts fields from untrusted text with Go's regexp
// package, which implements RE2 semantics: matching simulates the automaton
// over a set of states instead of backtracking, and the package docs
// guarantee time linear in the size of the input.
//
// Backtracking engines (PCRE, Python re, JavaScript RegExp, Go's third-party
// regexp2) can take exponential time on patterns like (a+)+$ against
// "aaaa…!", so a 30-byte header can pin a WAF core at 100% (ReDoS). RE2 gives
// that up for safety: no backreferences and no look-around. Patterns are
// compiled once in the constructor (never as package-level variables) and
// inputs are size-capped, because linear in a 1 GB line is still slow.
package re2scan

import (
	"fmt"
	"regexp"
	"sort"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrTooLong rejects inputs above the configured cap.
const ErrTooLong = Error("re2scan: input exceeds limit")

type field struct {
	name string
	re   *regexp.Regexp
}

// Extractor applies named patterns. Safe for concurrent use (*regexp.Regexp is).
type Extractor struct {
	fields   []field
	maxInput int
}

// New compiles patterns (name -> RE2 expression). If a pattern has a
// capture group, the first group is extracted; otherwise the whole match.
func New(patterns map[string]string, maxInput int) (*Extractor, error) {
	e := &Extractor{maxInput: maxInput}
	names := make([]string, 0, len(patterns))
	for n := range patterns {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		re, err := regexp.Compile(patterns[n])
		if err != nil {
			return nil, fmt.Errorf("re2scan: field %s: %w", n, err)
		}
		e.fields = append(e.fields, field{name: n, re: re})
	}
	return e, nil
}

// Extract returns every match per field name.
func (e *Extractor) Extract(line string) (map[string][]string, error) {
	if len(line) > e.maxInput {
		return nil, ErrTooLong
	}
	out := map[string][]string{}
	for _, f := range e.fields {
		for _, m := range f.re.FindAllStringSubmatch(line, -1) {
			v := m[0]
			if len(m) > 1 {
				v = m[1]
			}
			out[f.name] = append(out[f.name], v)
		}
	}
	return out, nil
}
