package main

import (
	"strings"
	"testing"
)

func TestEverySampleRuns(t *testing.T) {
	for _, e := range Experiments() {
		out, err := Run(e.Name, e.Sample)
		if err != nil || out == "" {
			t.Errorf("%s: err=%v out=%q", e.Name, err, out)
		}
	}
}

func TestKnownAnswers(t *testing.T) {
	cases := []struct{ name, want string }{
		{"swrr", "api-a → api-b → api-a → api-a → api-c → api-a → api-b → api-a"},
		{"merkle", "verify real entry:     true\nverify tampered entry: false"},
		{"lpm", "10.20.3.4        → corp-lab"},
		{"toposort", "wave 1 (run in parallel): build"},
		{"varint", "round trip ok: true"},
	}
	for _, c := range cases {
		e := find(t, c.name)
		out, err := Run(e.Name, e.Sample)
		if err != nil || !strings.Contains(out, c.want) {
			t.Errorf("%s: want %q in\n%s (err %v)", c.name, c.want, out, err)
		}
	}
}

func TestBadInputIsAnErrorNotAPanic(t *testing.T) {
	for _, e := range Experiments() {
		for _, in := range []string{"", "picks=-1\nbuckets=0\nrate=x", "---", strings.Repeat("a", maxInput+1)} {
			func() {
				defer func() {
					if r := recover(); r != nil {
						t.Errorf("%s panicked on %.20q: %v", e.Name, in, r)
					}
				}()
				_, _ = Run(e.Name, in)
			}()
		}
	}
	if _, err := Run("nope", ""); err == nil {
		t.Error("unknown experiment must fail")
	}
}

func find(t *testing.T, name string) Experiment {
	t.Helper()
	for _, e := range Experiments() {
		if e.Name == name {
			return e
		}
	}
	t.Fatalf("no %s", name)
	return Experiment{}
}
