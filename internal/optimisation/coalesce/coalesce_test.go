package coalesce_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/coalesce"
)

func TestStampedeCollapses(t *testing.T) {
	g := coalesce.New[string, string](time.Second)
	var origin atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup
	for range 1000 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, _, err := g.Do(context.Background(), "jwks", func(context.Context) (string, error) {
				origin.Add(1)
				<-release
				return "keys-v7", nil
			})
			if err != nil || v != "keys-v7" {
				t.Errorf("v=%q err=%v", v, err)
			}
		}()
	}
	time.Sleep(50 * time.Millisecond)
	close(release)
	wg.Wait()
	if n := origin.Load(); n != 1 {
		t.Fatalf("origin called %d times", n)
	}
}

func TestCancelledWaiterDoesNotKillSharedFetch(t *testing.T) {
	g := coalesce.New[string, int](time.Second)
	started := make(chan struct{})
	release := make(chan struct{})
	fetch := func(ctx context.Context) (int, error) {
		close(started)
		select {
		case <-release:
			return 42, ctx.Err()
		case <-ctx.Done():
			return 0, ctx.Err()
		}
	}
	impatient, cancel := context.WithCancel(context.Background())
	errc := make(chan error, 1)
	go func() { _, _, err := g.Do(impatient, "k", fetch); errc <- err }()
	<-started
	res := make(chan int, 1)
	go func() { v, _, _ := g.Do(context.Background(), "k", fetch); res <- v }()
	time.Sleep(10 * time.Millisecond)
	cancel()
	if err := <-errc; !errors.Is(err, context.Canceled) {
		t.Fatalf("impatient caller should see Canceled, got %v", err)
	}
	close(release)
	if v := <-res; v != 42 {
		t.Fatalf("patient caller got %d", v)
	}
}

func TestPanicBecomesError(t *testing.T) {
	g := coalesce.New[int, int](time.Second)
	_, _, err := g.Do(context.Background(), 1, func(context.Context) (int, error) { panic("nil map") })
	var pe *coalesce.PanicError
	if !errors.As(err, &pe) {
		t.Fatalf("got %v", err)
	}
}

// ExampleGroup fronts an identity provider's key endpoint.
func ExampleGroup() {
	keys := coalesce.New[string, []byte](5 * time.Second) // or xsingleflight.New()
	v, shared, err := keys.Do(context.Background(), "https://login.example/jwks", func(ctx context.Context) ([]byte, error) {
		return []byte(`{"keys":[]}`), nil // http.NewRequestWithContext(ctx, ...)
	})
	fmt.Println(string(v), shared, err)
	// Output: {"keys":[]} false <nil>
}
