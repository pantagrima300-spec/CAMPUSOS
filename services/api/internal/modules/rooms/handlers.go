package rooms

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"
	"golang.org/x/time/rate"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
)

// Handler serves the rooms REST API and the read-only WebSocket event stream. Writes always go
// through REST so each one is authorised the same way; the socket only pushes events.
type Handler struct {
	store    *PGStore
	hub      *Hub
	log      *slog.Logger
	now      func() time.Time
	origins  []string // host patterns accepted for the WebSocket handshake
	chatLim  *limiters
	joinLim  *limiters
	writeLim *limiters
}

func NewHandler(store *PGStore, hub *Hub, log *slog.Logger, allowedOrigins []string) *Handler {
	var patterns []string
	for _, o := range allowedOrigins {
		if u, err := url.Parse(o); err == nil && u.Host != "" {
			patterns = append(patterns, u.Host)
		}
	}
	return &Handler{
		store: store, hub: hub, log: log, now: time.Now, origins: patterns,
		chatLim:  newLimiters(1, 5),    // 1 message per second, bursts of 5
		joinLim:  newLimiters(0.2, 10), // invite-code guessing: about 12 a minute
		writeLim: newLimiters(5, 20),   // room / task / resource writes
	}
}

// ---- small helpers ----

type limiters struct {
	mu  sync.Mutex
	m   map[string]*entry
	rps rate.Limit
	b   int
}
type entry struct {
	l    *rate.Limiter
	seen time.Time
}

func newLimiters(rps float64, burst int) *limiters {
	return &limiters{m: map[string]*entry{}, rps: rate.Limit(rps), b: burst}
}

func (l *limiters) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.m) > 5000 {
		for k, e := range l.m {
			if time.Since(e.seen) > 10*time.Minute {
				delete(l.m, k)
			}
		}
	}
	e, ok := l.m[key]
	if !ok {
		e = &entry{l: rate.NewLimiter(l.rps, l.b)}
		l.m[key] = e
	}
	e.seen = time.Now()
	return e.l.Allow()
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "2")
	httpx.WriteError(w, &httpx.Error{Status: http.StatusTooManyRequests, Code: "rate_limited", Message: "slow down a little and try again"})
}

func isMod(role string) bool { return role == "owner" || role == "moderator" }

func fail(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httpx.WriteError(w, httpx.NotFound("not found"))
	case errors.Is(err, ErrForbidden):
		httpx.WriteError(w, httpx.Forbidden("you do not have permission to do that"))
	case errors.Is(err, ErrRemoved):
		httpx.WriteError(w, httpx.Forbidden("you were removed from this room"))
	case errors.Is(err, ErrClosed):
		httpx.WriteError(w, httpx.Conflict("room_closed", "this room is closed"))
	case errors.Is(err, ErrFull):
		httpx.WriteError(w, httpx.Conflict("room_full", "this room is full"))
	case errors.Is(err, ErrLimit):
		httpx.WriteError(w, httpx.Conflict("limit_reached", "a limit was reached (rooms, tasks or resources)"))
	case errors.Is(err, ErrAlreadyIn):
		httpx.WriteError(w, httpx.Conflict("already_member", "you are already in this room"))
	case errors.Is(err, ErrOwnerRules):
		httpx.WriteError(w, httpx.Conflict("owner_cannot_leave", "the owner cannot leave; close the room instead"))
	case errors.Is(err, ErrBadTarget):
		httpx.WriteError(w, httpx.Validation(map[string]string{"target": "that person or item is not valid here"}))
	case errors.Is(err, ErrTimerState):
		httpx.WriteError(w, httpx.Conflict("timer_state", "that is not possible in the timer's current state"))
	default:
		httpx.WriteError(w, err)
	}
}

type userFunc func(w http.ResponseWriter, r *http.Request, uid string)

func (h *Handler) user(fn userFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		uid, ok := auth.UserID(r.Context())
		if !ok {
			httpx.WriteError(w, httpx.Unauthorized("authentication required"))
			return
		}
		fn(w, r, uid)
	}
}

// roomFunc runs after membership has been proven; non-members and unknown ids both get 404.
type roomFunc func(w http.ResponseWriter, r *http.Request, uid, roomID, role, status string)

