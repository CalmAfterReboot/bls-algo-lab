package brotliasset_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/compression/brotliasset"
)

type gzipEnc struct{}

func (gzipEnc) Token() string { return "gzip" }
func (gzipEnc) Encode(dst io.Writer, src []byte) error {
	w, _ := gzip.NewWriterLevel(dst, gzip.BestCompression)
	if _, err := w.Write(src); err != nil {
		return err
	}
	return w.Close()
}

func site() fstest.MapFS {
	return fstest.MapFS{
		"index.html": {Data: []byte(strings.Repeat("<div class=\"card\">algorithm</div>\n", 200))},
		"logo.png":   {Data: []byte{0x89, 'P', 'N', 'G'}},
	}
}

func TestNegotiation(t *testing.T) {
	h, err := brotliasset.New(context.Background(), site(), gzipEnc{})
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct{ path, accept, want string }{
		{"/index.html", "br, gzip;q=0.8", "gzip"},
		{"/index.html", "gzip;q=0", ""},
		{"/index.html", "", ""},
		{"/logo.png", "gzip", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		req.Header.Set("Accept-Encoding", c.accept)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if got := rec.Header().Get("Content-Encoding"); got != c.want || rec.Header().Get("Vary") != "Accept-Encoding" {
			t.Errorf("%s %q: encoding %q", c.path, c.accept, got)
		}
	}
}

// ExampleHandler serves the offline lab's assets with negotiated encoding.
func ExampleHandler() {
	h, _ := brotliasset.New(context.Background(), site(), gzipEnc{} /* andybalholm.Brotli{Level: 11} first */)
	req := httptest.NewRequest(http.MethodGet, "/index.html", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	zr, _ := gzip.NewReader(bytes.NewReader(rec.Body.Bytes()))
	plain, _ := io.ReadAll(zr)
	fmt.Println(rec.Header().Get("Content-Encoding"), rec.Body.Len() < len(plain)/10)
	// Output: gzip true
}
