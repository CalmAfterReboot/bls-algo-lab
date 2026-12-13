// Package entropy measures Shannon entropy and uses it, with context rules,
// to flag likely secrets in text (commits, logs, configs).
//
// H = -Σ p(b)·log2 p(b) over byte frequencies, between 0 and 8 bits per byte.
// Packed or encrypted binaries sit above about 7.2; English text sits near 4.
// On its own, entropy floods analysts with false positives (UUIDs, hashes,
// minified JS), so Scanner applies a charset-aware threshold, a minimum
// length and an allowlist of benign formats.
package entropy

import (
	"math"
	"regexp"
	"strings"
)

// Shannon returns bits per byte of data.
func Shannon(data []byte) float64 {
	if len(data) == 0 {
		return 0
	}
	var freq [256]int
	for _, b := range data {
		freq[b]++
	}
	n := float64(len(data))
	h := 0.0
	for _, c := range freq {
		if c > 0 {
			p := float64(c) / n
			h -= p * math.Log2(p)
		}
	}
	return h
}

// Finding is one suspected secret.
type Finding struct {
	Token   string
	Entropy float64
}

// Config tunes the scanner.
type Config struct {
	MinLen        int     // ignore shorter tokens (default 20)
	Base64Thresh  float64 // default 4.5 bits/char
	HexThresh     float64 // default 3.0 bits/char (hex tops out at 4.0)
	BenignPattern []string
}

// Scanner flags high-entropy tokens.
type Scanner struct {
	cfg    Config
	benign []*regexp.Regexp
}

// NewScanner compiles benign patterns (UUIDs are always benign).
func NewScanner(cfg Config) (*Scanner, error) {
	if cfg.MinLen == 0 {
		cfg.MinLen = 20
	}
	if cfg.Base64Thresh == 0 {
		cfg.Base64Thresh = 4.5
	}
	if cfg.HexThresh == 0 {
		cfg.HexThresh = 3.0
	}
	pats := append([]string{`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`}, cfg.BenignPattern...)
	s := &Scanner{cfg: cfg}
	for _, p := range pats {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, err
		}
		s.benign = append(s.benign, re)
	}
	return s, nil
}

// Scan splits text on characters that cannot appear in tokens and returns
// tokens above the threshold for their character set.
func (s *Scanner) Scan(text string) []Finding {
	isTok := func(r rune) bool {
		return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || strings.ContainsRune("+/=_-", r)
	}
	var out []Finding
	for _, tok := range strings.FieldsFunc(text, func(r rune) bool { return !isTok(r) }) {
		if len(tok) < s.cfg.MinLen || s.isBenign(tok) {
			continue
		}
		h := Shannon([]byte(tok))
		thresh := s.cfg.Base64Thresh
		if isHex(tok) {
			thresh = s.cfg.HexThresh
		}
		if h >= thresh {
			out = append(out, Finding{Token: tok, Entropy: h})
		}
	}
	return out
}

func (s *Scanner) isBenign(tok string) bool {
	for _, re := range s.benign {
		if re.MatchString(tok) {
			return true
		}
	}
	return false
}

func isHex(s string) bool {
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}
