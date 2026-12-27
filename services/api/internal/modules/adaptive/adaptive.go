package adaptive

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

const (
	PtsWrongLast      = 40
	PtsConfidentWrong = 20
	PtsLuckyRight     = 25
	PtsUnseen         = 20
	PtsWeakTopic      = 20
	PtsPrereqBoost    = 15
	PtsPrereqBlock    = -30
	PtsDue            = 15
	PtsNotDue         = -25
	PtsFit            = 10
	PtsTooHard        = -10

	MinEvidence = 3
	WeakBelow   = 0.6
)

const Statement = "A suggested order for your own questions, built from your answers and the confidence you reported. " +
	"The scores are hand-set heuristics, not probabilities, and this is not a measure of what you know."

type Question struct {
	ID          string
	SubjectID   string
	SubjectName string
	Kind        string
	Prompt      string
	Difficulty  int
	Nodes       []string
	Attempts    int
	Correct     int
	LastCorrect *bool
	LastAt      *time.Time
	LastConf    *int

	History []Answer
}

func (q Question) history() []Answer {
	if len(q.History) > 0 {
		return q.History
	}
	if q.LastCorrect != nil && q.LastAt != nil {
		return []Answer{{Correct: *q.LastCorrect, Conf: q.LastConf, At: *q.LastAt}}
	}
	return nil
}

type Node struct {
	ID      string
	Title   string
	Prereqs []string
}

type Snapshot struct {
	Questions []Question
	Nodes     map[string]Node

	Sessions, AdaptiveSessions int
}

type Reason struct {
	Code   string `json:"code"`
	Text   string `json:"text"`
	Points int    `json:"points"`
}

type Recommendation struct {
	QuestionID  string   `json:"question_id"`
	Prompt      string   `json:"prompt"`
	Kind        string   `json:"kind"`
	Difficulty  int      `json:"difficulty"`
	SubjectName string   `json:"subject_name"`
	Topics      []string `json:"topics"`
	Score       int      `json:"score"`
	Reasons     []Reason `json:"reasons"`
}

type Result struct {
	Items        []Recommendation `json:"items"`
	Considered   int              `json:"considered"`
	DueForReview int              `json:"due_for_review"`
	Statement    string           `json:"statement"`
}

type evidence struct{ n, c int }

func (e evidence) weak() bool {
	if e.n < MinEvidence {
		return false
	}
	_, hi := wilson(e.c, e.n)
	return hi < WeakBelow
}

func wilson(c, n int) (low, high float64) {
	if n == 0 {
		return 0, 1
	}
	const z = 1.96
	p := float64(c) / float64(n)
	nf := float64(n)
	d := 1 + z*z/nf
	centre := (p + z*z/(2*nf)) / d
	half := z * math.Sqrt(p*(1-p)/nf+z*z/(4*nf*nf)) / d
	return math.Max(0, centre-half), math.Min(1, centre+half)
}

func days(from, to time.Time) int {
	d := int(to.Sub(from).Hours() / 24)
	if d < 0 {
		return 0
	}
	return d
}

func since(n int) string {
	switch n {
	case 0:
		return "today"
	case 1:
		return "1 day ago"
	}
	return fmt.Sprintf("%d days ago", n)
}

