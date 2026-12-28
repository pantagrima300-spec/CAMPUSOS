package auth

import (
	"context"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

const (
	refreshCookie = "campusos_rt"
	cookiePath    = "/api/v1/auth"
	webClient     = "web"
)

type Handler struct {
	svc          *Service
	cookieSecure bool
}

func NewHandler(svc *Service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

func (h *Handler) Routes(strict func(http.Handler) http.Handler) http.Handler {
	r := chi.NewRouter()
	r.Use(strict)
	r.Post("/register", h.register)
	r.Post("/login", h.login)
	r.Post("/refresh", h.refresh)
	r.Post("/logout", h.logout)
	r.With(h.RequireAuth).Post("/password", h.changePassword)
	return r
}

type credentials struct {
	Email       string `json:"email"`
	Password    string `json:"password"`
	DisplayName string `json:"display_name"`
}

type refreshBody struct {
	RefreshToken string `json:"refresh_token"`
}

type userJSON struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
}

type sessionJSON struct {
	User         userJSON `json:"user"`
	AccessToken  string   `json:"access_token"`
	ExpiresIn    int      `json:"expires_in"`
	RefreshToken string   `json:"refresh_token,omitempty"`
}

func isWeb(r *http.Request) bool { return r.Header.Get("X-Client") == webClient }

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	s, err := h.svc.Register(r.Context(), in.Email, in.Password, in.DisplayName)
	h.respond(w, r, http.StatusCreated, s, err)
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in credentials
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	s, err := h.svc.Login(r.Context(), in.Email, in.Password)
	h.respond(w, r, http.StatusOK, s, err)
}

type passwordChange struct {
	CurrentPassword string `json:"current_password"`
	NewPassword     string `json:"new_password"`
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	uid, ok := UserID(r.Context())
	if !ok {
		httpx.WriteError(w, httpx.Unauthorized("authentication required"))
		return
	}
	var in passwordChange
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	s, err := h.svc.ChangePassword(r.Context(), uid, in.CurrentPassword, in.NewPassword)
	h.respond(w, r, http.StatusOK, s, err)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	raw, err := h.presentedRefreshToken(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	s, err := h.svc.Refresh(r.Context(), raw)
	if err != nil && isWeb(r) {
		h.clearCookie(w)
	}
	h.respond(w, r, http.StatusOK, s, err)
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	raw, err := h.presentedRefreshToken(w, r)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if err := h.svc.Logout(r.Context(), raw); err != nil {
		httpx.WriteError(w, err)
		return
	}
	h.clearCookie(w)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) presentedRefreshToken(w http.ResponseWriter, r *http.Request) (string, error) {
	if isWeb(r) {
		c, err := r.Cookie(refreshCookie)
		if err != nil {
			return "", nil
		}
		return c.Value, nil
	}
	if strings.HasPrefix(r.Header.Get("Content-Type"), "application/json") {
		var b refreshBody
		if err := httpx.DecodeJSON(w, r, &b); err != nil {
			return "", err
		}
		return b.RefreshToken, nil
	}
	return "", nil
}

func (h *Handler) respond(w http.ResponseWriter, r *http.Request, status int, s Session, err error) {
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	out := sessionJSON{
		User:        userJSON{ID: s.User.ID, Email: s.User.Email, DisplayName: s.User.DisplayName},
		AccessToken: s.AccessToken,
		ExpiresIn:   s.ExpiresIn,
	}
	if isWeb(r) {
		http.SetCookie(w, &http.Cookie{
			Name: refreshCookie, Value: s.RefreshToken, Path: cookiePath,
			MaxAge: int(s.RefreshTTL.Seconds()), HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteStrictMode,
		})
	} else {
		out.RefreshToken = s.RefreshToken
	}
	httpx.WriteJSON(w, status, out)
}

func (h *Handler) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name: refreshCookie, Value: "", Path: cookiePath, MaxAge: -1,
		HttpOnly: true, Secure: h.cookieSecure, SameSite: http.SameSiteStrictMode,
	})
}

type ctxKey struct{}

func UserID(ctx context.Context) (string, bool) {
	id, ok := ctx.Value(ctxKey{}).(string)
	return id, ok && id != ""
}

func (h *Handler) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok || tok == "" {
			httpx.WriteError(w, httpx.Unauthorized("authentication required"))
			return
		}
		id, err := h.svc.Authenticate(tok)
		if err != nil {
			httpx.WriteError(w, httpx.Unauthorized("authentication required"))
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, id)))
	})
}
