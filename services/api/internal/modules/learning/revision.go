package learning

import (
	"sort"
	"strconv"
)

const (
	WeakBelowPercent = 60

	MaxSuggestions = 10
)

type TopicLink struct {
	NodeID, TopicID, Topic, Subject string
}

type RevisionInputs struct {
	Mastery []Mastery
	Links   map[string]TopicLink
	Planned map[string]string
}

type Suggestion struct {
	TopicID  string `json:"topic_id"`
	Topic    string `json:"topic"`
	Subject  string `json:"subject"`
	NodeID   string `json:"node_id"`
	NodeName string `json:"node_title"`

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

	Considered     int    `json:"considered"`
	NotLinked      int    `json:"not_linked"`
	AlreadyPlanned int    `json:"already_planned"`
	Statement      string `json:"statement"`
}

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
