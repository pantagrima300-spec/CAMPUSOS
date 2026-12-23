package adaptive

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

type Store interface {
	Snapshot(ctx context.Context, uid, subjectID string) (Snapshot, error)
}

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

// Snapshot reads one user's questions with their attempt history, and the confirmed part of their
// knowledge graph. Every statement filters by user_id; rejected and merely suggested graph items are ignored.
func (s *PGStore) Snapshot(ctx context.Context, uid, subjectID string) (Snapshot, error) {
	snap := Snapshot{Nodes: map[string]Node{}}
	byID := map[string]int{}

	rows, err := s.pool.Query(ctx, `
SELECT q.id::text, q.subject_id::text, sub.name, q.kind, q.prompt, q.difficulty,
       coalesce(t.n, 0)::int, coalesce(t.c, 0)::int, l.is_correct, l.created_at, l.confidence
  FROM questions q
  JOIN subjects sub ON sub.id = q.subject_id AND sub.user_id = q.user_id
  LEFT JOIN LATERAL (SELECT count(*) AS n, count(*) FILTER (WHERE a.is_correct) AS c
                       FROM question_attempts a WHERE a.question_id = q.id AND a.user_id = q.user_id) t ON true
  LEFT JOIN LATERAL (SELECT a.is_correct, a.created_at, a.confidence FROM question_attempts a
                      WHERE a.question_id = q.id AND a.user_id = q.user_id ORDER BY a.created_at DESC LIMIT 1) l ON true
 WHERE q.user_id = $1::uuid AND ($2 = '' OR q.subject_id = $2::uuid)`, uid, subjectID)
	if err != nil {
		return snap, err
	}
	for rows.Next() {
		var q Question
		var diff int16
		var conf *int16
		var at *time.Time
		if err := rows.Scan(&q.ID, &q.SubjectID, &q.SubjectName, &q.Kind, &q.Prompt, &diff, &q.Attempts, &q.Correct, &q.LastCorrect, &at, &conf); err != nil {
			rows.Close()
			return snap, err
		}
		q.Difficulty, q.LastAt = int(diff), at
		if conf != nil {
			c := int(*conf)
			q.LastConf = &c
		}
		byID[q.ID] = len(snap.Questions)
		snap.Questions = append(snap.Questions, q)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return snap, err
	}

	if err := s.pool.QueryRow(ctx, `SELECT count(*)::int, (count(*) FILTER (WHERE filters->>'order' = 'adaptive'))::int FROM practice_sessions WHERE user_id = $1::uuid`, uid).Scan(&snap.Sessions, &snap.AdaptiveSessions); err != nil {
		return snap, err
	}

	hr, err := s.pool.Query(ctx, `
SELECT question_id::text, is_correct, confidence, created_at FROM question_attempts
 WHERE user_id = $1::uuid AND created_at >= now() - interval '365 days' ORDER BY created_at`, uid)
	if err != nil {
		return snap, err
	}
	for hr.Next() {
		var qid string
		var a Answer
		var conf *int16
		if err := hr.Scan(&qid, &a.Correct, &conf, &a.At); err != nil {
			hr.Close()
			return snap, err
		}
		if conf != nil {
			c := int(*conf)
			a.Conf = &c
		}
		if i, ok := byID[qid]; ok {
			snap.Questions[i].History = append(snap.Questions[i].History, a)
		}
	}
	hr.Close()
	if err := hr.Err(); err != nil {
		return snap, err
	}

	nr, err := s.pool.Query(ctx, `
SELECT id::text, title FROM knowledge_nodes
 WHERE user_id = $1::uuid AND status = 'confirmed' AND ($2 = '' OR subject_id = $2::uuid)`, uid, subjectID)
	if err != nil {
		return snap, err
	}
	for nr.Next() {
		var n Node
		if err := nr.Scan(&n.ID, &n.Title); err != nil {
			nr.Close()
			return snap, err
		}
		snap.Nodes[n.ID] = n
	}
	nr.Close()
	if err := nr.Err(); err != nil {
		return snap, err
	}

	er, err := s.pool.Query(ctx, `
SELECT from_id::text, to_id::text FROM knowledge_edges
 WHERE user_id = $1::uuid AND kind = 'REQUIRES' AND status = 'confirmed'`, uid)
	if err != nil {
		return snap, err
	}
	for er.Next() {
		var from, to string
		if err := er.Scan(&from, &to); err != nil {
			er.Close()
			return snap, err
		}
		if n, ok := snap.Nodes[from]; ok {
			if _, ok := snap.Nodes[to]; ok {
				n.Prereqs = append(n.Prereqs, to)
				snap.Nodes[from] = n
			}
		}
	}
	er.Close()
	if err := er.Err(); err != nil {
		return snap, err
	}

	lr, err := s.pool.Query(ctx, `
SELECT l.question_id::text, l.node_id::text FROM knowledge_links l
  JOIN knowledge_nodes n ON n.id = l.node_id AND n.user_id = l.user_id AND n.status = 'confirmed'
 WHERE l.user_id = $1::uuid AND l.question_id IS NOT NULL`, uid)
	if err != nil {
		return snap, err
	}
	for lr.Next() {
		var qid, nid string
		if err := lr.Scan(&qid, &nid); err != nil {
			lr.Close()
			return snap, err
		}
		if i, ok := byID[qid]; ok {
			if _, ok := snap.Nodes[nid]; ok {
				snap.Questions[i].Nodes = append(snap.Questions[i].Nodes, nid)
			}
		}
	}
	lr.Close()
	return snap, lr.Err()
}
