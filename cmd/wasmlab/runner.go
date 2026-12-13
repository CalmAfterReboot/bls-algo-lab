// Command wasmlab compiles the repo's real algorithm packages to WebAssembly so
// visitors can run them in the browser. Each experiment parses a small text
// input, calls the package exactly as a service would, and returns text.
// Nothing here is a re-implementation: the playground shows the same code the
// tests cover.
package main

import (
	"bufio"
	_ "embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/varint"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/distributed/jumphrw"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/lpm"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/swrr"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/tokenbucket"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/hll"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/myersdiff"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/pipelines/toposort"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/merkle"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bloom"
)

//go:embed samples.json
var samplesJSON []byte

// sample returns the editable starting input for an experiment. samples.json is
// the single source: gencat embeds the same file into the story page.
func sample(name string) string {
	var m map[string]string
	if err := json.Unmarshal(samplesJSON, &m); err != nil {
		return ""
	}
	return m[name]
}

// maxInput bounds every experiment so a pasted novel cannot hang the tab.
const maxInput = 64 << 10

// Experiment is one runnable demo: Sample is the editable starting input.
type Experiment struct {
	Name   string
	Sample string
	Run    func(in string) (string, error)
}

// Experiments returns the registry. A constructor, not a global, so tests
// and the wasm entry point each get their own copy.
func Experiments() []Experiment {
	return []Experiment{
		{"swrr", sample("swrr"), runSWRR},
		{"jump", sample("jump"), runJump},
		{"bloom", sample("bloom"), runBloom},
		{"hll", sample("hll"), runHLL},
		{"merkle", sample("merkle"), runMerkle},
		{"diff", sample("diff"), runDiff},
		{"lpm", sample("lpm"), runLPM},
		{"tokenbucket", sample("tokenbucket"), runTokenBucket},
		{"toposort", sample("toposort"), runToposort},
		{"varint", sample("varint"), runVarint},
	}
}

// Run looks up an experiment by name and runs it on in.
func Run(name, in string) (string, error) {
	if len(in) > maxInput {
		return "", fmt.Errorf("input is %d bytes; the limit is %d", len(in), maxInput)
	}
	for _, e := range Experiments() {
		if e.Name == name {
			return e.Run(in)
		}
	}
	return "", fmt.Errorf("no experiment %q", name)
}

// kv parses "key=value" lines and "key: a b c" lists, skipping comments.
type kv struct {
	vals  map[string]string
	lists map[string][]string
	rest  []string
}

func parse(in string) kv {
	p := kv{vals: map[string]string{}, lists: map[string][]string{}}
	sc := bufio.NewScanner(strings.NewReader(in))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if k, v, ok := strings.Cut(line, ":"); ok && !strings.Contains(k, " ") && !strings.Contains(k, "=") {
			p.lists[k] = strings.Fields(v)
			continue
		}
		if k, v, ok := strings.Cut(line, "="); ok && !strings.Contains(k, " ") {
			p.vals[strings.TrimSpace(k)] = strings.TrimSpace(v)
			continue
		}
		p.rest = append(p.rest, line)
	}
	return p
}

func (p kv) int(k string, def, lo, hi int) (int, error) {
	s, ok := p.vals[k]
	if !ok {
		return def, nil
	}
	n, err := strconv.Atoi(s)
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s must be a whole number from %d to %d", k, lo, hi)
	}
	return n, nil
}

func runSWRR(in string) (string, error) {
	p := parse(in)
	picks, err := p.int("picks", 8, 1, 200)
	if err != nil {
		return "", err
	}
	var peers []swrr.Peer[string]
	for k, v := range p.vals {
		if k == "picks" {
			continue
		}
		w, err := strconv.Atoi(v)
		if err != nil {
			return "", fmt.Errorf("weight for %s must be a number", k)
		}
		peers = append(peers, swrr.Peer[string]{Item: k, Weight: w})
	}
	slices.SortFunc(peers, func(a, b swrr.Peer[string]) int { return strings.Compare(a.Item, b.Item) })
	b, err := swrr.New(peers)
	if err != nil {
		return "", err
	}
	seq, count := make([]string, picks), map[string]int{}
	for i := range seq {
		seq[i] = b.Next()
		count[seq[i]]++
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "sequence: %s\n\n", strings.Join(seq, " → "))
	for _, pr := range peers {
		fmt.Fprintf(&sb, "%-8s weight %d  picked %d\n", pr.Item, pr.Weight, count[pr.Item])
	}
	sb.WriteString("\nNo backend gets a long run of consecutive picks: that is the 'smooth' part.")
	return sb.String(), nil
}