func Rank(s Snapshot, now time.Time, limit int) Result {

	ev := map[string]evidence{}
	for _, q := range s.Questions {
		for _, n := range q.Nodes {
			e := ev[n]
			e.n += q.Attempts
			e.c += q.Correct
			ev[n] = e
		}
	}
	title := func(id string) string {
		if n, ok := s.Nodes[id]; ok {
			return n.Title
		}
		return "a topic"
	}

	dependents := map[string][]string{}
	for id, n := range s.Nodes {
		for _, p := range n.Prereqs {
			dependents[p] = append(dependents[p], id)
		}
	}

	dueCount := 0
	for _, q := range s.Questions {
		if rv, ok := Schedule(q.history()); ok && !rv.Due.After(now) {
			dueCount++
		}
	}
	out := make([]Recommendation, 0, len(s.Questions))
	for _, q := range s.Questions {
		var rs []Reason
		add := func(code string, pts int, f string, a ...any) {
			rs = append(rs, Reason{Code: code, Points: pts, Text: fmt.Sprintf(f, a...)})
		}
		switch {
		case q.Attempts == 0:
			add("unseen", PtsUnseen, "You have not attempted this question yet.")
		case q.LastCorrect != nil && !*q.LastCorrect:
			when := ""
			if q.LastAt != nil {
				when = " (" + since(days(*q.LastAt, now)) + ")"
			}
			add("wrong_last", PtsWrongLast, "You got this wrong the last time you answered it%s.", when)
			if q.LastConf != nil && *q.LastConf == 3 {
				add("confident_wrong", PtsConfidentWrong, "You said you were very sure, so the idea behind it is worth re-checking.")
			}
		case q.LastCorrect != nil && *q.LastCorrect:
			if q.LastConf != nil && *q.LastConf == 1 {
				add("lucky_right", PtsLuckyRight, "You got it right but said you were guessing.")
			}
			if rv, ok := Schedule(q.history()); ok && q.LastAt != nil {
				gap := days(*q.LastAt, now)
				if !rv.Due.After(now) {
					add("due", PtsDue, "You last got this right %s; its review interval of %d day(s) has passed.", since(gap), rv.IntervalDays)
				} else {
					add("not_due", PtsNotDue, "You got this right %s; it is next due in %d day(s).", since(gap), maxInt(1, days(now, rv.Due)))
				}
			}
		}

		var topics []string
		for _, id := range q.Nodes {
			topics = append(topics, title(id))
			e := ev[id]
			if e.weak() {
				add("weak_topic", PtsWeakTopic, "Your answers in %s are %d of %d right.", title(id), e.c, e.n)
			}

			for _, p := range s.Nodes[id].Prereqs {
				if pe := ev[p]; pe.weak() {
					add("prereq_gap", PtsPrereqBlock, "%s builds on %s, where your answers are %d of %d right; practise that first.", title(id), title(p), pe.c, pe.n)
				}
			}

			if e.weak() {
				for _, d := range dependents[id] {
					add("prereq_for", PtsPrereqBoost, "%s is needed for %s.", title(id), title(d))
					break
				}
			}
			if e.n >= MinEvidence && q.Difficulty > 0 {
				acc := float64(e.c) / float64(e.n)
				target := 3
				switch {
				case acc < 0.5:
					target = 1
				case acc < 0.8:
					target = 2
				}
				switch {
				case q.Difficulty == target:
					add("difficulty_fit", PtsFit, "Difficulty %d suits your %d of %d in %s.", q.Difficulty, e.c, e.n, title(id))
				case q.Difficulty-target >= 2:
					add("too_hard", PtsTooHard, "Difficulty %d is a big step up from your %d of %d in %s.", q.Difficulty, e.c, e.n, title(id))
				}
			}
		}

		rs = dedupe(rs)
		score := 0
		for _, r := range rs {
			score += r.Points
		}
		if score <= 0 {
			continue
		}
		sort.SliceStable(rs, func(i, j int) bool { return abs(rs[i].Points) > abs(rs[j].Points) })
		p := q.Prompt
		if r := []rune(p); len(r) > 200 {
			p = string(r[:200]) + "…"
		}
		out = append(out, Recommendation{QuestionID: q.ID, Prompt: p, Kind: q.Kind, Difficulty: q.Difficulty, SubjectName: q.SubjectName, Topics: topics, Score: score, Reasons: rs})
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return strings.Compare(out[i].QuestionID, out[j].QuestionID) < 0
	})
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return Result{Items: out, Considered: len(s.Questions), DueForReview: dueCount, Statement: Statement}
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

func dedupe(rs []Reason) []Reason {
	seen := map[string]bool{}
	out := rs[:0:0]
	for _, r := range rs {
		if seen[r.Code] {
			continue
		}
		seen[r.Code] = true
		out = append(out, r)
	}
	return out
}

func sortEstimates(e []TopicEstimate) {
	sort.SliceStable(e, func(i, j int) bool {

		if e[i].Enough != e[j].Enough {
			return e[i].Enough
		}
		if e[i].Enough && *e[i].Estimate != *e[j].Estimate {
			return *e[i].Estimate < *e[j].Estimate
		}
		if e[i].Title != e[j].Title {
			return e[i].Title < e[j].Title
		}
		return e[i].NodeID < e[j].NodeID
	})
}
