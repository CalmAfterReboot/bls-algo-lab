package lexer_test

import (
	"errors"
	"fmt"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/telemetry/lexer"
)

const policy = `config firewall policy
    edit 7
        set name "Staff to Internet"
        set srcintf "port2"
        set dstintf "wan1"
        set action accept
        set service "HTTP" "HTTPS"
        set logtraffic all
    next
    edit 8
        set name "Guest \"Wi-Fi\""
        set action accept
    next
end
`

func TestParsePolicy(t *testing.T) {
	blocks, err := lexer.Parse(policy, 8)
	if err != nil {
		t.Fatal(err)
	}
	b := blocks[0]
	if b.Path != "firewall policy" || len(b.Entries) != 2 {
		t.Fatalf("%+v", b)
	}
	if got := b.Entries[0].Settings["service"]; len(got) != 2 || got[1] != "HTTPS" {
		t.Fatalf("service %v", got)
	}
	if b.Entries[1].Settings["name"][0] != `Guest "Wi-Fi"` {
		t.Fatal("escaped quotes")
	}
}

func TestStrictErrors(t *testing.T) {
	for name, in := range map[string]string{
		"unterminated quote": "config system dns\n set primary \"8.8.8.8\nend\n",
		"missing end":        "config system dns\n set primary 1.1.1.1\n",
		"missing next":       "config firewall address\n edit a\n set subnet 10.0.0.0/8\nend\n",
		"too deep":           "config a\n edit 1\n config b\n edit 2\n config c\n end\n next\n end\n next\nend\n",
	} {
		if _, err := lexer.Parse(in, 2); !errors.Is(err, lexer.ErrSyntax) {
			t.Errorf("%s: want ErrSyntax, got %v", name, err)
		}
	}
}

func FuzzParseNeverPanics(f *testing.F) {
	f.Add(policy)
	f.Add("config a\n edit \"x\n")
	f.Fuzz(func(t *testing.T, in string) { _, _ = lexer.Parse(in, 16) })
}

// ExampleParse is a config-drift audit that flags accept policies without logging.
func ExampleParse() {
	blocks, _ := lexer.Parse(policy, 8)
	for _, e := range blocks[0].Entries {
		s := e.Settings
		if len(s["action"]) > 0 && s["action"][0] == "accept" && (len(s["logtraffic"]) == 0 || s["logtraffic"][0] == "disable") {
			fmt.Println("policy", e.ID, "accepts traffic without logging")
		} else {
			fmt.Println("policy", e.ID, "ok")
		}
	}
	// Output:
	// policy 7 ok
	// policy 8 accepts traffic without logging
}