func runJump(in string) (string, error) {
	p := parse(in)
	n, err := p.int("buckets", 4, 1, 1000)
	if err != nil {
		return "", err
	}
	m, err := p.int("grow-to", n+1, 1, 1000)
	if err != nil {
		return "", err
	}
	keys, err := p.int("keys", 2000, 1, 100000)
	if err != nil {
		return "", err
	}
	moved, before := 0, make([]int, n)
	for i := range keys {
		h := jumphrw.KeyHash("user:" + strconv.Itoa(i))
		a, b := jumphrw.Jump(h, n), jumphrw.Jump(h, m)
		before[a]++
		if a != b {
			moved++
		}
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d keys over %d buckets: %v\n", keys, n, before)
	fmt.Fprintf(&sb, "resize %d → %d buckets: %d keys moved (%.1f%%)\n", n, m, moved, 100*float64(moved)/float64(keys))
	if m > n {
		fmt.Fprintf(&sb, "ideal minimum is 1/%d = %.1f%%; modulo hashing would move about %.0f%%\n", m, 100/float64(m), 100*(1-1/float64(m)))
	}
	return sb.String(), nil
}

func runBloom(in string) (string, error) {
	p := parse(in)
	n, err := p.int("capacity", 1000, 1, 10_000_000)
	if err != nil {
		return "", err
	}
	fp, err := strconv.ParseFloat(p.vals["false-positive"], 64)
	if err != nil {
		fp = 0.01
	}
	f, err := bloom.NewWithEstimates(uint64(n), fp)
	if err != nil {
		return "", err
	}
	for _, s := range p.lists["add"] {
		f.Add([]byte(s))
	}
	var sb strings.Builder
	for _, s := range p.lists["test"] {
		verdict := "definitely not in the set"
		if f.Test([]byte(s)) {
			verdict = "maybe in the set"
		}
		fmt.Fprintf(&sb, "%-10s %s\n", s, verdict)
	}
	fmt.Fprintf(&sb, "\n%+v\n", f.Stats())
	sb.WriteString("A Bloom filter can say 'maybe' wrongly, never 'no' wrongly.")
	return sb.String(), nil
}

func runHLL(in string) (string, error) {
	p := parse(in)
	prec, err := p.int("precision", 12, 4, 18)
	if err != nil {
		return "", err
	}
	n, err := p.int("unique-items", 100000, 1, 2_000_000)
	if err != nil {
		return "", err
	}
	s, err := hll.New(uint8(prec))
	if err != nil {
		return "", err
	}
	for i := range n {
		s.Insert([]byte("visitor-" + strconv.Itoa(i)))
	}
	est := s.Estimate()
	errPct := 100 * (float64(est) - float64(n)) / float64(n)
	return fmt.Sprintf("true distinct: %d\nestimate:      %d (%+.2f%%)\nmemory:        %d bytes (an exact set would need megabytes)", n, est, errPct, s.SizeBytes()), nil
}

func runMerkle(in string) (string, error) {
	p := parse(in)
	if len(p.rest) == 0 {
		return "", errors.New("add at least one log line")
	}
	l := merkle.NewLog()
	for _, line := range p.rest {
		l.Append([]byte(line))
	}
	idx, err := p.int("prove", 0, 0, len(p.rest)-1)
	if err != nil {
		return "", err
	}
	proof, err := l.InclusionProof(uint64(idx))
	if err != nil {
		return "", err
	}
	root := l.Root()
	ok := merkle.VerifyInclusion(uint64(idx), l.Size(), merkle.LeafHash([]byte(p.rest[idx])), proof, root)
	forged := merkle.VerifyInclusion(uint64(idx), l.Size(), merkle.LeafHash([]byte(p.rest[idx]+"!")), proof, root)
	var sb strings.Builder
	fmt.Fprintf(&sb, "entries: %d\nroot:    %s\n\nproof that entry %d (%q) is in the log:\n", l.Size(), hex.EncodeToString(root[:8])+"…", idx, p.rest[idx])
	for i, h := range proof {
		fmt.Fprintf(&sb, "  %d. %s…\n", i+1, hex.EncodeToString(h[:8]))
	}
	fmt.Fprintf(&sb, "\nverify real entry:     %v\nverify tampered entry: %v", ok, forged)
	return sb.String(), nil
}

func runDiff(in string) (string, error) {
	a, b, ok := strings.Cut(in, "\n---\n")
	if !ok {
		return "", errors.New("separate the old and new text with a line containing only ---")
	}
	ops, err := myersdiff.Lines(strings.Split(a, "\n"), strings.Split(b, "\n"), 2000)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s\nedit distance: %d", myersdiff.Unified(ops, false), myersdiff.Distance(ops)), nil
}

func runLPM(in string) (string, error) {
	p := parse(in)
	t := lpm.NewTrie()
	for _, line := range p.rest {
		f := strings.Fields(line)
		if len(f) != 2 {
			return "", fmt.Errorf("want 'prefix label', got %q", line)
		}
		pfx, err := netip.ParsePrefix(f[0])
		if err != nil {
			return "", err
		}
		t.Insert(pfx, f[1])
	}
	var sb strings.Builder
	for _, s := range p.lists["lookup"] {
		ip, err := netip.ParseAddr(s)
		if err != nil {
			fmt.Fprintf(&sb, "%-16s not an IP address\n", s)
			continue
		}
		if label, ok := t.Lookup(ip); ok {
			fmt.Fprintf(&sb, "%-16s → %s (longest matching prefix wins)\n", s, label)
		} else {
			fmt.Fprintf(&sb, "%-16s → no match\n", s)
		}
	}
	return sb.String(), nil
}

// stepClock is a manual clock, so the demo is deterministic.
type stepClock struct{ t time.Time }

func (c *stepClock) Now() time.Time { return c.t }

func runTokenBucket(in string) (string, error) {
	p := parse(in)
	rate, err := p.int("rate", 2, 1, 10000)
	if err != nil {
		return "", err
	}
	burst, err := p.int("burst", 3, 1, 10000)
	if err != nil {
		return "", err
	}
	clk := &stepClock{t: time.Unix(0, 0)}
	b, err := tokenbucket.NewBucket(float64(rate), burst, clk)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "rate %d/s, burst %d\n\n", rate, burst)
	for _, s := range p.lists["requests"] {
		ms, err := strconv.Atoi(s)
		if err != nil || ms < 0 {
			return "", fmt.Errorf("request offset %q must be milliseconds ≥ 0", s)
		}
		clk.t = time.Unix(0, 0).Add(time.Duration(ms) * time.Millisecond)
		verdict := "429 rejected"
		if b.Allow() {
			verdict = "200 allowed"
		}
		fmt.Fprintf(&sb, "t=%5dms  %s   tokens left %.2f\n", ms, verdict, b.Tokens())
	}
	return sb.String(), nil
}

func runToposort(in string) (string, error) {
	g := toposort.Graph{}
	for k, v := range parse(in).lists {
		g[k] = v
	}
	waves, err := toposort.Waves(g)
	if err != nil {
		return "", err
	}
	var sb strings.Builder
	for i, w := range waves {
		fmt.Fprintf(&sb, "wave %d (run in parallel): %s\n", i+1, strings.Join(w, ", "))
	}
	return sb.String(), nil
}

func runVarint(in string) (string, error) {
	var ids []uint32
	for _, s := range parse(in).lists["ids"] {
		n, err := strconv.ParseUint(s, 10, 32)
		if err != nil {
			return "", fmt.Errorf("%q is not a document id", s)
		}
		ids = append(ids, uint32(n))
	}
	enc, err := varint.EncodePostings(ids)
	if err != nil {
		return "", err
	}
	back, err := varint.DecodePostings(enc, len(ids))
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("ids:      %v\nencoded:  % x\nsize:     %d bytes (fixed 32-bit would be %d)\nround trip ok: %v", ids, enc, len(enc), 4*len(ids), slices.Equal(ids, back)), nil
}
