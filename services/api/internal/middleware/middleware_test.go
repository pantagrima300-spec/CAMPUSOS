package middleware

import (
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
)

var ok = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })

func TestRateLimitBlocksAfterBurst(t *testing.T) {
	h := RateLimit(0.001, 2)(ok)
	codes := make([]int, 0, 4)
	for i := 0; i < 4; i++ {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = "203.0.113.9:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		codes = append(codes, rec.Code)
	}
	if codes[0] != 200 || codes[1] != 200 || codes[2] != 429 || codes[3] != 429 {
		t.Fatalf("unexpected status sequence: %v", codes)
	}
}

func TestRateLimitIsPerClient(t *testing.T) {
	h := RateLimit(0.001, 1)(ok)
	for _, addr := range []string{"203.0.113.1:1", "203.0.113.2:1"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("%s: first request should pass, got %d", addr, rec.Code)
		}
	}
}

func TestCORSOnlyAllowsConfiguredOrigins(t *testing.T) {
	h := CORS([]string{"http://localhost:5173"})(ok)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Origin", "http://localhost:5173")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "http://localhost:5173" {
		t.Fatalf("allowed origin not echoed, got %q", got)
	}

	req = httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Origin", "https://evil.example")
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Fatalf("disallowed origin must not be echoed, got %q", got)
	}
}

func TestPreflightShortCircuits(t *testing.T) {
	h := CORS([]string{"http://localhost:5173"})(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Fatal("handler must not run for OPTIONS")
	}))
	req := httptest.NewRequest(http.MethodOptions, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("got %d", rec.Code)
	}
}

func TestRecovererReturns500(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := Recoverer(log)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("boom") }))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("got %d", rec.Code)
	}
	if body := rec.Body.String(); contains(body, "boom") {
		t.Fatalf("panic detail leaked to client: %s", body)
	}
}

func TestRequestIDIgnoresClientValue(t *testing.T) {
	var seen string
	h := WithRequestID(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { seen = RequestID(r.Context()) }))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("X-Request-ID", "attacker\nforged")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if seen == "" || seen == "attacker\nforged" || rec.Header().Get("X-Request-ID") != seen {
		t.Fatalf("bad request id %q / %q", seen, rec.Header().Get("X-Request-ID"))
	}
}

func TestSecurityHeaders(t *testing.T) {
	rec := httptest.NewRecorder()
	SecurityHeaders(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("X-Content-Type-Options") != "nosniff" || rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatalf("missing headers: %v", rec.Header())
	}
}

func contains(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}

func TestHSTS(t *testing.T) {
	rec := httptest.NewRecorder()
	HSTS(ok).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if got := rec.Header().Get("Strict-Transport-Security"); got != "max-age=31536000; includeSubDomains" {
		t.Fatalf("HSTS header = %q", got)
	}
}

func TestClientIP(t *testing.T) {
	_, proxies, _ := net.ParseCIDR("172.28.0.0/24")
	_, inner, _ := net.ParseCIDR("10.0.0.0/8")
	trusted := []*net.IPNet{proxies, inner}
	cases := []struct {
		name, peer string
		xff        []string
		want       string
	}{
		{"direct client, header ignored (cannot pick its own bucket)", "203.0.113.9:5000", []string{"198.51.100.1"}, "203.0.113.9:5000"},
		{"proxy with one client", "172.28.0.2:4000", []string{"198.51.100.7"}, "198.51.100.7:0"},
		{"client-supplied value to the left of the real one is ignored", "172.28.0.2:4000", []string{"6.6.6.6, 198.51.100.7"}, "198.51.100.7:0"},
		{"two trusted hops", "172.28.0.2:4000", []string{"198.51.100.7, 10.1.2.3"}, "198.51.100.7:0"},
		{"several header lines", "172.28.0.2:4000", []string{"6.6.6.6", "198.51.100.7"}, "198.51.100.7:0"},
		{"no header: the proxy itself", "172.28.0.2:4000", nil, "172.28.0.2:4000"},
		{"malformed entry: keep the proxy", "172.28.0.2:4000", []string{"not-an-ip"}, "172.28.0.2:4000"},
		{"ipv6 client", "172.28.0.2:4000", []string{"2001:db8::5"}, "[2001:db8::5]:0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var got string
			h := ClientIP(trusted)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }))
			req := httptest.NewRequest("GET", "/", nil)
			req.RemoteAddr = c.peer
			for _, v := range c.xff {
				req.Header.Add("X-Forwarded-For", v)
			}
			h.ServeHTTP(httptest.NewRecorder(), req)
			if got != c.want {
				t.Fatalf("RemoteAddr = %q, want %q", got, c.want)
			}
		})
	}
	// With no trusted proxies the middleware changes nothing at all.
	var got string
	h := ClientIP(nil)(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got = r.RemoteAddr }))
	req := httptest.NewRequest("GET", "/", nil)
	req.RemoteAddr = "172.28.0.2:1"
	req.Header.Set("X-Forwarded-For", "1.2.3.4")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if got != "172.28.0.2:1" {
		t.Fatalf("no-op expected, got %q", got)
	}
}

// Behind a proxy every student arrives from the proxy's address. Without ClientIP they would share one rate
// limit bucket; with it each real client gets its own.
func TestRateLimitPerClientBehindProxy(t *testing.T) {
	_, proxies, _ := net.ParseCIDR("172.28.0.0/24")
	h := ClientIP([]*net.IPNet{proxies})(RateLimit(0.001, 1)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) })))
	do := func(client string) int {
		req := httptest.NewRequest("GET", "/", nil)
		req.RemoteAddr = "172.28.0.2:4000"
		req.Header.Set("X-Forwarded-For", client)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		return rec.Code
	}
	if do("198.51.100.1") != 200 || do("198.51.100.2") != 200 {
		t.Fatal("two different clients behind one proxy must each get their own allowance")
	}
	if do("198.51.100.1") != 429 {
		t.Fatal("the same client must still be limited")
	}
}