func (h *Handler) member(fn roomFunc) http.HandlerFunc {
	return h.user(func(w http.ResponseWriter, r *http.Request, uid string) {
		id := chi.URLParam(r, "id")
		if !catalog.IsUUID(id) {
			httpx.WriteError(w, httpx.NotFound("not found"))
			return
		}
		role, status, err := h.store.Membership(r.Context(), id, uid)
		if err != nil {
			fail(w, err)
			return
		}
		fn(w, r, uid, id, role, status)
	})
}

// openRoom additionally refuses writes to a closed room.
func (h *Handler) openRoom(fn roomFunc) http.HandlerFunc {
	return h.member(func(w http.ResponseWriter, r *http.Request, uid, id, role, status string) {
		if status != "open" {
			fail(w, ErrClosed)
			return
		}
		fn(w, r, uid, id, role, status)
	})
}

func (h *Handler) modOnly(fn roomFunc) http.HandlerFunc {
	return h.openRoom(func(w http.ResponseWriter, r *http.Request, uid, id, role, status string) {
		if !isMod(role) {
			fail(w, ErrForbidden)
			return
		}
		fn(w, r, uid, id, role, status)
	})
}

func idParam(w http.ResponseWriter, r *http.Request, name string) (string, bool) {
	v := chi.URLParam(r, name)
	if !catalog.IsUUID(v) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return "", false
	}
	return v, true
}

func (h *Handler) publish(roomID string, fn func() (*Event, error)) error {
	return h.hub.Serialise(roomID, fn)
}

func decode(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := httpx.DecodeJSON(w, r, dst); err != nil {
		httpx.WriteError(w, err)
		return false
	}
	return true
}

// ---- routes ----

func (h *Handler) Routes() http.Handler {
	r := chi.NewRouter()
	r.Post("/", h.user(h.createRoom))
	r.Get("/", h.user(h.listRooms))
	r.Get("/discover", h.user(h.discover))
	r.Post("/join", h.user(h.joinByCode))

	r.Get("/{id}", h.member(h.getRoom))
	r.Put("/{id}", h.modOnly(h.updateRoom))
	r.Post("/{id}/join", h.user(h.joinDiscoverable))
	r.Post("/{id}/leave", h.member(h.leave))
	r.Post("/{id}/close", h.openRoom(h.closeRoom))
	r.Post("/{id}/invite-code", h.modOnly(h.regenerateCode))
	r.Delete("/{id}/members/{uid}", h.openRoom(h.removeMember))
	r.Patch("/{id}/members/{uid}", h.openRoom(h.setRole))
	r.Post("/{id}/ticket", h.member(h.ticket))

	r.Get("/{id}/tasks", h.member(h.listTasks))
	r.Post("/{id}/tasks", h.openRoom(h.createTask))
	r.Patch("/{id}/tasks/{tid}", h.openRoom(h.updateTask))
	r.Delete("/{id}/tasks/{tid}", h.openRoom(h.deleteTask))

	r.Get("/{id}/messages", h.member(h.listMessages))
	r.Post("/{id}/messages", h.openRoom(h.sendMessage))
	r.Delete("/{id}/messages/{mid}", h.openRoom(h.deleteMessage))

	r.Get("/{id}/timer", h.member(h.getTimer))
	r.Post("/{id}/timer", h.modOnly(h.postTimer))

	r.Get("/{id}/resources", h.member(h.listResources))
	r.Post("/{id}/resources", h.openRoom(h.addResource))
	r.Delete("/{id}/resources/{rid}", h.openRoom(h.deleteResource))

	r.Post("/{id}/reports", h.member(h.report))
	r.Get("/{id}/reports", h.member(h.listReports))
	return r
}

// BlockRoutes are mounted at /blocks.
func (h *Handler) BlockRoutes() http.Handler {
	r := chi.NewRouter()
	r.Get("/", h.user(func(w http.ResponseWriter, r *http.Request, uid string) {
		ps, err := h.store.ListBlocks(r.Context(), uid)
		if err != nil {
			fail(w, err)
			return
		}
		httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": ps})
	}))
	r.Put("/{uid}", h.user(func(w http.ResponseWriter, r *http.Request, uid string) {
		t, ok := idParam(w, r, "uid")
		if !ok {
			return
		}
		if err := h.store.Block(r.Context(), uid, t); err != nil {
			fail(w, err)
			return
		}
		h.hub.SetBlocked(uid, t, true)
		w.WriteHeader(http.StatusNoContent)
	}))
	r.Delete("/{uid}", h.user(func(w http.ResponseWriter, r *http.Request, uid string) {
		t, ok := idParam(w, r, "uid")
		if !ok {
			return
		}
		if err := h.store.Unblock(r.Context(), uid, t); err != nil {
			fail(w, err)
			return
		}
		h.hub.SetBlocked(uid, t, false)
		w.WriteHeader(http.StatusNoContent)
	}))
	return r
}

