// Package similarity detects look-alike strings: typosquatted domains,
// confusable package names and spoofed display names.
//
// Levenshtein distance counts insertions, deletions and substitutions with a
// two-row dynamic programme, O(m·n) time and O(min(m,n)) space. Jaro-Winkler
// scores 0..1 and boosts strings sharing a prefix, which suits names.
// Raw comparison misses homoglyphs (Cyrillic "а" vs Latin "a") and Punycode
// (xn--) labels, so Detector first decodes Punycode through an injected IDNA
// converter, then folds confusables, then compares. (Exact-hash checks such
// as SSDEEP/TLSH for binaries were merged into this entry; no maintained Go
// TLSH implementation was identified.)
package similarity

import "strings"

// Levenshtein returns the edit distance between a and b (by rune).
func Levenshtein(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	if len(ra) < len(rb) {
		ra, rb = rb, ra
	}
	prev := make([]int, len(rb)+1)
	cur := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev, cur = cur, prev
	}
	return prev[len(rb)]
}

// JaroWinkler returns similarity in [0,1] with the standard 0.1 prefix scale.
func JaroWinkler(a, b string) float64 {
	ra, rb := []rune(a), []rune(b)
	if len(ra) == 0 && len(rb) == 0 {
		return 1
	}
	window := max(len(ra), len(rb))/2 - 1
	window = max(window, 0)
	ma, mb := make([]bool, len(ra)), make([]bool, len(rb))
	matches := 0
	for i := range ra {
		for j := max(0, i-window); j < min(len(rb), i+window+1); j++ {
			if !mb[j] && ra[i] == rb[j] {
				ma[i], mb[j] = true, true
				matches++
				break
			}
		}
	}
	if matches == 0 {
		return 0
	}
	trans, k := 0, 0
	for i := range ra {
		if !ma[i] {
			continue
		}
		for !mb[k] {
			k++
		}
		if ra[i] != rb[k] {
			trans++
		}
		k++
	}
	m := float64(matches)
	jaro := (m/float64(len(ra)) + m/float64(len(rb)) + (m-float64(trans)/2)/m) / 3
	prefix := 0
	for prefix < min(4, len(ra), len(rb)) && ra[prefix] == rb[prefix] {
		prefix++
	}
	return jaro + float64(prefix)*0.1*(1-jaro)
}

// IDNA converts Punycode labels (xn--...) to Unicode so homoglyphs can be
// folded. golang.org/x/net/idna.Lookup satisfies it (see adapters/xidna).
type IDNA interface {
	ToUnicode(s string) (string, error)
}

// Distance is a pluggable edit-distance function (agnivade/levenshtein fits).
type Distance func(a, b string) int

// Detector flags candidates within MaxEdits of a protected name.
type Detector struct {
	protected []string
	maxEdits  int
	idna      IDNA
	dist      Distance
	fold      *strings.Replacer
}

// NewDetector builds a detector. idna may be nil (no IDNA step); dist nil
// means Levenshtein.
func NewDetector(protected []string, maxEdits int, idna IDNA, dist Distance) *Detector {
	if dist == nil {
		dist = Levenshtein
	}
	d := &Detector{maxEdits: maxEdits, idna: idna, dist: dist,
		fold: strings.NewReplacer(
			"а", "a", "е", "e", "о", "o", "р", "p", "с", "c", "х", "x", "і", "i", "ӏ", "l", // Cyrillic
			"0", "o", "1", "l", "rn", "m", "vv", "w",
		)}
	for _, p := range protected {
		d.protected = append(d.protected, d.normalise(p))
	}
	return d
}

func (d *Detector) normalise(s string) string {
	return d.fold.Replace(strings.ToLower(s))
}

// Suspicious returns the protected name a candidate imitates, if any.
func (d *Detector) Suspicious(candidate string) (string, bool) {
	lower := strings.ToLower(candidate)
	c := lower
	if d.idna != nil && strings.Contains(c, "xn--") {
		if u, err := d.idna.ToUnicode(c); err == nil {
			c = u
		}
	}
	c = d.normalise(c)
	for _, p := range d.protected {
		if c == p {
			if lower != p {
				return p, true // identical once decoded and folded: a homoglyph
			}
			continue // the genuine name
		}
		if d.dist(c, p) <= d.maxEdits {
			return p, true
		}
	}
	return "", false
}
