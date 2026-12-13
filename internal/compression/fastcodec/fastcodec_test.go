package fastcodec_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/fastcodec"
)

func TestPolicy(t *testing.T) {
	p := fastcodec.New(fastcodec.Flate{}, fastcodec.Policy{MaxDecoded: 1 << 20})
	text := bytes.Repeat([]byte(`{"metric":"if_in_octets","host":"sw-core-01"}`), 100)
	random := make([]byte, 4096)
	_, _ = rand.Read(random)
	for name, c := range map[string]struct {
		in         []byte
		compressed bool
	}{
		"repetitive": {text, true},
		"random":     {random, false},
		"tiny":       {[]byte("ok"), false},
	} {
		f, err := p.Pack(c.in)
		if err != nil {
			t.Fatal(err)
		}
		if (f[0] == 1) != c.compressed {
			t.Errorf("%s: compressed=%v", name, f[0] == 1)
		}
		out, err := p.Unpack(f)
		if err != nil || !bytes.Equal(out, c.in) {
			t.Fatalf("%s: round trip failed %v", name, err)
		}
	}
	small := fastcodec.New(fastcodec.Flate{}, fastcodec.Policy{MaxDecoded: 100})
	f, _ := p.Pack(text)
	if _, err := small.Unpack(f); !errors.Is(err, fastcodec.ErrTooLarge) {
		t.Fatal("decode cap must hold")
	}
}

// ExamplePacker compresses cache values only when it pays off.
func ExamplePacker() {
	pk := fastcodec.New(fastcodec.Flate{} /* s2codec.Codec{} in production */, fastcodec.Policy{MaxDecoded: 16 << 20})
	val := bytes.Repeat([]byte("vlan=20 site=north status=up "), 200)
	frame, _ := pk.Pack(val)
	fmt.Println(len(val), "->", len(frame) < len(val)/10)
	// Output: 5800 -> true
}
