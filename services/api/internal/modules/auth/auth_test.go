package auth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

var secret = []byte("0123456789abcdef0123456789abcdef")

func newSvc(t *testing.T) (*Service, *fakeStore) {
	t.Helper()
	st := newFakeStore()
	svc, err := NewService(st, NewTokenIssuer(secret, 15*time.Minute), 15*time.Minute, 24*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return svc, st
}

func TestPasswordRoundTrip(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$") {
		t.Fatalf("unexpected format: %s", h)
	}
	if ok, err := VerifyPassword("correct horse battery", h); !ok || err != nil {
		t.Fatalf("should verify: %v %v", ok, err)
	}
	if ok, _ := VerifyPassword("wrong password!!", h); ok {
		t.Fatal("wrong password verified")
	}
	h2, _ := HashPassword("correct horse battery")
	if h == h2 {
		t.Fatal("salts must differ")
	}
}

func TestVerifyRejectsMalformedAndHostileHashes(t *testing.T) {
	for _, h := range []string{
		"", "plaintext", "$argon2id$v=19$m=65536,t=2$abc$def",
		"$argon2i$v=19$m=1024,t=1,p=1$AAAA$AAAA",
		"$argon2id$v=19$m=99999999,t=2,p=1$AAAA$AAAA",
		"$argon2id$v=19$m=1024,t=0,p=1$AAAA$AAAA",
	} {
		if ok, err := VerifyPassword("x", h); ok || err == nil {
			t.Errorf("hash %q must be rejected, got ok=%v err=%v", h, ok, err)
		}
	}
}

func TestAccessTokenVerification(t *testing.T) {
	iss := NewTokenIssuer(secret, time.Minute)
	tok, _ := iss.Issue("u1")
	if id, err := iss.Verify(tok); err != nil || id != "u1" {
		t.Fatalf("got %q %v", id, err)
	}

	past := NewTokenIssuer(secret, time.Minute)
	past.now = func() time.Time { return time.Now().Add(-time.Hour) }
	old, _ := past.Issue("u1")
	if _, err := iss.Verify(old); err == nil {
		t.Fatal("expired token accepted")
	}

	other := NewTokenIssuer([]byte("another-secret-another-secret-12"), time.Minute)
	forged, _ := other.Issue("u1")
	if _, err := iss.Verify(forged); err == nil {
		t.Fatal("token signed with another key accepted")
	}

	none, _ := jwt.NewWithClaims(jwt.SigningMethodNone, jwt.RegisteredClaims{
		Issuer: jwtIssuer, Subject: "u1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if _, err := iss.Verify(none); err == nil {
		t.Fatal("alg=none token accepted")
	}

	bad, _ := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.RegisteredClaims{
		Issuer: "evil", Subject: "u1", ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour)),
	}).SignedString(secret)
	if _, err := iss.Verify(bad); err == nil {
		t.Fatal("wrong issuer accepted")
	}
	if _, err := iss.Verify("garbage"); err == nil {
		t.Fatal("garbage accepted")
	}
}

func TestRegisterValidation(t *testing.T) {
	svc, _ := newSvc(t)
	_, err := svc.Register(context.Background(), "not-an-email", "short", "  ")
	he, ok := err.(*httpx.Error)
	if !ok || he.Status != 422 {
		t.Fatalf("want 422, got %v", err)
	}
	for _, f := range []string{"email", "password", "display_name"} {
		if he.Fields[f] == "" {
			t.Errorf("missing field error for %s: %v", f, he.Fields)
		}
	}
}

func TestRegisterNormalizesEmailAndRejectsDuplicates(t *testing.T) {
	svc, _ := newSvc(t)
	s, err := svc.Register(context.Background(), "  Student@Example.COM ", "a-long-enough-password", "Sam")
	if err != nil {
		t.Fatal(err)
	}
	if s.User.Email != "student@example.com" || s.AccessToken == "" || s.RefreshToken == "" {
		t.Fatalf("bad session: %+v", s)
	}
	_, err = svc.Register(context.Background(), "STUDENT@example.com", "another-long-password", "Sam2")
	if he, ok := err.(*httpx.Error); !ok || he.Status != 409 {
		t.Fatalf("want 409, got %v", err)
	}
}

func TestLogin(t *testing.T) {
	svc, st := newSvc(t)
	ctx := context.Background()
	if _, err := svc.Register(ctx, "a@b.co", "a-long-enough-password", "A"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, "a@b.co", "a-long-enough-password"); err != nil {
		t.Fatalf("valid login failed: %v", err)
	}

	_, wrongPw := svc.Login(ctx, "a@b.co", "not-the-password-x")
	_, noUser := svc.Login(ctx, "ghost@b.co", "not-the-password-x")
	if wrongPw == nil || noUser == nil || wrongPw.Error() != noUser.Error() {
		t.Fatalf("unknown email and wrong password must be indistinguishable: %v / %v", wrongPw, noUser)
	}
	if !st.hasAudit("login_failed") {
		t.Fatal("failed login not audited")
	}
}

