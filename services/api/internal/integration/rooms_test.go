package integration

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/AgrimaPant/campusos/services/api/internal/config"
	"github.com/AgrimaPant/campusos/services/api/internal/database"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/auth"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/catalog"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/health"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/profile"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/rooms"
	"github.com/AgrimaPant/campusos/services/api/internal/server"
	"github.com/AgrimaPant/campusos/services/api/migrations"
)

// wsClient reads a room socket into a channel so tests can wait for specific events.
type wsClient struct {
	conn   *websocket.Conn
	events chan map[string]any
	closed chan struct{}
}

func dialRoom(t *testing.T, ts *httptest.Server, c client, tok, roomID string, after string) (*wsClient, error) {
	t.Helper()
	code, tk := c.do("POST", "/rooms/"+roomID+"/ticket", tok, nil)
	if code != 200 {
		return nil, fmt.Errorf("ticket: %d %v", code, tk)
	}
	return dialWithTicket(t, ts, roomID, str(tk, "ticket"), after)
}

func dialWithTicket(t *testing.T, ts *httptest.Server, roomID, ticket, after string) (*wsClient, error) {
	t.Helper()
	u := "ws" + strings.TrimPrefix(ts.URL, "http") + "/api/v1/rooms/" + roomID + "/events?ticket=" + ticket
	if after != "" {
		u += "&after=" + after
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, u, nil)
	if err != nil {
		return nil, err
	}
	w := &wsClient{conn: conn, events: make(chan map[string]any, 1024), closed: make(chan struct{})}
	go func() {
		defer close(w.closed)
		for {
			_, data, err := conn.Read(context.Background())
			if err != nil {
				return
			}
			var m map[string]any
			_ = json.Unmarshal(data, &m)
			w.events <- m
		}
	}()
	t.Cleanup(func() { _ = conn.CloseNow() })
	return w, nil
}

// next returns the next event of the given type, skipping presence noise and earlier events.
func (w *wsClient) next(t *testing.T, typ string) map[string]any {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-w.events:
			if e["type"] == typ {
				return e
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %q event", typ)
		case <-w.closed:
			t.Fatalf("socket closed while waiting for %q event", typ)
		}
	}
}

// until reads events until one of typ arrives and returns everything seen before it (excluding presence).
func (w *wsClient) until(t *testing.T, typ string) (before []string, got map[string]any) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for {
		select {
		case e := <-w.events:
			if e["type"] == typ {
				return before, e
			}
			if e["type"] != "presence.changed" {
				before = append(before, fmt.Sprint(e["type"]))
			}
		case <-deadline:
			t.Fatalf("timed out waiting for %q (saw %v)", typ, before)
		}
	}
}

func (w *wsClient) waitClosed(t *testing.T) {
	t.Helper()
	select {
	case <-w.closed:
	case <-time.After(5 * time.Second):
		t.Fatal("socket was not closed")
	}
}

