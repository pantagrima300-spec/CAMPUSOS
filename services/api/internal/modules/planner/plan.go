package planner

import (
	"net/http"
	"sort"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

type planParams struct {
	weekStart time.Time
	today     time.Time // local date of the student
	nowMin    int       // local minutes since midnight
}

// parsePlanParams reads week_start (YYYY-MM-DD) and now_local (YYYY-MM-DDTHH:MM, the student's wall clock).
func parsePlanParams(w http.ResponseWriter, weekStart, nowLocal string) (planParams, bool) {
	var p planParams
	ws, err := time.Parse("2006-01-02", weekStart)
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"week_start": "use the format YYYY-MM-DD"}))
		return p, false
	}
	nl, err := time.Parse("2006-01-02T15:04", nowLocal)
	if err != nil {
		httpx.WriteError(w, httpx.Validation(map[string]string{"now_local": "use the format YYYY-MM-DDTHH:MM"}))
		return p, false
	}
	p.weekStart = ws
	p.today = time.Date(nl.Year(), nl.Month(), nl.Day(), 0, 0, 0, 0, time.UTC)
	p.nowMin = nl.Hour()*60 + nl.Minute()
	if ws.Before(p.today.AddDate(0, 0, -7)) || ws.After(p.today.AddDate(0, 0, 90)) {
		httpx.WriteError(w, httpx.Validation(map[string]string{"week_start": "choose a week within the last week or the next 90 days"}))
		return p, false
	}
	return p, true
}

func (p planParams) end() time.Time { return p.weekStart.AddDate(0, 0, 7) }

const fmtDate = "2006-01-02"

func (h *Handler) getPlan(w http.ResponseWriter, r *http.Request, uid string) {
	p, ok := parsePlanParams(w, r.URL.Query().Get("week_start"), r.URL.Query().Get("now_local"))
	if !ok {
		return
	}
	view, err := h.buildView(r, uid, p, nil)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}

// buildView assembles sessions and the explicit list of work that is not scheduled.
// reasons, when given (just after generation), explains each unscheduled topic precisely.
func (h *Handler) buildView(r *http.Request, uid string, p planParams, reasons map[string]string) (PlanView, error) {
	ctx := r.Context()
	start, end := p.weekStart.Format(fmtDate), p.end().Format(fmtDate)
	sessions, err := h.store.SessionsInRange(ctx, uid, start, end)
	if err != nil {
		return PlanView{}, err
	}
	states, err := h.store.TopicStates(ctx, uid, "", start, end)
	if err != nil {
		return PlanView{}, err
	}
	_, configured, err := h.store.GetSettings(ctx, uid)
	if err != nil {
		return PlanView{}, err
	}
	now := h.now().UTC()
	type row struct {
		t    TopicState
		left int
		pri  float64
	}
	var rows []row
	for _, t := range states {
		if t.Status == "done" {
			continue
		}
		left := t.EstimatedMinutes - t.StudiedMinutes - t.PlannedInRange - t.PlannedOutside
		if left > 0 {
			rows = append(rows, row{t, left, Score(h.scoreInput(t, now), now, h.weights).Score})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].pri > rows[j].pri })
	view := PlanView{WeekStart: start, Sessions: sessions, NeedsAvailability: !configured, Unscheduled: []UnscheduledTopic{}, Weights: h.weightsMap()}
	if view.Sessions == nil {
		view.Sessions = []Session{}
	}
	for _, x := range rows {
		reason := reasons[x.t.ID]
		switch {
		case !configured:
			reason = "set your weekly availability first"
		case reason == "":
			reason = "not scheduled yet: generate the plan, or it did not fit in the free time"
		}
		view.Unscheduled = append(view.Unscheduled, UnscheduledTopic{TopicID: x.t.ID, Title: x.t.Title, SubjectName: x.t.SubjectName, RemainingMinutes: x.left, Reason: reason})
	}
	return view, nil
}

func (h *Handler) generate(w http.ResponseWriter, r *http.Request, uid string) {
	var in struct {
		WeekStart string `json:"week_start"`
		NowLocal  string `json:"now_local"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	p, ok := parsePlanParams(w, in.WeekStart, in.NowLocal)
	if !ok {
		return
	}
	ctx := r.Context()
	cfg, configured, err := h.store.GetSettings(ctx, uid)
	if err != nil {
		fail(w, err)
		return
	}
	if !configured || len(cfg.Windows) == 0 {
		view, err := h.buildView(r, uid, p, nil)
		if err != nil {
			fail(w, err)
			return
		}
		view.NeedsAvailability = true
		httpx.WriteJSON(w, http.StatusOK, view)
		return
	}

	start, end := p.weekStart.Format(fmtDate), p.end().Format(fmtDate)
	states, err := h.store.TopicStates(ctx, uid, "", start, end)
	if err != nil {
		fail(w, err)
		return
	}
	classes, err := h.store.ClassIntervals(ctx, uid)
	if err != nil {
		fail(w, err)
		return
	}
	existing, err := h.store.SessionsInRange(ctx, uid, start, end)
	if err != nil {
		fail(w, err)
		return
	}

	windows := map[int][]Interval{}
	for _, wd := range cfg.Windows {
		s, _ := ParseHHMM(wd.StartTime)
		e, _ := ParseHHMM(wd.EndTime)
		windows[wd.DayOfWeek] = append(windows[wd.DayOfWeek], Interval{s, e})
	}
	days := make([]Day, 7)
	for i := range days {
		d := p.weekStart.AddDate(0, 0, i)
		wd := IsoWeekday(d)
		day := Day{Date: d.Format(fmtDate), Windows: windows[wd], Blocked: append([]Interval(nil), classes[wd]...)}
		switch {
		case d.Before(p.today):
			day.Skip = true
		case d.Equal(p.today):
			day.From = (p.nowMin + 4) / 5 * 5 // round up to 5 minutes
		}
		for _, s := range existing {
			if s.OnDate == day.Date && s.Status == "done" { // finished sessions are history: keep them and respect them
				a, _ := ParseHHMM(s.StartTime)
				b, _ := ParseHHMM(s.EndTime)
				day.Blocked = append(day.Blocked, Interval{a, b})
				day.Used += s.Minutes
			}
		}
		days[i] = day
	}

	now := h.now().UTC()
	titles := map[string]TopicState{}
	var jobs []Job
	for _, t := range states {
		titles[t.ID] = t
		if t.Status == "done" {
			continue
		}
		// Planned minutes inside this week will be replaced, so they do not count; elsewhere they do.
		left := t.EstimatedMinutes - t.StudiedMinutes - t.PlannedOutside
		if left > 0 {
			jobs = append(jobs, Job{TopicID: t.ID, Priority: Score(h.scoreInput(t, now), now, h.weights).Score, RemainingMinutes: left})
		}
	}
	res := Schedule(days, jobs, Settings{MaxMinutesPerDay: cfg.MaxMinutesPerDay, SessionMinutes: cfg.SessionMinutes, BreakMinutes: cfg.BreakMinutes})

	if err := h.store.ReplacePlanned(ctx, uid, start, end, res.Placed); err != nil {
		fail(w, err)
		return
	}
	reasons := map[string]string{}
	for _, u := range res.Unplaced {
		reasons[u.TopicID] = u.Reason
	}
	view, err := h.buildView(r, uid, p, reasons)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, view)
}
