package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
)

// Toys is catalog/toys.json: which animated figure each algorithm gets, the
// one-line story hook per chapter, and which entries have a browser experiment.
type Toys struct {
	Note        string            `json:"note"`
	Kinds       []string          `json:"kinds"`
	Toys        map[string]string `json:"toys"`
	DomainToys  map[string]string `json:"domainToys"`
	Chapters    map[string]string `json:"chapters"`
	Experiments map[string]string `json:"experiments"`
}

func loadToys(fsys fs.FS) (*Toys, error) {
	var t Toys
	if err := readJSON(fsys, "catalog/toys.json", &t); err != nil {
		return nil, err
	}
	return &t, nil
}

// validate checks the toy table against the catalogue so a new algorithm cannot
// ship without a figure, and no figure points at a missing entry.
func (t *Toys) validate(c *Catalog) error {
	var errs []error
	ids := map[string]bool{}
	for _, d := range c.Domains {
		if t.Chapters[d.Slug] == "" {
			errs = append(errs, fmt.Errorf("toys.json: no chapter line for domain %q", d.Slug))
		}
		if !slices.Contains(t.Kinds, t.DomainToys[d.Slug]) {
			errs = append(errs, fmt.Errorf("toys.json: domain %q has no valid domainToys kind", d.Slug))
		}
		for _, e := range d.Entries {
			ids[e.ID] = true
			if !slices.Contains(t.Kinds, t.Toys[e.ID]) {
				errs = append(errs, fmt.Errorf("toys.json: entry %q has no valid toy kind (got %q)", e.ID, t.Toys[e.ID]))
			}
		}
	}
	for id := range t.Toys {
		if !ids[id] {
			errs = append(errs, fmt.Errorf("toys.json: toy for unknown entry %q", id))
		}
	}
	for id := range t.Experiments {
		if !ids[id] {
			errs = append(errs, fmt.Errorf("toys.json: experiment for unknown entry %q", id))
		}
	}
	return errors.Join(errs...)
}

// storyPage renders web/index.html. It returns nil when the repo has no toys.json
// or story template (the unit-test fixtures), so the story page is optional.
func storyPage(fsys fs.FS, m *Model) ([]byte, error) {
	if _, err := fs.Stat(fsys, "catalog/toys.json"); err != nil {
		return nil, nil
	}
	tmpl, err := fs.ReadFile(fsys, "tools/gencat/story.html")
	if err != nil {
		return nil, fmt.Errorf("reading the story template: %w", err)
	}
	toysJS, err := fs.ReadFile(fsys, "tools/gencat/toys.js")
	if err != nil {
		return nil, fmt.Errorf("reading toys.js: %w", err)
	}
	samplesRaw, err := fs.ReadFile(fsys, "cmd/wasmlab/samples.json")
	if err != nil {
		return nil, fmt.Errorf("reading experiment samples: %w", err)
	}
	var samples map[string]string
	if err := json.Unmarshal(samplesRaw, &samples); err != nil {
		return nil, fmt.Errorf("cmd/wasmlab/samples.json: %w", err)
	}
	t, err := loadToys(fsys)
	if err != nil {
		return nil, err
	}
	if err := t.validate(m.Cat); err != nil {
		return nil, err
	}
	for _, exp := range t.Experiments {
		if samples[exp] == "" {
			return nil, fmt.Errorf("toys.json: experiment %q has no sample in cmd/wasmlab/samples.json", exp)
		}
	}
	type dom struct {
		Slug    string `json:"slug"`
		Title   string `json:"title"`
		Color   string `json:"color"`
		Summary string `json:"summary"`
		Chapter string `json:"chapter"`
		Toy     string `json:"toy"`
	}
	type ent struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Summary string `json:"summary"`
		Domain  string `json:"domain"`
		Toy     string `json:"toy"`
	}
	out := struct {
		Domains     []dom             `json:"domains"`
		Entries     []ent             `json:"entries"`
		Experiments map[string]string `json:"experiments"`
		Samples     map[string]string `json:"samples"`
	}{Experiments: t.Experiments, Samples: samples}
	for _, d := range m.Cat.Domains {
		out.Domains = append(out.Domains, dom{d.Slug, d.Title, d.Color, d.Summary, t.Chapters[d.Slug], t.DomainToys[d.Slug]})
		for _, e := range m.Entries[d.Slug] {
			out.Entries = append(out.Entries, ent{e.ID, e.Name, e.Summary, d.Slug, t.Toys[e.ID]})
		}
	}
	// json.Marshal escapes <, > and & so the result is safe inside <script>.
	data, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	for _, mk := range []string{"__STORY_DATA__", "__TOYS_JS__"} {
		if bytes.Count(tmpl, []byte(mk)) != 1 {
			return nil, fmt.Errorf("story template must contain %s exactly once", mk)
		}
	}
	tmpl = bytes.Replace(tmpl, []byte("__STORY_DATA__"), data, 1)
	return bytes.Replace(tmpl, []byte("__TOYS_JS__"), toysJS, 1), nil
}
