package bufpool_test

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/bufpool"
)

func TestNoCrossRequestLeak(t *testing.T) {
	p := bufpool.New(64, 1<<16, true)
	b := p.Get()
	b.WriteString("tenant-A secret: 4111-1111")
	backing := b.Bytes()[:b.Cap()]
	p.Put(b)
	if !bytes.Equal(backing[:26], make([]byte, 26)) {
		t.Fatal("zeroOnPut must wipe the backing array")
	}
	b2 := p.Get()
	if b2.Len() != 0 {
		t.Fatal("pooled buffer must come back empty")
	}
}

func TestOversizedNotRetained(t *testing.T) {
	p := bufpool.New(64, 1024, false)
	b := p.Get()
	b.Write(make([]byte, 1<<20))
	p.Put(b) // dropped
	if p.Get().Cap() >= 1<<20 {
		t.Fatal("huge buffer was pooled")
	}
}

func TestRingPolicies(t *testing.T) {
	r := bufpool.NewRing[int](3, bufpool.DropOldest)
	for i := range 5 {
		r.Push(i)
	}
	var got []int
	for {
		v, ok := r.Pop()
		if !ok {
			break
		}
		got = append(got, v)
	}
	if fmt.Sprint(got) != "[2 3 4]" {
		t.Fatalf("drop-oldest kept %v", got)
	}
	k := bufpool.NewRing[int](2, bufpool.DropNewest)
	k.Push(1)
	k.Push(2)
	if k.Push(3) {
		t.Fatal("drop-newest must refuse")
	}
	if _, dropped := k.Stats(); dropped != 1 {
		t.Fatal("drops must be counted")
	}
}

// ExampleRing buffers endpoint telemetry while the SIEM is unreachable.
func ExampleRing() {
	q := bufpool.NewRing[string](1000, bufpool.DropOldest)
	for i := range 1500 { // SIEM outage: producer keeps going, memory stays flat
		q.Push(fmt.Sprintf("event-%d", i))
	}
	n, dropped := q.Stats()
	first, _ := q.Pop()
	fmt.Println(n, dropped, first)
	// Output: 1000 500 event-500
}
