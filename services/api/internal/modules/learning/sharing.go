package learning

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

// ShareableMetric is the fixed list of things a student may show a room. Only coarse activity counts for the
// current week are shareable: topic mastery and mistakes reveal weaknesses and are deliberately not offered.
type ShareableMetric struct {
	Key         string `json:"key"`
	Label       string `json:"label"`
	Description string `json:"description"`
}

var Shareable = []ShareableMetric{
	{"weekly_active_days", "Active days this week", "How many days this week (Monday to now, UTC) you answered at least one practice question. Not which questions, topics or results."},
	{"weekly_study_minutes", "Study minutes this week", "Minutes of study sessions you marked done this week, and minutes still planned. Not which topics."},
}

func validMetric(k string) bool {
	for _, m := range Shareable {
		if m.Key == k {
			return true
		}
	}
	return false
}

type RoomShare struct {
	RoomID  string   `json:"room_id"`
	Title   string   `json:"title"`
	Metrics []string `json:"metrics"`
}

type Sharer struct {
	UserID      string
	DisplayName string
	Metrics     []string
}

type SharingStore interface {
	Mine(ctx context.Context, uid string) ([]RoomShare, error)
	// Set replaces the metrics shared with one room; false when the user is not a member of it.
	Set(ctx context.Context, uid, roomID string, metrics []string) (bool, error)
	// Sharers lists the members who share something with the room, excluding anyone blocked in either direction
	// with the viewer. isMember is false when the viewer is not a member.
	Sharers(ctx context.Context, viewer, roomID string) (isMember bool, out []Sharer, err error)
}

type PGSharing struct{ pool *pgxpool.Pool }

func NewPGSharing(pool *pgxpool.Pool) *PGSharing { return &PGSharing{pool: pool} }

