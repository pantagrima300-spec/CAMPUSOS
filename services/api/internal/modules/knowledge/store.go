package knowledge

import (
	"context"
	"errors"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Store is implemented by PGStore. Every statement filters by the student's id; ids alone never address a row.
type Store interface {
	Graph(ctx context.Context, uid, subjectID string) (Graph, error)
	CreateNode(ctx context.Context, uid string, in NodeInput) (Node, error)
	UpdateNode(ctx context.Context, uid, id string, in NodeUpdate) (Node, error)
	SetNodeStatus(ctx context.Context, uid, id, status string) (Node, error)
	DeleteNode(ctx context.Context, uid, id string) error
	CreateEdge(ctx context.Context, uid string, in EdgeInput) (Edge, error)
	SetEdgeStatus(ctx context.Context, uid, id, status string) (Edge, error)
	DeleteEdge(ctx context.Context, uid, id string) error
	Import(ctx context.Context, uid, subjectID string, parsed []ParsedNode, skipped int) (ImportResult, error)
	Bulk(ctx context.Context, uid, subjectID, action string) (BulkResult, error)
	Prerequisites(ctx context.Context, uid, nodeID string, includeSuggested bool) ([]Prereq, error)
	Gaps(ctx context.Context, uid, subjectID string) (GapReport, error)
	Links(ctx context.Context, uid, nodeID string) (Links, error)
	AddLink(ctx context.Context, uid, nodeID string, in LinkInput) error
	DeleteLink(ctx context.Context, uid, linkID string) error
	Suggestions(ctx context.Context, uid, nodeID string) ([]Suggestion, error)
	Recommendations(ctx context.Context, uid, subjectID string) (RecReport, error)
}

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

type queryer interface {
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

const nodeCols = `n.id::text, n.subject_id::text, n.topic_id::text, n.kind, n.title, n.origin, n.method, n.confidence, n.status`
const edgeCols = `e.id::text, e.from_id::text, e.to_id::text, e.kind, e.origin, e.method, e.confidence, e.status`

func scanNode(row pgx.Row) (Node, error) {
	var n Node
	err := row.Scan(&n.ID, &n.SubjectID, &n.TopicID, &n.Kind, &n.Title, &n.Origin, &n.Method, &n.Confidence, &n.Status)
	return n, mapErr(err)
}

func scanEdge(row pgx.Row) (Edge, error) {
	var e Edge
	err := row.Scan(&e.ID, &e.FromID, &e.ToID, &e.Kind, &e.Origin, &e.Method, &e.Confidence, &e.Status)
	return e, mapErr(err)
}

func mapErr(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" {
		switch pe.ConstraintName {
		case "knowledge_nodes_title":
			return &ConflictError{"you already have an item with that kind and title in this subject"}
		default:
			return &ConflictError{"that relationship already exists"}
		}
	}
	return err
}

func collect[T any](rows pgx.Rows, scan func(pgx.Row) (T, error)) ([]T, error) {
	defer rows.Close()
	out := []T{}
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// lock serialises writes per student so caps and the one-parent and no-cycle rules cannot be raced past.
func lock(ctx context.Context, tx pgx.Tx, uid string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('knowledge:' || $1))`, uid)
	return err
}

func (s *PGStore) inTx(ctx context.Context, uid string, fn func(tx pgx.Tx) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if err := lock(ctx, tx, uid); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func count(ctx context.Context, q queryer, table, uid string) (int, error) {
	var n int
	err := q.QueryRow(ctx, `SELECT count(*)::int FROM `+table+` WHERE user_id = $1::uuid`, uid).Scan(&n)
	return n, err
}

func subjectOwned(ctx context.Context, q queryer, uid, subjectID string) error {
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM subjects WHERE id = $1::uuid AND user_id = $2::uuid)`, subjectID, uid).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func getNode(ctx context.Context, q queryer, uid, id string) (Node, error) {
	return scanNode(q.QueryRow(ctx, `SELECT `+nodeCols+` FROM knowledge_nodes n WHERE n.id = $1::uuid AND n.user_id = $2::uuid`, id, uid))
}

// topicOwned checks that a planner topic belongs to the student and the subject.
func topicOK(ctx context.Context, q queryer, uid, subjectID string, topicID *string) error {
	if topicID == nil {
		return nil
	}
	var ok bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM topics WHERE id = $1::uuid AND user_id = $2::uuid AND subject_id = $3::uuid)`, *topicID, uid, subjectID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

// ---- reading ----

func (s *PGStore) Graph(ctx context.Context, uid, subjectID string) (Graph, error) {
	if err := subjectOwned(ctx, s.pool, uid, subjectID); err != nil {
		return Graph{}, err
	}
	rows, err := s.pool.Query(ctx, `SELECT `+nodeCols+` FROM knowledge_nodes n WHERE n.user_id = $1::uuid AND n.subject_id = $2::uuid ORDER BY n.created_at, n.id`, uid, subjectID)
	if err != nil {
		return Graph{}, err
	}
	nodes, err := collect(rows, scanNode)
	if err != nil {
		return Graph{}, err
	}
	rows, err = s.pool.Query(ctx, `
		SELECT DISTINCT `+edgeCols+`, e.created_at
		FROM knowledge_edges e
		JOIN knowledge_nodes a ON a.id = e.from_id AND a.user_id = e.user_id
		JOIN knowledge_nodes b ON b.id = e.to_id AND b.user_id = e.user_id
		WHERE e.user_id = $1::uuid AND (a.subject_id = $2::uuid OR b.subject_id = $2::uuid)
		ORDER BY e.created_at, e.id::text`, uid, subjectID)
	if err != nil {
		return Graph{}, err
	}
	edges, err := collect(rows, func(r pgx.Row) (Edge, error) {
		var e Edge
		var ts any
		err := r.Scan(&e.ID, &e.FromID, &e.ToID, &e.Kind, &e.Origin, &e.Method, &e.Confidence, &e.Status, &ts)
		return e, err
	})
	if err != nil {
		return Graph{}, err
	}
	rows, err = s.pool.Query(ctx, `
		SELECT `+nodeCols+` FROM knowledge_nodes n
		WHERE n.user_id = $1::uuid AND n.subject_id <> $2::uuid AND n.id IN (
			SELECT e.from_id FROM knowledge_edges e WHERE e.user_id = $1::uuid
			UNION SELECT e.to_id FROM knowledge_edges e WHERE e.user_id = $1::uuid)
		AND EXISTS (SELECT 1 FROM knowledge_edges e JOIN knowledge_nodes m ON m.user_id = e.user_id AND m.subject_id = $2::uuid
		            AND (m.id = e.from_id OR m.id = e.to_id) WHERE e.user_id = $1::uuid AND (e.from_id = n.id OR e.to_id = n.id))
		ORDER BY n.title, n.id`, uid, subjectID)
	if err != nil {
		return Graph{}, err
	}
	ext, err := collect(rows, scanNode)
	if err != nil {
		return Graph{}, err
	}
	counts := map[string]LinkCount{}
	rows, err = s.pool.Query(ctx, `
		SELECT l.node_id::text, count(l.document_id)::int, count(l.question_id)::int
		FROM knowledge_links l JOIN knowledge_nodes n ON n.id = l.node_id AND n.user_id = l.user_id
		WHERE l.user_id = $1::uuid AND n.subject_id = $2::uuid GROUP BY l.node_id`, uid, subjectID)
	if err != nil {
		return Graph{}, err
	}
	for rows.Next() {
		var id string
		var c LinkCount
		if err := rows.Scan(&id, &c.Documents, &c.Questions); err != nil {
			rows.Close()
			return Graph{}, err
		}
		counts[id] = c
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Graph{}, err
	}
	return Graph{Nodes: nodes, Edges: edges, External: ext, Links: counts}, nil
}

// ---- nodes ----

func (s *PGStore) CreateNode(ctx context.Context, uid string, in NodeInput) (Node, error) {
	var out Node
	err := s.inTx(ctx, uid, func(tx pgx.Tx) error {
		if err := subjectOwned(ctx, tx, uid, in.SubjectID); err != nil {
			return err
		}
		if err := topicOK(ctx, tx, uid, in.SubjectID, in.TopicID); err != nil {
			return err
		}
		if n, err := count(ctx, tx, "knowledge_nodes", uid); err != nil {
			return err
		} else if n >= MaxNodes {
			return ErrLimit
		}
		var parent Node
		if in.ParentID != nil {
			p, err := getNode(ctx, tx, uid, *in.ParentID)
			if err != nil {
				return err
			}
			if p.Status == StatusRejected {
				return &ConflictError{"the parent was rejected"}
			}
			parent = p
		}
		n, err := scanNode(tx.QueryRow(ctx, `
			INSERT INTO knowledge_nodes AS n (user_id, subject_id, topic_id, kind, title, origin, status)
			VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, 'student', 'confirmed')
			RETURNING `+nodeCols, uid, in.SubjectID, in.TopicID, in.Kind, in.Title))
		if err != nil {
			return err
		}
		if in.ParentID != nil {
			if _, err := addEdge(ctx, tx, uid, parent, n, EdgeContains, OriginStudent, StatusConfirmed, nil, nil); err != nil {
				return err
			}
		}
		out = n
		return nil
	})
	return out, err
}

func (s *PGStore) UpdateNode(ctx context.Context, uid, id string, in NodeUpdate) (Node, error) {
	var out Node
	err := s.inTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := getNode(ctx, tx, uid, id)
		if err != nil {
			return err
		}
		if err := topicOK(ctx, tx, uid, cur.SubjectID, in.TopicID); err != nil {
			return err
		}
		out, err = scanNode(tx.QueryRow(ctx, `
			UPDATE knowledge_nodes n SET title = $3, topic_id = $4::uuid WHERE n.id = $1::uuid AND n.user_id = $2::uuid
			RETURNING `+nodeCols, id, uid, in.Title, in.TopicID))
		return err
	})
	return out, err
}

// SetNodeStatus records the student's review. Confirming also confirms the suggested placement of the node
// under its parent. Rejecting rejects every relationship that touches the node.
func (s *PGStore) SetNodeStatus(ctx context.Context, uid, id, status string) (Node, error) {
	var out Node
	err := s.inTx(ctx, uid, func(tx pgx.Tx) error {
		n, err := scanNode(tx.QueryRow(ctx, `UPDATE knowledge_nodes n SET status = $3 WHERE n.id = $1::uuid AND n.user_id = $2::uuid RETURNING `+nodeCols, id, uid, status))
		if err != nil {
			return err
		}
		if status == StatusRejected {
			_, err = tx.Exec(ctx, `UPDATE knowledge_edges SET status = 'rejected' WHERE user_id = $1::uuid AND (from_id = $2::uuid OR to_id = $2::uuid) AND status <> 'rejected'`, uid, id)
		} else {
			_, err = tx.Exec(ctx, `
				UPDATE knowledge_edges e SET status = 'confirmed'
				WHERE e.user_id = $1::uuid AND e.to_id = $2::uuid AND e.kind = 'CONTAINS' AND e.status = 'suggested'
				  AND EXISTS (SELECT 1 FROM knowledge_nodes p WHERE p.id = e.from_id AND p.user_id = e.user_id AND p.status <> 'rejected')`, uid, id)
		}
		out = n
		return err
	})
	return out, err
}

func (s *PGStore) DeleteNode(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM knowledge_nodes WHERE id = $1::uuid AND user_id = $2::uuid`, id, uid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- edges ----

