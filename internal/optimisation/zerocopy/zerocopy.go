// Package zerocopy serves files to TCP connections so the kernel can move
// bytes from page cache to socket without copying them through user space.
//
// Two stdlib fast paths exist (read in the Go 1.24.7 source):
//   - (*net.TCPConn).ReadFrom(r) tries splice, then sendfile when r is an
//     *os.File (net/tcpsock_posix.go readFrom, net/sendfile_*.go). sendfile is
//     built for Linux, macOS (not iOS), FreeBSD, DragonFly and Solaris, and
//     Windows uses TransmitFile; elsewhere it falls back to a normal copy.
//   - (*os.File).WriteTo(w) uses sendfile on Linux when w exposes its socket
//     through syscall.Conn (os/zero_copy_linux.go getPollFDAndNetwork).
//
// io.Copy(dst, src) tries src.WriteTo first, then dst.ReadFrom. A wrapper
// that embeds net.Conn (for metrics or logging) exposes neither SyscallConn
// nor ReadFrom, so every byte goes through a 32 KiB user-space buffer.
// CountingConn forwards ReadFrom, and Send hands the *os.File straight to
// ReadFrom so the concrete type the kernel path checks for survives.
// Files are opened through os.Root (Go 1.24+), which refuses paths that
// escape the served directory ("../../etc/passwd", symlinks out).
package zerocopy

import (
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"sync/atomic"
	"time"
)

// CountingConn counts bytes written without hiding io.ReaderFrom.
type CountingConn struct {
	net.Conn
	written atomic.Int64
}

// NewCountingConn wraps c.
func NewCountingConn(c net.Conn) *CountingConn { return &CountingConn{Conn: c} }

// Write implements io.Writer.
func (c *CountingConn) Write(p []byte) (int, error) {
	n, err := c.Conn.Write(p)
	c.written.Add(int64(n))
	return n, err
}

// ReadFrom keeps the kernel fast path when the inner conn has one.
func (c *CountingConn) ReadFrom(r io.Reader) (int64, error) {
	var n int64
	var err error
	if rf, ok := c.Conn.(io.ReaderFrom); ok {
		n, err = rf.ReadFrom(r)
	} else {
		n, err = io.Copy(c.Conn, r)
	}
	c.written.Add(n)
	return n, err
}

// Written reports bytes sent.
func (c *CountingConn) Written() int64 { return c.written.Load() }

// Server sends files from one directory.
type Server struct{ root *os.Root }

// New opens dir as the served root.
func New(dir string) (*Server, error) {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("zerocopy: %w", err)
	}
	return &Server{root: r}, nil
}

// Close releases the root.
func (s *Server) Close() error { return s.root.Close() }

// Send streams name to conn; cancelling ctx aborts the transfer by expiring
// the connection's write deadline.
func (s *Server) Send(ctx context.Context, conn net.Conn, name string) (int64, error) {
	f, err := s.root.Open(name)
	if err != nil {
		return 0, fmt.Errorf("zerocopy: %w", err)
	}
	defer f.Close()
	stop := context.AfterFunc(ctx, func() { _ = conn.SetWriteDeadline(time.Unix(1, 0)) })
	defer stop()
	var n int64
	if rf, ok := conn.(io.ReaderFrom); ok {
		n, err = rf.ReadFrom(f) // *os.File reaches TCPConn's sendfile check intact
	} else {
		n, err = io.Copy(conn, f)
	}
	if ctx.Err() != nil {
		return n, ctx.Err()
	}
	return n, err
}
