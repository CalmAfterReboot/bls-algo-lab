// Package syncookies audits Linux TCP SYN-flood defences.
//
// With SYN cookies the kernel encodes connection state (MSS index, a time
// counter and a keyed hash) into the 32-bit SYN-ACK sequence number and keeps
// no per-connection memory until the client's ACK proves it saw the cookie.
// Enforcement is a kernel setting, so the Go side is an auditor: it reads
// /proc/sys through an fs.FS, which keeps it testable on any OS and lets it
// run against a mounted snapshot of a remote host.
package syncookies

import (
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"strings"
)

// Error is a constant error type.
type Error string

func (e Error) Error() string { return string(e) }

// ErrUnsupported is returned by NewSystem on non-Linux platforms.
const ErrUnsupported = Error("syncookies: /proc/sys is Linux-only")

// Report is the audit result.
type Report struct {
	SynCookies    int // 0 off, 1 on overflow, 2 always
	Timestamps    int
	MaxSynBacklog int
	Findings      []string
}

// OK reports whether no findings were raised.
func (r Report) OK() bool { return len(r.Findings) == 0 }

// Auditor reads kernel tunables from an fs.FS rooted at /proc/sys.
type Auditor struct{ fsys fs.FS }

// New wraps any fs.FS (tests use fstest.MapFS).
func New(fsys fs.FS) *Auditor { return &Auditor{fsys: fsys} }

// NewSystem returns an Auditor over the live kernel (Linux only).
func NewSystem() (*Auditor, error) {
	fsys, err := systemFS()
	if err != nil {
		return nil, err
	}
	return New(fsys), nil
}

// Audit reads the relevant sysctls and lists findings.
func (a *Auditor) Audit() (Report, error) {
	var r Report
	var err error
	if r.SynCookies, err = a.readInt("net/ipv4/tcp_syncookies"); err != nil {
		return r, err
	}
	if r.Timestamps, err = a.readInt("net/ipv4/tcp_timestamps"); err != nil {
		return r, err
	}
	if r.MaxSynBacklog, err = a.readInt("net/ipv4/tcp_max_syn_backlog"); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return r, err
	}
	switch r.SynCookies {
	case 0:
		r.Findings = append(r.Findings, "tcp_syncookies=0: SYN floods can exhaust the backlog")
	case 2:
		r.Findings = append(r.Findings, "tcp_syncookies=2: cookies sent unconditionally, even without a flood")
	}
	if r.SynCookies != 0 && r.Timestamps == 0 {
		r.Findings = append(r.Findings, "tcp_timestamps=0: cookie-mode connections lose TCP option negotiation (window scaling, SACK)")
	}
	return r, nil
}

func (a *Auditor) readInt(name string) (int, error) {
	b, err := fs.ReadFile(a.fsys, name)
	if err != nil {
		return 0, fmt.Errorf("syncookies: read %s: %w", name, err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil {
		return 0, fmt.Errorf("syncookies: parse %s: %w", name, err)
	}
	return n, nil
}
