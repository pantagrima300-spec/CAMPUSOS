package diagnosis

import (
	"net/http"
	"sort"
	"strconv"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/httpx"
)

func (h *Handler) codeRecent(w http.ResponseWriter, r *http.Request, uid string) {
	limit := 20
	if v, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && v >= 1 && v <= 50 {
		limit = v
	}
	items, err := h.store.LoadCode(r.Context(), uid, "", time.Now().AddDate(0, 0, -windowDays), limit)
	if err != nil {
		fail(w, err)
		return
	}
	for i := range items {
		items[i].Diagnosis = DiagnoseCode(items[i].Facts)
	}
	if items == nil {
		items = []CodeItem{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items, "engine_version": EngineVersion, "limits": codeLimits})
}

type hintView struct {
	Level   int       `json:"level"`
	Title   string    `json:"title"`
	Text    string    `json:"text"`
	Test    *TestView `json:"test,omitempty"`
	HasNext bool      `json:"has_next"`
}

// codeOne returns the diagnosis and, with ?hint=1..3, only that hint level. Levels are not stateful: the
// client reveals them one at a time. Level 3 is the only one that shows a test (the student's own).
func (h *Handler) codeOne(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := attemptID(w, r)
	if !ok {
		return
	}
	items, err := h.store.LoadCode(r.Context(), uid, id, time.Time{}, 1)
	if err != nil {
		fail(w, err)
		return
	}
	it := items[0]
	d := DiagnoseCode(it.Facts)
	it.Diagnosis = d
	out := map[string]any{"submission": it}
	if v := r.URL.Query().Get("hint"); v != "" {
		lvl, err := strconv.Atoi(v)
		if err != nil || lvl < 1 || lvl > 3 {
			httpx.WriteError(w, httpx.Validation(map[string]string{"hint": "must be 1, 2 or 3"}))
			return
		}
		if d == nil {
			httpx.WriteError(w, httpx.Conflict("nothing_to_hint", "this submission has nothing to get hints about"))
			return
		}
		hv := hintView{Level: lvl, Title: d.Hints[lvl-1].Title, Text: d.Hints[lvl-1].Text, HasNext: lvl < 3}
		if lvl == 3 {
			hv.Test = d.Failing
		}
		out["hint"] = hv
	}
	httpx.WriteJSON(w, http.StatusOK, out)
}

type CodeCategoryCount struct {
	Category string `json:"category"`
	Count    int    `json:"count"`
}

type CodeRepeated struct {
	ProblemID string `json:"problem_id"`
	Title     string `json:"title"`
	Failures  int    `json:"failures"`
}

type CodePatternReport struct {
	WindowDays int                 `json:"window_days"`
	Failed     int                 `json:"failed_submissions"`
	MinCount   int                 `json:"min_observations"`
	Categories []CodeCategoryCount `json:"categories"`
	RepeatedOn []CodeRepeated      `json:"problems_failed_repeatedly"`
	Note       string              `json:"note"`
}

func BuildCodePatterns(items []CodeItem) CodePatternReport {
	rep := CodePatternReport{WindowDays: windowDays, Failed: len(items), MinCount: MinPatternCount, Categories: []CodeCategoryCount{}, RepeatedOn: []CodeRepeated{}}
	counts := map[string]int{}
	byProblem := map[string]*CodeRepeated{}
	for _, it := range items {
		if d := DiagnoseCode(it.Facts); d != nil {
			counts[d.Primary]++
		}
		if it.ProblemID != nil {
			p := byProblem[*it.ProblemID]
			if p == nil {
				p = &CodeRepeated{ProblemID: *it.ProblemID, Title: it.ProblemTitle}
				byProblem[*it.ProblemID] = p
			}
			p.Failures++
		}
	}
	for _, c := range CodingCategories {
		if counts[c] >= MinPatternCount || c == CodeUnclear && counts[c] > 0 {
			rep.Categories = append(rep.Categories, CodeCategoryCount{c, counts[c]})
		}
	}
	sort.SliceStable(rep.Categories, func(i, j int) bool { return rep.Categories[i].Count > rep.Categories[j].Count })
	for _, p := range byProblem {
		if p.Failures >= MinPatternCount {
			rep.RepeatedOn = append(rep.RepeatedOn, *p)
		}
	}
	sort.Slice(rep.RepeatedOn, func(i, j int) bool {
		if rep.RepeatedOn[i].Failures != rep.RepeatedOn[j].Failures {
			return rep.RepeatedOn[i].Failures > rep.RepeatedOn[j].Failures
		}
		return rep.RepeatedOn[i].ProblemID < rep.RepeatedOn[j].ProblemID
	})
	switch {
	case rep.Failed < MinPatternCount:
		rep.Note = "Not enough failed submissions yet to say anything about patterns (at least 3 are needed)."
	case len(rep.Categories) == 0:
		rep.Note = "No cause appears often enough to call it a pattern. Causes seen fewer than 3 times are not shown."
	default:
		rep.Note = "Counts of the most likely cause per failed submission. These are hypotheses."
	}
	return rep
}

func (h *Handler) codePatterns(w http.ResponseWriter, r *http.Request, uid string) {
	items, err := h.store.LoadCode(r.Context(), uid, "", time.Now().AddDate(0, 0, -windowDays), maxPatternRows)
	if err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, BuildCodePatterns(items))
}

func validCodeCat(c string) bool {
	for _, x := range CodingCategories {
		if x == c {
			return true
		}
	}
	return false
}

func (h *Handler) codeFeedback(w http.ResponseWriter, r *http.Request, uid string) {
	id, ok := attemptID(w, r)
	if !ok {
		return
	}
	var in struct {
		Verdict           string  `json:"verdict"`
		CorrectedCategory *string `json:"corrected_category"`
	}
	if err := httpx.DecodeJSON(w, r, &in); err != nil {
		httpx.WriteError(w, err)
		return
	}
	f := map[string]string{}
	if in.Verdict != "agree" && in.Verdict != "disagree" && in.Verdict != "unsure" {
		f["verdict"] = "must be agree, disagree or unsure"
	}
	if in.CorrectedCategory != nil {
		if in.Verdict != "disagree" {
			f["corrected_category"] = "only allowed when you disagree"
		} else if !validCodeCat(*in.CorrectedCategory) {
			f["corrected_category"] = "unknown category"
		}
	}
	if len(f) > 0 {
		httpx.WriteError(w, httpx.Validation(f))
		return
	}
	items, err := h.store.LoadCode(r.Context(), uid, id, time.Time{}, 1)
	if err != nil {
		fail(w, err)
		return
	}
	d := DiagnoseCode(items[0].Facts)
	if d == nil {
		httpx.WriteError(w, httpx.Conflict("not_diagnosed", "this submission has no diagnosis to comment on"))
		return
	}
	fb := Feedback{Verdict: in.Verdict, CorrectedCategory: in.CorrectedCategory, ShownCategory: d.Primary}
	if err := h.store.SaveCodeFeedback(r.Context(), uid, id, fb, d.Label, EngineVersion); err != nil {
		fail(w, err)
		return
	}
	httpx.WriteJSON(w, http.StatusOK, fb)
}
