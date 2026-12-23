package diagnosis

import (
	"net/http"
	"sort"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

const (
	followupMinAge   = 7 * 24 * time.Hour // a miss must be at least a week old to be judged by what came after
	MinFollowupTotal = 10
	MinFollowupCause = 3
)

type FollowupRow struct {
	Category   string `json:"category"`
	FollowedUp int    `json:"followed_up"`
	RightNext  int    `json:"right_next_time"`
}

type FollowupReport struct {
	Eligible   int           `json:"missed_at_least_a_week_ago"`
	FollowedUp int           `json:"answered_again_later"`
	RightNext  int           `json:"right_next_time"`
	Reported   bool          `json:"enough_data"`
	ByCause    []FollowupRow `json:"by_cause"`
	Note       string        `json:"note"`
}

// BuildFollowup describes what happened the next time (at least a day later) each question missed at least a
// week ago was answered. It is observational: it cannot show that any recommendation or practice caused a
// change, because it does not know what the student practised, and selection, spaced repetition and chance
// all move the same numbers.
func BuildFollowup(items []Item, next map[string]bool, now time.Time) FollowupReport {
	rep := FollowupReport{ByCause: []FollowupRow{}}
	byCat := map[string]*FollowupRow{}
	for _, it := range items {
		if now.Sub(it.At) < followupMinAge {
			continue
		}
		rep.Eligible++
		ok, seen := next[it.AttemptID]
		if !seen {
			continue
		}
		rep.FollowedUp++
		if ok {
			rep.RightNext++
		}
		cat := CatUnclear
		if d := Diagnose(it.Facts); d != nil {
			cat = d.Primary
		}
		r := byCat[cat]
		if r == nil {
			r = &FollowupRow{Category: cat}
			byCat[cat] = r
		}
		r.FollowedUp++
		if ok {
			r.RightNext++
		}
	}
	rep.Reported = rep.FollowedUp >= MinFollowupTotal
	if rep.Reported {
		for _, r := range byCat {
			if r.FollowedUp >= MinFollowupCause {
				rep.ByCause = append(rep.ByCause, *r)
			}
		}
		sort.Slice(rep.ByCause, func(i, j int) bool { return rep.ByCause[i].Category < rep.ByCause[j].Category })
		rep.Note = "This is what happened the next time you answered a question you had missed. It does not show that practising or any recommendation made the difference: questions you return to are not a random sample, and spacing alone helps. Causes with fewer than 3 follow-ups are not shown."
	} else {
		rep.Note = "Not enough follow-ups yet to say anything (at least 10 questions you missed a week or more ago need to have been answered again)."
	}
	return rep
}

func (h *Handler) followup(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.Load(r.Context(), uid, "", time.Now().AddDate(0, 0, -windowDays), maxPatternRows)
	if err != nil {
		fail(w, err)
		return
	}
	ids := make([]string, len(items))
	for i, it := range items {
		ids[i] = it.AttemptID
	}
	next, err := h.store.NextOutcomes(r.Context(), uid, ids)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, BuildFollowup(items, next, time.Now()))
}
