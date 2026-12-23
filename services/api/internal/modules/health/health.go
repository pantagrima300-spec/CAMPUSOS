// Package health exposes liveness and readiness endpoints.
package health

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

// Pinger is satisfied by *pgxpool.Pool.
type Pinger interface {
	Ping(ctx context.Context) error
}

// Handler serves health endpoints.
type Handler struct {
	db      Pinger
	version string
}

// New returns a health Handler. version is a build identifier shown to clients.
func New(db Pinger, version string) *Handler { return &Handler{db: db, version: version} }

type response struct {
	Status  string            `json:"status"` // ok | degraded
	Version string            `json:"version"`
	Checks  map[string]string `json:"checks,omitempty"`
}

// Live reports that the process is running. It never touches dependencies, so
// an orchestrator will not restart the API just because the database is down.
func (h *Handler) Live(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusOK, response{Status: "ok", Version: h.version})
}

// Ready reports whether the API can serve traffic (database reachable).
func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	res := response{Status: "ok", Version: h.version, Checks: map[string]string{"database": "ok"}}
	code := http.StatusOK
	if err := h.db.Ping(ctx); err != nil {
		// Do not echo the driver error: it can contain host names and credentials hints.
		res.Status, res.Checks["database"] = "degraded", "unavailable"
		code = http.StatusServiceUnavailable
	}
	write(w, code, res)
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