// reaches reports whether `target` can be reached from `start` by following live edges of one kind.
func reaches(ctx context.Context, q queryer, uid, kind, start, target, skipEdge string) (bool, error) {
	var found bool
	err := q.QueryRow(ctx, `
		WITH RECURSIVE walk(node_id, path) AS (
			SELECT e.to_id, ARRAY[e.from_id, e.to_id] FROM knowledge_edges e
			WHERE e.user_id = $1::uuid AND e.from_id = $3::uuid AND e.kind = $2 AND e.status <> 'rejected' AND e.id::text <> $5
			UNION ALL
			SELECT e.to_id, w.path || e.to_id FROM walk w
			JOIN knowledge_edges e ON e.from_id = w.node_id AND e.user_id = $1::uuid AND e.kind = $2 AND e.status <> 'rejected' AND e.id::text <> $5
			WHERE NOT e.to_id = ANY (w.path) AND cardinality(w.path) < 200
		)
		SELECT EXISTS (SELECT 1 FROM walk WHERE node_id = $4::uuid)`, uid, kind, start, target, skipEdge).Scan(&found)
	return found, err
}

// checkLive applies the rules that need existing edges: acyclic hierarchy, prerequisites and ordering, and
// at most one live parent per node. skipEdge is the edge being re-reviewed, if any.
func checkLive(ctx context.Context, q queryer, uid, kind, from, to, skipEdge string) error {
	if kind == EdgeContains || kind == EdgeRequires || kind == EdgeFollows {
		cyc, err := reaches(ctx, q, uid, kind, to, from, skipEdge)
		if err != nil {
			return err
		}
		if cyc {
			return ErrCycle
		}
	}
	if kind == EdgeContains {
		var parents int
		if err := q.QueryRow(ctx, `SELECT count(*)::int FROM knowledge_edges WHERE user_id = $1::uuid AND to_id = $2::uuid AND kind = 'CONTAINS' AND status <> 'rejected' AND id::text <> $3`, uid, to, skipEdge).Scan(&parents); err != nil {
			return err
		}
		if parents > 0 {
			return &ConflictError{"this item already has a parent; remove or reject that placement first, or use RELATED_TO"}
		}
	}
	return nil
}

