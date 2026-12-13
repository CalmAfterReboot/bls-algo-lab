// Package keyagree establishes authenticated session keys with ephemeral
// X25519 (RFC 7748), Ed25519 identity signatures and HKDF.
//
// Raw ECDH is anonymous: an active man-in-the-middle can run one exchange
// with each side. Each party therefore signs its ephemeral public key with a
// long-term Ed25519 identity the peer already trusts. The shared secret is
// never used directly as a key; it goes through HKDF with the whole transcript
// (both identities and ephemeral keys) as info, producing one key per
// direction. Fresh ephemeral keys per session give forward secrecy.
package keyagree

import (
	"bytes"
	"crypto/ecdh"
	"crypto/ed25519"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrUnknownPeer is returned when the peer's identity is not trusted.
	ErrUnknownPeer = Error("keyagree: unknown peer")
	// ErrBadSignature is returned when the peer's hello signature is invalid.
	ErrBadSignature = Error("keyagree: bad hello signature")
)

// Hello is what each side sends.
type Hello struct {
	ID        string
	Ephemeral []byte // X25519 public key
	Sig       []byte // Ed25519 over the ephemeral key
}

// SessionKeys are directional AEAD keys.
type SessionKeys struct {
	Send, Recv []byte
}

// Identity is a party's long-term key plus the peers it trusts.
type Identity struct {
	id    string
	priv  ed25519.PrivateKey
	peers map[string]ed25519.PublicKey
}

// NewIdentity wires a long-term key and trusted peers.
func NewIdentity(id string, priv ed25519.PrivateKey, peers map[string]ed25519.PublicKey) *Identity {
	return &Identity{id: id, priv: priv, peers: peers}
}

// Pending is a half-finished handshake.
type Pending struct {
	self  *Identity
	eph   *ecdh.PrivateKey
	hello Hello
}

// Start creates an ephemeral key and a signed hello.
func (id *Identity) Start() (*Pending, Hello, error) {
	eph, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return nil, Hello{}, fmt.Errorf("keyagree: %w", err)
	}
	pub := eph.PublicKey().Bytes()
	h := Hello{ID: id.id, Ephemeral: pub, Sig: ed25519.Sign(id.priv, sigMsg(id.id, pub))}
	return &Pending{self: id, eph: eph, hello: h}, h, nil
}

func sigMsg(id string, eph []byte) []byte {
	return append([]byte("keyagree-v1\x00"+id+"\x00"), eph...)
}

// Finish verifies the peer and derives keys. initiator must be true on
// exactly one side so send/recv keys line up.
func (p *Pending) Finish(peer Hello, initiator bool) (SessionKeys, error) {
	pk, ok := p.self.peers[peer.ID]
	if !ok {
		return SessionKeys{}, ErrUnknownPeer
	}
	if !ed25519.Verify(pk, sigMsg(peer.ID, peer.Ephemeral), peer.Sig) {
		return SessionKeys{}, ErrBadSignature
	}
	peerPub, err := ecdh.X25519().NewPublicKey(peer.Ephemeral)
	if err != nil {
		return SessionKeys{}, fmt.Errorf("keyagree: %w", err)
	}
	shared, err := p.eph.ECDH(peerPub)
	if err != nil {
		return SessionKeys{}, fmt.Errorf("keyagree: %w", err)
	}
	first, second := p.hello, peer
	if !initiator {
		first, second = peer, p.hello
	}
	var transcript bytes.Buffer
	for _, h := range []Hello{first, second} {
		transcript.WriteString(h.ID + "\x00")
		transcript.Write(h.Ephemeral)
	}
	okm, err := hkdf.Key(sha256.New, shared, nil, "keyagree-v1 "+transcript.String(), 64)
	if err != nil {
		return SessionKeys{}, fmt.Errorf("keyagree: %w", err)
	}
	c2s, s2c := okm[:32], okm[32:]
	if initiator {
		return SessionKeys{Send: c2s, Recv: s2c}, nil
	}
	return SessionKeys{Send: s2c, Recv: c2s}, nil
}
