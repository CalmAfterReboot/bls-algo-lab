package blevesearch_test

import (
	"context"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/heavy/bleve"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/invindex"
)

func TestImplementsSearcher(t *testing.T) {
	s, err := blevesearch.Open("", 10)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var idx invindex.Searcher = s
	ctx := context.Background()
	_ = idx.Index(ctx, "kb-101", "FortiGate SD-WAN health check failing on wan2")
	_ = idx.Index(ctx, "kb-102", "Intune compliance policy for Windows 11")
	ids, err := idx.Search(ctx, "sd-wan")
	if err != nil || len(ids) != 1 || ids[0] != "kb-101" {
		t.Fatalf("got %v %v", ids, err)
	}
}