// addEdge inserts one edge after all checks. A rejected edge with the same ends is revived instead.
func addEdge(ctx context.Context, tx pgx.Tx, uid string, from, to Node, kind, origin, status string, method *string, conf *float32) (Edge, error) {
	if from.Status == StatusRejected || to.Status == StatusRejected {
		return Edge{}, &ConflictError{"one of these items was rejected"}
	}
	if err := checkEdgeShape(kind, from, to); err != nil {
		return Edge{}, err
	}
	if kind == EdgeRelated && from.ID > to.ID { // stored once, in a fixed direction
		from, to = to, from
	}
	var existing Edge
	var have bool
	e, err := scanEdge(tx.QueryRow(ctx, `SELECT `+edgeCols+` FROM knowledge_edges e WHERE e.user_id = $1::uuid AND e.from_id = $2::uuid AND e.to_id = $3::uuid AND e.kind = $4`, uid, from.ID, to.ID, kind))
	switch {
	case err == nil:
		existing, have = e, true
	case !errors.Is(err, ErrNotFound):
		return Edge{}, err
	}
	if have && existing.Status != StatusRejected {
		return Edge{}, &ConflictError{"that relationship already exists"}
	}
	skip := ""
	if have {
		skip = existing.ID
	}
	if err := checkLive(ctx, tx, uid, kind, from.ID, to.ID, skip); err != nil {
		return Edge{}, err
	}
	if have {
		return scanEdge(tx.QueryRow(ctx, `UPDATE knowledge_edges e SET status = $2 WHERE e.id = $1::uuid RETURNING `+edgeCols, existing.ID, status))
	}
	if n, err := count(ctx, tx, "knowledge_edges", uid); err != nil {
		return Edge{}, err
	} else if n >= MaxEdges {
		return Edge{}, ErrLimit
	}
	return scanEdge(tx.QueryRow(ctx, `
		INSERT INTO knowledge_edges AS e (user_id, from_id, to_id, kind, origin, method, confidence, status)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6, $7, $8) RETURNING `+edgeCols, uid, from.ID, to.ID, kind, origin, method, conf, status))
}

