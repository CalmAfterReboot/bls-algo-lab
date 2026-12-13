// Package fgaauthz implements rebac.Authorizer on OpenFGA, the CNCF
// Zanzibar-style authorisation server. The in-repo internal/graphs/rebac
// teaches the graph walk; OpenFGA is what runs it at scale, with a schema
// language, a persistent tuple store and caching.
//
// Verified against github.com/openfga/go-sdk v0.8.4 source:
// client/client.go:70 NewSdkClient(*ClientConfiguration) (*OpenFgaClient, error);
// :29 ClientConfiguration (ApiUrl, StoreId, AuthorizationModelId, Credentials);
// :2072 Check(ctx) -> :2098 Body(ClientCheckRequest) -> :2079
// Options(ClientCheckOptions) -> :2103 Execute() (*ClientCheckResponse, error);
// :2051 ClientCheckRequest{User, Relation, Object}; :2059 ClientCheckOptions
// (Consistency); :2067 ClientCheckResponse embeds CheckResponse, whose
// GetAllowed() is in model_check_response.go:46;
// model_consistency_preference.go:26-27 MINIMIZE_LATENCY and HIGHER_CONSISTENCY.
//
// Pin AuthorizationModelId in production. Without it, each check uses the
// latest model, so a model write changes authorisation behaviour everywhere
// at once. Fail closed: any error is a deny.
package fgaauthz

import (
	"context"

	fga "github.com/openfga/go-sdk"
	"github.com/openfga/go-sdk/client"
)

// Authorizer checks relations against an OpenFGA store.
type Authorizer struct {
	c      *client.OpenFgaClient
	strong bool
}

// New wraps an SDK client. strong selects HIGHER_CONSISTENCY, the
// equivalent of checking "at least as fresh as" a recent write (what
// Zanzibar calls a zookie); use it right after permission changes, for
// example on the revoke path.
func New(c *client.OpenFgaClient, strong bool) *Authorizer { return &Authorizer{c: c, strong: strong} }

// Check implements rebac.Authorizer. user is "user:alice", object is
// "document:budget-2027".
func (a *Authorizer) Check(ctx context.Context, user, relation, object string) (bool, error) {
	req := a.c.Check(ctx).Body(client.ClientCheckRequest{User: user, Relation: relation, Object: object})
	if a.strong {
		c := fga.CONSISTENCYPREFERENCE_HIGHER_CONSISTENCY
		req = req.Options(client.ClientCheckOptions{Consistency: &c})
	}
	resp, err := req.Execute()
	if err != nil {
		return false, err
	}
	return resp.GetAllowed(), nil
}
