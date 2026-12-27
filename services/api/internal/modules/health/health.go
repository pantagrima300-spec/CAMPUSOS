package health

import (
	"context"
	"encoding/json"
	"net/http"
	"time"
)

type Pinger interface {
	Ping(ctx context.Context) error
}

type Handler struct {
	db      Pinger
	version string
}

func New(db Pinger, version string) *Handler { return &Handler{db: db, version: version} }

type response struct {
	Status  string            `json:"status"`
	Version string            `json:"version"`
	Checks  map[string]string `json:"checks,omitempty"`
}

func (h *Handler) Live(w http.ResponseWriter, _ *http.Request) {
	write(w, http.StatusOK, response{Status: "ok", Version: h.version})
}

func (h *Handler) Ready(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()

	res := response{Status: "ok", Version: h.version, Checks: map[string]string{"database": "ok"}}
	code := http.StatusOK
	if err := h.db.Ping(ctx); err != nil {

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
