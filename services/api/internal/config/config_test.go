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
