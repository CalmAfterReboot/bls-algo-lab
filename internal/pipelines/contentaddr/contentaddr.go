// Package contentaddr names artefacts by the SHA-256 of their content, the
// way OCI registries, Git, Bazel, Nix and BuildKit do.
//
// A digest "sha256:<64 hex>" is immutable: if the bytes change, so does the
// name, so caches never serve stale results and a deployed image can be
// proved identical to what CI built. Two practices make it work. Build cache
// keys must be deterministic: inputs are hashed in sorted order, because Go
// map iteration (like timestamps and random IDs embedded in artefacts) varies
// between runs and silently drops the cache hit rate to zero. Deployments
// should pin by digest (image@sha256:…) rather than by a mutable tag such as
// :latest. adapters/godigest wraps github.com/opencontainers/go-digest.
package contentaddr

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"sort"
	"strings"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrFormat reports a malformed digest.
	ErrFormat = Error("contentaddr: digest must be sha256:<64 lowercase hex>")
	// ErrMismatch reports content that does not match its digest.
	ErrMismatch = Error("contentaddr: content does not match digest")
	// ErrUnpinned reports an image reference without a digest.
	ErrUnpinned = Error("contentaddr: image reference is not pinned by digest")
)

// Digest is "sha256:<hex>".
type Digest string

// Parse validates a digest string.
func Parse(s string) (Digest, error) {
	hexPart, ok := strings.CutPrefix(s, "sha256:")
	if !ok || len(hexPart) != 64 || strings.ToLower(hexPart) != hexPart {
		return "", ErrFormat
	}
	if _, err := hex.DecodeString(hexPart); err != nil {
		return "", ErrFormat
	}
	return Digest(s), nil
}

// FromReader streams r through SHA-256.
func FromReader(r io.Reader) (Digest, int64, error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return "", n, fmt.Errorf("contentaddr: %w", err)
	}
	return Digest("sha256:" + hex.EncodeToString(h.Sum(nil))), n, nil
}

// Verify checks that r's content matches d.
func Verify(r io.Reader, d Digest) error {
	got, _, err := FromReader(r)
	if err != nil {
		return err
	}
	if got != d {
		return fmt.Errorf("%w: got %s want %s", ErrMismatch, got, d)
	}
	return nil
}

// CacheKey derives a deterministic key for a build step from its name, input
// digests and environment (both sorted before hashing).
func CacheKey(step string, inputs map[string]Digest, env map[string]string) Digest {
	h := sha256.New()
	write := func(s string) { fmt.Fprintf(h, "%d:%s", len(s), s) }
	write(step)
	keys := make([]string, 0, len(inputs))
	for k := range inputs {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		write(k)
		write(string(inputs[k]))
	}
	keys = keys[:0]
	for k := range env {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		write(k)
		write(env[k])
	}
	return Digest("sha256:" + hex.EncodeToString(h.Sum(nil)))
}

// RequirePinned rejects container references that use only a mutable tag.
func RequirePinned(ref string) error {
	_, d, ok := strings.Cut(ref, "@")
	if !ok {
		return fmt.Errorf("%w: %s", ErrUnpinned, ref)
	}
	if _, err := Parse(d); err != nil {
		return fmt.Errorf("%w: %s", ErrUnpinned, ref)
	}
	return nil
}