func (s *PGStore) CreateEdge(ctx context.Context, uid string, in EdgeInput) (Edge, error) {
	var out Edge
	err := s.inTx(ctx, uid, func(tx pgx.Tx) error {
		from, err := getNode(ctx, tx, uid, in.FromID)
		if err != nil {
			return err
		}
		to, err := getNode(ctx, tx, uid, in.ToID)
		if err != nil {
			return err
		}
		out, err = addEdge(ctx, tx, uid, from, to, in.Kind, OriginStudent, StatusConfirmed, nil, nil)
		return err
	})
	return out, err
}

func (s *PGStore) SetEdgeStatus(ctx context.Context, uid, id, status string) (Edge, error) {
	var out Edge
	err := s.inTx(ctx, uid, func(tx pgx.Tx) error {
		cur, err := scanEdge(tx.QueryRow(ctx, `SELECT `+edgeCols+` FROM knowledge_edges e WHERE e.id = $1::uuid AND e.user_id = $2::uuid`, id, uid))
		if err != nil {
			return err
		}
		if status == StatusConfirmed && cur.Status == StatusRejected {
			// Reviving a rejected edge: both ends must be live and the rules must still hold.
			from, err := getNode(ctx, tx, uid, cur.FromID)
			if err != nil {
				return err
			}
			to, err := getNode(ctx, tx, uid, cur.ToID)
			if err != nil {
				return err
			}
			if from.Status == StatusRejected || to.Status == StatusRejected {
				return &ConflictError{"one of these items was rejected"}
			}
			if err := checkLive(ctx, tx, uid, cur.Kind, cur.FromID, cur.ToID, cur.ID); err != nil {
				return err
			}
		}
		out, err = scanEdge(tx.QueryRow(ctx, `UPDATE knowledge_edges e SET status = $3 WHERE e.id = $1::uuid AND e.user_id = $2::uuid RETURNING `+edgeCols, id, uid, status))
		return err
	})
	return out, err
}