func (s *PGSharing) Mine(ctx context.Context, uid string) ([]RoomShare, error) {
	rows, err := s.pool.Query(ctx, `
SELECT r.id::text, r.title, COALESCE(array_agg(l.metric ORDER BY l.metric) FILTER (WHERE l.metric IS NOT NULL), '{}')
  FROM room_members m
  JOIN study_rooms r ON r.id = m.room_id
  LEFT JOIN learning_sharing l ON l.room_id = m.room_id AND l.user_id = m.user_id
 WHERE m.user_id = $1::uuid
 GROUP BY r.id, r.title
 ORDER BY lower(r.title), r.id`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RoomShare{}
	for rows.Next() {
		var r RoomShare
		if err := rows.Scan(&r.RoomID, &r.Title, &r.Metrics); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGSharing) Set(ctx context.Context, uid, roomID string, metrics []string) (bool, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	var one int
	err = tx.QueryRow(ctx, `SELECT 1 FROM room_members WHERE room_id = $1::uuid AND user_id = $2::uuid FOR SHARE`, roomID, uid).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if _, err := tx.Exec(ctx, `DELETE FROM learning_sharing WHERE room_id = $1::uuid AND user_id = $2::uuid`, roomID, uid); err != nil {
		return false, err
	}
	for _, m := range metrics {
		if _, err := tx.Exec(ctx, `INSERT INTO learning_sharing (user_id, room_id, metric) VALUES ($1::uuid, $2::uuid, $3)`, uid, roomID, m); err != nil {
			return false, err
		}
	}
	return true, tx.Commit(ctx)
}

func (s *PGSharing) Sharers(ctx context.Context, viewer, roomID string) (bool, []Sharer, error) {
	var one int
	err := s.pool.QueryRow(ctx, `SELECT 1 FROM room_members WHERE room_id = $1::uuid AND user_id = $2::uuid`, roomID, viewer).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil, nil
	}
	if err != nil {
		return false, nil, err
	}
	rows, err := s.pool.Query(ctx, `
SELECT u.id::text, u.display_name, array_agg(l.metric ORDER BY l.metric)
  FROM learning_sharing l
  JOIN room_members m ON m.room_id = l.room_id AND m.user_id = l.user_id
  JOIN users u ON u.id = l.user_id
 WHERE l.room_id = $1::uuid
   AND NOT EXISTS (SELECT 1 FROM user_blocks b WHERE (b.blocker_id = u.id AND b.blocked_id = $2::uuid) OR (b.blocker_id = $2::uuid AND b.blocked_id = u.id))
 GROUP BY u.id, u.display_name
 ORDER BY lower(u.display_name), u.id`, roomID, viewer)
	if err != nil {
		return false, nil, err
	}
	defer rows.Close()
	var out []Sharer
	for rows.Next() {
		var x Sharer
		if err := rows.Scan(&x.UserID, &x.DisplayName, &x.Metrics); err != nil {
			return false, nil, err
		}
		out = append(out, x)
	}
	return true, out, rows.Err()
}

// ---- handlers ----

func (h *Handler) mountSharing(r chi.Router) {
	r.Get("/sharing", h.sharingGet)
	r.Put("/sharing/{roomID}", h.sharingPut)
	r.Get("/rooms/{roomID}", h.roomView)
}

func (h *Handler) uid(w http.ResponseWriter, r *http.Request) (string, bool) {
	uid, ok := auth.UserID(r.Context())
	if !ok {
		httpx.WriteError(w, httpx.Unauthorized("authentication required"))
	}
	return uid, ok
}

func (h *Handler) sharingGet(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.uid(w, r)
	if !ok {
		return
	}
	rooms, err := h.sharing.Mine(r.Context(), uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{
		"metrics":   Shareable,
		"rooms":     rooms,
		"statement": "Nothing is shared unless you turn it on for a specific room. Members see only the counts you enable, only while you are in that room, and only current-week activity, never topics, questions, results or mistakes.",
	})
}

func (h *Handler) sharingPut(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.uid(w, r)
	if !ok {
		return
	}
	room := chi.URLParam(r, "roomID")
	if !catalog.IsUUID(room) {
		httpx.WriteError(w, httpx.NotFound("room not found"))
		return
	}
	var in struct {
		Metrics []string `json:"metrics"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	seen := map[string]bool{}
	for _, m := range in.Metrics {
		if !validMetric(m) {
			httpx.WriteError(w, httpx.Validation(map[string]string{"metrics": "unknown metric " + m}))
			return
		}
		seen[m] = true
	}
	set := make([]string, 0, len(seen))
	for m := range seen {
		set = append(set, m)
	}
	sort.Strings(set)
	found, err := h.sharing.Set(r.Context(), uid, room, set)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !found {
		httpx.WriteError(w, httpx.NotFound("room not found"))
		return
	}
	h.audit(r.Context(), uid, "learning.sharing:"+room+":"+strings.Join(set, ","))
	w.WriteHeader(http.StatusNoContent)
}

type SharedMember struct {
	DisplayName string         `json:"display_name"`
	You         bool           `json:"you"`
	Values      map[string]any `json:"values"`
}

// roomView returns, for each member who opted in, exactly the metrics they enabled for this room.
func (h *Handler) roomView(w http.ResponseWriter, r *http.Request) {
	uid, ok := h.uid(w, r)
	if !ok {
		return
	}
	room := chi.URLParam(r, "roomID")
	if !catalog.IsUUID(room) {
		httpx.WriteError(w, httpx.NotFound("room not found"))
		return
	}
	member, sharers, err := h.sharing.Sharers(r.Context(), uid, room)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}
	if !member {
		httpx.WriteError(w, httpx.NotFound("room not found"))
		return
	}
	now := h.now()
	out := []SharedMember{}
	for _, s := range sharers {
		in, err := h.store.Load(r.Context(), s.UserID, now)
		if err != nil {
			httpx.WriteError(w, err)
			return
		}
		out = append(out, SharedMember{DisplayName: s.DisplayName, You: s.UserID == uid, Values: sharedValues(Build(in), s.Metrics)})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"members": out, "week_start": monday(now).Format("2006-01-02"), "as_of": now.UTC().Format(time.RFC3339)})
}

// sharedValues picks the enabled metrics from the current week of a profile and nothing else.
func sharedValues(p Profile, enabled []string) map[string]any {
	v := map[string]any{}
	cw, ww := p.Consistency.Weeks[len(p.Consistency.Weeks)-1], p.Workload.Weeks[len(p.Workload.Weeks)-1]
	for _, m := range enabled {
		switch m {
		case "weekly_active_days":
			v[m] = cw.ActiveDays
		case "weekly_study_minutes":
			v[m] = map[string]int{"done": ww.Done, "still_planned": ww.Planned}
		}
	}
	return v
}
