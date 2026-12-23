// Package config loads runtime configuration from environment variables.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime settings for the API process.
type Config struct {
	Env             string // development | test | production
	HTTPAddr        string
	DatabaseURL     string
	LogLevel        string
	CORSOrigins     []string
	ShutdownTimeout time.Duration
	RateLimitRPS    float64
	RateLimitBurst  int
	// Tighter per-IP limit for register/login/refresh/logout.
	AuthRateLimitRPS   float64
	AuthRateLimitBurst int
	AutoMigrate        bool
	JWTSecret          []byte
	AccessTTL          time.Duration
	RefreshTTL         time.Duration
	CookieSecure       bool // Secure flag on the web refresh cookie
	AI                 AIConfig
	Code               CodeConfig
}

// CodeConfig configures the Coding Arena. Without RunnerURL the arena can store problems but refuses to run
// code: nothing is executed in the API process and no result is faked.
type CodeConfig struct {
	RunnerURL   string
	RunnerToken string
	Workers     int // submissions judged at once
	MaxQueued   int // queued or running submissions per student
	DailyLimit  int // submissions and runs per student per rolling 24 hours
}

// AIConfig configures the optional AI providers. Both are off unless fully configured; the
// assistant then degrades (keyword search only, no generated answers) instead of faking output.
type AIConfig struct {
	// Generation: Anthropic Messages API.
	APIKey  string
	BaseURL string
	Model   string
	// Embeddings: any OpenAI-compatible /embeddings endpoint. APIKey may be empty for a local server.
	EmbedBaseURL string
	EmbedModel   string
	EmbedAPIKey  string
	DailyLimit   int // questions per student per rolling 24 hours
	// Cosine similarity below which a vector match is ignored; 0 keeps every nearest neighbour.
	MinSimilarity float64
}

// Load reads configuration from the process environment and validates it.
func Load() (Config, error) { return load(os.Getenv) }

func load(get func(string) string) (Config, error) {
	c := Config{
		Env:             envOr(get, "CAMPUSOS_ENV", "development"),
		HTTPAddr:        envOr(get, "API_HTTP_ADDR", ":8080"),
		DatabaseURL:     get("DATABASE_URL"),
		LogLevel:        envOr(get, "LOG_LEVEL", "info"),
		CORSOrigins:     splitList(envOr(get, "CORS_ALLOWED_ORIGINS", "http://localhost:5173")),
		ShutdownTimeout: 15 * time.Second,
		RateLimitRPS:    20,
		RateLimitBurst:  40,

		AuthRateLimitRPS:   0.5,
		AuthRateLimitBurst: 10,
		AutoMigrate:        envOr(get, "API_AUTO_MIGRATE", "false") == "true",
		JWTSecret:          []byte(get("JWT_SECRET")),
		AccessTTL:          15 * time.Minute,
		RefreshTTL:         30 * 24 * time.Hour,
	}
	c.CookieSecure = c.Env == "production"

	var errs []error
	if len(c.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET is required and must be at least 32 bytes (generate with: openssl rand -base64 48)"))
	}
	if c.DatabaseURL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	switch c.Env {
	case "development", "test", "production":
	default:
		errs = append(errs, fmt.Errorf("CAMPUSOS_ENV must be development, test or production, got %q", c.Env))
	}
	if v := get("API_SHUTDOWN_TIMEOUT_SECONDS"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("API_SHUTDOWN_TIMEOUT_SECONDS must be a positive integer, got %q", v))
		} else {
			c.ShutdownTimeout = time.Duration(n) * time.Second
		}
	}
	if v := get("API_RATE_LIMIT_RPS"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 {
			errs = append(errs, fmt.Errorf("API_RATE_LIMIT_RPS must be a positive number, got %q", v))
		} else {
			c.RateLimitRPS = f
		}
	}
	if v := get("API_RATE_LIMIT_BURST"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("API_RATE_LIMIT_BURST must be a positive integer, got %q", v))
		} else {
			c.RateLimitBurst = n
		}
	}
	if v := get("API_AUTH_RATE_LIMIT_RPS"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f <= 0 {
			errs = append(errs, fmt.Errorf("API_AUTH_RATE_LIMIT_RPS must be a positive number, got %q", v))
		} else {
			c.AuthRateLimitRPS = f
		}
	}
	if v := get("API_AUTH_RATE_LIMIT_BURST"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("API_AUTH_RATE_LIMIT_BURST must be a positive integer, got %q", v))
		} else {
			c.AuthRateLimitBurst = n
		}
	}
	c.AI = AIConfig{
		APIKey: get("AI_API_KEY"), BaseURL: envOr(get, "AI_BASE_URL", "https://api.anthropic.com"), Model: envOr(get, "AI_MODEL", "claude-sonnet-5-6"),
		EmbedBaseURL: get("EMBED_BASE_URL"), EmbedModel: get("EMBED_MODEL"), EmbedAPIKey: get("EMBED_API_KEY"), DailyLimit: 60,
	}
	if v := get("AI_DAILY_QUESTION_LIMIT"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("AI_DAILY_QUESTION_LIMIT must be a positive integer, got %q", v))
		} else {
			c.AI.DailyLimit = n
		}
	}
	if v := get("EMBED_MIN_SIMILARITY"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 || f >= 1 {
			errs = append(errs, fmt.Errorf("EMBED_MIN_SIMILARITY must be a number from 0 to below 1, got %q", v))
		} else {
			c.AI.MinSimilarity = f
		}
	}
	c.Code = CodeConfig{RunnerURL: strings.TrimRight(get("RUNNER_URL"), "/"), RunnerToken: get("RUNNER_TOKEN"), Workers: 2, MaxQueued: 3, DailyLimit: 300}
	for _, kv := range []struct {
		name string
		dst  *int
		max  int
	}{{"CODE_WORKERS", &c.Code.Workers, 16}, {"CODE_MAX_QUEUED_PER_USER", &c.Code.MaxQueued, 20}, {"CODE_DAILY_LIMIT", &c.Code.DailyLimit, 100000}} {
		if v := get(kv.name); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n <= 0 || n > kv.max {
				errs = append(errs, fmt.Errorf("%s must be an integer from 1 to %d, got %q", kv.name, kv.max, v))
			} else {
				*kv.dst = n
			}
		}
	}
	if c.Code.RunnerURL != "" && len(c.Code.RunnerToken) < 32 {
		errs = append(errs, errors.New("RUNNER_TOKEN must be at least 32 characters when RUNNER_URL is set"))
	}
	if c.Env == "production" && c.Code.RunnerURL != "" && !strings.HasPrefix(c.Code.RunnerURL, "https://") {
		errs = append(errs, errors.New("RUNNER_URL must use https in production"))
	}
	if (c.AI.EmbedBaseURL == "") != (c.AI.EmbedModel == "") {
		errs = append(errs, errors.New("EMBED_BASE_URL and EMBED_MODEL must be set together"))
	}
	if c.Env == "production" {
		for _, u := range []string{c.AI.BaseURL, c.AI.EmbedBaseURL} {
			if u != "" && !strings.HasPrefix(u, "https://") {
				errs = append(errs, errors.New("AI_BASE_URL and EMBED_BASE_URL must use https in production"))
				break
			}
		}
	}
	if c.Env == "production" {
		for _, o := range c.CORSOrigins {
			if o == "*" {
				errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS must not contain * in production"))
			}
		}
	}
	return c, errors.Join(errs...)
}

func envOr(get func(string) string, key, def string) string {
	if v := get(key); v != "" {
		return v
	}
	return def
}

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