func (s *PGStore) DeleteEdge(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM knowledge_edges WHERE id = $1::uuid AND user_id = $2::uuid`, id, uid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ---- import and bulk review ----

func (s *PGStore) Import(ctx context.Context, uid, subjectID string, parsed []ParsedNode, skipped int) (ImportResult, error) {
	res := ImportResult{Skipped: skipped}
	err := s.inTx(ctx, uid, func(tx pgx.Tx) error {
		if err := subjectOwned(ctx, tx, uid, subjectID); err != nil {
			return err
		}
		nNodes, err := count(ctx, tx, "knowledge_nodes", uid)
		if err != nil {
			return err
		}
		nEdges, err := count(ctx, tx, "knowledge_edges", uid)
		if err != nil {
			return err
		}
		if nNodes+len(parsed) > MaxNodes || nEdges+len(parsed) > MaxEdges {
			return ErrLimit
		}
		ids := make([]string, len(parsed))
		for i, p := range parsed {
			method, conf := p.Method, p.Confidence
			var id string
			err := tx.QueryRow(ctx, `
				INSERT INTO knowledge_nodes (user_id, subject_id, topic_id, kind, title, origin, method, confidence, status)
				VALUES ($1::uuid, $2::uuid,
				        (SELECT t.id FROM topics t WHERE t.user_id = $1::uuid AND t.subject_id = $2::uuid AND lower(t.title) = lower($4) AND $3 IN ('topic', 'subtopic') ORDER BY t.sort_order, t.id LIMIT 1),
				        $3, $4, 'extracted', $5, $6, 'suggested')
				ON CONFLICT (user_id, subject_id, kind, lower(title)) DO NOTHING RETURNING id::text`, uid, subjectID, p.Kind, p.Title, method, conf).Scan(&id)
			switch {
			case err == nil:
				res.CreatedNodes++
				ids[i] = id
				var linked bool
				if err := tx.QueryRow(ctx, `SELECT topic_id IS NOT NULL FROM knowledge_nodes WHERE id = $1::uuid`, id).Scan(&linked); err != nil {
					return err
				}
				if linked {
					res.LinkedTopics++
				}
				if p.Parent >= 0 && ids[p.Parent] != "" {
					tag, err := tx.Exec(ctx, `
						INSERT INTO knowledge_edges (user_id, from_id, to_id, kind, origin, method, confidence, status)
						SELECT $1::uuid, $2::uuid, $3::uuid, 'CONTAINS', 'extracted', $4, $5, 'suggested'
						WHERE NOT EXISTS (SELECT 1 FROM knowledge_edges x WHERE x.user_id = $1::uuid AND x.to_id = $3::uuid AND x.kind = 'CONTAINS' AND x.status <> 'rejected')`,
						uid, ids[p.Parent], id, method, conf)
					if err != nil {
						return err
					}
					res.CreatedEdges += int(tag.RowsAffected())
				}
			case errors.Is(err, pgx.ErrNoRows): // already there: reuse it as a parent, add nothing
				res.Skipped++
				if err := tx.QueryRow(ctx, `SELECT id::text FROM knowledge_nodes WHERE user_id = $1::uuid AND subject_id = $2::uuid AND kind = $3 AND lower(title) = lower($4)`, uid, subjectID, p.Kind, p.Title).Scan(&ids[i]); err != nil {
					return err
				}
			default:
				return err
			}
		}
		return nil
	})
	return res, err
}

func (s *PGStore) Bulk(ctx context.Context, uid, subjectID, action string) (BulkResult, error) {
	var res BulkResult
	err := s.inTx(ctx, uid, func(tx pgx.Tx) error {
		if err := subjectOwned(ctx, tx, uid, subjectID); err != nil {
			return err
		}
		if action == "confirm_suggested" {
			tag, err := tx.Exec(ctx, `UPDATE knowledge_nodes SET status = 'confirmed' WHERE user_id = $1::uuid AND subject_id = $2::uuid AND status = 'suggested'`, uid, subjectID)
			if err != nil {
				return err
			}
			res.Nodes = int(tag.RowsAffected())
			tag, err = tx.Exec(ctx, `
				UPDATE knowledge_edges e SET status = 'confirmed'
				WHERE e.user_id = $1::uuid AND e.status = 'suggested'
				  AND EXISTS (SELECT 1 FROM knowledge_nodes n WHERE n.id = e.to_id AND n.user_id = e.user_id AND n.subject_id = $2::uuid)
				  AND NOT EXISTS (SELECT 1 FROM knowledge_nodes n WHERE n.id IN (e.from_id, e.to_id) AND n.user_id = e.user_id AND n.status = 'rejected')`, uid, subjectID)
			if err != nil {
				return err
			}
			res.Edges = int(tag.RowsAffected())
			return nil
		}
		tag, err := tx.Exec(ctx, `DELETE FROM knowledge_edges e WHERE e.user_id = $1::uuid AND e.status = 'suggested'
			AND EXISTS (SELECT 1 FROM knowledge_nodes n WHERE n.id = e.to_id AND n.user_id = e.user_id AND n.subject_id = $2::uuid)`, uid, subjectID)
		if err != nil {
			return err
		}
		res.Edges = int(tag.RowsAffected())
		tag, err = tx.Exec(ctx, `DELETE FROM knowledge_nodes WHERE user_id = $1::uuid AND subject_id = $2::uuid AND status = 'suggested'`, uid, subjectID)
		res.Nodes = int(tag.RowsAffected())
		return err
	})
	return res, err
}

// ---- traversal ----

func (s *PGStore) Prerequisites(ctx context.Context, uid, nodeID string, includeSuggested bool) ([]Prereq, error) {
	if _, err := getNode(ctx, s.pool, uid, nodeID); err != nil {
		return nil, err
	}
	statuses := []string{StatusConfirmed}
	if includeSuggested {
		statuses = append(statuses, StatusSuggested)
	}
	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE walk(node_id, depth, path, all_confirmed) AS (
			SELECT e.to_id, 1, ARRAY[e.from_id, e.to_id], e.status = 'confirmed' FROM knowledge_edges e
			WHERE e.user_id = $1::uuid AND e.from_id = $2::uuid AND e.kind = 'REQUIRES' AND e.status = ANY ($3)
			UNION ALL
			SELECT e.to_id, w.depth + 1, w.path || e.to_id, w.all_confirmed AND e.status = 'confirmed' FROM walk w
			JOIN knowledge_edges e ON e.from_id = w.node_id AND e.user_id = $1::uuid AND e.kind = 'REQUIRES' AND e.status = ANY ($3)
			WHERE NOT e.to_id = ANY (w.path) AND w.depth < $4
		), best AS (
			SELECT DISTINCT ON (node_id) node_id, depth, all_confirmed FROM walk ORDER BY node_id, all_confirmed DESC, depth
		)
		SELECT `+nodeCols+`, b.depth, b.all_confirmed, t.status
		FROM best b JOIN knowledge_nodes n ON n.id = b.node_id AND n.user_id = $1::uuid AND n.status <> 'rejected'
		LEFT JOIN topics t ON t.id = n.topic_id AND t.user_id = n.user_id
		ORDER BY b.depth, n.title, n.id`, uid, nodeID, statuses, MaxDepth)
	if err != nil {
		return nil, err
	}
	return collect(rows, func(r pgx.Row) (Prereq, error) {
		var p Prereq
		err := r.Scan(&p.Node.ID, &p.Node.SubjectID, &p.Node.TopicID, &p.Node.Kind, &p.Node.Title, &p.Node.Origin, &p.Node.Method, &p.Node.Confidence, &p.Node.Status, &p.Depth, &p.AllConfirmed, &p.TopicStatus)
		return p, err
	})
}

