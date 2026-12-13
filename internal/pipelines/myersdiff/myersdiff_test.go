package myersdiff_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/myersdiff"
)

func split(s string) []string { return strings.Split(s, "") }

func TestMyersPaperExample(t *testing.T) {
	// The paper's example: ABCABBA -> CBABAC has edit distance 5.
	ops, err := myersdiff.Lines(split("ABCABBA"), split("CBABAC"), 0)
	if err != nil || myersdiff.Distance(ops) != 5 {
		t.Fatalf("distance %d err %v", myersdiff.Distance(ops), err)
	}
	var a, b strings.Builder // replaying the script must rebuild both inputs
	for _, o := range ops {
		if o.Kind != myersdiff.Insert {
			a.WriteString(o.Line)
		}
		if o.Kind != myersdiff.Delete {
			b.WriteString(o.Line)
		}
	}
	if a.String() != "ABCABBA" || b.String() != "CBABAC" {
		t.Fatalf("replay %q %q", a.String(), b.String())
	}
}

func FuzzScriptReplays(f *testing.F) {
	f.Add("a\nb\nc", "a\nc\nd")
	f.Fuzz(func(t *testing.T, x, y string) {
		ops, err := myersdiff.Lines(strings.Split(x, "\n"), strings.Split(y, "\n"), 0)
		if err != nil {
			t.Fatal(err)
		}
		var a, b []string
		for _, o := range ops {
			if o.Kind != myersdiff.Insert {
				a = append(a, o.Line)
			}
			if o.Kind != myersdiff.Delete {
				b = append(b, o.Line)
			}
		}
		if strings.Join(a, "\n") != x || strings.Join(b, "\n") != y {
			t.Fatal("script does not replay")
		}
	})
}

func TestBudget(t *testing.T) {
	a := strings.Split(strings.Repeat("x\n", 500), "\n")
	b := strings.Split(strings.Repeat("y\n", 500), "\n")
	if _, err := myersdiff.Lines(a, b, 100); !errors.Is(err, myersdiff.ErrTooDifferent) {
		t.Fatal("budget must stop runaway diffs")
	}
}

// ExampleLines reports drift between a switch's golden config and its live config.
func ExampleLines() {
	golden := []string{"hostname sw-core-01", "ntp server 10.0.0.123", "snmp-server community **** ro", "logging host 10.0.0.50"}
	live := []string{"hostname sw-core-01", "ntp server 10.0.0.123", "snmp-server community public rw", "logging host 10.0.0.50"}
	ops, _ := myersdiff.Lines(golden, live, 1000)
	fmt.Print(myersdiff.Unified(ops, false))
	// Output:
	// -snmp-server community **** ro
	// +snmp-server community public rw
}
