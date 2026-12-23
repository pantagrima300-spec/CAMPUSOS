package docintel

import (
	"sort"
	"strings"
)

const (
	TypeSyllabus   = "syllabus"
	TypeNotes      = "lecture_notes"
	TypePastPaper  = "past_paper"
	TypeAssignment = "assignment"
	TypeOther      = "other"
)

var DocTypes = []string{TypeSyllabus, TypeNotes, TypePastPaper, TypeAssignment, TypeOther}

type Evidence struct {
	Term   string `json:"term"`
	Weight int    `json:"weight"`
	Count  int    `json:"count"`
}

type Classification struct {
	Type       string     `json:"doc_type"`
	Confidence float32    `json:"confidence"`
	Evidence   []Evidence `json:"evidence"`
}

// rules are visible phrases with integer weights, matched case-insensitively. A phrase counts at most
// three times so one repeated word cannot decide the type. Weights are our own judgement, tuned by reading
// examples, not learned.
var rules = map[string]map[string]int{
	TypeSyllabus: {
		"syllabus": 3, "course outcomes": 3, "course objectives": 2, "credits": 2, "l-t-p": 3, "prerequisite": 2,
		"text books": 2, "textbooks": 2, "reference books": 2, "evaluation scheme": 2, "unit i": 2, "unit 1": 2, "module 1": 2, "learning outcomes": 2, "course code": 2, "contact hours": 2,
	},
	TypePastPaper: {
		"time allowed": 3, "maximum marks": 3, "max. marks": 3, "answer all": 3, "attempt any": 3, "section a": 2, "section b": 2,
		"end semester": 2, "end-semester": 2, "mid semester": 2, "examination": 2, "roll no": 2, "question paper": 3, "all questions are compulsory": 3, "marks)": 1, "[5]": 1, "[10]": 1,
	},
	TypeAssignment: {
		"assignment": 3, "submission": 2, "submit": 2, "due date": 3, "deadline": 2, "late submission": 2, "plagiarism": 2, "marks will be deducted": 2, "problem statement": 2,
	},
	TypeNotes: {
		"lecture": 3, "definition": 2, "theorem": 2, "proof": 2, "example": 1, "figure": 1, "recall that": 2, "note that": 1, "in this chapter": 2, "summary": 1, "key points": 2,
	},
}

// Classify scores each type by weighted phrase matches. Confidence is the winner's share of all matched
// weight, scaled down when the winning score is small or the margin over the runner-up is thin:
// confidence = share x min(1, top/6) x (0.5 + 0.5 x margin). Below a score of 4 the answer is "other".
// The evidence (phrase, weight, count) is returned so the student can see why.
func Classify(text string) Classification {
	low := strings.ToLower(text)
	if len(low) > 60000 {
		low = low[:60000]
	}
	scores := map[string]int{}
	ev := map[string][]Evidence{}
	for typ, rs := range rules {
		for term, w := range rs {
			n := strings.Count(low, term)
			if n == 0 {
				continue
			}
			if n > 3 {
				n = 3
			}
			scores[typ] += w * n
			ev[typ] = append(ev[typ], Evidence{Term: term, Weight: w, Count: n})
		}
	}
	type kv struct {
		t string
		s int
	}
	var ranked []kv
	sum := 0
	for _, t := range DocTypes[:4] {
		ranked = append(ranked, kv{t, scores[t]})
		sum += scores[t]
	}
	sort.SliceStable(ranked, func(i, j int) bool {
		if ranked[i].s != ranked[j].s {
			return ranked[i].s > ranked[j].s
		}
		return ranked[i].t < ranked[j].t
	})
	top := ranked[0]
	if top.s < 4 || sum == 0 {
		return Classification{Type: TypeOther, Confidence: 0.2, Evidence: []Evidence{}}
	}
	share := float64(top.s) / float64(sum)
	margin := float64(top.s-ranked[1].s) / float64(top.s)
	scale := float64(top.s) / 6
	if scale > 1 {
		scale = 1
	}
	conf := share * scale * (0.5 + 0.5*margin)
	e := ev[top.t]
	sort.Slice(e, func(i, j int) bool {
		if e[i].Weight*e[i].Count != e[j].Weight*e[j].Count {
			return e[i].Weight*e[i].Count > e[j].Weight*e[j].Count
		}
		return e[i].Term < e[j].Term
	})
	if len(e) > 6 {
		e = e[:6]
	}
	return Classification{Type: top.t, Confidence: float32(conf), Evidence: e}
}
