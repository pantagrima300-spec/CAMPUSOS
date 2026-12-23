package practice

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

func mapCollectionErr(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) && pgErr.Code == "23505" {
		return ErrNameTaken
	}
	return mapErr(err)
}

func (s *PGStore) ListCollections(ctx context.Context, uid string) ([]Collection, error) {
	rows, err := s.pool.Query(ctx, `
SELECT c.id::text, c.name, c.description, c.created_at,
       (SELECT count(*) FROM question_collection_items i WHERE i.collection_id = c.id AND i.user_id = c.user_id)::int
  FROM question_collections c WHERE c.user_id = $1::uuid ORDER BY lower(c.name)`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Collection{}
	for rows.Next() {
		var c Collection
		if err := rows.Scan(&c.ID, &c.Name, &c.Description, &c.CreatedAt, &c.Questions); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateCollection(ctx context.Context, uid string, in CollectionInput) (string, error) {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return "", err
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext('practice_collections:' || $1))`, uid); err != nil {
		return "", err
	}
	var n int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM question_collections WHERE user_id = $1::uuid`, uid).Scan(&n); err != nil {
		return "", err
	}
	if n >= MaxCollections {
		return "", ErrCollectionFull
	}
	var id string
	if err := tx.QueryRow(ctx, `INSERT INTO question_collections (user_id, name, description) VALUES ($1::uuid, $2, $3) RETURNING id::text`,
		uid, in.Name, ptrIfSet(in.Description)).Scan(&id); err != nil {
		return "", mapCollectionErr(err)
	}
	return id, tx.Commit(ctx)
}

func (s *PGStore) UpdateCollection(ctx context.Context, uid, id string, in CollectionInput) error {
	tag, err := s.pool.Exec(ctx, `UPDATE question_collections SET name = $3, description = $4 WHERE user_id = $1::uuid AND id = $2::uuid`,
		uid, id, in.Name, ptrIfSet(in.Description))
	if err != nil {
		return mapCollectionErr(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) DeleteCollection(ctx context.Context, uid, id string) error {
	tag, err := s.pool.Exec(ctx, `DELETE FROM question_collections WHERE user_id = $1::uuid AND id = $2::uuid`, uid, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// SetCollectionMember adds or removes a question. Both must belong to the student; adding twice is fine.
func (s *PGStore) SetCollectionMember(ctx context.Context, uid, collectionID, questionID string, on bool) error {
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM question_collections WHERE user_id = $1::uuid AND id = $2::uuid)
	   AND EXISTS (SELECT 1 FROM questions WHERE user_id = $1::uuid AND id = $3::uuid)`, uid, collectionID, questionID).Scan(&ok); err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	if on {
		_, err := s.pool.Exec(ctx, `INSERT INTO question_collection_items (collection_id, question_id, user_id) VALUES ($1::uuid, $2::uuid, $3::uuid) ON CONFLICT DO NOTHING`,
			collectionID, questionID, uid)
		return mapErr(err)
	}
	_, err := s.pool.Exec(ctx, `DELETE FROM question_collection_items WHERE user_id = $1::uuid AND collection_id = $2::uuid AND question_id = $3::uuid`, uid, collectionID, questionID)
	return err
}

func (s *PGStore) QuestionCollections(ctx context.Context, uid, questionID string) ([]string, error) {
	var ok bool
	if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM questions WHERE user_id = $1::uuid AND id = $2::uuid)`, uid, questionID).Scan(&ok); err != nil {
		return nil, err
	}
	if !ok {
		return nil, ErrNotFound
	}
	rows, err := s.pool.Query(ctx, `SELECT collection_id::text FROM question_collection_items WHERE user_id = $1::uuid AND question_id = $2::uuid ORDER BY added_at`, uid, questionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}
