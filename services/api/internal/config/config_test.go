package config

import (
	"strings"
	"testing"
	"time"
)

const goodSecret = "0123456789abcdef0123456789abcdef"

func env(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaults(t *testing.T) {
	c, err := load(env(map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if c.HTTPAddr != ":8080" || c.Env != "development" || c.ShutdownTimeout != 15*time.Second {
		t.Fatalf("unexpected defaults: %+v", c)
	}
	if c.AutoMigrate || c.CookieSecure {
		t.Fatal("auto-migrate and secure cookie must default to false in development")
	}
	if c.AccessTTL != 15*time.Minute {
		t.Fatalf("access ttl: %v", c.AccessTTL)
	}
}

func TestProductionRequiresSecureCookies(t *testing.T) {
	c, err := load(env(map[string]string{"DATABASE_URL": "x", "JWT_SECRET": goodSecret, "CAMPUSOS_ENV": "production"}))
	if err != nil || !c.CookieSecure {
		t.Fatalf("err=%v secure=%v", err, c.CookieSecure)
	}
}

func TestLoadRejectsInvalid(t *testing.T) {
	base := func(k, v string) map[string]string {
		return map[string]string{"DATABASE_URL": "x", "JWT_SECRET": goodSecret, k: v}
	}
	cases := map[string]map[string]string{
		"missing database url":  {"JWT_SECRET": goodSecret},
		"missing jwt secret":    {"DATABASE_URL": "x"},
		"short jwt secret":      {"DATABASE_URL": "x", "JWT_SECRET": "short"},
		"bad env":               base("CAMPUSOS_ENV", "staging"),
		"bad shutdown":          base("API_SHUTDOWN_TIMEOUT_SECONDS", "-3"),
		"bad rps":               base("API_RATE_LIMIT_RPS", "abc"),
		"bad burst":             base("API_RATE_LIMIT_BURST", "0"),
		"wildcard cors in prod": {"DATABASE_URL": "x", "JWT_SECRET": goodSecret, "CAMPUSOS_ENV": "production", "CORS_ALLOWED_ORIGINS": "*"},
	}
	for name, m := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := load(env(m)); err == nil {
				t.Fatal("expected an error")
			}
		})
	}
}

func TestLoadReportsAllErrors(t *testing.T) {
	_, err := load(env(map[string]string{"CAMPUSOS_ENV": "nope"}))
	if err == nil {
		t.Fatal("expected error")
	}
	msg := err.Error()
	for _, want := range []string{"DATABASE_URL", "CAMPUSOS_ENV", "JWT_SECRET"} {
		if !strings.Contains(msg, want) {
			t.Fatalf("expected %s reported, got %q", want, msg)
		}
	}
}

func TestAIConfig(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret}
	with := func(kv map[string]string) (Config, error) {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range kv {
			m[k] = v
		}
		return load(env(m))
	}
	c, err := with(nil)
	if err != nil || c.AI.APIKey != "" || c.AI.EmbedBaseURL != "" || c.AI.DailyLimit != 60 {
		t.Fatalf("AI must be off by default: %+v %v", c.AI, err)
	}
	if _, err := with(map[string]string{"EMBED_BASE_URL": "http://localhost:11434/v1"}); err == nil {
		t.Fatal("EMBED_BASE_URL without EMBED_MODEL must be rejected")
	}
	if _, err := with(map[string]string{"EMBED_MIN_SIMILARITY": "1.5"}); err == nil {
		t.Fatal("similarity of 1.5 accepted")
	}
	if _, err := with(map[string]string{"AI_DAILY_QUESTION_LIMIT": "0"}); err == nil {
		t.Fatal("zero daily limit accepted")
	}
	_, err = with(map[string]string{"CAMPUSOS_ENV": "production", "AI_API_KEY": "k", "AI_BASE_URL": "http://insecure.example"})
	if err == nil || !strings.Contains(err.Error(), "https") {
		t.Fatalf("plain-http provider accepted in production: %v", err)
	}
}

