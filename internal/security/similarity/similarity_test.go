package similarity_test

import (
	"fmt"
	"math"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/similarity"
)

func TestLevenshtein(t *testing.T) {
	cases := []struct {
		a, b string
		want int
	}{
		{"kitten", "sitting", 3},
		{"", "abc", 3},
		{"flaw", "lawn", 2},
		{"école", "ecole", 1},
	}
	for _, c := range cases {
		if got := similarity.Levenshtein(c.a, c.b); got != c.want {
			t.Errorf("%q,%q = %d want %d", c.a, c.b, got, c.want)
		}
	}
}

func TestJaroWinkler(t *testing.T) {
	// Classic reference pair: MARTHA/MARHTA ≈ 0.961.
	if got := similarity.JaroWinkler("MARTHA", "MARHTA"); math.Abs(got-0.9611) > 0.001 {
		t.Fatalf("got %.4f", got)
	}
	if similarity.JaroWinkler("abc", "abc") != 1 {
		t.Fatal("identical strings score 1")
	}
}

func TestHomoglyphsAndTyposquats(t *testing.T) {
	d := similarity.NewDetector([]string{"microsoft.com", "contoso.org"}, 2, nil, nil)
	for _, c := range []string{"micr0soft.com", "rnicrosoft.com", "mіcrosoft.com" /* Cyrillic і */, "contosso.org"} {
		if _, ok := d.Suspicious(c); !ok {
			t.Errorf("%q should be flagged", c)
		}
	}
	for _, c := range []string{"microsoft.com", "example.net"} {
		if _, ok := d.Suspicious(c); ok {
			t.Errorf("%q should not be flagged", c)
		}
	}
}

// ExampleDetector screens newly registered domains from a certificate
// transparency feed.
func ExampleDetector() {
	d := similarity.NewDetector([]string{"trust-schools.org.uk"}, 2, nil /* xidna.Lookup() decodes xn-- labels */, nil)
	for _, domain := range []string{"trust-schoo1s.org.uk", "weather.example"} {
		brand, hit := d.Suspicious(domain)
		fmt.Println(domain, hit, brand)
	}
	// Output:
	// trust-schoo1s.org.uk true trust-schools.org.uk
	// weather.example false
}