func TestRefreshRotationAndReuseDetection(t *testing.T) {
	svc, st := newSvc(t)
	ctx := context.Background()
	s0, _ := svc.Register(ctx, "a@b.co", "a-long-enough-password", "A")

	s1, err := svc.Refresh(ctx, s0.RefreshToken)
	if err != nil || s1.RefreshToken == s0.RefreshToken || s1.AccessToken == "" {
		t.Fatalf("rotation failed: %v", err)
	}

	if _, err := svc.Refresh(ctx, s0.RefreshToken); err == nil {
		t.Fatal("reused token accepted")
	}
	if !st.hasAudit("refresh_token_reuse") {
		t.Fatal("reuse not audited")
	}
	if _, err := svc.Refresh(ctx, s1.RefreshToken); err == nil {
		t.Fatal("family must be revoked after reuse")
	}
}

func TestRefreshRejectsUnknownAndExpired(t *testing.T) {
	svc, _ := newSvc(t)
	ctx := context.Background()
	if _, err := svc.Refresh(ctx, "does-not-exist"); err == nil {
		t.Fatal("unknown token accepted")
	}
	if _, err := svc.Refresh(ctx, ""); err == nil {
		t.Fatal("empty token accepted")
	}

	svc.now = func() time.Time { return time.Now().Add(-48 * time.Hour) }
	s, _ := svc.Register(ctx, "x@y.co", "a-long-enough-password", "X")
	if _, err := svc.Refresh(ctx, s.RefreshToken); err == nil {
		t.Fatal("expired token accepted")
	}
}

func TestLogoutRevokesSession(t *testing.T) {
	svc, _ := newSvc(t)
	ctx := context.Background()
	s, _ := svc.Register(ctx, "a@b.co", "a-long-enough-password", "A")
	if err := svc.Logout(ctx, s.RefreshToken); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Refresh(ctx, s.RefreshToken); err == nil {
		t.Fatal("token usable after logout")
	}
	if err := svc.Logout(ctx, "unknown"); err != nil {
		t.Fatalf("logout must be idempotent: %v", err)
	}
}

func newHandler(t *testing.T) (http.Handler, *Handler) {
	svc, _ := newSvc(t)
	h := NewHandler(svc, true)
	return h.Routes(func(n http.Handler) http.Handler { return n }), h
}

func post(h http.Handler, path, body string, hdr map[string]string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

const regBody = `{"email":"a@b.co","password":"a-long-enough-password","display_name":"A"}`

func TestHandlerMobileGetsRefreshTokenInBody(t *testing.T) {
	r, _ := newHandler(t)
	rec := post(r, "/register", regBody, nil)
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	var out sessionJSON
	_ = json.Unmarshal(rec.Body.Bytes(), &out)
	if out.RefreshToken == "" || len(rec.Result().Cookies()) != 0 {
		t.Fatalf("mobile must get body token and no cookie: %s", rec.Body)
	}

	rec = post(r, "/refresh", `{"refresh_token":"`+out.RefreshToken+`"}`, nil)
	if rec.Code != 200 {
		t.Fatalf("refresh: %d %s", rec.Code, rec.Body)
	}
}

func TestHandlerWebUsesHttpOnlyCookie(t *testing.T) {
	r, _ := newHandler(t)
	rec := post(r, "/register", regBody, map[string]string{"X-Client": "web"})
	if rec.Code != 201 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), "refresh_token") {
		t.Fatalf("web response must not expose the refresh token: %s", rec.Body)
	}
	cs := rec.Result().Cookies()
	if len(cs) != 1 {
		t.Fatalf("expected one cookie, got %d", len(cs))
	}
	c := cs[0]
	if !c.HttpOnly || !c.Secure || c.SameSite != http.SameSiteStrictMode || c.Path != "/api/v1/auth" {
		t.Fatalf("cookie flags wrong: %+v", c)
	}

	rec = post(r, "/refresh", `{}`, nil, c)
	if rec.Code != 401 {
		t.Fatalf("cookie without X-Client header must be rejected, got %d", rec.Code)
	}
	rec = post(r, "/refresh", `{}`, map[string]string{"X-Client": "web"}, c)
	if rec.Code != 200 {
		t.Fatalf("web refresh: %d %s", rec.Code, rec.Body)
	}

	rec = post(r, "/refresh", `{}`, map[string]string{"X-Client": "web"}, &http.Cookie{Name: refreshCookie, Value: "bogus"})
	if rec.Code != 401 {
		t.Fatalf("got %d", rec.Code)
	}
	if cs := rec.Result().Cookies(); len(cs) != 1 || cs[0].MaxAge >= 0 {
		t.Fatalf("cookie should be cleared: %+v", cs)
	}
}