// ---- rooms ----

func (h *Handler) createRoom(w http.ResponseWriter, r *http.Request, uid string) {
	if !h.writeLim.allow(uid) {
		tooMany(w)
		return
	}
	var in RoomInput
	if !decode(w, r, &in) {
		return
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	id, err := h.store.CreateRoom(r.Context(), uid, in)
	if err != nil {
		fail(w, err)
		return
	}
	room, err := h.store.GetRoom(r.Context(), id, uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, room)
}

func (h *Handler) listRooms(w http.ResponseWriter, r *http.Request, uid string) {
	rs, err := h.store.MyRooms(r.Context(), uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": rs})
}

func (h *Handler) discover(w http.ResponseWriter, r *http.Request, uid string) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if utf8.RuneCountInString(q) > 100 {
		httpx.WriteError(w, httpx.BadRequest("search text is too long"))
		return
	}
	items, err := h.store.Discover(r.Context(), uid, q)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

type detail struct {
	Room    Room     `json:"room"`
	Members []Member `json:"members"`
	Timer   Timer    `json:"timer"`
}

func (h *Handler) detail(ctx context.Context, roomID, uid string) (detail, error) {
	room, err := h.store.GetRoom(ctx, roomID, uid)
	if err != nil {
		return detail{}, err
	}
	members, err := h.store.Members(ctx, roomID, h.hub.Online(roomID))
	if err != nil {
		return detail{}, err
	}
	tr, err := h.store.GetTimer(ctx, roomID)
	if err != nil {
		return detail{}, err
	}
	return detail{Room: room, Members: members, Timer: tr.View(h.now())}, nil
}

func (h *Handler) getRoom(w http.ResponseWriter, r *http.Request, uid, id, _, _ string) {
	d, err := h.detail(r.Context(), id, uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

func (h *Handler) updateRoom(w http.ResponseWriter, r *http.Request, uid, id, role, _ string) {
	var in RoomInput
	if !decode(w, r, &in) {
		return
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	cur, err := h.store.GetRoom(r.Context(), id, uid)
	if err != nil {
		fail(w, err)
		return
	}
	if in.Visibility != cur.Visibility && role != "owner" {
		fail(w, ErrForbidden) // only the owner changes who can discover the room
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.UpdateRoom(r.Context(), id, in) }); err != nil {
		fail(w, err)
		return
	}
	h.getRoom(w, r, uid, id, role, "open")
}

func (h *Handler) joinByCode(w http.ResponseWriter, r *http.Request, uid string) {
	if !h.joinLim.allow(uid) {
		tooMany(w)
		return
	}
	var in struct {
		InviteCode string `json:"invite_code"`
	}
	if !decode(w, r, &in) {
		return
	}
	code := NormaliseInvite(in.InviteCode)
	if !ValidInvite(code) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"invite_code": "enter the 10-character code you were given"}))
		return
	}
	roomID, err := h.store.RoomIDByCode(r.Context(), code)
	if err != nil {
		fail(w, err)
		return
	}
	err = h.publish(roomID, func() (*Event, error) {
		_, ev, err := h.store.JoinByCode(r.Context(), uid, code)
		return ev, err
	})
	h.joined(w, r, uid, roomID, err)
}

func (h *Handler) joinDiscoverable(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := idParam(w, r, "id")
	if !ok {
		return
	}
	if !h.joinLim.allow(uid) {
		tooMany(w)
		return
	}
	err := h.publish(id, func() (*Event, error) {
		_, ev, err := h.store.JoinDiscoverable(r.Context(), uid, id)
		return ev, err
	})
	h.joined(w, r, uid, id, err)
}

func (h *Handler) joined(w http.ResponseWriter, r *http.Request, uid, roomID string, err error) {
	if err != nil {
		fail(w, err)
		return
	}
	d, err := h.detail(r.Context(), roomID, uid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, d)
}

