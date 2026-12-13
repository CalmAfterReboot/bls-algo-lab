package syncookies_test

import (
	"fmt"
	"runtime"
	"testing"
	"testing/fstest"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/syncookies"
)

func sysfs(cookies, ts string) fstest.MapFS {
	return fstest.MapFS{
		"net/ipv4/tcp_syncookies":      {Data: []byte(cookies + "\n")},
		"net/ipv4/tcp_timestamps":      {Data: []byte(ts + "\n")},
		"net/ipv4/tcp_max_syn_backlog": {Data: []byte("4096\n")},
	}
}

func TestFindings(t *testing.T) {
	cases := []struct {
		name, cookies, ts string
		findings          int
	}{
		{"hardened", "1", "1", 0},
		{"cookies off", "0", "1", 1},
		{"timestamps off", "1", "0", 1},
		{"always on, ts off", "2", "0", 2},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, err := syncookies.New(sysfs(c.cookies, c.ts)).Audit()
			if err != nil {
				t.Fatal(err)
			}
			if len(r.Findings) != c.findings {
				t.Fatalf("findings %v", r.Findings)
			}
		})
	}
}

func TestSystemPortability(t *testing.T) {
	_, err := syncookies.NewSystem()
	if runtime.GOOS != "linux" && err == nil {
		t.Fatal("non-Linux must return ErrUnsupported")
	}
}

// ExampleAuditor runs the audit as part of a host-compliance job.
func ExampleAuditor() {
	aud := syncookies.New(sysfs("0", "1")) // production: syncookies.NewSystem()
	r, _ := aud.Audit()
	fmt.Println(r.OK())
	for _, f := range r.Findings {
		fmt.Println(f)
	}
	// Output:
	// false
	// tcp_syncookies=0: SYN floods can exhaust the backlog
}
