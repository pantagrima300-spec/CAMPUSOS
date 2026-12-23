package assistant

import "sort"

// Hit is a retrieved chunk with its fused score.
type Hit struct {
	ChunkID string
	Score   float64
}

const rrfK = 60 // standard reciprocal-rank-fusion constant

// Fuse merges ranked lists of chunk ids (best first) with reciprocal rank fusion. It needs no
// score calibration between keyword rank and vector distance, which are not comparable.
// Ties break by chunk id so the result is deterministic.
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
