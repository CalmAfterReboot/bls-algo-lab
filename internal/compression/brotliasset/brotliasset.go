// Package brotliasset serves static assets pre-compressed at start-up and
// negotiates Content-Encoding per request.
//
// Brotli (RFC 7932) adds second-order context modelling and a built-in static
// dictionary of common web strings to LZ77 + Huffman, which typically beats
// gzip on HTML, CSS, JS and JSON. Its top levels are slow, so compress once
// at build or start-up time, never per request at level 11. Only static
// assets are compressed here: compressing a response that mixes a secret
// (CSRF token, session data) with attacker-reflected input over TLS leaks the
// secret through ciphertext length (the BREACH attack). Encoders are a port:
// stdlib gzip in tests, adapters/andybalholm for Brotli.
package brotliasset

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
)

// Encoder compresses one asset. Token is the Content-Encoding value ("br", "gzip").
type Encoder interface {
	Token() string
	Encode(dst io.Writer, src []byte) error
}

type asset struct {
	ctype    string
	identity []byte
	variants map[string][]byte
}

// Handler serves a pre-compressed fs.FS.
type Handler struct {
	assets map[string]*asset
	order  []string // preferred encodings
}

// Compressible lists extensions worth compressing (images and archives are not).
func Compressible(name string) bool {
	switch strings.ToLower(path.Ext(name)) {
	case ".html", ".css", ".js", ".mjs", ".json", ".svg", ".txt", ".xml", ".map", ".wasm":
		return true
	}
	return false
}

// New loads every file in fsys and pre-compresses compressible ones with
// each encoder (listed in preference order). Variants that are not smaller
// than the original are dropped.
func New(ctx context.Context, fsys fs.FS, encoders ...Encoder) (*Handler, error) {
	h := &Handler{assets: map[string]*asset{}}
	for _, e := range encoders {
		h.order = append(h.order, e.Token())
	}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		data, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		a := &asset{ctype: mime.TypeByExtension(path.Ext(p)), identity: data, variants: map[string][]byte{}}
		if Compressible(p) {
			for _, e := range encoders {
				var b bytes.Buffer
				if err := e.Encode(&b, data); err != nil {
					return fmt.Errorf("brotliasset: %s %s: %w", e.Token(), p, err)
				}
				if b.Len() < len(data) {
					a.variants[e.Token()] = b.Bytes()
				}
			}
		}
		h.assets["/"+p] = a
		return nil
	})
	return h, err
}

// accepts reports whether Accept-Encoding allows token with q > 0.
func accepts(header, token string) bool {
	for _, part := range strings.Split(header, ",") {
		name, params, _ := strings.Cut(strings.TrimSpace(part), ";")
		if !strings.EqualFold(strings.TrimSpace(name), token) {
			continue
		}
		q := 1.0
		if v, ok := strings.CutPrefix(strings.TrimSpace(params), "q="); ok {
			if f, err := strconv.ParseFloat(v, 64); err == nil {
				q = f
			}
		}
		return q > 0
	}
	return false
}

// ServeHTTP implements http.Handler.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a, ok := h.assets[r.URL.Path]
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Vary", "Accept-Encoding")
	if a.ctype != "" {
		w.Header().Set("Content-Type", a.ctype)
	}
	body := a.identity
	for _, tok := range h.order {
		if v, ok := a.variants[tok]; ok && accepts(r.Header.Get("Accept-Encoding"), tok) {
			w.Header().Set("Content-Encoding", tok)
			body = v
			break
		}
	}
	_, _ = w.Write(body)
}
