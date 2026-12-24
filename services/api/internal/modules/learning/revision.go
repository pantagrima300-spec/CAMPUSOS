package learning

import (
	"sort"
	"strconv"
)

// Revision suggestions are the one missing link in the study loop: practice results feeding back into the
// planner. They are suggestions only. Nothing here writes a study session, and the student decides.

const (
	// WeakBelowPercent matches the adaptive module's rule: a topic is weak when the upper end of its 95%
	// interval is below 60%. Reusing it keeps one definition of "weak" across the product.
	WeakBelowPercent = 60
	// MaxSuggestions caps the list so it stays a short, actionable list rather than a backlog.
	MaxSuggestions = 10
)

// TopicLink ties a confirmed graph node to the planner topic the student linked it to.
type TopicLink struct {
	NodeID, TopicID, Topic, Subject string
}

// RevisionInputs is everything the builder reads. Planned maps a topic to its next planned session date
// (YYYY-MM-DD, today or later); a topic with one is not suggested again.
type RevisionInputs struct {
	Mastery []Mastery
	Links   map[string]TopicLink // by node id
	Planned map[string]string    // by topic id
}

type Suggestion struct {
	TopicID  string `json:"topic_id"`
	Topic    string `json:"topic"`
	Subject  string `json:"subject"`
	NodeID   string `json:"node_id"`
	NodeName string `json:"node_title"`
	// Reason is "weak" (estimate interval below the threshold) or "due" (linked questions past their review date).
	Reason   string `json:"reason"`
	Text     string `json:"text"`
	Attempts int    `json:"attempts"`
	Estimate *int   `json:"estimate"`
	Low      *int   `json:"low"`
	High     *int   `json:"high"`
	DueNow   int    `json:"due_now"`
}

type RevisionReport struct {
	Items []Suggestion `json:"items"`
	// Counts that explain what was left out, so an empty list is never mysterious.
	Considered     int    `json:"considered"`      // graph topics that have any practice evidence
	NotLinked      int    `json:"not_linked"`      // weak or due, but the node has no planner topic to revise
	AlreadyPlanned int    `json:"already_planned"` // weak or due, but a session is already planned
	Statement      string `json:"statement"`
}

// BuildRevision returns weak-or-due topics that can be revised in the planner and are not already planned.
// Weak topics come first (lowest estimate first), then due ones (most overdue questions first).
func BuildRevision(in RevisionInputs) RevisionReport {
	rep := RevisionReport{Items: []Suggestion{}}
	for _, m := range in.Mastery {
		if m.Attempts > 0 || m.DueNow > 0 {
			rep.Considered++
		}
		weak := m.Enough && m.Estimate != nil && m.Low != nil && m.High != nil && *m.High < WeakBelowPercent
		due := m.DueNow > 0
		if !weak && !due {
			continue
		}
		link, ok := in.Links[m.NodeID]
		if !ok {
			rep.NotLinked++
			continue
		}
		if _, planned := in.Planned[link.TopicID]; planned {
			rep.AlreadyPlanned++
			continue
		}
		s := Suggestion{TopicID: link.TopicID, Topic: link.Topic, Subject: link.Subject, NodeID: m.NodeID, NodeName: m.Title,
			Attempts: m.Attempts, Estimate: m.Estimate, Low: m.Low, High: m.High, DueNow: m.DueNow}
		if weak {
			s.Reason = "weak"
			s.Text = "Your recent answers on this topic: " + strconv.Itoa(*m.Estimate) + "% (range " + strconv.Itoa(*m.Low) + "% to " +
				strconv.Itoa(*m.High) + "%, from " + strconv.Itoa(m.Attempts) + " answers). The whole range is under " +
				strconv.Itoa(WeakBelowPercent) + "%."
		} else {
			s.Reason = "due"
			s.Text = strconv.Itoa(m.DueNow) + " linked question(s) are past their review date."
		}
		rep.Items = append(rep.Items, s)
	}
	sort.SliceStable(rep.Items, func(i, j int) bool {
		a, b := rep.Items[i], rep.Items[j]
		if a.Reason != b.Reason {
			return a.Reason == "weak"
		}
		if a.Reason == "weak" && *a.Estimate != *b.Estimate {
			return *a.Estimate < *b.Estimate
		}
		if a.DueNow != b.DueNow {
			return a.DueNow > b.DueNow
		}
		return a.Topic < b.Topic
	})
	if len(rep.Items) > MaxSuggestions {
		rep.Items = rep.Items[:MaxSuggestions]
	}
	rep.Statement = "These are suggestions from your own recent answers, not predictions and not automatic changes: nothing is " +
		"added to your plan unless you add it. An estimate is a summary of how recent practice went, not a measure of what you know."
	return rep
}
