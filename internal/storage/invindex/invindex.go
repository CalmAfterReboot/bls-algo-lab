// Package invindex is an inverted index: term -> sorted list of document IDs
// (a postings list), the core of Lucene, Elasticsearch, OpenSearch and Splunk.
//
// Indexing tokenises each document and appends its ID to each term's list.
// An AND query intersects the lists, smallest first, so cost depends on the
// matching documents rather than the corpus size. The danger is the term
// dictionary: indexing raw base64 payloads, UUIDs or session IDs creates
// millions of unique terms and exhausts memory. MaxTermLen and MaxTerms cap
// it, and tokens dropped that way are counted so they can be alerted on.
// heavy/bleve implements the same Searcher port with github.com/blevesearch/bleve/v2.
package invindex

import (
	"context"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// Searcher is the port log-search code depends on.
type Searcher interface {
	Index(ctx context.Context, id string, text string) error
	Search(ctx context.Context, query string) ([]string, error)
}

// Config bounds the dictionary.
type Config struct {
	MaxTermLen int // longer tokens are dropped (default 40)
	MaxTerms   int // dictionary cap (default 1,000,000)
}

// Index is a goroutine-safe in-memory inverted index.
type Index struct {
	mu       sync.RWMutex
	cfg      Config
	postings map[string][]uint32
	ids      []string
	dropped  int
}

// New returns an empty index.
func New(cfg Config) *Index {
	if cfg.MaxTermLen <= 0 {
		cfg.MaxTermLen = 40
	}
	if cfg.MaxTerms <= 0 {
		cfg.MaxTerms = 1_000_000
	}
	return &Index{cfg: cfg, postings: map[string][]uint32{}}
}

func tokens(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '.' && r != '-' && r != '_'
	})
}

// Index adds a document (IDs are assigned in insertion order, keeping every
// postings list sorted without re-sorting).
func (ix *Index) Index(ctx context.Context, id, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	ix.mu.Lock()
	defer ix.mu.Unlock()
	doc := uint32(len(ix.ids))
	ix.ids = append(ix.ids, id)
	seen := map[string]bool{}
	for _, t := range tokens(text) {
		if seen[t] {
			continue
		}
		seen[t] = true
		if len(t) > ix.cfg.MaxTermLen {
			ix.dropped++
			continue
		}
		if _, ok := ix.postings[t]; !ok && len(ix.postings) >= ix.cfg.MaxTerms {
			ix.dropped++
			continue
		}
		ix.postings[t] = append(ix.postings[t], doc)
	}
	return nil
}

// Search returns IDs of documents containing every query term.
func (ix *Index) Search(ctx context.Context, query string) ([]string, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	terms := tokens(query)
	if len(terms) == 0 {
		return nil, nil
	}
	lists := make([][]uint32, 0, len(terms))
	for _, t := range terms {
		p, ok := ix.postings[t]
		if !ok {
			return nil, nil
		}
		lists = append(lists, p)
	}
	sort.Slice(lists, func(i, j int) bool { return len(lists[i]) < len(lists[j]) })
	acc := lists[0]
	for _, l := range lists[1:] {
		acc = intersect(acc, l)
	}
	if len(acc) == 0 {
		return nil, nil
	}
	out := make([]string, len(acc))
	for i, d := range acc {
		out[i] = ix.ids[d]
	}
	return out, nil
}

func intersect(a, b []uint32) []uint32 {
	var out []uint32
	for i, j := 0, 0; i < len(a) && j < len(b); {
		switch {
		case a[i] == b[j]:
			out = append(out, a[i])
			i++
			j++
		case a[i] < b[j]:
			i++
		default:
			j++
		}
	}
	return out
}

// Stats reports dictionary size and dropped tokens.
func (ix *Index) Stats() (terms, dropped int) {
	ix.mu.RLock()
	defer ix.mu.RUnlock()
	return len(ix.postings), ix.dropped
}
