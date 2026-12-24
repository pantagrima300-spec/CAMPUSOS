package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

// ---- actions (PostgreSQL) ----

func (s *PGStore) ListSubjectRefs(ctx context.Context, uid string) ([]SubjectRef, error) {
	rows, err := s.pool.Query(ctx, `SELECT id::text, name FROM subjects WHERE user_id = $1 ORDER BY semester DESC, name LIMIT 60`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SubjectRef
	for rows.Next() {
		var r SubjectRef
		if err := rows.Scan(&r.ID, &r.Name); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) CountActionsSince(ctx context.Context, uid string, since time.Time) (int, error) {
	var n int
	err := s.pool.QueryRow(ctx, `SELECT count(*) FROM assistant_actions WHERE user_id = $1 AND created_at >= $2 AND status <> 'info'`, uid, since).Scan(&n)
	return n, err
}

func (s *PGStore) CreateActions(ctx context.Context, uid, conversationID, messageID string, actions []NewAction, expires time.Time) ([]ActionView, error) {
	out := make([]ActionView, 0, len(actions))
	for _, a := range actions {
		params, err := json.Marshal(a.Params)
		if err != nil {
			return nil, err
		}
		var v ActionView
		err = s.pool.QueryRow(ctx, `
INSERT INTO assistant_actions (user_id, conversation_id, message_id, kind, params, summary, status, from_documents, expires_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9)
RETURNING id::text, kind, summary, status, COALESCE(error, ''), from_documents, expires_at`,
			uid, conversationID, messageID, a.Kind, params, a.Summary, a.Status, a.FromDocuments, expires).
			Scan(&v.ID, &v.Kind, &v.Summary, &v.Status, &v.Error, &v.FromDocuments, &v.ExpiresAt)
		if err != nil {
			return nil, mapErr(err)
		}
		v.Fields, v.To = a.Params.Fields, a.Params.To
		out = append(out, v)
	}
	return out, nil
}

func scanActionView(row interface{ Scan(...any) error }) (ActionView, string, error) {
	var v ActionView
	var raw []byte
	var msgID string
	if err := row.Scan(&v.ID, &msgID, &v.Kind, &v.Summary, &v.Status, &v.Error, &v.FromDocuments, &v.ExpiresAt, &raw); err != nil {
		return v, "", err
	}
	var p actionParams
	_ = json.Unmarshal(raw, &p)
	v.Fields, v.To = p.Fields, p.To
	if v.Fields == nil {
		v.Fields = []ActionField{}
	}
	// A proposal that waited too long is shown as expired even if nothing has touched the row yet.
	if v.Status == "proposed" && !v.ExpiresAt.After(time.Now()) {
		v.Status = "expired"
	}
	return v, msgID, nil
}

const actionCols = `id::text, message_id::text, kind, summary, status, COALESCE(error, ''), from_documents, expires_at, params`

func (s *PGStore) ActionsForMessages(ctx context.Context, uid string, ids []string) (map[string][]ActionView, error) {
	out := map[string][]ActionView{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT `+actionCols+` FROM assistant_actions WHERE user_id = $1 AND message_id = ANY($2::uuid[]) ORDER BY created_at, id`, uid, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		v, msgID, err := scanActionView(rows)
		if err != nil {
			return nil, err
		}
		out[msgID] = append(out[msgID], v)
	}
	return out, rows.Err()
}

func (s *PGStore) GetActionView(ctx context.Context, uid, id string) (ActionView, error) {
	v, _, err := scanActionView(s.pool.QueryRow(ctx, `SELECT `+actionCols+` FROM assistant_actions WHERE user_id = $1 AND id = $2`, uid, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return v, ErrNotFound
	}
	return v, err
}

func (s *PGStore) ClaimAction(ctx context.Context, uid, id string) (storedAction, int, error) {
	var a storedAction
	var raw []byte
	err := s.pool.QueryRow(ctx, `
UPDATE assistant_actions SET status = 'confirmed', decided_at = now()
 WHERE user_id = $1 AND id = $2 AND status = 'proposed' AND expires_at > now()
RETURNING kind, params`, uid, id).Scan(&a.Kind, &raw)
	if err == nil {
		_ = json.Unmarshal(raw, &a.params)
		return a, claimOK, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return a, 0, err
	}
	var status string
	var expired bool
	err = s.pool.QueryRow(ctx, `SELECT status, expires_at <= now() FROM assistant_actions WHERE user_id = $1 AND id = $2`, uid, id).Scan(&status, &expired)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return a, claimMissing, nil
	case err != nil:
		return a, 0, err
	case status == "expired" || (status == "proposed" && expired):
		_, _ = s.pool.Exec(ctx, `UPDATE assistant_actions SET status = 'expired', decided_at = now() WHERE user_id = $1 AND id = $2 AND status = 'proposed'`, uid, id)
		return a, claimExpired, nil
	}
	return a, claimDecided, nil
}

func (s *PGStore) FinishAction(ctx context.Context, uid, id, status, errText string) error {
	_, err := s.pool.Exec(ctx, `UPDATE assistant_actions SET status = $3, error = NULLIF($4, '') WHERE user_id = $1 AND id = $2 AND status = 'confirmed'`, uid, id, status, errText)
	return err
}

func (s *PGStore) CancelAction(ctx context.Context, uid, id string) (bool, error) {
	tag, err := s.pool.Exec(ctx, `UPDATE assistant_actions SET status = 'cancelled', decided_at = now() WHERE user_id = $1 AND id = $2 AND status = 'proposed' AND expires_at > now()`, uid, id)
	return tag.RowsAffected() == 1, err
}
