// Package ahocorasick finds every occurrence of thousands of literal patterns
// in one linear pass (Aho & Corasick, 1975).
//
// Build: insert all patterns into a byte trie; then a breadth-first pass gives
// every node a failure link to the longest proper suffix that is also a trie
// path, and a dictionary link to the nearest suffix node that ends a pattern.
// Scan: follow edges, fall back along failure links on a miss, and report
// matches via dictionary links. Cost is O(text + matches), independent of the
// number of patterns, unlike looping strings.Contains (O(patterns × text)).
//
// MaxTotalBytes bounds trie memory, because pattern lists usually come from
// external threat feeds. adapters/cloudflareac wraps
// github.com/cloudflare/ahocorasick behind the same Scanner port.
package ahocorasick

import "context"

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrConfig reports empty patterns or a pattern set over the byte budget.
const ErrConfig = Error("ahocorasick: invalid pattern set")

// Scanner is the port DLP/IDS code depends on: distinct pattern indices found.
type Scanner interface {
	Scan(text []byte) []int
}

// Match is one occurrence; End is exclusive.
type Match struct {
	Pattern int
	End     int
}

type node struct {
	next     map[byte]int32
	fail     int32
	dict     int32 // nearest suffix node with output, or -1
	out      int32 // pattern ending here, or -1
	patterns []int32
}

// Matcher is an immutable automaton, safe for concurrent scans.
type Matcher struct {
	nodes []node
	lens  []int
}

// Compile builds the automaton.
func Compile(patterns []string, maxTotalBytes int) (*Matcher, error) {
	total := 0
	for _, p := range patterns {
		if p == "" {
			return nil, ErrConfig
		}
		total += len(p)
	}
	if len(patterns) == 0 || total > maxTotalBytes {
		return nil, ErrConfig
	}
	m := &Matcher{nodes: []node{{next: map[byte]int32{}, dict: -1, out: -1}}}
	for i, p := range patterns {
		cur := int32(0)
		for j := 0; j < len(p); j++ {
			nx, ok := m.nodes[cur].next[p[j]]
			if !ok {
				nx = int32(len(m.nodes))
				m.nodes = append(m.nodes, node{next: map[byte]int32{}, dict: -1, out: -1})
				m.nodes[cur].next[p[j]] = nx
			}
			cur = nx
		}
		m.nodes[cur].patterns = append(m.nodes[cur].patterns, int32(i))
		m.nodes[cur].out = int32(i)
		m.lens = append(m.lens, len(p))
	}
	queue := make([]int32, 0, len(m.nodes))
	for _, child := range m.nodes[0].next {
		queue = append(queue, child) // depth-1 nodes fail to root
	}
	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for b, v := range m.nodes[u].next {
			f := m.nodes[u].fail
			for {
				if w, ok := m.nodes[f].next[b]; ok && w != v {
					m.nodes[v].fail = w
					break
				}
				if f == 0 {
					m.nodes[v].fail = 0
					break
				}
				f = m.nodes[f].fail
			}
			fv := m.nodes[v].fail
			if m.nodes[fv].out >= 0 {
				m.nodes[v].dict = fv
			} else {
				m.nodes[v].dict = m.nodes[fv].dict
			}
			queue = append(queue, v)
		}
	}
	return m, nil
}

// FindAll calls fn for each match in order of end position; fn returns false
// to stop. ctx is checked every 64 KiB so huge payloads stay cancellable.
func (m *Matcher) FindAll(ctx context.Context, text []byte, fn func(Match) bool) error {
	cur := int32(0)
	for i := 0; i < len(text); i++ {
		if i&0xFFFF == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		for {
			if nx, ok := m.nodes[cur].next[text[i]]; ok {
				cur = nx
				break
			}
			if cur == 0 {
				break
			}
			cur = m.nodes[cur].fail
		}
		for n := cur; n > 0; n = m.nodes[n].dict {
			for _, p := range m.nodes[n].patterns {
				if !fn(Match{Pattern: int(p), End: i + 1}) {
					return nil
				}
			}
		}
	}
	return nil
}

// Scan implements Scanner: distinct pattern indices in first-seen order.
func (m *Matcher) Scan(text []byte) []int {
	seen := map[int]bool{}
	var out []int
	_ = m.FindAll(context.Background(), text, func(mt Match) bool {
		if !seen[mt.Pattern] {
			seen[mt.Pattern] = true
			out = append(out, mt.Pattern)
		}
		return true
	})
	return out
}
