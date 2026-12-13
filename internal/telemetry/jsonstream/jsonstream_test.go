package jsonstream_test

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/CalmAfterReboot/bls-algo-lab/internal/telemetry/jsonstream"
)

type signIn struct {
	User   string `json:"user"`
	Result string `json:"result"`
}

func TestNDJSONArrayAndLimits(t *testing.T) {
	ctx := context.Background()
	nd := "{\"user\":\"a\",\"result\":\"ok\"}\n{\"user\":\"b\",\"result\":\"fail\"}\n"
	arr := `  [{"user":"a","result":"ok"},{"user":"b","result":"fail"}]`
	for name, in := range map[string]string{"ndjson": nd, "array": arr} {
		var got []string
		n, err := jsonstream.Decode(ctx, strings.NewReader(in), jsonstream.Limits{MaxBytes: 1 << 20}, func(s signIn) error {
			got = append(got, s.User)
			return nil
		})
		if err != nil || n != 2 || strings.Join(got, "") != "ab" {
			t.Fatalf("%s: n=%d err=%v got=%v", name, n, err, got)
		}
	}
	_, err := jsonstream.Decode(ctx, strings.NewReader(nd), jsonstream.Limits{MaxBytes: 30}, func(signIn) error { return nil })
	if !errors.Is(err, jsonstream.ErrTooLarge) {
		t.Fatalf("byte limit must fail loudly, got %v", err)
	}
	_, err = jsonstream.Decode(ctx, strings.NewReader(nd), jsonstream.Limits{MaxBytes: 1 << 20, MaxRecords: 1}, func(signIn) error { return nil })
	if !errors.Is(err, jsonstream.ErrTooMany) {
		t.Fatalf("record limit: %v", err)
	}
	_, err = jsonstream.Decode(ctx, strings.NewReader(`{"user":"a","admin":true}`), jsonstream.Limits{MaxBytes: 100, DisallowExtra: true}, func(signIn) error { return nil })
	if err == nil {
		t.Fatal("unknown field must be rejected in strict mode")
	}
}

// ExampleDecode is an ingestion endpoint for audit-log exports.
func ExampleDecode() {
	h := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := http.MaxBytesReader(w, r.Body, 100<<20)
		failures := 0
		n, err := jsonstream.Decode(r.Context(), body, jsonstream.Limits{MaxBytes: 100 << 20, MaxRecords: 5_000_000}, func(s signIn) error {
			if s.Result == "fail" {
				failures++
			}
			return nil
		})
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		fmt.Fprintf(w, "%d records, %d failures", n, failures)
	})
	req := httptest.NewRequest(http.MethodPost, "/ingest", strings.NewReader("{\"user\":\"a\",\"result\":\"fail\"}\n{\"user\":\"b\",\"result\":\"ok\"}\n"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	fmt.Println(rec.Body.String())
	// Output: 2 records, 1 failures
}
