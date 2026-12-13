// Command gencat generates the domain READMEs, docs/CATALOG.md, docs/ADAPTERS.md and the
// offline lab (lab/index.html) from catalog/*.json and the Go sources, so
// the prose, the code and the lab can never drift apart.
//
//	go run ./tools/gencat            # write files
//	go run ./tools/gencat -check     # fail if any generated file is stale (CI)
//
// It reads the tree through an fs.FS and writes through os.Root, so it cannot
// write outside -root.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"strings"
)

func main() {
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "gencat:", err)
		os.Exit(1)
	}
}

func run(args []string, stdout io.Writer) error {
	fl := flag.NewFlagSet("gencat", flag.ContinueOnError)
	root := fl.String("root", ".", "repository root")
	check := fl.Bool("check", false, "report stale files instead of writing them")
	if err := fl.Parse(args); err != nil {
		return err
	}
	outputs, err := generate(os.DirFS(*root))
	if err != nil {
		return err
	}
	r, err := os.OpenRoot(*root)
	if err != nil {
		return err
	}
	defer r.Close()
	var stale []string
	for _, name := range sortedKeys(outputs) {
		want := outputs[name]
		have, err := fs.ReadFile(r.FS(), name)
		if err == nil && bytes.Equal(have, want) {
			continue
		}
		if *check {
			stale = append(stale, name)
			continue
		}
		if err := writeFile(r, name, want); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "wrote", name)
	}
	if len(stale) > 0 {
		return fmt.Errorf("stale generated files (run go run ./tools/gencat): %v", stale)
	}
	return nil
}

// writeFile creates parent directories and writes name inside r. It uses only
// the Go 1.24 os.Root methods (MkdirAll and WriteFile arrived in 1.25).
func writeFile(r *os.Root, name string, data []byte) error {
	dir := ""
	for _, part := range strings.Split(path.Dir(name), "/") {
		if part == "." {
			continue
		}
		dir = path.Join(dir, part)
		if err := r.Mkdir(dir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return err
		}
	}
	f, err := r.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	return f.Close()
}

// generate returns every generated file keyed by repo-relative path.
func generate(fsys fs.FS) (map[string][]byte, error) {
	c, err := loadCatalog(fsys)
	if err != nil {
		return nil, err
	}
	m, err := buildModel(fsys, c)
	if err != nil {
		return nil, err
	}
	out := map[string][]byte{"docs/CATALOG.md": catalogMD(m), "docs/ADAPTERS.md": adaptersMD(m)}
	for _, d := range c.Domains {
		out[path.Join("internal", d.Slug, "README.md")] = domainREADME(m, d)
	}
	data, err := labJSON(m)
	if err != nil {
		return nil, err
	}
	tmpl, err := fs.ReadFile(fsys, "tools/gencat/lab.html")
	if err != nil {
		return nil, errors.Join(errors.New("reading the lab template"), err)
	}
	if out["lab/index.html"], err = labHTML(tmpl, data); err != nil {
		return nil, err
	}
	if page, err := storyPage(fsys, m); err != nil {
		return nil, err
	} else if page != nil {
		out["web/index.html"] = page
	}
	return out, nil
}