func TestHandlerRejectsBadBodies(t *testing.T) {
	r, _ := newHandler(t)
	for name, body := range map[string]string{
		"not json":      `nope`,
		"unknown field": `{"email":"a@b.co","password":"a-long-enough-password","display_name":"A","is_admin":true}`,
		"two objects":   regBody + regBody,
	} {
		if rec := post(r, "/register", body, nil); rec.Code != 400 {
			t.Errorf("%s: got %d", name, rec.Code)
		}
	}
	if rec := post(r, "/register", `{"email":"bad","password":"x","display_name":""}`, nil); rec.Code != 422 {
		t.Errorf("validation: got %d", rec.Code)
	}
}

func TestRequireAuth(t *testing.T) {
	_, h := newHandler(t)
	var got string
	protected := h.RequireAuth(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { got, _ = UserID(r.Context()) }))

	for name, hdr := range map[string]string{"missing": "", "wrong scheme": "Basic abc", "garbage": "Bearer nope"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		if hdr != "" {
			req.Header.Set("Authorization", hdr)
		}
		rec := httptest.NewRecorder()
		protected.ServeHTTP(rec, req)
		if rec.Code != 401 {
			t.Errorf("%s: got %d", name, rec.Code)
		}
	}

	tok, _ := h.svc.tokens.Issue("user-42")
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	protected.ServeHTTP(httptest.NewRecorder(), req)
	if got != "user-42" {
		t.Fatalf("user id not in context: %q", got)
	}
}

func TestNormalizeEmail(t *testing.T) {
	for in, ok := range map[string]bool{
		"a@b.co": true, " A@B.CO ": true, "a@b": false, "": false, "a b@c.de": false,
		"Name <a@b.co>": false, strings.Repeat("a", 250) + "@b.co": false,
	} {
		if _, got := NormalizeEmail(in); got != ok {
			t.Errorf("%q: got %v want %v", in, got, ok)
		}
	}
}

func TestLoginThrottleAfterRepeatedFailures(t *testing.T) {
	svc, _ := newSvc(t)
	ctx := context.Background()
	if _, err := svc.Register(ctx, "a@b.co", "a-long-enough-password", "A"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Register(ctx, "c@d.co", "another-long-password", "C"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < maxLoginFailures; i++ {
		if _, err := svc.Login(ctx, "a@b.co", "wrong-password-xx"); err == nil || err.(*httpx.Error).Status != 401 {
			t.Fatalf("attempt %d: want 401, got %v", i, err)
		}
	}

	if _, err := svc.Login(ctx, "a@b.co", "a-long-enough-password"); err == nil || err.(*httpx.Error).Status != 429 {
		t.Fatalf("want 429 while throttled, got %v", err)
	}

	if _, err := svc.Login(ctx, "c@d.co", "another-long-password"); err != nil {
		t.Fatalf("other account must not be throttled: %v", err)
	}
}

func TestCommonPasswordsAreRefused(t *testing.T) {
	for _, p := range []string{"password123", "Password123", "12345678", "qwertyuiop"} {
		if ValidatePassword(p) == "" {
			t.Errorf("%q should be refused", p)
		}
	}
	if m := ValidatePassword("a-long-enough-password"); m != "" {
		t.Errorf("good password refused: %s", m)
	}
}

func TestChangePassword(t *testing.T) {
	svc, st := newSvc(t)
	ctx := context.Background()
	reg, err := svc.Register(ctx, "a@b.co", "a-long-enough-password", "A")
	if err != nil {
		t.Fatal(err)
	}
	uid := reg.User.ID

	for name, c := range map[string]struct{ cur, next, field string }{
		"wrong current":   {"not-the-password-x", "another-long-password", "current_password"},
		"empty current":   {"", "another-long-password", "current_password"},
		"too short":       {"a-long-enough-password", "short", "new_password"},
		"same as current": {"a-long-enough-password", "a-long-enough-password", "new_password"},
		"too common":      {"a-long-enough-password", "password123", "new_password"},
	} {
		_, err := svc.ChangePassword(ctx, uid, c.cur, c.next)
		he, ok := err.(*httpx.Error)
		if !ok || he.Status != 422 || he.Fields[c.field] == "" {
			t.Errorf("%s: want 422 on %s, got %v", name, c.field, err)
		}
	}
	if _, err := svc.Login(ctx, "a@b.co", "a-long-enough-password"); err != nil {
		t.Fatalf("a refused change must leave the old password working: %v", err)
	}

	sess, err := svc.ChangePassword(ctx, uid, "a-long-enough-password", "another-long-password")
	if err != nil {
		t.Fatalf("valid change failed: %v", err)
	}
	if sess.AccessToken == "" || sess.RefreshToken == "" {
		t.Fatal("a successful change must return a fresh session")
	}
	if _, err := svc.Login(ctx, "a@b.co", "a-long-enough-password"); err == nil {
		t.Fatal("old password must stop working")
	}
	if _, err := svc.Login(ctx, "a@b.co", "another-long-password"); err != nil {
		t.Fatalf("new password must work: %v", err)
	}
	if _, err := svc.Refresh(ctx, reg.RefreshToken); err == nil {
		t.Fatal("refresh tokens issued before the change must be revoked")
	}
	if !st.hasAudit("password_changed") {
		t.Fatal("password change not audited")
	}
}
