package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"testing/fstest"
)

const pkgSrc = `// Package demo shows how gencat reads a package.
//
// It has a second paragraph.
package demo

// Add adds.
func Add(a, b int) int { return a + b }
`

const testSrc = `package demo_test

import "fmt"

// ExampleAdd is the caller example.
func ExampleAdd() {
	fmt.Println(1 + 2)
	// Output: 3
}
`

const adapterSrc = `// Package lib adapts a library.
//
// Verified against example.org/lib v1.0.0 source: lib.go:10 Do().
package lib
`

func fixture() fstest.MapFS {
	dom := `{"slug":"net","order":1,"title":"Networking","short":"Net","color":"#000","summary":"S.","entries":[
	 {"id":"demo","draft":1,"status":"fixed","change":"Changed.","name":"Demo <algo>","summary":"One line.",
	  "steps":["a","b","c"],"useCases":["u1","u2"],"failureModes":["f1","f2"],"complexity":"O(1)",
	  "libs":[{"module":"example.org/lib","adapter":"adapters/lib"}],"stdlib":["fmt"]}]}`
	return fstest.MapFS{
		"catalog/01-net.json":                   {Data: []byte(dom)},
		"catalog/libraries.json":                {Data: []byte(`{"note":"n","libraries":{"example.org/lib":{"version":"v1.0.0","commitDate":"2026-01-01","licence":"MIT","requiredBy":"core","checkedFrom":"clone"}}}`)},
		"catalog/research-sources.json":         {Data: []byte(`{"note":"r","byDraftEntry":{"1":[{"title":"T","url":"https://example.org/t"}]}}`)},
		"catalog/drills.json":                   {Data: []byte(`[{"entry":"demo","title":"t","desc":"d","options":["x","y"],"answer":1,"why":"w"}]`)},
		"internal/net/demo/demo.go":             {Data: []byte(pkgSrc)},
		"internal/net/demo/demo_test.go":        {Data: []byte(testSrc)},
		"internal/net/demo/adapters/lib/lib.go": {Data: []byte(adapterSrc)},
		"tools/gencat/lab.html":                 {Data: []byte(`<script id="lab-data" type="application/json">__LAB_DATA__</script>`)},
	}
}

func TestGenerate(t *testing.T) {
	out, err := generate(fixture())
	if err != nil {
		t.Fatal(err)
	}
	readme := string(out["internal/net/README.md"])
	for _, want := range []string{"## Demo <algo>", "Package demo shows how gencat reads a package.", "1. a", "`ExampleAdd`", "example.org/lib v1.0.0 (MIT)", "Verified against example.org/lib v1.0.0 source", "[T](https://example.org/t)", "draft #1, fixed"} {
		if !strings.Contains(readme, want) {
			t.Errorf("README missing %q", want)
		}
	}
	lab := out["lab/index.html"]
	if bytes.Contains(lab, []byte("<algo>")) {
		t.Fatal("lab data must not contain raw '<' (script injection)")
	}
	start := bytes.Index(lab, []byte(">")) + 1
	end := bytes.LastIndex(lab, []byte("</script>"))
	var data struct {
		Entries []struct {
			ID    string `json:"id"`
			Files []SrcFile
		} `json:"entries"`
	}
	if err := json.Unmarshal(lab[start:end], &data); err != nil {
		t.Fatal(err)
	}
	if len(data.Entries) != 1 || len(data.Entries[0].Files) != 3 { // impl, example, adapter
		t.Fatalf("unexpected lab data: %+v", data.Entries)
	}
	if !strings.Contains(string(out["docs/CATALOG.md"]), "1 algorithms in 1 domains") {
		t.Fatalf("catalog index: %s", out["docs/CATALOG.md"])
	}
}

func TestValidationFailsClosed(t *testing.T) {
	cases := map[string]func(fstest.MapFS){
		"uncatalogued package": func(f fstest.MapFS) {
			f["internal/net/extra/extra.go"] = &fstest.MapFile{Data: []byte("package extra\n")}
		},
		"missing example": func(f fstest.MapFS) { delete(f, "internal/net/demo/demo_test.go") },
		"unknown library": func(f fstest.MapFS) {
			f["catalog/libraries.json"] = &fstest.MapFile{Data: []byte(`{"note":"n","libraries":{}}`)}
		},
		"missing adapter": func(f fstest.MapFS) { delete(f, "internal/net/demo/adapters/lib/lib.go") },
		"bad drill": func(f fstest.MapFS) {
			f["catalog/drills.json"] = &fstest.MapFile{Data: []byte(`[{"entry":"nope","title":"t","desc":"d","options":["x"],"answer":0,"why":"w"}]`)}
		},
		"unknown json field": func(f fstest.MapFS) { f["catalog/drills.json"] = &fstest.MapFile{Data: []byte(`[{"entri":"demo"}]`)} },
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			f := fixture()
			mutate(f)
			if _, err := generate(f); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestLabMarkerMustBeUnique(t *testing.T) {
	if _, err := labHTML([]byte("__LAB_DATA__ __LAB_DATA__"), []byte("{}")); err == nil {
		t.Fatal("two markers must be rejected")
	}
}
