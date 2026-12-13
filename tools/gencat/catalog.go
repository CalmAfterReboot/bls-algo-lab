package main

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"path"
	"slices"
	"sort"
	"strings"
)

// Lib is a library reference inside a catalogue entry.
type Lib struct {
	Module  string `json:"module"`
	Adapter string `json:"adapter"` // "adapters/x" (relative to the package) or "heavy/..." (repo root)
}

// Entry is one algorithm in catalog/NN-domain.json.
type Entry struct {
	ID           string   `json:"id"`
	Draft        int      `json:"draft"` // number in the original draft; 0 = added
	Status       string   `json:"status"`
	Change       string   `json:"change"`
	Name         string   `json:"name"`
	Summary      string   `json:"summary"`
	Steps        []string `json:"steps"`
	UseCases     []string `json:"useCases"`
	FailureModes []string `json:"failureModes"`
	Complexity   string   `json:"complexity"`
	Libs         []Lib    `json:"libs"`
	Stdlib       []string `json:"stdlib"`
}

// Domain is one catalogue file.
type Domain struct {
	Slug    string  `json:"slug"`
	Order   int     `json:"order"`
	Title   string  `json:"title"`
	Short   string  `json:"short"`
	Color   string  `json:"color"`
	Summary string  `json:"summary"`
	Entries []Entry `json:"entries"`
	File    string  `json:"-"`
}

// LibInfo is a row of catalog/libraries.json.
type LibInfo struct {
	Version     string `json:"version"`
	CommitDate  string `json:"commitDate"`
	Licence     string `json:"licence"`
	RequiredBy  string `json:"requiredBy"` // which go.mod requires it
	CheckedFrom string `json:"checkedFrom"`
}

// Source is a cited web page.
type Source struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}

// Drill is a triage scenario in catalog/drills.json.
type Drill struct {
	Title   string   `json:"title"`
	Desc    string   `json:"desc"`
	Options []string `json:"options"`
	Answer  int      `json:"answer"`
	Why     string   `json:"why"`
	Entry   string   `json:"entry"`
}

// Catalog is everything under catalog/.
type Catalog struct {
	Domains       []Domain
	Libraries     map[string]LibInfo
	LibrariesNote string
	Research      map[string][]Source
	ResearchNote  string
	Drills        []Drill
}

func readJSON(fsys fs.FS, name string, v any) error {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// loadCatalog reads and cross-checks catalog/*.json against the source tree.
// It fails closed: any inconsistency is an error, so a stale catalogue cannot
// be published.
func loadCatalog(fsys fs.FS) (*Catalog, error) {
	c := &Catalog{}
	files, err := fs.Glob(fsys, "catalog/[0-9][0-9]-*.json")
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("no catalog/NN-*.json files")
	}
	for _, f := range files {
		var d Domain
		if err := readJSON(fsys, f, &d); err != nil {
			return nil, err
		}
		d.File = f
		c.Domains = append(c.Domains, d)
	}
	sort.Slice(c.Domains, func(i, j int) bool { return c.Domains[i].Order < c.Domains[j].Order })

	var libs struct {
		Note      string             `json:"note"`
		Libraries map[string]LibInfo `json:"libraries"`
	}
	if err := readJSON(fsys, "catalog/libraries.json", &libs); err != nil {
		return nil, err
	}
	c.Libraries, c.LibrariesNote = libs.Libraries, libs.Note

	var rs struct {
		Note         string              `json:"note"`
		ByDraftEntry map[string][]Source `json:"byDraftEntry"`
	}
	if err := readJSON(fsys, "catalog/research-sources.json", &rs); err != nil {
		return nil, err
	}
	c.Research, c.ResearchNote = rs.ByDraftEntry, rs.Note

	if err := readJSON(fsys, "catalog/drills.json", &c.Drills); err != nil {
		return nil, err
	}
	return c, c.validate(fsys)
}

func (c *Catalog) validate(fsys fs.FS) error {
	var errs []string
	bad := func(format string, a ...any) { errs = append(errs, fmt.Sprintf(format, a...)) }
	ids := map[string]bool{}
	drafts := map[int]string{}
	known := map[string]bool{}
	for _, d := range c.Domains {
		for _, e := range d.Entries {
			key := d.Slug + "/" + e.ID
			known[key] = true
			if ids[e.ID] {
				bad("duplicate id %q", e.ID)
			}
			ids[e.ID] = true
			if e.Draft != 0 {
				if prev, ok := drafts[e.Draft]; ok {
					bad("draft #%d used by %s and %s", e.Draft, prev, e.ID)
				}
				drafts[e.Draft] = e.ID
			}
			if !slices.Contains([]string{"kept", "fixed", "new"}, e.Status) {
				bad("%s: status %q", e.ID, e.Status)
			}
			if (e.Status == "new") != (e.Draft == 0) {
				bad("%s: status new must go with draft 0", e.ID)
			}
			if e.Summary == "" || len(e.Steps) < 3 || len(e.UseCases) < 2 || len(e.FailureModes) < 2 || e.Complexity == "" {
				bad("%s: incomplete entry", e.ID)
			}
			pkgDir := path.Join("internal", d.Slug, e.ID)
			if _, err := fs.Stat(fsys, path.Join(pkgDir, e.ID+".go")); err != nil {
				bad("%s: missing %s/%s.go", e.ID, pkgDir, e.ID)
			}
			for _, l := range e.Libs {
				if _, ok := c.Libraries[l.Module]; !ok {
					bad("%s: library %s not in catalog/libraries.json", e.ID, l.Module)
				}
				if _, err := fs.Stat(fsys, adapterDir(pkgDir, l.Adapter)); err != nil {
					bad("%s: adapter %s not found", e.ID, l.Adapter)
				}
			}
		}
	}
	// Every package on disk must be catalogued.
	dirs, _ := fs.Glob(fsys, "internal/*/*")
	for _, dir := range dirs {
		if st, err := fs.Stat(fsys, dir); err != nil || !st.IsDir() || strings.HasPrefix(dir, "internal/platform/") {
			continue
		}
		if !known[strings.TrimPrefix(dir, "internal/")] {
			bad("package %s has no catalogue entry", dir)
		}
	}
	for i, dr := range c.Drills {
		if !ids[dr.Entry] || dr.Answer < 0 || dr.Answer >= len(dr.Options) {
			bad("drill %d (%s): bad entry or answer", i, dr.Title)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("catalogue check failed:\n  %s", strings.Join(errs, "\n  "))
	}
	return nil
}

func adapterDir(pkgDir, adapter string) string {
	if strings.HasPrefix(adapter, "heavy/") {
		return adapter
	}
	return path.Join(pkgDir, adapter)
}

// count returns the number of entries.
func (c *Catalog) count() int {
	n := 0
	for _, d := range c.Domains {
		n += len(d.Entries)
	}
	return n
}
