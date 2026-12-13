package zstddict_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/zstddict"
)

const sampleDict = `{"ts":"2026-11-25T09:00:00Z","user":"","action":"signin","result":"success","app":"Microsoft 365","ip":"","device":"","ca_policy":"Require MFA","risk":"none"}`

func event(i int) []byte {
	return fmt.Appendf(nil, `{"ts":"2026-11-25T09:%02d:00Z","user":"user%03d@trust.example","action":"signin","result":"success","app":"Microsoft 365","ip":"10.20.%d.%d","device":"LT-%04d","ca_policy":"Require MFA","risk":"none"}`, i%60, i, i%255, i%7, i)
}

func TestDictionaryHelpsSmallRecords(t *testing.T) {
	plain := zstddict.NewRegistry(zstddict.Deflate{}, 4096)
	plain.Add(0, nil)
	withDict := zstddict.NewRegistry(zstddict.Deflate{}, 4096)
	withDict.Add(1, []byte(sampleDict))
	var a, b int
	for i := range 100 {
		p, _ := plain.Encode(event(i))
		d, _ := withDict.Encode(event(i))
		a, b = a+len(p), b+len(d)
		if out, err := withDict.Decode(d); err != nil || string(out) != string(event(i)) {
			t.Fatal("round trip")
		}
	}
	if float64(b) > 0.7*float64(a) {
		t.Fatalf("dictionary saved too little: %d vs %d bytes", b, a)
	}
}

func TestRotationKeepsOldRecordsReadable(t *testing.T) {
	r := zstddict.NewRegistry(zstddict.Deflate{}, 4096)
	r.Add(1, []byte(sampleDict))
	old, _ := r.Encode(event(1))
	r.Add(2, []byte(sampleDict+`"department":"science"`))
	if _, err := r.Decode(old); err != nil {
		t.Fatal("old record unreadable after rotation")
	}
	other := zstddict.NewRegistry(zstddict.Deflate{}, 4096)
	if _, err := other.Decode(old); !errors.Is(err, zstddict.ErrUnknownDict) {
		t.Fatal("missing dictionary must be reported")
	}
}

// ExampleRegistry stores sign-in events compactly in a KV store.
func ExampleRegistry() {
	reg := zstddict.NewRegistry(zstddict.Deflate{} /* klauspostdict.Codec{} */, 64<<10)
	reg.Add(7, []byte(sampleDict))
	frame, _ := reg.Encode(event(42))
	back, _ := reg.Decode(frame)
	fmt.Println(len(frame) < len(event(42))/2, string(back) == string(event(42)))
	// Output: true true
}
