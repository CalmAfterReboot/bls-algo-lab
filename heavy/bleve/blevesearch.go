// Package blevesearch implements invindex.Searcher on Bleve, a full-text
// engine with analysers, BM25-style scoring and on-disk segments.
//
// Verified against github.com/blevesearch/bleve/v2 v2.6.3 source:
// index.go:291 New(path string, mapping mapping.IndexMapping) (Index, error);
// index.go:300 NewMemOnly; index.go:320 Open(path string) (Index, error);
// mapping.go:20 NewIndexMapping(); query.go:224 NewQueryStringQuery(q string);
// search.go:469 NewSearchRequestOptions(q, size, from int, explain bool);
// index.go:247 Index(id string, data interface{}) error;
// index.go:260 SearchInContext(ctx, *SearchRequest) (*SearchResult, error);
// search.go:554 SearchResult.Hits; search/search.go:143 DocumentMatch.ID.
//
// Security: the query-string syntax lets users write field:, wildcard and
// regexp queries. Wildcards and regexps can be expensive, so cap the query
// length and the result size, and always pass a context with a deadline.
package blevesearch

import (
	"context"
	"errors"
	"os"

	"github.com/blevesearch/bleve/v2"
)

// Error is the package's constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrQueryTooLong rejects oversized query strings.
const ErrQueryTooLong = Error("blevesearch: query too long")

type doc struct {
	Text string `json:"text"`
}

// Searcher is a Bleve-backed full-text index.
type Searcher struct {
	idx      bleve.Index
	maxHits  int
	maxQuery int
}

// Open opens the index at path, creating it with the default mapping if it
// does not exist. An empty path gives an in-memory index (tests).
func Open(path string, maxHits int) (*Searcher, error) {
	var (
		idx bleve.Index
		err error
	)
	switch {
	case path == "":
		idx, err = bleve.NewMemOnly(bleve.NewIndexMapping())
	default:
		if _, statErr := os.Stat(path); errors.Is(statErr, os.ErrNotExist) {
			idx, err = bleve.New(path, bleve.NewIndexMapping())
		} else {
			idx, err = bleve.Open(path)
		}
	}
	if err != nil {
		return nil, err
	}
	return &Searcher{idx: idx, maxHits: max(maxHits, 1), maxQuery: 256}, nil
}

// Index implements invindex.Searcher.
func (s *Searcher) Index(ctx context.Context, id, text string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return s.idx.Index(id, doc{Text: text})
}

// Search implements invindex.Searcher using Bleve's query-string syntax.
func (s *Searcher) Search(ctx context.Context, query string) ([]string, error) {
	if len(query) > s.maxQuery {
		return nil, ErrQueryTooLong
	}
	req := bleve.NewSearchRequestOptions(bleve.NewQueryStringQuery(query), s.maxHits, 0, false)
	res, err := s.idx.SearchInContext(ctx, req)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, h := range res.Hits {
		ids = append(ids, h.ID)
	}
	return ids, nil
}

// Close closes the index.
func (s *Searcher) Close() error { return s.idx.Close() }
