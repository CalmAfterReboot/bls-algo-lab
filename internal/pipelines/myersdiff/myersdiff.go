// Package myersdiff computes a shortest line-based edit script with Myers'
// O(ND) algorithm (Algorithmica, 1986): the engine behind git diff and
// config-drift reports.
//
// Picture an edit graph: moving right deletes a line of A, moving down
// inserts a line of B, and diagonals (matching lines) are free. For d = 0, 1,
// 2, … the algorithm records, per diagonal k = x − y, the furthest x reachable
// with d edits, greedily following free diagonals ("snakes"). The first d
// that reaches the corner is the minimum edit distance; a saved trace of the
// frontier lets it walk back and emit the script. Cost is O((N+M)·D), which
// is fast for similar files and quadratic for unrelated ones, so MaxEdits
// bounds the work: a 40 MB lockfile against a regenerated one fails fast
// instead of stalling a CI runner. adapters/godiff wraps
// github.com/sergi/go-diff (diff-match-patch, with a timeout).
package myersdiff

import "strings"

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrTooDifferent means the edit distance exceeds MaxEdits.
const ErrTooDifferent = Error("myersdiff: inputs differ by more than the edit budget")

// Kind of edit.
type Kind byte

// Kinds, using unified-diff markers.
const (
	Equal  Kind = ' '
	Delete Kind = '-'
	Insert Kind = '+'
)

// Op is one line of the script.
type Op struct {
	Kind Kind
	Line string
}

// Lines diffs a against b with at most maxEdits edits (0 = no limit).
func Lines(a, b []string, maxEdits int) ([]Op, error) {
	n, m := len(a), len(b)
	maxD := n + m
	if maxEdits > 0 && maxEdits < maxD {
		maxD = maxEdits
	}
	off := maxD + 1
	v := make([]int, 2*maxD+3)
	var trace [][]int
	for d := 0; d <= maxD; d++ {
		trace = append(trace, append([]int(nil), v...))
		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
				x = v[off+k+1] // move down (insert)
			} else {
				x = v[off+k-1] + 1 // move right (delete)
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[off+k] = x
			if x >= n && y >= m {
				return backtrack(trace, a, b, off), nil
			}
		}
	}
	return nil, ErrTooDifferent
}

func backtrack(trace [][]int, a, b []string, off int) []Op {
	var ops []Op
	x, y := len(a), len(b)
	for d := len(trace) - 1; d >= 0; d-- {
		v := trace[d]
		k := x - y
		var pk int
		if k == -d || (k != d && v[off+k-1] < v[off+k+1]) {
			pk = k + 1
		} else {
			pk = k - 1
		}
		px := v[off+pk]
		py := px - pk
		for x > px && y > py {
			ops = append(ops, Op{Equal, a[x-1]})
			x--
			y--
		}
		if d > 0 {
			if x == px {
				ops = append(ops, Op{Insert, b[y-1]})
				y--
			} else {
				ops = append(ops, Op{Delete, a[x-1]})
				x--
			}
		}
	}
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}
	return ops
}

// Unified renders changed lines with markers (equal lines omitted when
// context is false).
func Unified(ops []Op, context bool) string {
	var sb strings.Builder
	for _, o := range ops {
		if o.Kind == Equal && !context {
			continue
		}
		sb.WriteByte(byte(o.Kind))
		sb.WriteString(o.Line)
		sb.WriteByte('\n')
	}
	return sb.String()
}

// Distance counts inserts and deletes.
func Distance(ops []Op) int {
	d := 0
	for _, o := range ops {
		if o.Kind != Equal {
			d++
		}
	}
	return d
}
