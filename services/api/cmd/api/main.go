// Command api runs the CampusOS HTTP API.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/academics"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/adaptive"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/assistant"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/career"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/coding"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/diagnosis"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/docintel"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/insights"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/knowledge"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/learning"
	lwire "github.com/AgrimaPant/campusos/services/api/internal/modules/learning/wire"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/optimisation"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/pyq"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/rooms"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// version is overridden at build time: -ldflags "-X main.version=1.2.3".
var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "fatal:", err)
		os.Exit(1)
	}
}

func run() error {
	migrateOnly := flag.Bool("migrate", false, "apply database migrations and exit")
	flag.Parse()

	cfg, err := config.Load()
	if err != nil {
		return fmt.Errorf("configuration: %w", err)
	}
	log := newLogger(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := database.Connect(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()

	if *migrateOnly || cfg.AutoMigrate {
		applied, err := database.Migrate(ctx, pool, migrations.FS)
		if err != nil {
			return err
		}
		log.Info("migrations complete", slog.Any("applied", applied))
		if *migrateOnly {
			return nil
		}
	}

	tokens := auth.NewTokenIssuer(cfg.JWTSecret, cfg.AccessTTL)
	authSvc, err := auth.NewService(auth.NewPGStore(pool, log), tokens, cfg.AccessTTL, cfg.RefreshTTL)
	if err != nil {
		return fmt.Errorf("auth service: %w", err)
	}
	var gen assistant.Generator
	if cfg.AI.APIKey != "" {
		gen = assistant.NewAnthropicGenerator(cfg.AI.BaseURL, cfg.AI.APIKey, cfg.AI.Model)
	}
	var emb assistant.Embedder
	if cfg.AI.EmbedBaseURL != "" {
		emb = assistant.NewOpenAIEmbedder(cfg.AI.EmbedBaseURL, cfg.AI.EmbedAPIKey, cfg.AI.EmbedModel)
	}
	log.Info("ai assistant", slog.Bool("generation", gen != nil), slog.Bool("embeddings", emb != nil))
	// Student code never runs in this process. With a runner configured, a worker sends queued submissions to
	// the separate code-runner service; without one the arena stores problems but refuses to run anything.
	codeStore := coding.NewPGStore(pool)
	codeOpts := coding.Options{MaxQueued: cfg.Code.MaxQueued, DailyLimit: cfg.Code.DailyLimit}
	if cfg.Code.RunnerURL != "" {
		runner := coding.NewHTTPRunner(cfg.Code.RunnerURL, cfg.Code.RunnerToken)
		worker := coding.NewWorker(codeStore, runner, log, cfg.Code.Workers)
		codeOpts.Runner, codeOpts.Notify = runner, worker.Notify
		go worker.Run(ctx)
	}
	log.Info("coding arena", slog.Bool("runner", cfg.Code.RunnerURL != ""))
	optStore := optimisation.NewPGStore(pool)
	if n, err := optStore.FailStale(ctx); err != nil {
		log.Warn("optlab stale recovery failed", slog.String("err", err.Error()))
	} else if n > 0 {
		log.Info("optlab stale experiments marked failed", slog.Int64("n", n))
	}
	optRunner := optimisation.NewRunner(ctx, optStore)
	mods := server.Modules{
		Optimisation: optimisation.NewHandler(optStore, optRunner),
		Diagnosis:    diagnosis.NewHandler(diagnosis.NewPGStore(pool)),
		Learning:     learning.NewHandler(learning.NewPGStore(pool), learning.NewPGSharing(pool), lwire.Mastery(adaptive.NewPGStore(pool)), lwire.Mistakes(diagnosis.NewPGStore(pool))),
		DocIntel:     docintel.NewHandler(docintel.NewPGStore(pool)),
		Coding:       coding.NewHandler(codeStore, codeOpts),
		Career:       career.NewHandler(career.NewPGStore(pool)),
		Knowledge:    knowledge.NewHandler(knowledge.NewPGStore(pool)),
		Insights:     insights.NewHandler(insights.NewPGStore(pool), insights.Options{Generator: gen, Consent: assistant.NewPGStore(pool).Consent}),
		Health:       health.New(pool, version),
		Auth:         auth.NewHandler(authSvc, cfg.CookieSecure),
		Catalog:      catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile:      profile.NewHandler(profile.NewPGStore(pool)),
		Academics:    academics.NewHandler(academics.NewPGStore(pool)),
		Planner:      planner.NewHandler(planner.NewPGStore(pool)),
		Practice:     practice.NewHandler(practice.NewPGStore(pool)),
		PYQ:          pyq.NewHandler(pyq.NewPGStore(pool, practice.NewPGStore(pool))),
		Adaptive:     adaptive.NewHandler(adaptive.NewPGStore(pool), practice.NewPGStore(pool)),
		Assistant:    assistant.NewHandler(assistant.NewPGStore(pool), log, assistant.Options{Generator: gen, Embedder: emb, DailyLimit: cfg.AI.DailyLimit, MinSimilarity: cfg.AI.MinSimilarity}),
		Rooms:        rooms.NewHandler(rooms.NewPGStore(pool), rooms.NewHub(), log, cfg.CORSOrigins),
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.NewRouter(cfg, log, mods),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    1 << 16,
	}

	errc := make(chan error, 1)
	go func() {
		log.Info("api listening", slog.String("addr", cfg.HTTPAddr), slog.String("env", cfg.Env), slog.String("version", version))
		errc <- srv.ListenAndServe()
	}()

	select {
	case err := <-errc:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
		log.Info("shutdown signal received")
		sctx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
		defer cancel()
		if err := srv.Shutdown(sctx); err != nil {
			return fmt.Errorf("graceful shutdown: %w", err)
		}
	}
	return nil
}

func newLogger(cfg config.Config) *slog.Logger {
	var lvl slog.Level
	if err := lvl.UnmarshalText([]byte(cfg.LogLevel)); err != nil {
		lvl = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: lvl}
	if cfg.Env == "development" {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, opts))
}
