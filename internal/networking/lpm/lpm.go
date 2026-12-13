// Package lpm implements longest-prefix-match (LPM) lookup for IP blocklists,
// firewall ACLs and routing tables.
//
// Trie is a readable one-bit-per-level reference implementation. For
// production tables with 100k+ prefixes use the adapters/bartlpm adapter,
// which wraps github.com/gaissmai/bart (a popcount-compressed multibit trie).
// Both satisfy Table, so Blocklist does not care which one it gets.
package lpm

import (
	"fmt"
	"net/http"
	"net/netip"
	"sync"
)

// Error is a constant error type; the package needs no package-level variables.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrInvalidPrefix is returned for unparsable or IPv4-mapped-IPv6 prefixes.
	ErrInvalidPrefix = Error("lpm: invalid prefix")
	// ErrInvalidAddr is returned for unparsable addresses.
	ErrInvalidAddr = Error("lpm: invalid address")
)

// Table is the port Blocklist consumes. Implementations need not be
// goroutine-safe: Blocklist serialises writes and allows concurrent reads.
type Table interface {
	Insert(pfx netip.Prefix, label string)
	Lookup(ip netip.Addr) (label string, ok bool)
}

// Trie is a binary prefix trie with one root per address family.
// Lookup walks at most 32 (IPv4) or 128 (IPv6) levels, independent of the
// number of stored prefixes.
type Trie struct {
	v4, v6 *node
}

type node struct {
	child [2]*node
	label string
	set   bool
}

// NewTrie returns an empty trie.
func NewTrie() *Trie { return &Trie{v4: &node{}, v6: &node{}} }

// Insert stores label for pfx (masked to its network address).
func (t *Trie) Insert(pfx netip.Prefix, label string) {
	pfx = pfx.Masked()
	addr := pfx.Addr()
	n := t.root(addr)
	b := addr.AsSlice()
	for i := range pfx.Bits() {
		bit := (b[i/8] >> (7 - uint(i%8))) & 1
		if n.child[bit] == nil {
			n.child[bit] = &node{}
		}
		n = n.child[bit]
	}
	n.label, n.set = label, true
}

// Lookup returns the label of the most specific prefix containing ip.
func (t *Trie) Lookup(ip netip.Addr) (string, bool) {
	ip = ip.Unmap()
	n := t.root(ip)
	b := ip.AsSlice()
	best, found := n.label, n.set
	for i := range len(b) * 8 {
		n = n.child[(b[i/8]>>(7-uint(i%8)))&1]
		if n == nil {
			break
		}
		if n.set {
			best, found = n.label, true
		}
	}
	return best, found
}

func (t *Trie) root(a netip.Addr) *node {
	if a.Is4() {
		return t.v4
	}
	return t.v6
}

// Blocklist is a goroutine-safe CIDR blocklist over any Table.
type Blocklist struct {
	mu    sync.RWMutex
	table Table
}

// NewBlocklist wires a Table into a Blocklist.
func NewBlocklist(t Table) (*Blocklist, error) {
	if t == nil {
		return nil, Error("lpm: nil table")
	}
	return &Blocklist{table: t}, nil
}

// Block adds a CIDR. IPv4-mapped IPv6 prefixes are rejected because they would
// silently never match native IPv4 lookups.
func (b *Blocklist) Block(cidr, reason string) error {
	pfx, err := netip.ParsePrefix(cidr)
	if err != nil {
		return fmt.Errorf("%w: %q: %v", ErrInvalidPrefix, cidr, err)
	}
	if pfx.Addr().Is4In6() {
		return fmt.Errorf("%w: %q is IPv4-mapped; use the IPv4 form", ErrInvalidPrefix, cidr)
	}
	b.mu.Lock()
	b.table.Insert(pfx.Masked(), reason)
	b.mu.Unlock()
	return nil
}

// Check reports whether ip falls inside any blocked prefix.
func (b *Blocklist) Check(ip string) (reason string, blocked bool, err error) {
	addr, err := netip.ParseAddr(ip)
	if err != nil {
		return "", false, fmt.Errorf("%w: %q", ErrInvalidAddr, ip)
	}
	return b.CheckAddr(addr)
}

// CheckAddr is Check for an already-parsed address. IPv4-mapped IPv6
// addresses are unmapped first.
func (b *Blocklist) CheckAddr(addr netip.Addr) (string, bool, error) {
	b.mu.RLock()
	reason, ok := b.table.Lookup(addr.Unmap())
	b.mu.RUnlock()
	return reason, ok, nil
}

// ClientIP extracts the client address of a request. Inject a trusted-proxy
// aware implementation in production; never trust X-Forwarded-For blindly.
type ClientIP func(*http.Request) (netip.Addr, error)

// Middleware rejects requests from blocked addresses with 403 and fails
// closed (403) when the client address cannot be determined.
func (b *Blocklist) Middleware(next http.Handler, clientIP ClientIP) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		addr, err := clientIP(r)
		if err != nil {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		if _, blocked, _ := b.CheckAddr(addr); blocked {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// RemoteAddrIP returns the TCP peer address of r (no proxy headers).
func RemoteAddrIP(r *http.Request) (netip.Addr, error) {
	ap, err := netip.ParseAddrPort(r.RemoteAddr)
	if err != nil {
		return netip.Addr{}, fmt.Errorf("%w: %q", ErrInvalidAddr, r.RemoteAddr)
	}
	return ap.Addr(), nil
}