func (s *PGStore) Gaps(ctx context.Context, uid, subjectID string) (GapReport, error) {
	if err := subjectOwned(ctx, s.pool, uid, subjectID); err != nil {
		return GapReport{}, err
	}
	rep := GapReport{Gaps: []Gap{}, Notes: []string{
		"A possible gap means: a topic you have started depends (by a relationship you confirmed) on a topic you have not started. It is a prompt to check, not a measure of what you know.",
		"Only confirmed relationships are used. Suggested ones count after you confirm them.",
	}}
	rows, err := s.pool.Query(ctx, `
		WITH RECURSIVE clo(root, node_id, depth, path) AS (
			SELECT e.from_id, e.to_id, 1, ARRAY[e.from_id, e.to_id] FROM knowledge_edges e
			JOIN knowledge_nodes n ON n.id = e.from_id AND n.user_id = e.user_id
			WHERE e.user_id = $1::uuid AND e.kind = 'REQUIRES' AND e.status = 'confirmed' AND n.subject_id = $2::uuid AND n.status <> 'rejected'
			UNION ALL
			SELECT c.root, e.to_id, c.depth + 1, c.path || e.to_id FROM clo c
			JOIN knowledge_edges e ON e.from_id = c.node_id AND e.user_id = $1::uuid AND e.kind = 'REQUIRES' AND e.status = 'confirmed'
			WHERE NOT e.to_id = ANY (c.path) AND c.depth < $3
		), pairs AS (SELECT DISTINCT ON (root, node_id) root, node_id, depth FROM clo ORDER BY root, node_id, depth)
		SELECT `+nodeCols+`, p.depth, tr.status, `+`pn.id::text, pn.subject_id::text, pn.topic_id::text, pn.kind, pn.title, pn.origin, pn.method, pn.confidence, pn.status, tp.status
		FROM pairs p
		JOIN knowledge_nodes n ON n.id = p.root AND n.user_id = $1::uuid
		JOIN knowledge_nodes pn ON pn.id = p.node_id AND pn.user_id = $1::uuid AND pn.status <> 'rejected'
		LEFT JOIN topics tr ON tr.id = n.topic_id AND tr.user_id = n.user_id
		LEFT JOIN topics tp ON tp.id = pn.topic_id AND tp.user_id = pn.user_id
		ORDER BY p.depth, n.title, pn.title, n.id, pn.id`, uid, subjectID, MaxDepth)
	if err != nil {
		return rep, err
	}
	defer rows.Close()
	for rows.Next() {
		var g Gap
		var rootTopic, preTopic *string
		if err := rows.Scan(&g.Node.ID, &g.Node.SubjectID, &g.Node.TopicID, &g.Node.Kind, &g.Node.Title, &g.Node.Origin, &g.Node.Method, &g.Node.Confidence, &g.Node.Status, &g.Depth, &rootTopic,
			&g.Prerequisite.ID, &g.Prerequisite.SubjectID, &g.Prerequisite.TopicID, &g.Prerequisite.Kind, &g.Prerequisite.Title, &g.Prerequisite.Origin, &g.Prerequisite.Method, &g.Prerequisite.Confidence, &g.Prerequisite.Status, &preTopic); err != nil {
			return rep, err
		}
		if rootTopic == nil || *rootTopic == "not_started" {
			continue // nothing started here, so no prerequisite can be missing
		}
		if preTopic == nil {
			rep.UnlinkedPrerequisites++
			continue
		}
		if *preTopic != "not_started" {
			continue
		}
		g.Reason = "You have " + map[string]string{"in_progress": "started", "done": "finished"}[*rootTopic] + " \"" + g.Node.Title + "\", which needs \"" + g.Prerequisite.Title + "\", and that is not started in your planner."
		rep.Gaps = append(rep.Gaps, g)
	}
	return rep, rows.Err()
}

