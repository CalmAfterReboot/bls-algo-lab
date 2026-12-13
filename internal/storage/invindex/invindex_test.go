package invindex_test

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/invindex"
)

func TestANDQueryAndGuards(t *testing.T) {
	ctx := context.Background()
	ix := invindex.New(invindex.Config{MaxTermLen: 20, MaxTerms: 50})
	_ = ix.Index(ctx, "e1", "Failed login user=alice src=203.0.113.9")
	_ = ix.Index(ctx, "e2", "Successful login user=alice src=10.0.0.4")
	_ = ix.Index(ctx, "e3", "Failed login user=bob src=203.0.113.9 payload="+strings.Repeat("QUJD", 30))
	got, _ := ix.Search(ctx, "failed 203.0.113.9")
	if !slices.Equal(got, []string{"e1", "e3"}) {
		t.Fatalf("got %v", got)
	}
	if got, _ := ix.Search(ctx, "alice bob"); got != nil {
		t.Fatalf("AND of disjoint terms: %v", got)
	}
	if _, dropped := ix.Stats(); dropped != 1 {
		t.Fatalf("the 120-char payload token should be dropped, dropped=%d", dropped)
	}
}

// ExampleIndex answers an incident-response question over ingested events.
func ExampleIndex() {
	ctx := context.Background()
	var s invindex.Searcher = invindex.New(invindex.Config{}) // or the bleve adapter
	_ = s.Index(ctx, "evt-101", "powershell -enc host=ws-114 user=svc_backup")
	_ = s.Index(ctx, "evt-102", "rdp logon host=ws-114 user=helpdesk")
	_ = s.Index(ctx, "evt-103", "powershell -enc host=srv-dc01 user=svc_backup")
	hits, _ := s.Search(ctx, "powershell svc_backup")
	fmt.Println(hits)
	// Output: [evt-101 evt-103]
}