func TestCodeConfig(t *testing.T) {
	with := func(kv map[string]string) (Config, error) {
		m := map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret}
		for k, v := range kv {
			m[k] = v
		}
		return load(env(m))
	}
	token := strings.Repeat("t", 32)
	c, err := with(nil)
	if err != nil || c.Code.RunnerURL != "" || c.Code.Workers != 2 || c.Code.MaxQueued != 3 || c.Code.DailyLimit != 300 {
		t.Fatalf("the arena must be off by default with safe limits: %+v %v", c.Code, err)
	}
	c, err = with(map[string]string{"RUNNER_URL": "http://127.0.0.1:8090/", "RUNNER_TOKEN": token})
	if err != nil || c.Code.RunnerURL != "http://127.0.0.1:8090" {
		t.Fatalf("trailing slash must be trimmed: %+v %v", c.Code, err)
	}
	if _, err := with(map[string]string{"RUNNER_URL": "http://127.0.0.1:8090", "RUNNER_TOKEN": "short"}); err == nil {
		t.Fatal("a short runner token was accepted")
	}
	if _, err := with(map[string]string{"CAMPUSOS_ENV": "production", "RUNNER_URL": "http://runner.internal", "RUNNER_TOKEN": token}); err == nil {
		t.Fatal("plain http runner accepted in production")
	}
	for k, v := range map[string]string{"CODE_WORKERS": "17", "CODE_MAX_QUEUED_PER_USER": "0", "CODE_DAILY_LIMIT": "abc"} {
		if _, err := with(map[string]string{k: v}); err == nil {
			t.Fatalf("%s=%s accepted", k, v)
		}
	}
}

func TestAuditRetention(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "postgres://x", "JWT_SECRET": goodSecret}
	c, err := load(env(base))
	if err != nil || c.AuditRetention != 365*24*time.Hour {
		t.Fatalf("default retention should be a year: %v %v", c.AuditRetention, err)
	}
	with := func(v string) (Config, error) {
		m := map[string]string{"AUDIT_RETENTION_DAYS": v}
		for k, x := range base {
			m[k] = x
		}
		return load(env(m))
	}
	if c, err := with("90"); err != nil || c.AuditRetention != 90*24*time.Hour {
		t.Fatalf("90 days: %v %v", c.AuditRetention, err)
	}
	// Too short would make the log useless for investigating anything; absurdly long is a typo.
	for _, bad := range []string{"0", "29", "3651", "-5", "a year"} {
		if _, err := with(bad); err == nil || !strings.Contains(err.Error(), "AUDIT_RETENTION_DAYS") {
			t.Errorf("%q should be rejected, got %v", bad, err)
		}
	}
}

func TestProductionRejectsPlaceholderSecrets(t *testing.T) {
	prod := func(secret string) map[string]string {
		return map[string]string{"DATABASE_URL": "x", "JWT_SECRET": secret, "CAMPUSOS_ENV": "production"}
	}
	for name, secret := range map[string]string{
		"example file value": "replace-with-a-long-random-value-of-at-least-32-bytes",
		"one repeated char":  strings.Repeat("a", 40),
		"two chars":          strings.Repeat("ab", 20),
		"contains password":  "Xk3Vq9Lm2Zp7Rt5Yw8Nb4Hd6Jf1Gc0S-password",
	} {
		if _, err := load(env(prod(secret))); err == nil || !strings.Contains(err.Error(), "JWT_SECRET") {
			t.Errorf("%s: expected a JWT_SECRET error, got %v", name, err)
		}
		// The same value is still accepted outside production, so local setup stays easy.
		m := prod(secret)
		m["CAMPUSOS_ENV"] = "development"
		if _, err := load(env(m)); err != nil {
			t.Errorf("%s: development should accept it: %v", name, err)
		}
	}
	if _, err := load(env(prod("Xk3Vq9Lm2Zp7Rt5Yw8Nb4Hd6Jf1Gc0SaEu+/="))); err != nil {
		t.Errorf("a random-looking secret must pass: %v", err)
	}
	m := prod("Xk3Vq9Lm2Zp7Rt5Yw8Nb4Hd6Jf1Gc0SaEu+/=")
	m["RUNNER_URL"], m["RUNNER_TOKEN"] = "https://runner.internal", strings.Repeat("z", 40)
	if _, err := load(env(m)); err == nil || !strings.Contains(err.Error(), "RUNNER_TOKEN") {
		t.Errorf("weak runner token must be refused in production: %v", err)
	}
}

