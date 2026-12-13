package zerocopy_test

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/zerocopy"
)

func loopback() (client net.Conn, received chan []byte, err error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, nil, err
	}
	received = make(chan []byte, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		b, _ := io.ReadAll(c)
		received <- b
		_ = c.Close()
		_ = ln.Close()
	}()
	client, err = net.Dial("tcp", ln.Addr().String())
	return client, received, err
}

func TestSendPreservesReaderFromAndBlocksTraversal(t *testing.T) {
	dir := t.TempDir()
	payload := bytes.Repeat([]byte("installer-chunk "), 64<<10)
	_ = os.WriteFile(filepath.Join(dir, "win11.iso"), payload, 0o600)
	srv, err := zerocopy.New(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer srv.Close()

	raw, got, err := loopback()
	if err != nil {
		t.Fatal(err)
	}
	cc := zerocopy.NewCountingConn(raw)
	if _, ok := any(cc).(io.ReaderFrom); !ok {
		t.Fatal("wrapper must expose io.ReaderFrom")
	}
	n, err := srv.Send(context.Background(), cc, "win11.iso")
	_ = raw.Close()
	if err != nil || n != int64(len(payload)) || cc.Written() != n {
		t.Fatalf("n=%d written=%d err=%v", n, cc.Written(), err)
	}
	if !bytes.Equal(<-got, payload) {
		t.Fatal("payload corrupted")
	}
	if _, err := srv.Send(context.Background(), cc, "../../etc/passwd"); err == nil {
		t.Fatal("path traversal must be refused by os.Root")
	}
}

// ExampleServer is an artefact server streaming images to imaging clients.
func ExampleServer() {
	dir, _ := os.MkdirTemp("", "artefacts")
	defer os.RemoveAll(dir)
	_ = os.WriteFile(filepath.Join(dir, "driverpack.zip"), make([]byte, 1<<20), 0o600)
	srv, _ := zerocopy.New(dir)
	defer srv.Close()

	conn, got, err := loopback()
	if err != nil {
		fmt.Println(err)
		return
	}
	metered := zerocopy.NewCountingConn(conn) // metrics without losing sendfile
	n, err := srv.Send(context.Background(), metered, "driverpack.zip")
	_ = conn.Close()
	fmt.Println(n, len(<-got), err)
	// Output: 1048576 1048576 <nil>
}
