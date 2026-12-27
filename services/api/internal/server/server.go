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

type Modules struct {
	Health       *health.Handler
	Auth         *auth.Handler
	Catalog      *catalog.Handler
	Profile      *profile.Handler
	Assistant    *assistant.Handler
	Planner      *planner.Handler
	Practice     *practice.Handler
	Coding       *coding.Handler
	Insights     *insights.Handler
	Career       *career.Handler
	Knowledge    *knowledge.Handler
	PYQ          *pyq.Handler
	Adaptive     *adaptive.Handler
	Optimisation *optimisation.Handler
	Diagnosis    *diagnosis.Handler
	Learning     *learning.Handler
	DocIntel     *docintel.Handler
	Academics    *academics.Handler
	Rooms        *rooms.Handler
}

func NewRouter(cfg config.Config, log *slog.Logger, m Modules) http.Handler {
	r := chi.NewRouter()
	r.Use(
		middleware.ClientIP(cfg.TrustedProxies),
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
		r.Mount("/auth", m.Auth.Routes(middleware.RateLimit(cfg.AuthRateLimitRPS, cfg.AuthRateLimitBurst)))

		if m.Rooms != nil {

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
