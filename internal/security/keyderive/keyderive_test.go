package keyderive_test

import (
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/keyderive"
)

func master() []byte { return bytes.Repeat([]byte{0x42}, 32) }

func TestIndependentKeys(t *testing.T) {
	d, err := keyderive.New(master(), []byte("salt"), "billing", map[string]int{"enc": 32, "mac": 32})
	if err != nil {
		t.Fatal(err)
	}
	a, _ := d.Key("enc", "tenant-a")
	b, _ := d.Key("enc", "tenant-b")
	m, _ := d.Key("mac", "tenant-a")
	again, _ := d.Key("enc", "tenant-a")
	if bytes.Equal(a, b) || bytes.Equal(a, m) || !bytes.Equal(a, again) {
		t.Fatal("keys must be deterministic and domain-separated")
	}
	if _, err := d.Key("signing", "tenant-a"); !errors.Is(err, keyderive.ErrPurpose) {
		t.Fatal("unknown purpose must fail")
	}
}

func TestLengthPrefixPreventsCollisions(t *testing.T) {
	d, _ := keyderive.New(master(), nil, "app", map[string]int{"ab": 32, "a": 32})
	k1, _ := d.Key("ab", "c")
	k2, _ := d.Key("a", "bc")
	if bytes.Equal(k1, k2) {
		t.Fatal("ambiguous concatenation collided")
	}
}

func TestRejectsShortMaster(t *testing.T) {
	if _, err := keyderive.New(make([]byte, 16), nil, "app", map[string]int{"enc": 32}); err == nil {
		t.Fatal("16-byte master must be rejected")
	}
}

// ExampleDeriver derives a per-tenant data key at request time instead of
// storing one key per tenant.
func ExampleDeriver() {
	d, _ := keyderive.New(master(), []byte("prod-2026"), "records", map[string]int{"column-enc": 32})
	k, _ := d.Key("column-enc", "school-0042")
	fmt.Println(len(k), hex.EncodeToString(k)[:8] != "")
	// Output: 32 true
}
