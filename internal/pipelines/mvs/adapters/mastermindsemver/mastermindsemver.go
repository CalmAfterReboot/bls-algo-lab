// Package mastermindsemver provides full SemVer 2.0 comparison for mvs via
// github.com/Masterminds/semver/v3.
//
// Verified against semver v3.5.0 source: version.go:176
// NewVersion(v string) (*Version, error), :525 (*Version).Compare(o *Version) int,
// constraints.go:41 NewConstraint and :94 (Constraints).Check(v *Version) bool.
package mastermindsemver

import "github.com/Masterminds/semver/v3"

// Comparer implements mvs.Comparer; unparsable versions sort lowest.
type Comparer struct{}

// Compare implements mvs.Comparer.
func (Comparer) Compare(a, b string) int {
	va, errA := semver.NewVersion(a)
	vb, errB := semver.NewVersion(b)
	switch {
	case errA != nil && errB != nil:
		return 0
	case errA != nil:
		return -1
	case errB != nil:
		return 1
	}
	return va.Compare(vb)
}

// Satisfies reports whether version meets constraint (e.g. ">= 1.20.2, < 2").
func Satisfies(version, constraint string) (bool, error) {
	c, err := semver.NewConstraint(constraint)
	if err != nil {
		return false, err
	}
	v, err := semver.NewVersion(version)
	if err != nil {
		return false, err
	}
	return c.Check(v), nil
}
