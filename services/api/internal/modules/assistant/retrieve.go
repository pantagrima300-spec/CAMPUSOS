package assistant

import "sort"

type Hit struct {
	ChunkID string
	Score   float64
}

const rrfK = 60

func Fuse(limit int, lists ...[]string) []Hit {
	score := map[string]float64{}
	for _, l := range lists {
		for rank, id := range l {
			score[id] += 1.0 / float64(rrfK+rank+1)
		}
	}
	out := make([]Hit, 0, len(score))
	for id, s := range score {
		out = append(out, Hit{ChunkID: id, Score: s})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].ChunkID < out[j].ChunkID
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}
