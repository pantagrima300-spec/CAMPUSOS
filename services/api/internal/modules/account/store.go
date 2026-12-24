// Package account lets a student leave and take their data with them: delete the account (after proving who
// they are again) and export their own rows. Both are schema-driven where possible, so a table added in a
// later phase is covered without anyone remembering to update a list.
package account

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Never exported: credentials and operational logs that are not the student's study data.
var notExported = []string{"refresh_tokens", "audit_log", "schema_migrations"}

// Derived or binary columns left out of an export (embeddings can be recomputed from the text).
var skippedTypes = []string{"vector", "bytea"}

type Store interface {
	PasswordHash(ctx context.Context, uid string) (string, error)
	// Delete removes the account and everything that belongs to it. Rooms the student owns pass to their
	// longest-standing member, or are deleted when nobody else is in them.
	Delete(ctx context.Context, uid string) (Deleted, error)
	// Export streams the student's own data as JSON.
	Export(ctx context.Context, uid string, now time.Time, w io.Writer) error
}

type Deleted struct {
	RoomsHandedOver int `json:"rooms_handed_over"`
	RoomsDeleted    int `json:"rooms_deleted"`
}

var ErrNotFound = errors.New("account not found")

type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func (s *PGStore) PasswordHash(ctx context.Context, uid string) (string, error) {
	var h string
	err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1::uuid AND deleted_at IS NULL`, uid).Scan(&h)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrNotFound
	}
	return h, err
}

func (s *PGStore) Delete(ctx context.Context, uid string) (Deleted, error) {
	var out Deleted
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	// study_rooms.owner_id cascades from users, so deleting an owner would silently delete the room and
	// every other member's messages. Hand each room over first, inside the same transaction.
	rows, err := tx.Query(ctx, `SELECT id::text FROM study_rooms WHERE owner_id = $1::uuid ORDER BY id FOR UPDATE`, uid)
	if err != nil {
		return out, err
	}
	var rooms []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return out, err
		}
		rooms = append(rooms, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}
	for _, room := range rooms {
		var next string
		err := tx.QueryRow(ctx, `SELECT user_id::text FROM room_members WHERE room_id = $1::uuid AND user_id <> $2::uuid ORDER BY joined_at, user_id LIMIT 1`, room, uid).Scan(&next)
		if errors.Is(err, pgx.ErrNoRows) {
			out.RoomsDeleted++ // nobody else is in it: it goes with the account
			continue
		}
		if err != nil {
			return out, err
		}
		// One owner per room is enforced by a unique index, so the old owner's membership goes first.
		if _, err := tx.Exec(ctx, `DELETE FROM room_members WHERE room_id = $1::uuid AND user_id = $2::uuid`, room, uid); err != nil {
			return out, err
		}
		if _, err := tx.Exec(ctx, `UPDATE room_members SET role = 'owner' WHERE room_id = $1::uuid AND user_id = $2::uuid`, room, next); err != nil {
			return out, err
		}
		if _, err := tx.Exec(ctx, `UPDATE study_rooms SET owner_id = $2::uuid WHERE id = $1::uuid`, room, next); err != nil {
			return out, err
		}
		out.RoomsHandedOver++
	}

	tag, err := tx.Exec(ctx, `DELETE FROM users WHERE id = $1::uuid AND deleted_at IS NULL`, uid)
	if err != nil {
		return out, err
	}
	if tag.RowsAffected() == 0 {
		return out, ErrNotFound
	}
	// No user id here on purpose: the account no longer exists and the event must not keep an identifier.
	if _, err := tx.Exec(ctx, `INSERT INTO audit_log (user_id, action) VALUES (NULL, $1)`,
		fmt.Sprintf("account.deleted:rooms_handed_over=%d:rooms_deleted=%d", out.RoomsHandedOver, out.RoomsDeleted)); err != nil {
		return out, err
	}
	return out, tx.Commit(ctx)
}

type tableSpec struct {
	Name string
	Skip []string
}

// exportTables finds every base table with a user_id column, so tables added later are exported without a code change.
func exportTables(ctx context.Context, q pgx.Tx) ([]tableSpec, error) {
	rows, err := q.Query(ctx, `
SELECT c.table_name,
       COALESCE((SELECT array_agg(v.column_name::text) FROM information_schema.columns v
                  WHERE v.table_schema = c.table_schema AND v.table_name = c.table_name AND v.udt_name = ANY($1)), '{}')
  FROM information_schema.columns c
  JOIN information_schema.tables t ON t.table_schema = c.table_schema AND t.table_name = c.table_name AND t.table_type = 'BASE TABLE'
 WHERE c.table_schema = 'public' AND c.column_name = 'user_id' AND c.table_name <> ALL($2)
 ORDER BY c.table_name`, skippedTypes, notExported)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []tableSpec
	for rows.Next() {
		var t tableSpec
		if err := rows.Scan(&t.Name, &t.Skip); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PGStore) Export(ctx context.Context, uid string, now time.Time, w io.Writer) error {
	// One consistent snapshot, read-only.
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx) //nolint:errcheck

	var email, name string
	var created time.Time
	if err := tx.QueryRow(ctx, `SELECT email::text, display_name, created_at FROM users WHERE id = $1::uuid AND deleted_at IS NULL`, uid).Scan(&email, &name, &created); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	tables, err := exportTables(ctx, tx)
	if err != nil {
		return err
	}
	head, _ := jsonString(map[string]any{
		"schema_version": SchemaVersion, "exported_at": now.UTC().Format(time.RFC3339),
		"account": map[string]any{"email": email, "display_name": name, "created_at": created.UTC().Format(time.RFC3339)},
		"notes":   exportNote,
	})
	// head is a complete object; reopen it so the tables can be streamed into it.
	if _, err := io.WriteString(w, strings.TrimSuffix(head, "}")+`,"tables":{`); err != nil {
		return err
	}
	first := true
	write := func(name, sql string, args ...any) error {
		if !first {
			if _, err := io.WriteString(w, ","); err != nil {
				return err
			}
		}
		first = false
		key, _ := jsonString(name)
		if _, err := io.WriteString(w, key+":["); err != nil {
			return err
		}
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		n := 0
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			if n > 0 {
				if _, err := io.WriteString(w, ","); err != nil {
					return err
				}
			}
			if _, err := w.Write(raw); err != nil {
				return err
			}
			n++
		}
		if err := rows.Err(); err != nil {
			return err
		}
		_, err = io.WriteString(w, "]")
		return err
	}
	for _, t := range tables {
		if !validIdent(t.Name) {
			return fmt.Errorf("unexpected table name %q", t.Name)
		}
		if err := write(t.Name, fmt.Sprintf(`SELECT (to_jsonb(t) - $2::text[])::text FROM %s t WHERE t.user_id = $1::uuid`, pgx.Identifier{t.Name}.Sanitize()), uid, t.Skip); err != nil {
			return err
		}
	}
	// Messages the student wrote in rooms: their own words, not other members'.
	if err := write("room_messages_written", `SELECT to_jsonb(m)::text FROM room_messages m WHERE m.sender_id = $1::uuid ORDER BY m.created_at`, uid); err != nil {
		return err
	}
	_, err = io.WriteString(w, "}}")
	return err
}

func validIdent(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !(r == '_' || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')) {
			return false
		}
	}
	return true
}
