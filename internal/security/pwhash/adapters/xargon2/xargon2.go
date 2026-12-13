// Package xargon2 provides the Argon2id KDF from golang.org/x/crypto.
//
// Verified against golang.org/x/crypto v0.59.0 source: argon2/argon2.go:101
// IDKey(password, salt []byte, time, memory uint32, threads uint8, keyLen uint32) []byte.
// The memory argument is in KiB, which matches pwhash.Params.MemoryKiB.
package xargon2

import (
	"golang.org/x/crypto/argon2"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/pwhash"
)

// KDF returns argon2.IDKey as a pwhash.KDF.
func KDF() pwhash.KDF { return argon2.IDKey }
