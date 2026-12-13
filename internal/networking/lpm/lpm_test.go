package lpm_test

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/lpm"
)

func TestLongestPrefixWins(t *testing.T) {
	bl, err := lpm.NewBlocklist(lpm.NewTrie())
	if err != nil {
		t.Fatal(err)
	}
	for cidr, reason := range map[string]string{
		"198.51.100.0/24":  "tor-exit",
		"198.51.100.42/32": "scanner",
		"10.0.0.0/8":       "rfc1918",
		"2001:db8::/32":    "doc-v6",
		"0.0.0.0/0":        "default",
	} {
		if err := bl.Block(cidr, reason); err != nil {
			t.Fatal(err)
		}
	}
	cases := []struct {
		ip, want string
	}{
		{"198.51.100.42", "scanner"},
		{"198.51.100.7", "tor-exit"},
		{"10.200.1.1", "rfc1918"},
		{"::ffff:10.0.0.1", "rfc1918"}, // IPv4-mapped lookups are unmapped
		{"2001:db8::1", "doc-v6"},
		{"203.0.113.9", "default"},
	}
	for _, c := range cases {
		got, ok, err := bl.Check(c.ip)
		if err != nil || !ok || got != c.want {
			t.Errorf("Check(%s) = %q,%v,%v want %q", c.ip, got, ok, err, c.want)
		}
	}
	if _, ok, _ := bl.Check("2001:db9::1"); ok {
		t.Error("unexpected IPv6 match")
	}
}

func TestRejectsMappedPrefixAndBadInput(t *testing.T) {
	bl, _ := lpm.NewBlocklist(lpm.NewTrie())
	if err := bl.Block("::ffff:10.0.0.0/104", "x"); !errors.Is(err, lpm.ErrInvalidPrefix) {
		t.Fatalf("want ErrInvalidPrefix, got %v", err)
	}
	if _, _, err := bl.Check("not-an-ip"); !errors.Is(err, lpm.ErrInvalidAddr) {
		t.Fatalf("want ErrInvalidAddr, got %v", err)
	}
}

func FuzzTrieMatchesLinearScan(f *testing.F) {
	f.Add([]byte{198, 51, 100, 42}, uint8(24))
	f.Fuzz(func(t *testing.T, ip []byte, bits uint8) {
		if len(ip) != 4 {
			return
		}
		addr := netip.AddrFrom4([4]byte(ip))
		pfx := netip.PrefixFrom(addr, int(bits%33)).Masked()
		tr := lpm.NewTrie()
		tr.Insert(pfx, "p")
		_, got := tr.Lookup(addr)
		if got != pfx.Contains(addr) {
			t.Fatalf("trie=%v contains=%v for %v in %v", got, pfx.Contains(addr), addr, pfx)
		}
	})
}

// ExampleBlocklist_Middleware wires the blocklist in front of an API handler,
// the way an ingress service would.
func ExampleBlocklist_Middleware() {
	bl, _ := lpm.NewBlocklist(lpm.NewTrie()) // swap in bartlpm.New() for large feeds
	_ = bl.Block("198.51.100.0/24", "tor-exit")

	api := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "ok") })
	h := bl.Middleware(api, lpm.RemoteAddrIP)

	for _, peer := range []string{"198.51.100.9:5555", "203.0.113.5:443"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = peer
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		fmt.Println(peer, rec.Code)
	}
	// Output:
	// 198.51.100.9:5555 403
	// 203.0.113.5:443 200
}
