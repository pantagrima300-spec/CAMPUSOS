// Package server wires middleware and module routes into one http.Handler.
package server

import (
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/middleware"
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
	"github.com/AgrimaPant/campusos/services/api/internal/modules/optimisation"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/planner"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/practice"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/pyq"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/rooms"
)

// Modules are the feature handlers mounted by the router.
type Modules struct {
	Health       *health.Handler
	Auth         *auth.Handler
	Catalog      *catalog.Handler
	Profile      *profile.Handler
	Assistant    *assistant.Handler    // optional in tests
	Planner      *planner.Handler      // optional in tests; nil means the routes are not mounted
	Practice     *practice.Handler     // optional in tests
	Coding       *coding.Handler       // optional in tests
	Insights     *insights.Handler     // optional in tests
	Career       *career.Handler       // optional in tests
	Knowledge    *knowledge.Handler    // optional in tests
	PYQ          *pyq.Handler          // optional in tests
	Adaptive     *adaptive.Handler     // optional in tests
	Optimisation *optimisation.Handler // optional in tests
	Diagnosis    *diagnosis.Handler    // optional in tests
	Learning     *learning.Handler     // optional in tests
	DocIntel     *docintel.Handler     // optional in tests
	Academics    *academics.Handler    // optional in tests; nil means the routes are not mounted
	Rooms        *rooms.Handler        // optional in tests; nil means the routes are not mounted
}

// NewRouter builds the API router. Each feature module owns its own sub-router
// under /api/v1; protected modules are mounted behind auth.RequireAuth.
func NewRouter(cfg config.Config, log *slog.Logger, m Modules) http.Handler {
	r := chi.NewRouter()
	r.Use(
		middleware.ClientIP(cfg.TrustedProxies), // first, so the logger and both rate limiters see the real client
		middleware.WithRequestID,
		middleware.Recoverer(log),
		middleware.Logger(log),
		middleware.SecurityHeaders,
		hstsIf(cfg.Env == "production"),
		middleware.CORS(cfg.CORSOrigins),
		middleware.RateLimit(cfg.RateLimitRPS, cfg.RateLimitBurst),
	)

	r.Get("/healthz", m.Health.Live)
	r.Get("/readyz", m.Health.Ready)

	r.Route("/api/v1", func(r chi.Router) {
		r.Get("/health", m.Health.Ready)
		r.Mount("/auth", m.Auth.Routes(middleware.RateLimit(cfg.AuthRateLimitRPS, cfg.AuthRateLimitBurst))) // tighter than global: slows password guessing

		if m.Rooms != nil {
			// The WebSocket cannot send an Authorization header; it authenticates with a one-time
			// ticket issued by the authenticated POST /rooms/{id}/ticket.
			r.Get("/rooms/{id}/events", m.Rooms.Events)
		}

		r.Group(func(r chi.Router) {
			r.Use(m.Auth.RequireAuth)
			r.Mount("/me", m.Profile.Routes())
			if m.Planner != nil {
				r.Mount("/planner", m.Planner.Routes())
			}
			if m.PYQ != nil {
				r.Mount("/pyq", m.PYQ.Routes())
			}
			if m.Adaptive != nil {
				r.Mount("/adaptive", m.Adaptive.Routes())
			}
			if m.Learning != nil {
				r.Mount("/learning", m.Learning.Routes())
			}
			if m.Diagnosis != nil {
				r.Mount("/diagnosis", m.Diagnosis.Routes())
			}
			if m.DocIntel != nil {
				r.Mount("/docintel", m.DocIntel.Routes())
			}
			if m.Optimisation != nil {
				r.Mount("/optlab", m.Optimisation.Routes())
			}
			if m.Knowledge != nil {
				r.Mount("/knowledge", m.Knowledge.Routes())
			}
			if m.Career != nil {
				r.Mount("/career", m.Career.Routes())
			}
			if m.Insights != nil {
				r.Mount("/insights", m.Insights.Routes())
			}
			if m.Coding != nil {
				r.Mount("/coding", m.Coding.Routes())
			}
			if m.Practice != nil {
				r.Mount("/practice", m.Practice.Routes())
			}
			if m.Assistant != nil {
				r.Mount("/assistant", m.Assistant.Routes())
			}
			if m.Rooms != nil {
				r.Mount("/rooms", m.Rooms.Routes())
				r.Mount("/blocks", m.Rooms.BlockRoutes())
			}
			if m.Academics != nil {
				r.Mount("/academics", m.Academics.Routes())
			}
			r.Mount("/", m.Catalog.Routes())
		})
	})

	r.NotFound(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, httpx.NotFound("resource not found"))
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, _ *http.Request) {
		httpx.WriteError(w, &httpx.Error{Status: 405, Code: "method_not_allowed", Message: "method not allowed"})
	})
	if m.Assistant != nil {
		// Confirmed assistant actions run through this same router, as the student, so every check applies.
		m.Assistant.SetDispatcher(r)
	}
	return r
}

func hstsIf(on bool) func(http.Handler) http.Handler {
	if !on {
		return func(next http.Handler) http.Handler { return next }
	}
	return middleware.HSTS
}
