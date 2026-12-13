package baoshamir_test

import (
	"bytes"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/heavy/openbao"
	internal "github.com/CalmAfterReboot/bls-algo-lab/internal/security/shamir"
)

func TestInteroperatesWithPort(t *testing.T) {
	var s internal.Splitter = baoshamir.Splitter{}
	secret := []byte("break-glass admin password")
	shares, err := s.Split(secret, 5, 3)
	if err != nil {
		t.Fatal(err)
	}
	got, err := s.Combine([][]byte{shares[4], shares[0], shares[2]})
	if err != nil || !bytes.Equal(got, secret) {
		t.Fatalf("got %q %v", got, err)
	}
}
