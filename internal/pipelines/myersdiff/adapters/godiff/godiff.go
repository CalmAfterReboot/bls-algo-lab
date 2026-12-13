// Package godiff produces line diffs with github.com/sergi/go-diff.
//
// Verified against go-diff v1.4.5 source: diffmatchpatch.go:36 New(),
// field DiffTimeout time.Duration (default time.Second, line 39),
// diff.go:85 DiffMain(text1, text2 string, checklines bool) []Diff,
// :395 DiffLinesToChars(text1, text2 string) (string, string, []string),
// :408 DiffCharsToLines(diffs []Diff, lineArray []string) []Diff,
// :1159 DiffPrettyText(diffs []Diff) string.
package godiff

import (
	"time"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// LineDiff returns a human-readable line-level diff with a time budget.
func LineDiff(a, b string, budget time.Duration) string {
	dmp := diffmatchpatch.New()
	dmp.DiffTimeout = budget
	ca, cb, lines := dmp.DiffLinesToChars(a, b)
	diffs := dmp.DiffCharsToLines(dmp.DiffMain(ca, cb, false), lines)
	return dmp.DiffPrettyText(diffs)
}