func TestRoomsEndToEnd(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping PostgreSQL integration test")
	}
	ctx := context.Background()
	pool, err := database.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if _, err := database.Migrate(ctx, pool, migrations.FS); err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	svc, err := auth.NewService(auth.NewPGStore(pool, log), auth.NewTokenIssuer([]byte("integration-test-secret-0123456789"), time.Minute), time.Minute, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{RateLimitRPS: 1000, RateLimitBurst: 1000, AuthRateLimitRPS: 1000, AuthRateLimitBurst: 1000}
	ts := httptest.NewServer(server.NewRouter(cfg, log, server.Modules{
		Health:  health.New(pool, "it"),
		Auth:    auth.NewHandler(svc, false),
		Catalog: catalog.NewHandler(catalog.NewPGStore(pool)),
		Profile: profile.NewHandler(profile.NewPGStore(pool)),
		Rooms:   rooms.NewHandler(rooms.NewPGStore(pool), rooms.NewHub(), log, []string{"http://localhost:5173"}),
	}))
	defer ts.Close()
	c := client{t: t, base: ts.URL + "/api/v1"}

	suffix := fmt.Sprintf("%d", time.Now().UnixNano())
	emails := map[string]string{}
	toks := map[string]string{}
	ids := map[string]string{}
	var all []any
	for _, n := range []string{"alice", "bob", "carol", "dave", "erin", "frank"} {
		emails[n] = n + "-room-" + suffix + "@example.com"
		all = append(all, emails[n])
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(ctx, `DELETE FROM study_rooms WHERE owner_id IN (SELECT id FROM users WHERE email LIKE $1)`, "%-room-"+suffix+"@example.com")
		_, _ = pool.Exec(ctx, `DELETE FROM users WHERE email LIKE $1`, "%-room-"+suffix+"@example.com")
		_, _ = pool.Exec(ctx, `DELETE FROM universities WHERE slug LIKE $1`, "%rooms-uni-"+suffix+"%")
	})
	for n, e := range emails {
		code, r := c.do("POST", "/auth/register", "", map[string]any{"email": e, "password": "a-long-enough-password", "display_name": strings.ToUpper(n[:1]) + n[1:]})
		if code != 201 {
			t.Fatalf("register %s: %d %v", n, code, r)
		}
		toks[n] = str(r, "access_token")
		ids[n] = str(r, "user", "id")
	}
	_ = all
	call := func(want int, method, path, who string, body any) map[string]any {
		t.Helper()
		code, out := c.do(method, path, toks[who], body)
		if code != want {
			t.Fatalf("%s %s as %s: got %d, want %d: %v", method, path, who, code, want, out)
		}
		return out
	}

	// --- authentication is required everywhere; the socket needs a ticket ---
	for _, p := range []string{"/rooms", "/rooms/discover", "/blocks"} {
		call(401, "GET", p, "", nil)
	}
	call(401, "POST", "/rooms", "", map[string]any{"title": "x"})
	if _, err := dialWithTicket(t, ts, "11111111-1111-4111-8111-111111111111", "bogus", ""); err == nil || !strings.Contains(err.Error(), "401") {
		t.Fatalf("a socket without a valid ticket must be refused with 401, got %v", err)
	}

	// --- two universities: Alice, Bob, Erin, Frank, Dave share one; Carol is elsewhere ---
	_, u1 := c.do("POST", "/universities", toks["alice"], map[string]any{"name": "Rooms Uni " + suffix})
	_, u2 := c.do("POST", "/universities", toks["carol"], map[string]any{"name": "Rooms Uni " + suffix + " Other"})
	for n, u := range map[string]map[string]any{"alice": u1, "bob": u1, "erin": u1, "frank": u1, "dave": u1, "carol": u2} {
		call(200, "PUT", "/me/workspace", n, map[string]any{"university_id": str(u, "id"), "semester": 4, "academic_year": "2025-26"})
	}

	// --- create: validation, defaults, private invite room ---
	call(422, "POST", "/rooms", "alice", map[string]any{"title": " ", "visibility": "private"})
	call(422, "POST", "/rooms", "alice", map[string]any{"title": "x", "visibility": "public"})
	call(400, "POST", "/rooms", "alice", map[string]any{"title": "x", "owner_id": ids["bob"]})
	priv := call(201, "POST", "/rooms", "alice", map[string]any{"title": "Private cram", "goal": "Finish unit 3", "subject_label": "Algorithms"})
	if priv["visibility"] != "private" || priv["my_role"] != "owner" || priv["member_count"] != 1.0 {
		t.Fatalf("private room: %v", priv)
	}
	privID, code := str(priv, "id"), str(priv, "invite_code")
	if len(code) != 10 {
		t.Fatalf("owner must see the invite code: %v", priv)
	}
	open := call(201, "POST", "/rooms", "alice", map[string]any{"title": "Open study table", "goal": "OS revision", "visibility": "discoverable"})
	openID := str(open, "id")

	// --- discovery is scoped to the university and hides private rooms ---
	found := func(who, q string) []string {
		var names []string
		for _, x := range list(call(200, "GET", "/rooms/discover?q="+q, who, nil)) {
			names = append(names, str(x.(map[string]any), "title"))
		}
		return names
	}
	if got := found("bob", ""); len(got) != 1 || got[0] != "Open study table" {
		t.Fatalf("bob should discover only the open room: %v", got)
	}
	if got := found("carol", ""); len(got) != 0 {
		t.Fatalf("carol is at another university: %v", got)
	}
	if got := found("bob", "nomatch"); len(got) != 0 {
		t.Fatalf("search: %v", got)
	}
	if got := found("bob", "%25"); len(got) != 0 {
		t.Fatalf("LIKE wildcards must be escaped: %v", got)
	}
	if got := found("alice", ""); len(got) != 0 {
		t.Fatalf("you do not discover rooms you are already in: %v", got)
	}
	call(404, "POST", "/rooms/"+openID+"/join", "carol", nil)  // wrong university
	call(404, "POST", "/rooms/"+privID+"/join", "bob", nil)    // private rooms are not joinable by id
	call(404, "GET", "/rooms/"+privID, "bob", nil)             // non-members cannot even see it exists
	call(404, "GET", "/rooms/"+privID+"/messages", "bob", nil) // nor read, post or list anything
	call(404, "POST", "/rooms/"+privID+"/messages", "bob", map[string]any{"content": "hi"})
	call(404, "GET", "/rooms/"+privID+"/tasks", "bob", nil)
	call(404, "POST", "/rooms/"+privID+"/ticket", "bob", nil)
	call(404, "GET", "/rooms/not-a-uuid", "alice", nil)

	// --- joining: by id (discoverable) and by invite code ---
	call(422, "POST", "/rooms/join", "bob", map[string]any{"invite_code": "short"})
	call(404, "POST", "/rooms/join", "bob", map[string]any{"invite_code": "ABCDEFGHJK"})
	bobJoin := call(200, "POST", "/rooms/"+openID+"/join", "bob", nil)
	if m := bobJoin["room"].(map[string]any); m["my_role"] != "member" || m["invite_code"] != nil || m["member_count"] != 2.0 {
		t.Fatalf("a plain member must not see the invite code: %v", m)
	}
	call(409, "POST", "/rooms/"+openID+"/join", "bob", nil)
	call(200, "POST", "/rooms/join", "bob", map[string]any{"invite_code": strings.ToLower(code[:5]) + "-" + code[5:]}) // sloppy paste still works
	call(200, "POST", "/rooms/join", "erin", map[string]any{"invite_code": code})
	call(200, "POST", "/rooms/"+openID+"/join", "erin", nil)
	call(200, "POST", "/rooms/"+openID+"/join", "dave", nil)
	if n := len(list(call(200, "GET", "/rooms", "bob", nil))); n != 2 {
		t.Fatalf("bob is in 2 rooms, saw %d", n)
	}
	if got := found("bob", ""); len(got) != 0 {
		t.Fatalf("joined rooms leave discovery: %v", got)
	}

	// --- realtime: tickets are single use, only members connect, events reach members ---
	_, tk := c.do("POST", "/rooms/"+openID+"/ticket", toks["bob"], nil)
	bob, err := dialWithTicket(t, ts, openID, str(tk, "ticket"), "")
	if err != nil {
		t.Fatal(err)
	}
	bob.next(t, "ready")
	if _, err := dialWithTicket(t, ts, openID, str(tk, "ticket"), ""); err == nil {
		t.Fatal("a ticket must work only once")
	}
	_, tkOther := c.do("POST", "/rooms/"+openID+"/ticket", toks["bob"], nil)
	if _, err := dialWithTicket(t, ts, privID, str(tkOther, "ticket"), ""); err == nil {
		t.Fatal("a ticket for one room must not open another")
	}
	call(404, "POST", "/rooms/"+openID+"/ticket", "carol", nil)

	// --- chat ---
	call(422, "POST", "/rooms/"+openID+"/messages", "alice", map[string]any{"content": "   "})
	call(422, "POST", "/rooms/"+openID+"/messages", "alice", map[string]any{"content": strings.Repeat("x", 2001)})
	m1 := call(201, "POST", "/rooms/"+openID+"/messages", "alice", map[string]any{"content": "  Welcome everyone  "})
	if m1["content"] != "Welcome everyone" || m1["sender_name"] != "Alice" {
		t.Fatalf("message: %v", m1)
	}
	ev := bob.next(t, "message.created")
	if p, _ := ev["payload"].(map[string]any); p["content"] != "Welcome everyone" || ev["seq"].(float64) < 1 {
		t.Fatalf("live event: %v", ev)
	}
	call(201, "POST", "/rooms/"+openID+"/messages", "bob", map[string]any{"content": "Hi!"})
	call(201, "POST", "/rooms/"+openID+"/messages", "bob", map[string]any{"content": "Second"})
	hist := list(call(200, "GET", "/rooms/"+openID+"/messages", "erin", nil))
	if len(hist) != 3 || hist[0].(map[string]any)["content"] != "Welcome everyone" || hist[2].(map[string]any)["content"] != "Second" {
		t.Fatalf("history order: %v", hist)
	}
	page := call(200, "GET", fmt.Sprintf("/rooms/%s/messages?limit=1&before_seq=%v", openID, hist[2].(map[string]any)["seq"]), "erin", nil)
	if l := list(page); len(l) != 1 || l[0].(map[string]any)["content"] != "Hi!" || page["has_more"] != true {
		t.Fatalf("pagination: %v", page)
	}
	call(400, "GET", "/rooms/"+openID+"/messages?limit=1000", "erin", nil)
	call(400, "GET", "/rooms/"+openID+"/messages?before_seq=abc", "erin", nil)
	call(403, "DELETE", "/rooms/"+openID+"/messages/"+str(hist[1].(map[string]any), "id"), "erin", nil)  // not hers
	call(204, "DELETE", "/rooms/"+openID+"/messages/"+str(hist[1].(map[string]any), "id"), "alice", nil) // moderator may
	bob.next(t, "message.deleted")                                                                       // everything above has now been delivered to bob

	// --- blocks: hide a student's chat from you only, live and in history ---
	call(404, "PUT", "/blocks/"+ids["carol"], "bob", nil) // you may only block people you share a room with
	call(404, "PUT", "/blocks/"+ids["alice"][:35]+"x", "bob", nil)
	call(422, "PUT", "/blocks/"+ids["bob"], "bob", nil) // not yourself
	call(204, "PUT", "/blocks/"+ids["alice"], "bob", nil)
	call(204, "PUT", "/blocks/"+ids["alice"], "bob", nil) // idempotent
	call(201, "POST", "/rooms/"+openID+"/messages", "alice", map[string]any{"content": "blocked chatter"})
	call(201, "POST", "/rooms/"+openID+"/tasks", "alice", map[string]any{"title": "Sentinel after chatter"})
	if seen, _ := bob.until(t, "tasks.changed"); contains(seen, "message.created") {
		t.Fatalf("bob received a message from someone he blocked: %v", seen)
	}
	for _, x := range list(call(200, "GET", "/rooms/"+openID+"/messages", "bob", nil)) {
		if strings.Contains(str(x.(map[string]any), "content"), "chatter") {
			t.Fatal("blocked sender's message appeared in history")
		}
	}
	found2 := false
	for _, x := range list(call(200, "GET", "/rooms/"+openID+"/messages", "erin", nil)) {
		found2 = found2 || strings.Contains(str(x.(map[string]any), "content"), "chatter")
	}
	if !found2 {
		t.Fatal("blocking must not hide the message from other students")
	}
	if l := list(call(200, "GET", "/blocks", "bob", nil)); len(l) != 1 {
		t.Fatalf("blocks list: %v", l)
	}
	call(204, "DELETE", "/blocks/"+ids["alice"], "bob", nil)

	// --- tasks and permissions ---
	call(422, "POST", "/rooms/"+openID+"/tasks", "bob", map[string]any{"title": ""})
	call(422, "POST", "/rooms/"+openID+"/tasks", "bob", map[string]any{"title": "x", "assigned_to": ids["carol"]}) // not a member
	bt := call(201, "POST", "/rooms/"+openID+"/tasks", "bob", map[string]any{"title": "Summarise chapter 4", "assigned_to": ids["alice"]})
	bobTask := str(bt, "id")
	if bt["assignee_name"] != "Alice" || bt["status"] != "todo" {
		t.Fatalf("task: %v", bt)
	}
	call(200, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "alice", map[string]any{"status": "done"}) // assignee ticks it off
	call(200, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "erin", map[string]any{"status": "todo"})  // any member may change status
	call(403, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "erin", map[string]any{"title": "Hijack"}) // but not rename
	call(403, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "erin", map[string]any{"assigned_to": ids["erin"]})
	call(200, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "bob", map[string]any{"title": "Summarise chapter 5"})
	call(422, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "bob", map[string]any{"status": "almost"})
	call(422, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "bob", map[string]any{"colour": "red"})
	call(422, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "bob", map[string]any{"assigned_to": ids["carol"]})
	un := call(200, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "bob", map[string]any{"assigned_to": nil})
	if un["assigned_to"] != nil {
		t.Fatalf("unassign: %v", un)
	}
	call(200, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "erin", map[string]any{"assigned_to": ids["erin"]}) // claim an unassigned task
	call(200, "PATCH", "/rooms/"+openID+"/tasks/"+bobTask, "erin", map[string]any{"assigned_to": nil})         // and drop it again
	call(403, "DELETE", "/rooms/"+openID+"/tasks/"+bobTask, "erin", nil)
	call(404, "PATCH", "/rooms/"+privID+"/tasks/"+bobTask, "alice", map[string]any{"status": "done"}) // a task id from another room
	call(204, "DELETE", "/rooms/"+openID+"/tasks/"+bobTask, "alice", nil)
	call(404, "DELETE", "/rooms/"+openID+"/tasks/"+bobTask, "alice", nil)

	// --- resources: only http(s) links ---
	for _, u := range []string{"javascript:alert(1)", "data:text/html,x", "file:///etc/passwd", "ftp://x.test/a", ""} {
		call(422, "POST", "/rooms/"+openID+"/resources", "bob", map[string]any{"title": "Bad", "url": u})
	}
	call(201, "POST", "/rooms/"+openID+"/resources", "bob", map[string]any{"title": "Lecture notes", "url": "https://example.com/notes.pdf"})
	res := list(call(200, "GET", "/rooms/"+openID+"/resources", "erin", nil))
	if len(res) != 1 || res[0].(map[string]any)["added_by_name"] != "Bob" {
		t.Fatalf("resources: %v", res)
	}
	rid := str(res[0].(map[string]any), "id")
	call(403, "DELETE", "/rooms/"+openID+"/resources/"+rid, "erin", nil)
	call(204, "DELETE", "/rooms/"+openID+"/resources/"+rid, "bob", nil)

	// --- the shared timer: server-authoritative, moderators control it ---
	call(403, "POST", "/rooms/"+openID+"/timer", "bob", map[string]any{"action": "start", "phase": "focus", "minutes": 25})
	call(422, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "start", "phase": "focus", "minutes": 0})
	call(422, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "start", "phase": "focus", "minutes": 500})
	call(409, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "pause"})
	started := call(200, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "start", "phase": "focus", "minutes": 25})
	if started["status"] != "running" || started["remaining_seconds"].(float64) < 1495 || started["server_time"] == nil || started["ends_at"] == nil {
		t.Fatalf("started: %v", started)
	}
	tev := bob.next(t, "timer.updated")
	if p, _ := tev["payload"].(map[string]any); p["status"] != "running" || p["ends_at"] != started["ends_at"] {
		t.Fatalf("every connected client must get the same ends_at: %v vs %v", p, started)
	}
	if g := call(200, "GET", "/rooms/"+openID+"/timer", "erin", nil); g["ends_at"] != started["ends_at"] {
		t.Fatalf("members must read the same deadline: %v", g)
	}
	paused := call(200, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "pause"})
	if paused["status"] != "paused" || paused["ends_at"] != nil {
		t.Fatalf("paused: %v", paused)
	}
	time.Sleep(1200 * time.Millisecond)
	if g := call(200, "GET", "/rooms/"+openID+"/timer", "bob", nil); g["remaining_seconds"] != paused["remaining_seconds"] {
		t.Fatalf("a paused timer must not drift: %v vs %v", g, paused)
	}
	call(200, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "resume"})
	call(409, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "resume"})
	if d := call(200, "GET", "/rooms/"+openID, "bob", nil); d["timer"].(map[string]any)["status"] != "running" {
		t.Fatalf("room detail carries the timer: %v", d["timer"])
	}
	call(200, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "start", "phase": "break", "minutes": 1})
	if r := call(200, "POST", "/rooms/"+openID+"/timer", "alice", map[string]any{"action": "reset"}); r["status"] != "idle" {
		t.Fatalf("reset: %v", r)
	}

	// --- presence ---
	d := call(200, "GET", "/rooms/"+openID, "alice", nil)
	online := map[string]bool{}
	for _, m := range d["members"].([]any) {
		mm := m.(map[string]any)
		online[mm["display_name"].(string)] = mm["online"] == true
	}
	if !online["Bob"] || online["Erin"] {
		t.Fatalf("presence: %v", online)
	}

	// --- roles and moderation ---
	call(403, "PATCH", "/rooms/"+openID+"/members/"+ids["erin"], "bob", map[string]any{"role": "moderator"}) // only the owner promotes
	call(422, "PATCH", "/rooms/"+openID+"/members/"+ids["erin"], "alice", map[string]any{"role": "owner"})
	call(204, "PATCH", "/rooms/"+openID+"/members/"+ids["bob"], "alice", map[string]any{"role": "moderator"})
	call(204, "PATCH", "/rooms/"+openID+"/members/"+ids["dave"], "alice", map[string]any{"role": "moderator"})
	call(422, "PATCH", "/rooms/"+openID+"/members/"+ids["alice"], "alice", map[string]any{"role": "member"}) // the owner's role is fixed
	if g := call(200, "GET", "/rooms/"+openID, "bob", nil); g["room"].(map[string]any)["invite_code"] == nil {
		t.Fatal("moderators see the invite code")
	}
	call(200, "POST", "/rooms/"+openID+"/timer", "bob", map[string]any{"action": "start", "phase": "focus", "minutes": 5}) // now allowed
	newCode := str(call(200, "POST", "/rooms/"+openID+"/invite-code", "bob", nil), "invite_code")
	if len(newCode) != 10 || newCode == str(open, "invite_code") {
		t.Fatalf("regenerated code: %q", newCode)
	}
	call(403, "POST", "/rooms/"+openID+"/invite-code", "erin", nil)
	call(403, "PUT", "/rooms/"+openID, "erin", map[string]any{"title": "Mine now", "visibility": "discoverable"})
	call(403, "PUT", "/rooms/"+openID, "bob", map[string]any{"title": "Open study table", "visibility": "private"}) // only the owner changes visibility
	call(200, "PUT", "/rooms/"+openID, "bob", map[string]any{"title": "Open study table (OS)", "goal": "OS revision", "visibility": "discoverable"})

	call(422, "DELETE", "/rooms/"+openID+"/members/"+ids["alice"], "bob", nil)   // nobody removes the owner
	call(403, "DELETE", "/rooms/"+openID+"/members/"+ids["bob"], "bob", nil)     // use leave instead
	call(422, "DELETE", "/rooms/"+openID+"/members/"+ids["dave"], "bob", nil)    // a moderator cannot remove another moderator
	call(403, "DELETE", "/rooms/"+openID+"/members/"+ids["bob"], "erin", nil)    // members cannot remove anyone
	call(422, "DELETE", "/rooms/"+openID+"/members/"+ids["carol"], "alice", nil) // not in this room

	call(403, "POST", "/rooms/"+openID+"/close", "bob", nil) // only the owner closes a room

	// --- reports go to the room's moderators ---
	hist = list(call(200, "GET", "/rooms/"+openID+"/messages", "erin", nil))
	msgID := str(hist[0].(map[string]any), "id")
	call(422, "POST", "/rooms/"+openID+"/reports", "erin", map[string]any{"target_type": "message", "target_id": msgID, "reason": ""})
	call(422, "POST", "/rooms/"+openID+"/reports", "erin", map[string]any{"target_type": "message", "reason": "rude"})
	call(422, "POST", "/rooms/"+openID+"/reports", "erin", map[string]any{"target_type": "message", "target_id": "11111111-1111-4111-8111-111111111111", "reason": "rude"})
	call(422, "POST", "/rooms/"+openID+"/reports", "erin", map[string]any{"target_type": "user", "target_id": ids["carol"], "reason": "rude"})
	call(201, "POST", "/rooms/"+openID+"/reports", "erin", map[string]any{"target_type": "message", "target_id": msgID, "reason": "Off-topic spam"})
	call(201, "POST", "/rooms/"+openID+"/reports", "erin", map[string]any{"target_type": "user", "target_id": ids["dave"], "reason": "Posting links I did not ask for"})
	call(403, "GET", "/rooms/"+openID+"/reports", "erin", nil)
	if rep := list(call(200, "GET", "/rooms/"+openID+"/reports", "alice", nil)); len(rep) != 2 || rep[0].(map[string]any)["reporter_name"] != "Erin" {
		t.Fatalf("reports: %v", rep)
	}
	call(404, "GET", "/rooms/"+privID+"/reports", "carol", nil)
	call(403, "GET", "/rooms/"+privID+"/reports", "bob", nil)

	// --- reconnecting clients replay what they missed, in order ---
	seqBefore := int64(call(200, "GET", "/rooms/"+openID, "alice", nil)["room"].(map[string]any)["last_seq"].(float64))
	call(201, "POST", "/rooms/"+openID+"/tasks", "alice", map[string]any{"title": "Replay me"})
	call(201, "POST", "/rooms/"+openID+"/resources", "alice", map[string]any{"title": "Replay link", "url": "https://example.com/r"})
	call(201, "POST", "/rooms/"+openID+"/messages", "alice", map[string]any{"content": "Replay chat"})
	bob2, err := dialRoom(t, ts, c, toks["bob"], openID, fmt.Sprint(seqBefore))
	if err != nil {
		t.Fatal(err)
	}
	replayed, _ := bob2.until(t, "ready")
	if fmt.Sprint(replayed) != "[tasks.changed resources.changed message.created]" {
		t.Fatalf("replay should be exactly the three missed events in order, got %v", replayed)
	}

	// --- removing a member ends their access immediately ---
	erin, err := dialRoom(t, ts, c, toks["erin"], openID, "")
	if err != nil {
		t.Fatal(err)
	}
	erin.next(t, "ready")
	call(204, "DELETE", "/rooms/"+openID+"/members/"+ids["erin"], "bob", nil)
	erin.waitClosed(t)
	call(404, "GET", "/rooms/"+openID, "erin", nil)
	call(404, "POST", "/rooms/"+openID+"/messages", "erin", map[string]any{"content": "still here?"})
	call(404, "POST", "/rooms/"+openID+"/ticket", "erin", nil)
	call(403, "POST", "/rooms/"+openID+"/join", "erin", nil)
	call(403, "POST", "/rooms/join", "erin", map[string]any{"invite_code": newCode})
	if got := found("erin", ""); len(got) != 0 {
		t.Fatalf("a removed student no longer discovers the room: %v", got)
	}
	call(409, "POST", "/rooms/"+openID+"/leave", "alice", nil) // the owner closes instead of leaving
	call(204, "POST", "/rooms/"+openID+"/leave", "dave", nil)
	call(404, "GET", "/rooms/"+openID, "dave", nil)
	call(200, "POST", "/rooms/"+openID+"/join", "dave", nil) // leaving is not a ban

	// --- tickets are checked against live membership ---
	_, tkB := c.do("POST", "/rooms/"+openID+"/ticket", toks["bob"], nil)
	call(204, "POST", "/rooms/"+openID+"/leave", "bob", nil)
	if _, err := dialWithTicket(t, ts, openID, str(tkB, "ticket"), ""); err == nil {
		t.Fatal("a ticket must not outlive membership")
	}
	bob.waitClosed(t)

	// --- limits, owner blocks, rate limits and closing ---
	room3 := call(201, "POST", "/rooms", "alice", map[string]any{"title": "Third", "visibility": "discoverable"})
	r3 := str(room3, "id")
	var last int
	for i := 0; i < 9; i++ {
		code, _ := c.do("POST", "/rooms", toks["alice"], map[string]any{"title": fmt.Sprintf("Filler %d", i)})
		last = code
		if code == 409 {
			break
		}
	}
	if last != 409 {
		t.Fatal("an owner can only run 10 open rooms at once")
	}

	call(200, "POST", "/rooms/"+r3+"/join", "frank", nil)
	var ok201, limited int
	for i := 0; i < 9; i++ {
		code, _ := c.do("POST", "/rooms/"+r3+"/messages", toks["frank"], map[string]any{"content": fmt.Sprintf("spam %d", i)})
		switch code {
		case 201:
			ok201++
		case 429:
			limited++
		}
	}
	if ok201 < 5 || limited == 0 {
		t.Fatalf("chat must be rate limited per user: %d accepted, %d refused", ok201, limited)
	}
	call(204, "PUT", "/blocks/"+ids["frank"], "alice", nil)
	call(204, "POST", "/rooms/"+r3+"/leave", "frank", nil)
	call(404, "POST", "/rooms/"+r3+"/join", "frank", nil) // the owner blocked him: the room looks like it does not exist
	if got := found("frank", ""); contains(got, "Third") {
		t.Fatalf("an owner's block hides their rooms from the blocked student: %v", got)
	}

	call(204, "POST", "/rooms/"+r3+"/close", "alice", nil)
	call(409, "POST", "/rooms/"+r3+"/messages", "alice", map[string]any{"content": "after close"})
	call(409, "POST", "/rooms/"+r3+"/tasks", "alice", map[string]any{"title": "after close"})
	call(409, "POST", "/rooms/"+r3+"/timer", "alice", map[string]any{"action": "start", "phase": "focus", "minutes": 5})
	if d := call(200, "GET", "/rooms/"+r3, "alice", nil); d["room"].(map[string]any)["status"] != "closed" {
		t.Fatalf("closed: %v", d)
	}
	call(200, "GET", "/rooms/"+r3+"/messages", "alice", nil) // history stays readable
	if got := found("bob", ""); contains(got, "Third") {
		t.Fatalf("closed rooms are not discoverable: %v", got)
	}

	// --- the event log keeps only the most recent events; old clients are told to reload ---
	room4 := str(call(201, "POST", "/rooms", "carol", map[string]any{"title": "Carol's room"}), "id")
	for i := 0; i < rooms.EventRetention+10; i++ {
		code, _ := c.do("POST", "/rooms/"+room4+"/timer", toks["carol"], map[string]any{"action": "reset"})
		if code != 200 {
			t.Fatalf("reset %d: %d", i, code)
		}
	}
	old, err := dialRoom(t, ts, c, toks["carol"], room4, "1")
	if err != nil {
		t.Fatal(err)
	}
	if before, _ := old.until(t, "ready"); len(before) != 1 || before[0] != "resync" {
		t.Fatalf("a client further behind than the retained log must be told to resync, got %v", before)
	}

	// --- audit trail for moderation ---
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM audit_log WHERE action LIKE 'room.%' AND (action LIKE '%'||$1||'%' OR action LIKE '%'||$2||'%')`, openID, r3).Scan(&n); err != nil || n < 4 {
		t.Fatalf("expected moderation actions in the audit log, found %d (%v)", n, err)
	}
	// deleting a student removes their rooms and memberships
	if _, err := pool.Exec(ctx, `DELETE FROM users WHERE id = $1`, ids["carol"]); err != nil {
		t.Fatal(err)
	}
	var left int
	_ = pool.QueryRow(ctx, `SELECT count(*) FROM study_rooms WHERE id = $1`, room4).Scan(&left)
	if left != 0 {
		t.Fatal("rooms must be deleted with their owner")
	}
}

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
}