func (h *Handler) leave(w http.ResponseWriter, r *http.Request, uid, id, _, _ string) {
	if err := h.publish(id, func() (*Event, error) { return h.store.Leave(r.Context(), id, uid) }); err != nil {
		fail(w, err)
		return
	}
	h.hub.Kick(id, uid, "left")
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) closeRoom(w http.ResponseWriter, r *http.Request, uid, id, role, _ string) {
	if role != "owner" {
		fail(w, ErrForbidden)
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.Close(r.Context(), id) }); err != nil {
		fail(w, err)
		return
	}
	h.store.Audit(r.Context(), uid, "room.closed:"+id)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) regenerateCode(w http.ResponseWriter, r *http.Request, _, id, _, _ string) {
	code, err := h.store.RegenerateCode(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]string{"invite_code": code})
}

func (h *Handler) removeMember(w http.ResponseWriter, r *http.Request, uid, id, role, _ string) {
	target, ok := idParam(w, r, "uid")
	if !ok {
		return
	}
	if !isMod(role) || target == uid {
		fail(w, ErrForbidden)
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.RemoveMember(r.Context(), id, uid, role, target) }); err != nil {
		fail(w, err)
		return
	}
	h.hub.Kick(id, target, "removed")
	h.store.Audit(r.Context(), uid, "room.member_removed:"+id+":"+target)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) setRole(w http.ResponseWriter, r *http.Request, uid, id, role, _ string) {
	target, ok := idParam(w, r, "uid")
	if !ok {
		return
	}
	if role != "owner" {
		fail(w, ErrForbidden)
		return
	}
	var in struct {
		Role string `json:"role"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Role != "moderator" && in.Role != "member" {
		httpx.WriteError(w, httpx.Validation(map[string]string{"role": "must be moderator or member"}))
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.SetRole(r.Context(), id, target, in.Role) }); err != nil {
		fail(w, err)
		return
	}
	h.store.Audit(r.Context(), uid, "room.role_changed:"+id+":"+target+":"+in.Role)
	w.WriteHeader(http.StatusNoContent)
}

func (h *Handler) ticket(w http.ResponseWriter, _ *http.Request, uid, id, _, _ string) {
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"ticket": h.hub.IssueTicket(uid, id), "expires_in": int(ticketTTL.Seconds())})
}

// ---- tasks ----

func (h *Handler) listTasks(w http.ResponseWriter, r *http.Request, _, id, _, _ string) {
	ts, err := h.store.ListTasks(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": ts})
}

func (h *Handler) createTask(w http.ResponseWriter, r *http.Request, uid, id, _, _ string) {
	if !h.writeLim.allow(uid) {
		tooMany(w)
		return
	}
	var in TaskInput
	if !decode(w, r, &in) {
		return
	}
	in.Normalise()
	f := in.Validate()
	if in.AssignedTo != nil && !catalog.IsUUID(*in.AssignedTo) {
		f["assigned_to"] = "choose a room member"
	}
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	var taskID string
	err := h.publish(id, func() (*Event, error) {
		t, ev, err := h.store.CreateTask(r.Context(), id, uid, in)
		taskID = t
		return ev, err
	})
	if err != nil {
		fail(w, err)
		return
	}
	t, err := h.store.GetTask(r.Context(), id, taskID)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, t)
}

func (h *Handler) updateTask(w http.ResponseWriter, r *http.Request, uid, id, role, _ string) {
	tid, ok := idParam(w, r, "tid")
	if !ok {
		return
	}
	// Decode into a map-like struct so "assigned_to": null (unassign) differs from "absent".
	var raw map[string]any
	if !decode(w, r, &raw) {
		return
	}
	cur, err := h.store.GetTask(r.Context(), id, tid)
	if err != nil {
		fail(w, err)
		return
	}
	creator := cur.CreatedBy != nil && *cur.CreatedBy == uid
	var p TaskPatch
	f := map[string]string{}
	for k, v := range raw {
		switch k {
		case "title":
			s, _ := v.(string)
			s = clean(s)
			if s == "" || utf8.RuneCountInString(s) > maxTaskTitleRunes {
				f["title"] = "enter a title up to 200 characters"
			}
			p.Title = &s
		case "status":
			s, _ := v.(string)
			if s != "todo" && s != "done" {
				f["status"] = "must be todo or done"
			}
			p.Status = &s
		case "assigned_to":
			p.AssignSet = true
			if v != nil {
				s, _ := v.(string)
				if !catalog.IsUUID(s) {
					f["assigned_to"] = "choose a room member"
				}
				p.AssignedTo = &s
			}
		default:
			f[k] = "unknown field"
		}
	}
	if len(raw) == 0 {
		f["body"] = "nothing to change"
	}
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	// Anyone in the room can tick a task off. Renaming is for the task's creator and moderators.
	// Assigning is for them too, except that anyone may claim an unassigned task for themselves
	// or drop a task that is assigned to them.
	privileged := creator || isMod(role)
	claim := p.AssignSet && p.AssignedTo != nil && *p.AssignedTo == uid && cur.AssignedTo == nil
	drop := p.AssignSet && p.AssignedTo == nil && cur.AssignedTo != nil && *cur.AssignedTo == uid
	if (p.Title != nil && !privileged) || (p.AssignSet && !privileged && !claim && !drop) {
		fail(w, ErrForbidden)
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.UpdateTask(r.Context(), id, tid, p) }); err != nil {
		fail(w, err)
		return
	}
	t, err := h.store.GetTask(r.Context(), id, tid)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, t)
}

func (h *Handler) deleteTask(w http.ResponseWriter, r *http.Request, uid, id, role, _ string) {
	tid, ok := idParam(w, r, "tid")
	if !ok {
		return
	}
	cur, err := h.store.GetTask(r.Context(), id, tid)
	if err != nil {
		fail(w, err)
		return
	}
	if !(isMod(role) || (cur.CreatedBy != nil && *cur.CreatedBy == uid)) {
		fail(w, ErrForbidden)
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.DeleteTask(r.Context(), id, tid) }); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- chat ----

func (h *Handler) listMessages(w http.ResponseWriter, r *http.Request, uid, id, _, _ string) {
	q := r.URL.Query()
	var before int64
	if v := q.Get("before_seq"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			httpx.WriteError(w, httpx.BadRequest("before_seq must be a positive number"))
			return
		}
		before = n
	}
	limit := DefaultHistory
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > MaxHistoryPage {
			httpx.WriteError(w, httpx.BadRequest("limit must be between 1 and 100"))
			return
		}
		limit = n
	}
	ms, err := h.store.ListMessages(r.Context(), id, uid, before, limit)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": ms, "has_more": len(ms) == limit})
}

func (h *Handler) sendMessage(w http.ResponseWriter, r *http.Request, uid, id, _, _ string) {
	if !h.chatLim.allow(uid) {
		tooMany(w)
		return
	}
	var in struct {
		Content string `json:"content"`
	}
	if !decode(w, r, &in) {
		return
	}
	content := strings.TrimSpace(strings.ReplaceAll(in.Content, "\x00", ""))
	if content == "" || utf8.RuneCountInString(content) > MaxMessageRunes {
		httpx.WriteError(w, httpx.Validation(map[string]string{"content": "write a message up to 2000 characters"}))
		return
	}
	var msg Message
	err := h.publish(id, func() (*Event, error) {
		m, ev, err := h.store.CreateMessage(r.Context(), id, uid, content)
		msg = m
		return ev, err
	})
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, msg)
}

func (h *Handler) deleteMessage(w http.ResponseWriter, r *http.Request, uid, id, role, _ string) {
	mid, ok := idParam(w, r, "mid")
	if !ok {
		return
	}
	sender, err := h.store.MessageSender(r.Context(), id, mid)
	if err != nil {
		fail(w, err)
		return
	}
	if !(isMod(role) || (sender != nil && *sender == uid)) {
		fail(w, ErrForbidden)
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.DeleteMessage(r.Context(), id, mid) }); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- timer ----

func (h *Handler) getTimer(w http.ResponseWriter, r *http.Request, _, id, _, _ string) {
	tr, err := h.store.GetTimer(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, tr.View(h.now()))
}

func (h *Handler) postTimer(w http.ResponseWriter, r *http.Request, uid, id, _, _ string) {
	var in TimerAction
	if !decode(w, r, &in) {
		return
	}
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	var view Timer
	err := h.publish(id, func() (*Event, error) {
		v, ev, err := h.store.ApplyTimer(r.Context(), id, uid, h.now(), in)
		view = v
		return ev, err
	})
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

// ---- resources ----

func (h *Handler) listResources(w http.ResponseWriter, r *http.Request, _, id, _, _ string) {
	rs, err := h.store.ListResources(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": rs})
}

func (h *Handler) addResource(w http.ResponseWriter, r *http.Request, uid, id, _, _ string) {
	if !h.writeLim.allow(uid) {
		tooMany(w)
		return
	}
	var in ResourceInput
	if !decode(w, r, &in) {
		return
	}
	in.Normalise()
	if f := in.Validate(); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.AddResource(r.Context(), id, uid, in) }); err != nil {
		fail(w, err)
		return
	}
	rs, err := h.store.ListResources(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{"items": rs})
}

func (h *Handler) deleteResource(w http.ResponseWriter, r *http.Request, uid, id, role, _ string) {
	rid, ok := idParam(w, r, "rid")
	if !ok {
		return
	}
	by, err := h.store.ResourceAdder(r.Context(), id, rid)
	if err != nil {
		fail(w, err)
		return
	}
	if !(isMod(role) || (by != nil && *by == uid)) {
		fail(w, ErrForbidden)
		return
	}
	if err := h.publish(id, func() (*Event, error) { return h.store.DeleteResource(r.Context(), id, rid) }); err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---- safety ----

func (h *Handler) report(w http.ResponseWriter, r *http.Request, uid, id, _, _ string) {
	if !h.writeLim.allow(uid) {
		tooMany(w)
		return
	}
	var in ReportInput
	if !decode(w, r, &in) {
		return
	}
	in.Normalise()
	if f := in.Validate(catalog.IsUUID); len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	if err := h.store.CreateReport(r.Context(), id, uid, in); err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, map[string]string{"status": "received"})
}

// listReports shows a room's reports to its owner and moderators. CampusOS has no platform-wide
// moderation team: reports reach the people who run the room, and that limit is documented.
func (h *Handler) listReports(w http.ResponseWriter, r *http.Request, _, id, role, _ string) {
	if !isMod(role) {
		fail(w, ErrForbidden)
		return
	}
	rs, err := h.store.ListReports(r.Context(), id)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": rs})
}

// ---- WebSocket ----

// Events upgrades to a read-only WebSocket. Authentication is a one-time ticket from
// POST /rooms/{id}/ticket (so the access token never appears in a URL). Optional ?after=N
// replays retained events with seq > N before live delivery.
func (h *Handler) Events(w http.ResponseWriter, r *http.Request) {
	roomID := chi.URLParam(r, "id")
	if !catalog.IsUUID(roomID) {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return
	}
	uid, ok := h.hub.RedeemTicket(r.URL.Query().Get("ticket"), roomID)
	if !ok {
		httpx.WriteError(w, httpx.Unauthorized("connection ticket is missing, expired or already used"))
		return
	}
	ctx := r.Context()
	if _, status, err := h.store.Membership(ctx, roomID, uid); err != nil || status == "" {
		httpx.WriteError(w, httpx.NotFound("not found"))
		return
	}
	after := int64(-1)
	if v := r.URL.Query().Get("after"); v != "" {
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n < 0 {
			httpx.WriteError(w, httpx.BadRequest("after must be a positive number"))
			return
		}
		after = n
	}
	blocked, err := h.store.BlockedSet(ctx, uid)
	if err != nil {
		httpx.WriteError(w, err)
		return
	}

	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.origins})
	if err != nil {
		return // Accept has already replied
	}
	ws.SetReadLimit(512)
	c := &conn{userID: uid, roomID: roomID, out: make(chan []byte, sendBuffer), blocked: blocked}
	c.close = func(code websocket.StatusCode, reason string) { _ = ws.Close(code, reason) }
	if !h.hub.add(c) {
		_ = ws.Close(websocket.StatusTryAgainLater, "too many connections")
		return
	}
	defer func() {
		h.hub.remove(c)
		h.hub.presence(roomID)
	}()
	rctx := ws.CloseRead(ctx) // clients never write; any data frame closes the socket
	h.hub.presence(roomID)

	if after >= 0 {
		evs, gap, err := h.store.EventsAfter(rctx, roomID, after)
		if err != nil {
			_ = ws.Close(websocket.StatusInternalError, "could not replay")
			return
		}
		if gap {
			_ = writeJSON(rctx, ws, Event{Type: "resync"})
		}
		for _, e := range evs {
			if e.SenderID != "" && blocked[e.SenderID] {
				continue
			}
			if err := writeJSON(rctx, ws, e); err != nil {
				return
			}
		}
	}
	if err := writeJSON(rctx, ws, Event{Type: "ready", At: h.now().UTC()}); err != nil {
		return
	}
	c.pump(rctx, ws)
	_ = ws.Close(websocket.StatusNormalClosure, "")
}
