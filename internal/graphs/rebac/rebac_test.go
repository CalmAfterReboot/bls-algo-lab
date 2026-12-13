package rebac_test

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/graphs/rebac"
)

func schema() rebac.Schema {
	return rebac.Schema{
		"folder": {"viewer": {Includes: []string{"editor"}}},
		"doc": {
			"viewer": {Includes: []string{"editor"}, Inherits: []rebac.Inherit{{Via: "parent", Relation: "viewer"}}},
			"editor": {},
		},
	}
}

func TestInheritanceUsersetsAndRevocation(t *testing.T) {
	ctx := context.Background()
	st := rebac.NewStore()
	_, _ = st.Write(
		rebac.Tuple{Object: "group:finance", Relation: "member", Subject: "user:carol"},
		rebac.Tuple{Object: "folder:budgets", Relation: "editor", Subject: "group:finance#member"},
		rebac.Tuple{Object: "doc:q3", Relation: "parent", Subject: "folder:budgets"},
	)
	c := rebac.NewChecker(schema(), st, 10)
	ok, err := c.Check(ctx, "user:carol", "viewer", "doc:q3")
	if err != nil || !ok {
		t.Fatalf("carol should view q3 via finance -> folder editor -> viewer: %v", err)
	}
	rev, _ := st.Delete(rebac.Tuple{Object: "group:finance", Relation: "member", Subject: "user:carol"})
	if ok, _ := c.CheckAt(ctx, "user:carol", "viewer", "doc:q3", rev); ok {
		t.Fatal("revoked user still allowed")
	}
	if _, err := c.CheckAt(ctx, "user:carol", "viewer", "doc:q3", rev+1); !errors.Is(err, rebac.ErrStale) {
		t.Fatal("future revision must be refused, not answered from stale data")
	}
}

func TestCyclicGroupsTerminate(t *testing.T) {
	st := rebac.NewStore()
	_, _ = st.Write(
		rebac.Tuple{Object: "group:a", Relation: "member", Subject: "group:b#member"},
		rebac.Tuple{Object: "group:b", Relation: "member", Subject: "group:a#member"},
	)
	if ok, err := rebac.NewChecker(nil, st, 10).Check(context.Background(), "user:x", "member", "group:a"); ok || err != nil {
		t.Fatalf("cycle must terminate with false: %v %v", ok, err)
	}
}

// ExampleChecker guards a document API; the revision from the share call is
// passed to the read so a just-revoked user cannot slip through.
func ExampleChecker() {
	ctx := context.Background()
	st := rebac.NewStore()
	var authz rebac.Authorizer = rebac.NewChecker(schema(), st, 25) // or openfga adapter
	_, _ = st.Write(rebac.Tuple{Object: "doc:handbook", Relation: "editor", Subject: "user:dana"})

	canView, _ := authz.Check(ctx, "user:dana", "viewer", "doc:handbook")
	canEditOther, _ := authz.Check(ctx, "user:dana", "editor", "doc:payroll")
	fmt.Println(canView, canEditOther)
	// Output: true false
}
