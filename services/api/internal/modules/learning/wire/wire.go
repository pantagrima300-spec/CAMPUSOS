// Package wire adapts the adaptive and diagnosis modules to the narrow read-only functions the learning
// profile needs, so the learning package itself imports neither.
package wire

import (
	"context"
	"time"

	"github.com/AgrimaPant/campusos/services/api/internal/modules/adaptive"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/diagnosis"
	"github.com/AgrimaPant/campusos/services/api/internal/modules/learning"
)

func Mastery(s adaptive.Store) learning.MasteryFunc {
	return func(ctx context.Context, uid string, now time.Time) ([]learning.Mastery, error) {
		snap, err := s.Snapshot(ctx, uid, "")
		if err != nil {
			return nil, err
		}
		out := []learning.Mastery{}
		for _, e := range adaptive.Estimates(snap, now) {
			out = append(out, learning.Mastery{NodeID: e.NodeID, Title: e.Title, Attempts: e.Attempts, Enough: e.Enough, Estimate: e.Estimate,
				Low: e.Low, High: e.High, ConfidentErrors: e.ConfidentErrors, GuessedRight: e.GuessedRight, DueNow: e.DueNow})
		}
		return out, nil
	}
}

func Mistakes(s diagnosis.Store) learning.MistakesFunc {
	return func(ctx context.Context, uid string, now time.Time) (learning.Mistakes, error) {
		items, err := s.Load(ctx, uid, "", now.AddDate(0, 0, -learning.WindowDays), 300)
		if err != nil {
			return learning.Mistakes{}, err
		}
		rep := diagnosis.BuildPatterns(items)
		m := learning.Mistakes{WrongAnswers: rep.WrongAnswers, Note: rep.Note}
		for _, c := range rep.Categories {
			m.Categories = append(m.Categories, learning.CategoryCount{Category: c.Category, Count: c.Count})
		}
		for _, r := range rep.Repeated {
			m.Repeated = append(m.Repeated, learning.Repeated{QuestionID: r.QuestionID, Prompt: r.Prompt, Subject: r.Subject, Misses: r.Misses})
		}
		return m, nil
	}
}
