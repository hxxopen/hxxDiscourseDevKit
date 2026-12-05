package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestErrorHelpers(t *testing.T) {
	cause := errors.New("secret-internal")
	err := Internal(cause).WithDetails("field", "name")
	if err.Status != http.StatusInternalServerError || err.Code != "INTERNAL" {
		t.Fatalf("status/code = %d %s", err.Status, err.Code)
	}
	if !errors.Is(err, cause) {
		t.Fatal("expected Unwrap to expose the cause")
	}
	if !strings.Contains(err.Error(), "secret-internal") {
		t.Fatalf("Error() = %q, want it to include the cause for logs", err.Error())
	}
	if BadRequest("VALIDATION_FAILED", "bad").Status != http.StatusBadRequest {
		t.Fatal("BadRequest status")
	}
	if Unauthorized("no").Code != "UNAUTHORIZED" {
		t.Fatal("Unauthorized code")
	}
	if NotFound("MISSING", "no").Status != http.StatusNotFound {
		t.Fatal("NotFound status")
	}
	if Conflict("EXISTS", "no").Status != http.StatusConflict {
		t.Fatal("Conflict status")
	}
}

func TestWriteErrorMasksUnknownErrors(t *testing.T) {
	handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		WriteError(w, r, errors.New("password=supersecret"), discardLogger())
	}))
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/api/v1/system/disk", nil)
	req.Header.Set("X-Request-ID", "req_test")
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	var body ErrorBody
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != "INTERNAL" || body.Error.Message != "internal server error" {
		t.Fatalf("body = %+v", body.Error)
	}
	if strings.Contains(rec.Body.String(), "supersecret") {
		t.Fatalf("response leaked cause: %s", rec.Body.String())
	}
	if body.Error.RequestID != "req_test" {
		t.Fatalf("request_id = %q", body.Error.RequestID)
	}
}

func TestDecodeJSON(t *testing.T) {
	t.Run("ok", func(t *testing.T) {
		var dst struct {
			Name string `json:"name"`
		}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"alpha"}`))
		if err := DecodeJSON(httptest.NewRecorder(), req, &dst); err != nil {
			t.Fatal(err)
		}
		if dst.Name != "alpha" {
			t.Fatalf("name = %q", dst.Name)
		}
	})
	t.Run("unknown field", func(t *testing.T) {
		var dst struct {
			Name string `json:"name"`
		}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"alpha","extra":1}`))
		if err := DecodeJSON(httptest.NewRecorder(), req, &dst); err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("trailing data", func(t *testing.T) {
		var dst struct {
			Name string `json:"name"`
		}
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"name":"alpha"}{"x":1}`))
		if err := DecodeJSON(httptest.NewRecorder(), req, &dst); err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestRequestID(t *testing.T) {
	t.Run("uses header", func(t *testing.T) {
		var got string
		handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = RequestIDFrom(r.Context())
		}))
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-ID", "abc")
		handler.ServeHTTP(rec, req)
		if got != "abc" || rec.Header().Get("X-Request-ID") != "abc" {
			t.Fatalf("got = %q, header = %q", got, rec.Header().Get("X-Request-ID"))
		}
	})
	t.Run("rejects overly long header", func(t *testing.T) {
		var got string
		handler := RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = RequestIDFrom(r.Context())
		}))
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set("X-Request-ID", strings.Repeat("x", 129))
		handler.ServeHTTP(rec, req)
		if got == strings.Repeat("x", 129) || !strings.HasPrefix(got, "req_") {
			t.Fatalf("got = %q, want a generated request id", got)
		}
	})
}

func TestSecurityHeaders(t *testing.T) {
	handler := SecurityHeaders(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("X-Content-Type-Options = %q", rec.Header().Get("X-Content-Type-Options"))
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("X-Frame-Options = %q", rec.Header().Get("X-Frame-Options"))
	}
}

func TestRecoverer(t *testing.T) {
	handler := Recoverer(discardLogger())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/panic", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d", rec.Code)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("INTERNAL")) {
		t.Fatalf("body = %s", rec.Body.String())
	}
}
