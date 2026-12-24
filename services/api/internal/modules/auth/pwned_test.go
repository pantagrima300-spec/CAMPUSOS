package auth

import (
	"context"
	"crypto/sha1" //nolint:gosec
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

func sha1Upper(s string) string {
	sum := sha1.Sum([]byte(s)) //nolint:gosec
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

// fakeRange imitates the range endpoint: it knows breached passwords and answers with every suffix sharing the prefix,
// plus padding rows with count 0, exactly like the real service with Add-Padding.
func fakeRange(t *testing.T, breached map[string]int) (*httptest.Server, *[]string) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, r.URL.Path+"|"+r.Header.Get("Add-Padding")+"|"+r.Header.Get("User-Agent")+"|"+r.Header.Get("Cookie")+r.Header.Get("Authorization"))
		prefix := strings.TrimPrefix(r.URL.Path, "/range/")
		var b strings.Builder
		for pw, n := range breached {
			h := sha1Upper(pw)
			if strings.HasPrefix(h, prefix) {
				fmt.Fprintf(&b, "%s:%d\r\n", h[5:], n)
			}
		}
		b.WriteString("0000000000000000000000000000000000A:0\r\n") // padding row
		_, _ = w.Write([]byte(b.String()))
	}))
	t.Cleanup(srv.Close)
	return srv, &seen
}

func TestPwnedCheckerSendsOnlyAPrefix(t *testing.T) {
	srv, seen := fakeRange(t, map[string]int{"hunter2hunter2": 4242})
	c := NewPwnedChecker(srv.URL)
	n, err := c.Count(context.Background(), "hunter2hunter2")
	if err != nil || n != 4242 {
		t.Fatalf("breached password: %d %v", n, err)
	}
	if n, err := c.Count(context.Background(), "a-long-enough-password"); err != nil || n != 0 {
		t.Fatalf("clean password: %d %v", n, err)
	}
	for _, req := range *seen {
		path := strings.SplitN(req, "|", 2)[0]
		if len(strings.TrimPrefix(path, "/range/")) != 5 {
			t.Fatalf("request path must carry exactly a 5-character prefix: %q", path)
		}
		if strings.Contains(req, "hunter2") || strings.Contains(strings.ToUpper(req), sha1Upper("hunter2hunter2")[5:]) {
			t.Fatalf("password or the rest of its hash was sent: %q", req)
		}
		parts := strings.Split(req, "|")
		if parts[1] != "true" || parts[2] != "campusos-password-check" || parts[3] != "" {
			t.Fatalf("headers: padding %q agent %q credentials %q", parts[1], parts[2], parts[3])
		}
	}
}

func TestPwnedCheckerPaddingRowIsNotAMatch(t *testing.T) {
	// A padding suffix that happens to equal ours would have count 0 and must not count as breached.
	pw := "zero-count-password"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fmt.Fprintf(w, "%s:0\r\n", sha1Upper(pw)[5:])
	}))
	defer srv.Close()
	if n, err := NewPwnedChecker(srv.URL).Count(context.Background(), pw); err != nil || n != 0 {
		t.Fatalf("got %d %v", n, err)
	}
}

func TestRegisterRefusesBreachedPasswordButFailsOpen(t *testing.T) {
	srv, _ := fakeRange(t, map[string]int{"correct-horse-battery": 99})
	svc, _ := newSvc(t)
	svc.WithBreachCheck(NewPwnedChecker(srv.URL), nil)
	ctx := context.Background()

	_, err := svc.Register(ctx, "a@b.co", "correct-horse-battery", "A")
	he, ok := err.(*httpx.Error)
	if !ok || he.Status != 422 || !strings.Contains(he.Fields["password"], "data breach") {
		t.Fatalf("breached password must be a 422 on password, got %v", err)
	}
	if _, err := svc.Register(ctx, "a@b.co", "a-long-enough-password", "A"); err != nil {
		t.Fatalf("clean password refused: %v", err)
	}

	// Service down: registration still works.
	down := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(503) }))
	down.Close()
	svc.WithBreachCheck(NewPwnedChecker(down.URL), nil)
	if _, err := svc.Register(ctx, "c@d.co", "correct-horse-battery", "C"); err != nil {
		t.Fatalf("must fail open when the service is unreachable: %v", err)
	}
	// Error status: also fail open.
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(500) }))
	defer bad.Close()
	svc.WithBreachCheck(NewPwnedChecker(bad.URL), nil)
	if _, err := svc.Register(ctx, "e@f.co", "correct-horse-battery", "E"); err != nil {
		t.Fatalf("must fail open on a 500: %v", err)
	}
}

func TestBreachCheckNotCalledForInvalidRequests(t *testing.T) {
	var calls atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1) }))
	defer srv.Close()
	svc, _ := newSvc(t)
	svc.WithBreachCheck(NewPwnedChecker(srv.URL), nil)
	_, _ = svc.Register(context.Background(), "not-an-email", "some-long-password", "X") // bad email
	_, _ = svc.Register(context.Background(), "a@b.co", "short", "X")                    // too short
	_, _ = svc.Register(context.Background(), "a@b.co", "password123", "X")              // common list
	if calls.Load() != 0 {
		t.Fatalf("%d outbound calls for requests that were refused anyway", calls.Load())
	}
}
