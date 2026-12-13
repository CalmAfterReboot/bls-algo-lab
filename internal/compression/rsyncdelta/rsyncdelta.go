// Package rsyncdelta implements the rsync algorithm (Tridgell & Mackerras,
// 1996): send only the parts of a file the other side does not have.
//
// The receiver splits its old copy into fixed blocks and sends, per block, a
// cheap rolling checksum and a strong hash. The sender slides a window over
// its new file one byte at a time. The rolling sum is a = Σx mod 2^16 and
// b = Σ(L−i)·x mod 2^16; moving the window by one byte updates both in O(1)
// (drop the outgoing byte, add the incoming one). Only when the weak sum
// matches a block is the strong hash (SHA-256 here) computed. Output is a
// list of "copy block i" and "literal bytes" operations. Note that rsync's sum
// is Adler-like but is not hash/adler32 (which works modulo 65521). Encrypting
// or compressing a file without resettable framing destroys this: one edit
// scrambles every following byte.
package rsyncdelta

import (
	"bytes"
	"crypto/sha256"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrBadOp reports an operation that references a missing block.
const ErrBadOp = Error("rsyncdelta: delta references a block outside the base file")

// Signature describes the receiver's copy.
type Signature struct {
	BlockSize int
	weak      map[uint32][]int
	strong    [][32]byte
	lastLen   int
}

func sum(p []byte) (a, b uint32) {
	l := uint32(len(p))
	for i, x := range p {
		a += uint32(x)
		b += (l - uint32(i)) * uint32(x)
	}
	return a & 0xffff, b & 0xffff
}

// Sign computes block signatures of base.
func Sign(base []byte, blockSize int) Signature {
	s := Signature{BlockSize: blockSize, weak: map[uint32][]int{}}
	for i := 0; i < len(base); i += blockSize {
		blk := base[i:min(i+blockSize, len(base))]
		a, b := sum(blk)
		s.weak[a|b<<16] = append(s.weak[a|b<<16], len(s.strong))
		s.strong = append(s.strong, sha256.Sum256(blk))
		s.lastLen = len(blk)
	}
	return s
}

// Op copies block Block (>= 0) or emits Literal bytes.
type Op struct {
	Block   int
	Literal []byte
}

// Delta encodes target against sig.
func Delta(sig Signature, target []byte) []Op {
	var ops []Op
	var lit []byte
	flush := func() {
		if len(lit) > 0 {
			ops = append(ops, Op{Block: -1, Literal: lit})
			lit = nil
		}
	}
	L := sig.BlockSize
	i := 0
	var a, b uint32
	if len(target) >= L {
		a, b = sum(target[:L])
	}
	for i+L <= len(target) {
		if idx, ok := sig.match(a|b<<16, target[i:i+L]); ok {
			flush()
			ops = append(ops, Op{Block: idx})
			i += L
			if i+L <= len(target) {
				a, b = sum(target[i : i+L])
			}
			continue
		}
		out := uint32(target[i])
		lit = append(lit, target[i])
		if i+L < len(target) {
			in := uint32(target[i+L])
			a = (a - out + in) & 0xffff
			b = (b - uint32(L)*out + a) & 0xffff
		}
		i++
	}
	if tail := target[i:]; len(tail) > 0 { // short final block may still match
		if a, b := sum(tail); len(tail) == sig.lastLen {
			if idx, ok := sig.match(a|b<<16, tail); ok {
				flush()
				return append(ops, Op{Block: idx})
			}
		}
		lit = append(lit, tail...)
	}
	flush()
	return ops
}

func (s Signature) match(weak uint32, window []byte) (int, bool) {
	cands, ok := s.weak[weak]
	if !ok {
		return 0, false
	}
	strong := sha256.Sum256(window)
	for _, c := range cands {
		if s.strong[c] == strong {
			return c, true
		}
	}
	return 0, false
}

// Apply rebuilds the target from base and ops.
func Apply(base []byte, blockSize int, ops []Op) ([]byte, error) {
	var out bytes.Buffer
	for _, op := range ops {
		if op.Block < 0 {
			out.Write(op.Literal)
			continue
		}
		start := op.Block * blockSize
		if start >= len(base) {
			return nil, ErrBadOp
		}
		out.Write(base[start:min(start+blockSize, len(base))])
	}
	return out.Bytes(), nil
}

// LiteralBytes counts bytes that must actually be transferred.
func LiteralBytes(ops []Op) int {
	n := 0
	for _, op := range ops {
		n += len(op.Literal)
	}
	return n
}
