// Package bartlpm adapts github.com/gaissmai/bart to lpm.Table.
//
// Verified against bart v0.30.0 source: bart.go:29 (type Table[V any]),
// bartmethodsgenerated.go:342 Insert(pfx netip.Prefix, val V) and
// Lookup(ip netip.Addr) (val V, ok bool). bart.go:27-28 asks callers to unmap
// IPv4-in-IPv6 addresses first; lpm.Blocklist already does that.
package bartlpm

import (
	"net/netip"

	"github.com/gaissmai/bart"
)

// Table wraps a bart.Table[string].
type Table struct{ t *bart.Table[string] }

// New returns an empty bart-backed table.
func New() *Table { return &Table{t: new(bart.Table[string])} }

// Insert implements lpm.Table.
func (a *Table) Insert(pfx netip.Prefix, label string) { a.t.Insert(pfx, label) }

// Lookup implements lpm.Table.
func (a *Table) Lookup(ip netip.Addr) (string, bool) { return a.t.Lookup(ip) }
