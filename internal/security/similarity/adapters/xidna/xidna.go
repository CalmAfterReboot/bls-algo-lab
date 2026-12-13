// Package xidna supplies IDNA/Punycode conversion and a library edit distance.
//
// Verified against golang.org/x/net v0.63.0 source: idna/idna.go:242
// (*Profile).ToUnicode(s string) (string, error) and :284 the exported
// Lookup *Profile (referencing a library's exported variable is the one place
// this repository touches package-level state). Also verified
// github.com/agnivade/levenshtein v1.2.2 levenshtein.go:20
// ComputeDistance(a, b string) int.
package xidna

import (
	"github.com/agnivade/levenshtein"
	"golang.org/x/net/idna"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/similarity"
)

// Lookup returns the IDNA2008 lookup profile as a similarity.IDNA.
func Lookup() similarity.IDNA { return idna.Lookup }

// Distance returns agnivade/levenshtein as a similarity.Distance.
func Distance() similarity.Distance { return levenshtein.ComputeDistance }
