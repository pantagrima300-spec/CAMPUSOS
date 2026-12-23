package health

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type fakeDB struct{ err error }

func (f fakeDB) Ping(context.Context) error { return f.err }

func decode(t *testing.T, rec *httptest.ResponseRecorder) response {
	t.Helper()
	var r response
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil {
		t.Fatalf("invalid json %q: %v", rec.Body.String(), err)
	}
	return r
}

func TestLiveIgnoresDatabase(t *testing.T) {
	h := New(fakeDB{err: errors.New("down")}, "test")
	rec := httptest.NewRecorder()
	h.Live(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != 200 || decode(t, rec).Status != "ok" {
		t.Fatalf("live must be ok even when db is down: %d %s", rec.Code, rec.Body)
	}
}

func TestReadyOK(t *testing.T) {
	h := New(fakeDB{}, "test")
	rec := httptest.NewRecorder()
	h.Ready(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != 200 || decode(t, rec).Checks["database"] != "ok" {
		t.Fatalf("unexpected: %d %s", rec.Code, rec.Body)
	}
}

func TestReadyDegradedHidesDriverError(t *testing.T) {
	h := New(fakeDB{err: errors.New("dial tcp 10.0.0.5:5432: password authentication failed")}, "test")
	rec := httptest.NewRecorder()
	h.Ready(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("got %d", rec.Code)
	}
	if strings.Contains(rec.Body.String(), "10.0.0.5") || strings.Contains(rec.Body.String(), "password") {
		t.Fatalf("driver error leaked: %s", rec.Body)
	}
	if decode(t, rec).Status != "degraded" {
		t.Fatalf("status should be degraded: %s", rec.Body)
	}
}
