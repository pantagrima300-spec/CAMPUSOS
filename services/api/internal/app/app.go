// Package app wires the API's modules together. The production binary and the integration tests both use
// Build, so a test of "the whole API" exercises the same wiring that runs in production.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/middleware"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/academics"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/account"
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
)

// Build constructs every module. Background work it starts (the code-runner worker, optimisation runner)
// stops when ctx is cancelled.
func Build(ctx context.Context, cfg config.Config, log *slog.Logger, pool *pgxpool.Pool, version string) (server.Modules, error) {
	tokens := auth.NewTokenIssuer(cfg.JWTSecret, cfg.AccessTTL)
	authSvc, err := auth.NewService(auth.NewPGStore(pool, log), tokens, cfg.AccessTTL, cfg.RefreshTTL)
	if err == nil && cfg.PwnedCheck {
		authSvc.WithBreachCheck(auth.NewPwnedChecker(cfg.PwnedURL), log)
		log.Info("breached-password check on", slog.String("service", "pwned passwords range API (5-character hash prefix only)"))
	}
	if err != nil {
		return server.Modules{}, fmt.Errorf("auth service: %w", err)
	}
	var gen assistant.Generator
	if cfg.AI.APIKey != "" {
		gen = assistant.NewAnthropicGenerator(cfg.AI.BaseURL, cfg.AI.APIKey, cfg.AI.Model)
	}
	var emb assistant.Embedder
	if cfg.AI.EmbedBaseURL != "" {
		emb = assistant.NewOpenAIEmbedder(cfg.AI.EmbedBaseURL, cfg.AI.EmbedAPIKey, cfg.AI.EmbedModel)
	}
	if cfg.PDFWorkerPath != "" {
		// Fail closed: a configured worker that cannot be used must not silently fall back to in-process parsing.
		if st, err := os.Stat(cfg.PDFWorkerPath); err != nil || st.IsDir() {
			return server.Modules{}, fmt.Errorf("PDF_WORKER_PATH %q is not a usable file", cfg.PDFWorkerPath)
		}
	}
	assistant.SetPDFWorker(cfg.PDFWorkerPath)
	if cfg.PDFWorkerPath == "" && cfg.Env == "production" {
		log.Warn("PDF parsing runs inside the API process; set PDF_WORKER_PATH to isolate it")
	}
	var ocr assistant.OCR
	if cfg.AI.OCREnabled {
		ocr = assistant.NewAnthropicOCR(cfg.AI.BaseURL, cfg.AI.APIKey, cfg.AI.OCRModel)
	}
	log.Info("ai assistant", slog.Bool("generation", gen != nil), slog.Bool("embeddings", emb != nil), slog.Bool("ocr", ocr != nil))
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
	rec := audit.PG(pool)
	acct := account.NewHandler(account.NewPGStore(pool), rec)
	return server.Modules{
		Optimisation: optimisation.NewHandler(optStore, optRunner),
		Diagnosis:    diagnosis.NewHandler(diagnosis.NewPGStore(pool)),
		Learning:     learning.NewHandler(learning.NewPGStore(pool), learning.NewPGSharing(pool), lwire.Mastery(adaptive.NewPGStore(pool)), lwire.Mistakes(diagnosis.NewPGStore(pool))).WithGoals(learning.NewPGGoals(pool)).WithAudit(rec),
		DocIntel:     docintel.NewHandler(docintel.NewPGStore(pool)),
		Coding:       coding.NewHandler(codeStore, codeOpts).WithAudit(rec),
		Career:       career.NewHandler(career.NewPGStore(pool)),
		Knowledge:    knowledge.NewHandler(knowledge.NewPGStore(pool)),
		Insights:     insights.NewHandler(insights.NewPGStore(pool), insights.Options{Generator: gen, Consent: assistant.NewPGStore(pool).Consent}),
		Health:       health.New(pool, version),
		Auth:         auth.NewHandler(authSvc, cfg.CookieSecure),
		Catalog:      catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile:      profile.NewHandler(profile.NewPGStore(pool)).WithRoutes(acct.Mount(middleware.RateLimit(cfg.AuthRateLimitRPS, cfg.AuthRateLimitBurst))),
		Academics:    academics.NewHandler(academics.NewPGStore(pool)),
		Planner:      planner.NewHandler(planner.NewPGStore(pool)),
		Practice:     practice.NewHandler(practice.NewPGStore(pool)),
		PYQ:          pyq.NewHandler(pyq.NewPGStore(pool, practice.NewPGStore(pool))),
		Adaptive:     adaptive.NewHandler(adaptive.NewPGStore(pool), practice.NewPGStore(pool)),
		Assistant:    assistant.NewHandler(assistant.NewPGStore(pool), log, assistant.Options{Generator: gen, Embedder: emb, OCR: ocr, DailyLimit: cfg.AI.DailyLimit, MinSimilarity: cfg.AI.MinSimilarity}).WithAudit(rec),
		Rooms:        rooms.NewHandler(rooms.NewPGStore(pool), rooms.NewHub(), log, cfg.CORSOrigins),
	}, nil
}