// ---- links, suggestions, recommendations ----

func (s *PGStore) Links(ctx context.Context, uid, nodeID string) (Links, error) {
	if _, err := getNode(ctx, s.pool, uid, nodeID); err != nil {
		return Links{}, err
	}
	out := Links{Documents: []LinkedDoc{}, Questions: []LinkedQuestion{}}
	rows, err := s.pool.Query(ctx, `SELECT l.id::text, d.id::text, d.title FROM knowledge_links l
		JOIN documents d ON d.id = l.document_id AND d.user_id = l.user_id
		WHERE l.user_id = $1::uuid AND l.node_id = $2::uuid ORDER BY d.title, d.id`, uid, nodeID)
	if err != nil {
		return out, err
	}
	out.Documents, err = collect(rows, func(r pgx.Row) (LinkedDoc, error) {
		var d LinkedDoc
		return d, r.Scan(&d.LinkID, &d.ID, &d.Title)
	})
	if err != nil {
		return out, err
	}
	rows, err = s.pool.Query(ctx, `SELECT l.id::text, q.id::text, left(q.prompt, 200), q.kind, q.source_kind FROM knowledge_links l
		JOIN questions q ON q.id = l.question_id AND q.user_id = l.user_id
		WHERE l.user_id = $1::uuid AND l.node_id = $2::uuid ORDER BY l.created_at, q.id`, uid, nodeID)
	if err != nil {
		return out, err
	}
	out.Questions, err = collect(rows, func(r pgx.Row) (LinkedQuestion, error) {
		var q LinkedQuestion
		err := r.Scan(&q.LinkID, &q.ID, &q.Prompt, &q.Kind, &q.SourceKind)
		q.Relation = RelPractisedBy
		if q.SourceKind == "pyq" {
			q.Relation = RelAssessedBy
		}
		return q, err
	})
	return out, err
}

func (s *PGStore) AddLink(ctx context.Context, uid, nodeID string, in LinkInput) error {
	return s.inTx(ctx, uid, func(tx pgx.Tx) error {
		n, err := getNode(ctx, tx, uid, nodeID)
		if err != nil {
			return err
		}
		if n.Status == StatusRejected {
			return &ConflictError{"this item was rejected"}
		}
		var cnt int
		if err := tx.QueryRow(ctx, `SELECT count(*)::int FROM knowledge_links WHERE user_id = $1::uuid AND node_id = $2::uuid`, uid, nodeID).Scan(&cnt); err != nil {
			return err
		}
		if cnt >= MaxLinksPerNode {
			return ErrLimit
		}
		var ok bool
		if in.DocumentID != nil {
			err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM documents WHERE id = $1::uuid AND user_id = $2::uuid)`, *in.DocumentID, uid).Scan(&ok)
		} else {
			err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM questions WHERE id = $1::uuid AND user_id = $2::uuid)`, *in.QuestionID, uid).Scan(&ok)
		}
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `INSERT INTO knowledge_links (user_id, node_id, document_id, question_id) VALUES ($1::uuid, $2::uuid, $3::uuid, $4::uuid)`, uid, nodeID, in.DocumentID, in.QuestionID)
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return &ConflictError{"already linked"}
		}
		return err
	})
}

