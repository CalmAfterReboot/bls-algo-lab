package main

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/breaker"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/lpm"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/networking/tokenbucket"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/backoff"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/coalesce"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/optimisation/tinylfu"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/security/hmacsig"
	"github.com/CalmAfterReboot/bls-algo-lab/internal/storage/bloom"
)

// Error is the package's constant error type.
type Error string

func (e Error) Error() string { return string(e) }

const (
	// ErrNotFound is returned by a ProfileSource for an unknown id.
	ErrNotFound = Error("labserver: profile not found")
	// ErrDeps reports a missing dependency at construction time.
	ErrDeps = Error("labserver: missing dependency")
	// SignatureHeader carries the webhook signature (t=...,v1=...).
	SignatureHeader = "X-Signature"
)

// Profile is a directory record served by /v1/profile/{id}.
type Profile struct {
	ID          string    `json:"id"`
	DisplayName string    `json:"displayName"`
	Department  string    `json:"department"`
	FetchedAt   time.Time `json:"fetchedAt"`
}

// ProfileSource is the slow upstream (a directory API, an HR system).
type ProfileSource interface {
	Profile(ctx context.Context, id string) (Profile, error)
}

// Deps is everything the server needs. The composition root (wire.go plus
// wire_default.go or wire_adapters.go) builds it; tests build their own.
type Deps struct {
	Log       *slog.Logger
	Blocklist *lpm.Blocklist
	ClientIP  lpm.ClientIP
	IOC       *bloom.Checker
	Webhooks  *hmacsig.Verifier
	Limits    *tokenbucket.Registry
	Profiles  ProfileSource
	Cache     tinylfu.Cache[string, Profile]
	Breaker   breaker.Executor
	Retry     *backoff.Retrier
	Flights   *coalesce.Group[string, Profile]
	LabFS     fs.FS  // optional: serves the offline lab at /lab/
	Wiring    string // "stdlib" or "adapters", reported by /healthz
}

// Server is the HTTP service.
type Server struct{ d Deps }

// NewServer validates deps.
func NewServer(d Deps) (*Server, error) {
	if d.Log == nil || d.Blocklist == nil || d.ClientIP == nil || d.IOC == nil || d.Webhooks == nil ||
		d.Limits == nil || d.Profiles == nil || d.Cache == nil || d.Breaker == nil || d.Retry == nil || d.Flights == nil {
		return nil, ErrDeps
	}
	return &Server{d: d}, nil
}

// Handler returns the routed handler with its middleware chain. Requests
// pass, in order: access log -> IP blocklist (403) -> per-client token
// bucket (429) -> route.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "wiring": s.d.Wiring})
	})
	mux.HandleFunc("GET /v1/ioc/check", s.iocCheck)
	mux.Handle("POST /hooks", s.d.Webhooks.Middleware(http.HandlerFunc(s.hook), SignatureHeader))
	mux.HandleFunc("GET /v1/profile/{id}", s.profile)
	if s.d.LabFS != nil {
		mux.Handle("GET /lab/", http.StripPrefix("/lab/", http.FileServerFS(s.d.LabFS)))
	}
	var h http.Handler = mux
	h = s.d.Limits.Middleware(h, func(r *http.Request) string {
		ip, err := s.d.ClientIP(r)
		if err != nil {
			return "unknown" // the blocklist has already rejected these
		}
		return ip.String()
	})
	h = s.d.Blocklist.Middleware(h, s.d.ClientIP)
	return s.accessLog(h)
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) { w.status = code; w.ResponseWriter.WriteHeader(code) }

func (s *Server) accessLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		s.d.Log.LogAttrs(r.Context(), slog.LevelInfo, "request",
			slog.String("method", r.Method), slog.String("path", r.URL.Path),
			slog.Int("status", sw.status), slog.Duration("took", time.Since(start)))
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// iocCheck answers ?ip= from the LPM blocklist and ?domain= from the Bloom
// filter, confirming Bloom positives against the exact set.
func (s *Server) iocCheck(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch {
	case q.Get("ip") != "":
		addr, err := netip.ParseAddr(q.Get("ip"))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid ip"})
			return
		}
		reason, blocked, err := s.d.Blocklist.CheckAddr(addr)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"indicator": addr.String(), "type": "ip", "blocked": blocked, "reason": reason})
	case q.Get("domain") != "":
		d := strings.TrimSuffix(strings.ToLower(q.Get("domain")), ".")
		if len(d) > 253 || strings.ContainsAny(d, " /\\@") {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid domain"})
			return
		}
		bad, err := s.d.IOC.IsMalicious(r.Context(), d)
		if err != nil {
			s.d.Log.Error("ioc confirm failed", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "lookup unavailable"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"indicator": d, "type": "domain", "malicious": bad})
	default:
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "pass ip= or domain="})
	}
}

// hook runs only after hmacsig has verified the signature, the timestamp
// tolerance and the replay cache, and has bounded the body size.
func (s *Server) hook(w http.ResponseWriter, r *http.Request) {
	var ev struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&ev); err != nil || ev.Type == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid event"})
		return
	}
	s.d.Log.Info("webhook accepted", "type", ev.Type, "id", ev.ID)
	w.WriteHeader(http.StatusNoContent)
}

func validID(id string) bool {
	if id == "" || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

// profile is the read-through path: cache -> singleflight -> retry with
// jitter -> circuit breaker -> upstream. Each layer handles one failure mode:
// the cache absorbs repeat reads, singleflight collapses a stampede on a cold
// key, the retrier rides out transient errors without synchronised retries,
// and the breaker stops hammering an upstream that is down.
func (s *Server) profile(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if !validID(id) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	if p, ok := s.d.Cache.Get(id); ok {
		writeJSON(w, http.StatusOK, map[string]any{"profile": p, "source": "cache"})
		return
	}
	p, shared, err := s.d.Flights.Do(r.Context(), id, func(ctx context.Context) (Profile, error) {
		p, err := backoff.Do(ctx, s.d.Retry, func(ctx context.Context) (Profile, error) {
			var out Profile
			err := s.d.Breaker.Do(ctx, func(ctx context.Context) error {
				var e error
				out, e = s.d.Profiles.Profile(ctx, id)
				return e
			})
			if errors.Is(err, breaker.ErrOpen) || errors.Is(err, ErrNotFound) {
				return out, backoff.Permanent(err) // retrying will not help
			}
			return out, err
		})
		if err == nil {
			s.d.Cache.Set(id, p)
		}
		return p, err
	})
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"profile": p, "source": "origin", "shared": shared})
	case errors.Is(err, ErrNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "not found"})
	case errors.Is(err, breaker.ErrOpen):
		w.Header().Set("Retry-After", "5")
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "directory unavailable"})
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		writeJSON(w, http.StatusGatewayTimeout, map[string]string{"error": "timed out"})
	default:
		s.d.Log.Warn("profile fetch failed", "id", id, "err", err)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "upstream error"})
	}
}
