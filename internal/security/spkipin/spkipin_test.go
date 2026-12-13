package spkipin_test

import (
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/spkipin"
)

func backup() string {
	s := sha256.Sum256([]byte("offline backup key"))
	return base64.StdEncoding.EncodeToString(s[:])
}

func client(t testing.TB, srv *httptest.Server, pins []string) (*http.Client, error) {
	tr := srv.Client().Transport.(*http.Transport).Clone()
	cfg, err := spkipin.ClientConfig(tr.TLSClientConfig, pins)
	if err != nil {
		return nil, err
	}
	tr.TLSClientConfig = cfg
	return &http.Client{Transport: tr}, nil
}

func TestPinnedHandshake(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	defer srv.Close()
	good := spkipin.Pin(srv.Certificate())

	c, err := client(t, srv, []string{good, backup()})
	if err != nil {
		t.Fatal(err)
	}
	if resp, err := c.Get(srv.URL); err != nil {
		t.Fatalf("pinned handshake failed: %v", err)
	} else {
		resp.Body.Close()
	}

	other := sha256.Sum256([]byte("attacker"))
	c2, _ := client(t, srv, []string{base64.StdEncoding.EncodeToString(other[:]), backup()})
	if _, err := c2.Get(srv.URL); !errors.Is(err, spkipin.ErrPinMismatch) {
		t.Fatalf("want ErrPinMismatch, got %v", err)
	}
	if _, err := client(t, srv, []string{good}); !errors.Is(err, spkipin.ErrNeedBackupPin) {
		t.Fatal("single pin must be refused")
	}
}

// ExampleClientConfig pins an MDM agent's control-plane endpoint.
func ExampleClientConfig() {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { fmt.Fprint(w, "policy v42") }))
	defer srv.Close()
	tr := srv.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig, _ = spkipin.ClientConfig(tr.TLSClientConfig, []string{spkipin.Pin(srv.Certificate()), backup()})
	resp, err := (&http.Client{Transport: tr}).Get(srv.URL)
	if err == nil {
		defer resp.Body.Close()
	}
	fmt.Println(err == nil, resp.TLS.Version == 0x0304) // TLS 1.3
	// Output: true true
}