func (s *PGStore) DeleteLink(ctx context.Context, uid, linkID string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM knowledge_links WHERE id = $1::uuid AND user_id = $2::uuid`, linkID, uid)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) Suggestions(ctx context.Context, uid, nodeID string) ([]Suggestion, error) {
	n, err := getNode(ctx, s.pool, uid, nodeID)
	if err != nil {
		return nil, err
	}
	var out []Suggestion
	rows, err := s.pool.Query(ctx, `SELECT q.id::text, q.prompt, coalesce(q.unit, ''), array_to_string(q.tags, ' ') FROM questions q
		WHERE q.user_id = $1::uuid AND q.subject_id = $2::uuid
		  AND NOT EXISTS (SELECT 1 FROM knowledge_links l WHERE l.node_id = $3::uuid AND l.question_id = q.id)
		ORDER BY q.created_at DESC LIMIT 500`, uid, n.SubjectID, nodeID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, prompt, unit, tags string
		if err := rows.Scan(&id, &prompt, &unit, &tags); err != nil {
			rows.Close()
			return nil, err
		}
		if m, ok := MatchTitle(n.Title, prompt+" "+unit+" "+tags); ok {
			r := []rune(prompt)
			if len(r) > 100 {
				prompt = string(r[:100]) + "..."
			}
			out = append(out, Suggestion{Kind: "question", ID: id, Title: prompt, Matched: m})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	// Documents are matched on their title and file name only, not their full text.
	rows, err = s.pool.Query(ctx, `SELECT d.id::text, d.title, d.filename FROM documents d
		WHERE d.user_id = $1::uuid AND (d.subject_id = $2::uuid OR d.subject_id IS NULL)
		  AND NOT EXISTS (SELECT 1 FROM knowledge_links l WHERE l.node_id = $3::uuid AND l.document_id = d.id)
		ORDER BY d.created_at DESC LIMIT 200`, uid, n.SubjectID, nodeID)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, title, file string
		if err := rows.Scan(&id, &title, &file); err != nil {
			rows.Close()
			return nil, err
		}
		if m, ok := MatchTitle(n.Title, title+" "+file); ok {
			out = append(out, Suggestion{Kind: "document", ID: id, Title: title, Matched: m})
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if len(out[i].Matched) != len(out[j].Matched) {
			return len(out[i].Matched) > len(out[j].Matched)
		}
		return out[i].ID < out[j].ID
	})
	if len(out) > 10 {
		out = out[:10]
	}
	if out == nil {
		out = []Suggestion{}
	}
	return out, nil
}

func (s *PGStore) Recommendations(ctx context.Context, uid, subjectID string) (RecReport, error) {
	gaps, err := s.Gaps(ctx, uid, subjectID)
	if err != nil {
		return RecReport{}, err
	}
	rows, err := s.pool.Query(ctx, `
		SELECT `+nodeCols+`,
		       (SELECT count(*)::int FROM knowledge_links l WHERE l.node_id = n.id AND l.document_id IS NOT NULL),
		       (SELECT count(*)::int FROM knowledge_links l WHERE l.node_id = n.id AND l.question_id IS NOT NULL),
		       t.status
		FROM knowledge_nodes n LEFT JOIN topics t ON t.id = n.topic_id AND t.user_id = n.user_id
		WHERE n.user_id = $1::uuid AND n.subject_id = $2::uuid AND n.status = 'confirmed' AND n.kind IN ('topic', 'subtopic')
		ORDER BY n.id`, uid, subjectID)
	if err != nil {
		return RecReport{}, err
	}
	cov, err := collect(rows, func(r pgx.Row) (NodeCoverage, error) {
		var c NodeCoverage
		err := r.Scan(&c.Node.ID, &c.Node.SubjectID, &c.Node.TopicID, &c.Node.Kind, &c.Node.Title, &c.Node.Origin, &c.Node.Method, &c.Node.Confidence, &c.Node.Status, &c.Documents, &c.Questions, &c.TopicStatus)
		return c, err
	})
	if err != nil {
		return RecReport{}, err
	}
	return Recommend(gaps.Gaps, cov), nil
}
