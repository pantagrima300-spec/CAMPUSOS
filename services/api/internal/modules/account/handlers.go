package account

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/audit"
	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
)

// SchemaVersion is bumped whenever the export layout changes in a way a reader must notice.
const SchemaVersion = 1

const exportNote = "Your own study data as stored by CampusOS, one list per table. Left out: your password hash and sign-in tokens, " +
	"the security log, other people's messages and content, computed embeddings (they can be rebuilt from your text), " +
	"and the original files you uploaded (only their checksums are listed; keep your own copies). " +
	"Ids are internal and only meaningful inside this file."

func jsonString(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

type Handler struct {
	store  Store
	verify func(password, hash string) (bool, error)
	audit  audit.Func
	now    func() time.Time
}

func NewHandler(s Store, a audit.Func) *Handler {
	if a == nil {
		a = audit.Noop
	}
	return &Handler{store: s, verify: auth.VerifyPassword, audit: a, now: time.Now}
}

// Mount adds the account routes under /me. strict is the tighter rate limiter used for password checks.
func (h *Handler) Mount(strict func(http.Handler) http.Handler) func(chi.Router) {
	return func(r chi.Router) {
		r.With(strict).Delete("/", h.delete)
		r.Get("/export", h.export)
	}
}

type deleteInput struct {
	Password string `json:"password"`
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserID(r.Context())
	if !ok {
		httpx.WriteError(w, httpx.Unauthorized("authentication required"))
		return
	}
	var in deleteInput
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	if in.Password == "" {
		httpx.WriteError(w, httpx.Validation(map[string]string{"password": "enter your password to confirm"}))
		return
	}
	hash, err := h.store.PasswordHash(r.Context(), uid)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, httpx.Unauthorized("authentication required"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	okPw, err := h.verify(in.Password, hash)
	if err != nil || !okPw {
		h.audit(r.Context(), uid, "account.delete_denied")
		httpx.WriteError(w, httpx.Validation(map[string]string{"password": "that password is not correct"}))
		return
	}
	res, err := h.store.Delete(r.Context(), uid)
	if errors.Is(err, ErrNotFound) {
		httpx.WriteError(w, httpx.Unauthorized("authentication required"))
		return
	}
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"deleted":           true,
		"rooms_handed_over": res.RoomsHandedOver,
		"rooms_deleted":     res.RoomsDeleted,
		"statement": "Your account and study data were deleted. Messages you wrote in study rooms stay for the other members without your name. " +
			"Universities or departments you added for others to use stay, with you removed as the author. Backups made before today expire on their normal schedule.",
	})
}

func (h *Handler) export(w http.ResponseWriter, r *http.Request) {
	uid, ok := auth.UserID(r.Context())
	if !ok {
		httpx.WriteError(w, httpx.Unauthorized("authentication required"))
		return
	}
	now := h.now()
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="campusos-export-`+now.UTC().Format("2006-01-02")+`.json"`)
	// Written as it is read, so the status is already sent if something fails midway. The document is then
	// not valid JSON, which any reader notices; a silently truncated but valid export is the worse outcome.
	if err := h.store.Export(r.Context(), uid, now, w); err != nil {
		if errors.Is(err, ErrNotFound) {
			httpx.WriteError(w, httpx.Unauthorized("authentication required"))
			return
		}
		return
	}
	h.audit(r.Context(), uid, "account.exported")
}