func TestTrustedProxyCIDRs(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "x", "JWT_SECRET": goodSecret}
	with := func(v string) map[string]string {
		m := map[string]string{"TRUSTED_PROXY_CIDRS": v}
		for k, x := range base {
			m[k] = x
		}
		return m
	}
	c, err := load(env(with("172.28.0.0/24, 10.0.0.0/8")))
	if err != nil || len(c.TrustedProxies) != 2 {
		t.Fatalf("err=%v proxies=%v", err, c.TrustedProxies)
	}
	if c, _ := load(env(base)); len(c.TrustedProxies) != 0 {
		t.Fatal("no proxies must be trusted by default")
	}
	for _, bad := range []string{"172.28.0.2", "nonsense", "0.0.0.0/0", "::/0"} {
		if _, err := load(env(with(bad))); err == nil || !strings.Contains(err.Error(), "TRUSTED_PROXY_CIDRS") {
			t.Errorf("%q should be rejected, got %v", bad, err)
		}
	}
}

func TestOCRConfig(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "x", "JWT_SECRET": goodSecret}
	with := func(kv ...string) map[string]string {
		m := map[string]string{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	if c, err := load(env(base)); err != nil || c.AI.OCREnabled {
		t.Fatalf("OCR must be off by default: %v %v", err, c.AI.OCREnabled)
	}
	c, err := load(env(with("AI_OCR_ENABLED", "true", "AI_API_KEY", "k", "AI_MODEL", "m1")))
	if err != nil || !c.AI.OCREnabled || c.AI.OCRModel != "m1" {
		t.Fatalf("enabled: %v %+v", err, c.AI)
	}
	if c, _ = load(env(with("AI_OCR_ENABLED", "true", "AI_API_KEY", "k", "AI_OCR_MODEL", "v"))); c.AI.OCRModel != "v" {
		t.Fatal("AI_OCR_MODEL override")
	}
	for name, m := range map[string]map[string]string{
		"enabled without a key": with("AI_OCR_ENABLED", "true"),
		"not a boolean":         with("AI_OCR_ENABLED", "yes", "AI_API_KEY", "k"),
	} {
		if _, err := load(env(m)); err == nil || !strings.Contains(err.Error(), "AI_OCR_ENABLED") {
			t.Errorf("%s: expected an AI_OCR_ENABLED error, got %v", name, err)
		}
	}
}

func TestPwnedCheckConfig(t *testing.T) {
	base := map[string]string{"DATABASE_URL": "x", "JWT_SECRET": goodSecret}
	with := func(k, v string) map[string]string {
		m := map[string]string{k: v}
		for bk, bv := range base {
			m[bk] = bv
		}
		return m
	}
	if c, err := load(env(base)); err != nil || c.PwnedCheck {
		t.Fatalf("the breach check sends data to a third party, so it must be off by default: %v %v", err, c.PwnedCheck)
	}
	if c, err := load(env(with("PWNED_CHECK", "true"))); err != nil || !c.PwnedCheck {
		t.Fatalf("enable: %v %v", err, c.PwnedCheck)
	}
	if _, err := load(env(with("PWNED_CHECK", "maybe"))); err == nil {
		t.Fatal("a typo must not silently disable or enable the check")
	}
}
