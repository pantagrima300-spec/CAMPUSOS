package rooms

import (
	"math/rand"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

var t0 = time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)

func TestTimerLifecycle(t *testing.T) {
	cur := TimerRow{Phase: "focus", Status: "idle"}
	if v := cur.View(t0); v.Status != "idle" || v.RemainingSeconds != 0 || v.EndsAt != nil {
		t.Fatalf("idle view: %+v", v)
	}
	run, err := Apply(cur, TimerAction{Action: "start", Phase: "focus", Minutes: 25}, t0)
	if err != nil {
		t.Fatal(err)
	}
	if v := run.View(t0.Add(10 * time.Second)); v.Status != "running" || v.RemainingSeconds != 25*60-10 {
		t.Fatalf("running view: %+v", v)
	}
	// pause keeps exactly the remaining time, however long the pause lasts
	paused, err := Apply(run, TimerAction{Action: "pause"}, t0.Add(10*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	for _, later := range []time.Duration{time.Minute, time.Hour, 48 * time.Hour} {
		if v := paused.View(t0.Add(later)); v.Status != "paused" || v.RemainingSeconds != 25*60-10 {
			t.Fatalf("paused view after %v: %+v", later, v)
		}
	}
	resumeAt := t0.Add(time.Hour)
	again, err := Apply(paused, TimerAction{Action: "resume"}, resumeAt)
	if err != nil {
		t.Fatal(err)
	}
	if got := again.EndsAt.Sub(resumeAt); got != time.Duration(25*60-10)*time.Second {
		t.Fatalf("resume end offset %v", got)
	}
	// it finishes on its own, and a finished timer cannot be paused or resumed
	end := *again.EndsAt
	if v := again.View(end); v.Status != "finished" || v.RemainingSeconds != 0 {
		t.Fatalf("finished view: %+v", v)
	}
	if _, err := Apply(again, TimerAction{Action: "pause"}, end.Add(time.Second)); err == nil {
		t.Fatal("pausing a finished timer should fail")
	}
	if _, err := Apply(again, TimerAction{Action: "resume"}, end); err == nil {
		t.Fatal("resuming a running timer should fail")
	}
	if r, err := Apply(again, TimerAction{Action: "reset"}, end); err != nil || r.Status != "idle" || r.EndsAt != nil || r.RemainingSeconds != nil {
		t.Fatalf("reset: %+v %v", r, err)
	}
	// a new start works from any state and switches phase
	if r, err := Apply(paused, TimerAction{Action: "start", Phase: "break", Minutes: 5}, t0); err != nil || r.Phase != "break" || r.DurationSeconds != 300 {
		t.Fatalf("start from paused: %+v %v", r, err)
	}
	if _, err := Apply(cur, TimerAction{Action: "pause"}, t0); err == nil {
		t.Fatal("pausing an idle timer should fail")
	}
}

func TestTimerRemainingNeverNegativeOrGrows(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	for i := 0; i < 500; i++ {
		mins := 1 + rng.Intn(180)
		run, _ := Apply(TimerRow{Phase: "focus", Status: "idle"}, TimerAction{Action: "start", Phase: "focus", Minutes: mins}, t0)
		last := mins*60 + 1
		for step := 0; step < 20; step++ {
			at := t0.Add(time.Duration(rng.Intn(mins*60+600)) * time.Second)
			v := run.View(at)
			if v.RemainingSeconds < 0 || v.RemainingSeconds > mins*60 {
				t.Fatalf("remaining out of range: %+v", v)
			}
			_ = last
		}
		// pause then resume preserves remaining to the second regardless of the gap
		pauseAt := t0.Add(time.Duration(rng.Intn(mins*60)) * time.Second)
		before := run.View(pauseAt).RemainingSeconds
		if before == 0 {
			continue
		}
		p, err := Apply(run, TimerAction{Action: "pause"}, pauseAt)
		if err != nil {
			t.Fatal(err)
		}
		resumeAt := pauseAt.Add(time.Duration(rng.Intn(100000)) * time.Second)
		r, err := Apply(p, TimerAction{Action: "resume"}, resumeAt)
		if err != nil {
			t.Fatal(err)
		}
		if after := r.View(resumeAt).RemainingSeconds; after != before {
			t.Fatalf("pause/resume changed remaining %d -> %d", before, after)
		}
	}
}

func TestTimerActionValidation(t *testing.T) {
	bad := []TimerAction{{Action: "start", Phase: "focus", Minutes: 0}, {Action: "start", Phase: "focus", Minutes: 181}, {Action: "start", Phase: "nap", Minutes: 5}, {Action: "explode"}, {}}
	for _, a := range bad {
		if len(a.Validate()) == 0 {
			t.Errorf("expected %+v to be invalid", a)
		}
	}
	for _, a := range []TimerAction{{Action: "start", Phase: "break", Minutes: 5}, {Action: "pause"}, {Action: "resume"}, {Action: "reset"}} {
		if f := a.Validate(); len(f) != 0 {
			t.Errorf("%+v rejected: %v", a, f)
		}
	}
}

func TestInviteCodes(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		c := NewInviteCode()
		if !ValidInvite(c) {
			t.Fatalf("generated code is not valid: %q", c)
		}
		if seen[c] {
			t.Fatalf("duplicate code %q in 2000 draws", c)
		}
		seen[c] = true
	}
	if got := NormaliseInvite(" abcd-efgh jk "); got != "ABCDEFGHJK" {
		t.Fatalf("normalise: %q", got)
	}
	for _, c := range []string{"", "SHORT", "ABCDEFGHJ0", "ABCDEFGHIJ", strings.Repeat("A", 11)} {
		if ValidInvite(c) {
			t.Errorf("%q should be invalid", c)
		}
	}
}

func TestResourceURLValidation(t *testing.T) {
	ok := []string{"https://example.com/notes.pdf", "http://example.com", "https://example.com/a?b=c#d"}
	for _, u := range ok {
		if f := (ResourceInput{Title: "Notes", URL: u}).Validate(); len(f) != 0 {
			t.Errorf("%q rejected: %v", u, f)
		}
	}
	bad := []string{"", "javascript:alert(1)", "data:text/html,hi", "file:///etc/passwd", "ftp://example.com", "//example.com", "https://", "https://user:pw@example.com", "example.com", "https://" + strings.Repeat("a", 2100)}
	for _, u := range bad {
		if f := (ResourceInput{Title: "x", URL: u}).Validate(); f["url"] == "" {
			t.Errorf("%q should be rejected", u)
		}
	}
	blank := ResourceInput{Title: "  ", URL: " https://example.com "}
	blank.Normalise()
	if f := blank.Validate(); f["title"] == "" || f["url"] != "" {
		t.Errorf("blank title should be rejected and the url trimmed: %v", f)
	}
}

func TestRoomAndReportValidation(t *testing.T) {
	in := RoomInput{Title: "  Algo   night ", Goal: " finish  unit 2 "}
	in.Normalise()
	if in.Title != "Algo night" || in.Goal != "finish unit 2" || in.Visibility != "private" {
		t.Fatalf("normalise: %+v", in)
	}
	if f := in.Validate(); len(f) != 0 {
		t.Fatal(f)
	}
	if f := (RoomInput{Title: "", Visibility: "public"}).Validate(); f["title"] == "" || f["visibility"] == "" {
		t.Fatalf("expected title and visibility errors: %v", f)
	}
	if f := (RoomInput{Title: strings.Repeat("é", 101), Visibility: "private"}).Validate(); f["title"] == "" {
		t.Fatal("101 runes should be too long")
	}
	isUUID := func(s string) bool { return len(s) == 36 }
	id := "11111111-1111-4111-8111-111111111111"
	if f := (ReportInput{TargetType: "message", Reason: "spam"}).Validate(isUUID); f["target_id"] == "" {
		t.Fatal("message report needs a target")
	}
	if f := (ReportInput{TargetType: "room", Reason: "spam"}).Validate(isUUID); len(f) != 0 {
		t.Fatal(f)
	}
	if f := (ReportInput{TargetType: "user", TargetID: &id, Reason: ""}).Validate(isUUID); f["reason"] == "" {
		t.Fatal("reason required")
	}
}

func newConn(h *Hub, user, room string) (*conn, *atomic.Int32) {
	closed := new(atomic.Int32)
	c := &conn{userID: user, roomID: room, out: make(chan []byte, 2), blocked: map[string]bool{}}
	c.close = func(websocket.StatusCode, string) { closed.Add(1) }
	return c, closed
}

func TestHubTicketsAreSingleUseExpiringAndRoomBound(t *testing.T) {
	h := NewHub()
	now := t0
	h.now = func() time.Time { return now }
	tk := h.IssueTicket("u1", "r1")
	if _, ok := h.RedeemTicket(tk, "r2"); ok {
		t.Fatal("ticket must not work for another room")
	}
	if _, ok := h.RedeemTicket(tk, "r1"); ok {
		t.Fatal("a ticket that failed once is gone (single use)")
	}
	tk = h.IssueTicket("u1", "r1")
	if u, ok := h.RedeemTicket(tk, "r1"); !ok || u != "u1" {
		t.Fatal("valid ticket should redeem")
	}
	if _, ok := h.RedeemTicket(tk, "r1"); ok {
		t.Fatal("ticket reuse must fail")
	}
	tk = h.IssueTicket("u1", "r1")
	now = now.Add(ticketTTL + time.Second)
	if _, ok := h.RedeemTicket(tk, "r1"); ok {
		t.Fatal("expired ticket must fail")
	}
	if _, ok := h.RedeemTicket("nonsense", "r1"); ok {
		t.Fatal("unknown ticket must fail")
	}
}

func TestHubBroadcastIsolationBlocksAndSlowConsumers(t *testing.T) {
	h := NewHub()
	a, _ := newConn(h, "a", "room1")
	b, _ := newConn(h, "b", "room1")
	other, _ := newConn(h, "c", "room2")
	b.blocked["a"] = true
	for _, c := range []*conn{a, b, other} {
		if !h.add(c) {
			t.Fatal("add failed")
		}
	}
	h.broadcast("room1", Event{Seq: 1, Type: "message.created", SenderID: "a"})
	h.broadcast("room1", Event{Seq: 2, Type: "tasks.changed"})
	if len(a.out) != 2 {
		t.Fatalf("a got %d events", len(a.out))
	}
	if len(b.out) != 1 {
		t.Fatalf("b blocked a, so it should only get the task event; got %d", len(b.out))
	}
	if len(other.out) != 0 {
		t.Fatal("events leaked into another room")
	}
	// unblocking applies to live connections
	h.SetBlocked("b", "a", false)
	h.broadcast("room1", Event{Seq: 3, Type: "message.created", SenderID: "a"})
	if len(b.out) != 2 {
		t.Fatal("unblock did not apply")
	}
	// a consumer that never reads is dropped rather than blocking everyone else
	slow, closed := newConn(h, "s", "room1")
	h.add(slow)
	for i := 0; i < 5; i++ {
		h.broadcast("room1", Event{Seq: int64(10 + i), Type: "tasks.changed"})
	}
	time.Sleep(50 * time.Millisecond)
	if closed.Load() == 0 {
		t.Fatal("slow consumer was not closed")
	}
}

func TestHubKickOnlineAndConnectionCap(t *testing.T) {
	h := NewHub()
	var conns []*conn
	for i := 0; i < maxConnsInRoom; i++ {
		c, _ := newConn(h, "a", "room1")
		if !h.add(c) {
			t.Fatalf("connection %d refused", i)
		}
		conns = append(conns, c)
	}
	extra, _ := newConn(h, "a", "room1")
	if h.add(extra) {
		t.Fatal("per-user connection cap not enforced")
	}
	if other, _ := newConn(h, "b", "room1"); !h.add(other) {
		t.Fatal("another user should not be affected by a's cap")
	}
	on := h.Online("room1")
	if !on["a"] || !on["b"] || on["c"] {
		t.Fatalf("online: %v", on)
	}
	var closedCount atomic.Int32
	for _, c := range conns {
		c.close = func(websocket.StatusCode, string) { closedCount.Add(1) }
	}
	h.Kick("room1", "a", "removed")
	if int(closedCount.Load()) != maxConnsInRoom {
		t.Fatalf("kick closed %d connections", closedCount.Load())
	}
	for _, c := range conns {
		h.remove(c)
	}
	if h.Online("room1")["a"] {
		t.Fatal("a should be offline after removal")
	}
}

func TestHubSerialisesPerRoom(t *testing.T) {
	h := NewHub()
	c, _ := newConn(h, "a", "room1")
	c.out = make(chan []byte, 100)
	h.add(c)
	var wg sync.WaitGroup
	var mu sync.Mutex
	next := int64(0)
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = h.Serialise("room1", func() (*Event, error) {
				mu.Lock()
				next++
				n := next
				mu.Unlock()
				return &Event{Seq: n, Type: "tasks.changed"}, nil
			})
		}()
	}
	wg.Wait()
	var prev int64
	for len(c.out) > 0 {
		raw := <-c.out
		var seq int64
		for _, ch := range string(raw[strings.Index(string(raw), `"seq":`)+6:]) {
			if ch < '0' || ch > '9' {
				break
			}
			seq = seq*10 + int64(ch-'0')
		}
		if seq != prev+1 {
			t.Fatalf("events delivered out of order: %d after %d", seq, prev)
		}
		prev = seq
	}
	if prev != 50 {
		t.Fatalf("delivered %d of 50", prev)
	}
}
