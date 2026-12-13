package boundedpar_test

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/boundedpar"
)

func TestLimitIsHonoured(t *testing.T) {
	g, _ := boundedpar.WithContext(context.Background(), 8)
	var cur, peak atomic.Int32
	for range 200 {
		g.Go(func(context.Context) error {
			n := cur.Add(1)
			for {
				p := peak.Load()
				if n <= p || peak.CompareAndSwap(p, n) {
					break
				}
			}
			time.Sleep(time.Millisecond)
			cur.Add(-1)
			return nil
		})
	}
	if err := g.Wait(); err != nil || peak.Load() > 8 {
		t.Fatalf("peak concurrency %d err %v", peak.Load(), err)
	}
}

func TestFirstErrorCancels(t *testing.T) {
	g, ctx := boundedpar.WithContext(context.Background(), 4)
	boom := errors.New("switch unreachable")
	var started atomic.Int32
	for i := range 100 {
		g.Go(func(ctx context.Context) error {
			started.Add(1)
			if i == 0 {
				return boom
			}
			<-ctx.Done()
			return ctx.Err()
		})
	}
	if err := g.Wait(); !errors.Is(err, boom) || ctx.Err() == nil {
		t.Fatalf("err=%v ctxErr=%v", err, ctx.Err())
	}
	if started.Load() == 100 {
		t.Fatal("tasks after the failure should not all start")
	}
}

// ExampleGroup audits every switch in the estate, 16 at a time.
func ExampleGroup() {
	switches := make([]string, 150)
	for i := range switches {
		switches[i] = fmt.Sprintf("sw-%03d", i)
	}
	g, ctx := boundedpar.WithContext(context.Background(), 16) // or xerrgroup.WithLimit(ctx, 16)
	var audited atomic.Int32
	for _, sw := range switches {
		g.Go(func(ctx context.Context) error {
			_ = sw // ssh + "show running-config" here, honouring ctx
			audited.Add(1)
			return ctx.Err()
		})
	}
	fmt.Println(g.Wait(), audited.Load(), ctx.Err() != nil)
	// Output: <nil> 150 true
}
