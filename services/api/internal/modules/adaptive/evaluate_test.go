package adaptive

import (
	"strings"
	"testing"
)

func mkQ(id, node string, h ...Answer) Question {
	q := Question{ID: id, SubjectID: "s", History: h, Attempts: len(h)}
	if node != "" {
		q.Nodes = []string{node}
	}
	return q
}

func TestEvaluateEmptyAndTiny(t *testing.T) {
	e := Evaluate(Snapshot{}, now)
	if e.Forecast.N != 0 || e.Forecast.Brier != nil || !strings.Contains(e.Forecast.Verdict, "Too few") || e.Trend.FirstAcc != nil || e.Statement == "" || len(e.NotMeasured) == 0 {
		t.Fatalf("%+v", e)
	}
	if len(e.Calibration) != 3 || !strings.Contains(e.CalibrationNote, "Not enough") {
		t.Fatalf("calibration: %+v", e)
	}
}

func rep(n int, correct bool, conf int, daysAgo int) []Answer {
	var h []Answer
	for k := 0; k < n; k++ {
		c := conf
		h = append(h, ans(correct, &c, daysAgo))
	}
	return h
}

func TestCalibrationNoteFollowsTheData(t *testing.T) {
	good := append(append(rep(4, false, 1, 3), rep(1, true, 1, 3)...), append(rep(3, true, 2, 2), rep(2, false, 2, 2)...)...)
	good = append(good, append(rep(5, true, 3, 1), rep(1, false, 3, 1)...)...)
	e := Evaluate(Snapshot{Questions: []Question{mkQ("q", "", good...)}}, now)
	if !strings.Contains(e.CalibrationNote, "rises") {
		t.Fatalf("monotone: %q %+v", e.CalibrationNote, e.Calibration)
	}
	bad := append(append(rep(5, true, 1, 3), rep(5, true, 2, 2)...), append(rep(3, true, 3, 1), rep(3, false, 3, 1)...)...)
	e = Evaluate(Snapshot{Questions: []Question{mkQ("q", "", bad...)}}, now)
	if !strings.Contains(e.CalibrationNote, "does not track") {
		t.Fatalf("not monotone: %q", e.CalibrationNote)
	}
	if b := e.Calibration[2]; b.N != 6 || b.Correct != 3 || b.Low == nil || *b.Low >= *b.High {
		t.Fatalf("bin 3: %+v", b)
	}
}

func TestForecastBeatsBaselineWhenTopicsDiffer(t *testing.T) {
	// topic A is always right, topic B always wrong; knowing the topic predicts far better than the overall rate
	var a, b []Answer
	for d := 40; d > 0; d-- {
		a = append(a, ans(true, nil, d))
		b = append(b, ans(false, nil, d))
	}
	e := Evaluate(Snapshot{Nodes: map[string]Node{"A": {ID: "A"}, "B": {ID: "B"}}, Questions: []Question{mkQ("a", "A", a...), mkQ("b", "B", b...)}}, now)
	f := e.Forecast
	if f.N < MinForVerdict || f.Brier == nil || *f.Brier >= *f.BaselineBrier || !strings.Contains(f.Verdict, "better") {
		t.Fatalf("%+v", f)
	}
}

func TestForecastSaysSoWhenItDoesNotHelp(t *testing.T) {
	// one topic, answers alternate right/wrong: no signal in the history
	var h []Answer
	for d := 60; d > 0; d-- {
		h = append(h, ans(d%2 == 0, nil, d))
	}
	e := Evaluate(Snapshot{Nodes: map[string]Node{"A": {ID: "A"}}, Questions: []Question{mkQ("a", "A", h...)}}, now)
	if e.Forecast.N < MinForVerdict || !strings.Contains(e.Forecast.Verdict, "did not predict") {
		t.Fatalf("%+v", e.Forecast)
	}
}

func TestReviewTimingSeparatesBeforeAndAfterDue(t *testing.T) {
	// first answer right (due in 2 days). Repeat after 1 day is early, repeat after 5 days is late.
	early := mkQ("e", "", ans(true, nil, 10), ans(true, nil, 9))
	late := mkQ("l", "", ans(true, nil, 10), ans(false, nil, 5))
	e := Evaluate(Snapshot{Questions: []Question{early, late}}, now)
	r := e.Reviews
	if r.Repeats != 2 || r.BeforeN != 1 || r.AtOrAfterN != 1 || *r.BeforeAcc != 1 || *r.AtOrAfterAcc != 0 {
		t.Fatalf("%+v", r)
	}
}

func TestCoverageTrendAndEngagement(t *testing.T) {
	s := Snapshot{Sessions: 4, AdaptiveSessions: 1, Nodes: map[string]Node{"A": {ID: "A", Title: "A"}}, Questions: []Question{
		mkQ("1", "A", ans(false, i(1), 6), ans(true, i(2), 5)),
		mkQ("2", "A", ans(true, nil, 5), ans(true, nil, 4)),
		mkQ("3", ""),
	}}
	e := Evaluate(s, now)
	c := e.Coverage
	if c.Questions != 3 || c.Attempted != 2 || c.LinkedToTopic != 2 || c.Attempts != 4 || c.AttemptsWithConf != 2 || c.Topics != 1 || c.TopicsWithEvidence != 1 {
		t.Fatalf("%+v", c)
	}
	if e.Trend.FirstN != 2 || e.Trend.SecondN != 2 || *e.Trend.FirstAcc != 0.5 || *e.Trend.SecondAcc != 1 {
		t.Fatalf("%+v", e.Trend)
	}
	if e.Engagement.Sessions != 4 || e.Engagement.AdaptiveSessions != 1 || e.Engagement.ActiveDays != 3 {
		t.Fatalf("%+v", e.Engagement)
	}
}

func TestEvaluationWording(t *testing.T) {
	e := Evaluate(Snapshot{}, now)
	all := strings.ToLower(e.Statement + " " + strings.Join(e.NotMeasured, " "))
	for _, bad := range []string{"mastery", "predict exam", "will appear", "proves that", "proven"} {
		if strings.Contains(all, bad) {
			t.Fatalf("overclaiming %q", bad)
		}
	}
	if !strings.Contains(all, "improves learning") {
		t.Fatal("must say effectiveness is not measured")
	}
}
