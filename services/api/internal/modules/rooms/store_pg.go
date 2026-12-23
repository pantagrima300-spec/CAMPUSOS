package rooms

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PGStore holds every rooms query. Callers must establish membership first (Membership);
// mutating methods that publish an event write it in the same transaction as the change and
// return it so the caller can broadcast it after commit.
type PGStore struct{ pool *pgxpool.Pool }

func NewPGStore(pool *pgxpool.Pool) *PGStore { return &PGStore{pool: pool} }

func isUnique(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}
func isFK(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23503"
}
func noRows(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

func (s *PGStore) inTx(ctx context.Context, fn func(t pgx.Tx) error) error {
	t, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = t.Rollback(ctx) }()
	if err := fn(t); err != nil {
		return err
	}
	return t.Commit(ctx)
}

// appendEvent assigns the room's next sequence number and records the event.
func appendEvent(ctx context.Context, t pgx.Tx, roomID, typ string, payload any, sender string) (*Event, error) {
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	if payload == nil {
		raw = []byte("{}")
	}
	var seq int64
	var at time.Time
	if err := t.QueryRow(ctx, `UPDATE study_rooms SET last_seq = last_seq + 1 WHERE id = $1 RETURNING last_seq`, roomID).Scan(&seq); err != nil {
		return nil, err
	}
	var snd any
	if sender != "" {
		snd = sender
	}
	if err := t.QueryRow(ctx, `INSERT INTO room_events (room_id, seq, type, payload, sender_id) VALUES ($1,$2,$3,$4::jsonb,$5::uuid) RETURNING created_at`,
		roomID, seq, typ, string(raw), snd).Scan(&at); err != nil {
		return nil, err
	}
	if _, err := t.Exec(ctx, `DELETE FROM room_events WHERE room_id = $1 AND seq <= $2`, roomID, seq-EventRetention); err != nil {
		return nil, err
	}
	return &Event{Seq: seq, Type: typ, Payload: raw, At: at, SenderID: sender}, nil
}

// ---- membership ----

// Membership returns the caller's role and the room's status. ErrNotFound for non-members.
func (s *PGStore) Membership(ctx context.Context, roomID, uid string) (role, status string, err error) {
	err = s.pool.QueryRow(ctx, `SELECT m.role, r.status FROM room_members m JOIN study_rooms r ON r.id = m.room_id WHERE m.room_id = $1 AND m.user_id = $2`, roomID, uid).Scan(&role, &status)
	return role, status, noRows(err)
}

// ---- rooms ----

func (s *PGStore) CreateRoom(ctx context.Context, uid string, in RoomInput) (string, error) {
	var id string
	for attempt := 0; attempt < 5; attempt++ {
		err := s.inTx(ctx, func(t pgx.Tx) error {
			var owned int
			if err := t.QueryRow(ctx, `SELECT count(*) FROM study_rooms WHERE owner_id = $1 AND status = 'open'`, uid).Scan(&owned); err != nil {
				return err
			}
			if owned >= MaxOwnedRooms {
				return ErrLimit
			}
			if err := t.QueryRow(ctx, `
INSERT INTO study_rooms (owner_id, university_id, title, goal, subject_label, visibility, invite_code)
VALUES ($1, (SELECT university_id FROM workspaces WHERE user_id = $1), $2, $3, $4, $5, $6) RETURNING id::text`,
				uid, in.Title, in.Goal, in.SubjectLabel, in.Visibility, NewInviteCode()).Scan(&id); err != nil {
				return err
			}
			if _, err := t.Exec(ctx, `INSERT INTO room_members (room_id, user_id, role) VALUES ($1,$2,'owner')`, id, uid); err != nil {
				return err
			}
			_, err := t.Exec(ctx, `INSERT INTO room_timers (room_id) VALUES ($1)`, id)
			return err
		})
		if isUnique(err) { // invite-code collision: pick another code
			continue
		}
		return id, err
	}
	return "", errors.New("could not allocate an invite code")
}

const roomSelect = `
SELECT r.id::text, r.title, r.goal, r.subject_label, r.visibility, r.status, m.role,
       (SELECT count(*) FROM room_members x WHERE x.room_id = r.id)::int,
       o.id::text, o.display_name, r.invite_code, r.last_seq, r.created_at
  FROM study_rooms r
  JOIN room_members m ON m.room_id = r.id AND m.user_id = $1
  JOIN users o ON o.id = r.owner_id`

func scanRoom(row pgx.Row) (Room, error) {
	var r Room
	var code string
	if err := row.Scan(&r.ID, &r.Title, &r.Goal, &r.SubjectLabel, &r.Visibility, &r.Status, &r.MyRole, &r.MemberCount, &r.Owner.ID, &r.Owner.DisplayName, &code, &r.LastSeq, &r.CreatedAt); err != nil {
		return r, err
	}
	if r.MyRole == "owner" || r.MyRole == "moderator" {
		r.InviteCode = &code
	}
	return r, nil
}

func (s *PGStore) GetRoom(ctx context.Context, roomID, uid string) (Room, error) {
	r, err := scanRoom(s.pool.QueryRow(ctx, roomSelect+` WHERE r.id = $2`, uid, roomID))
	return r, noRows(err)
}

func (s *PGStore) MyRooms(ctx context.Context, uid string) ([]Room, error) {
	rows, err := s.pool.Query(ctx, roomSelect+` ORDER BY (r.status = 'open') DESC, r.created_at DESC LIMIT 100`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Room{}
	for rows.Next() {
		r, err := scanRoom(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Discover lists open discoverable rooms from the student's own university that they have not
// joined, are not removed from, and whose owner has not blocked them.
func (s *PGStore) Discover(ctx context.Context, uid, q string) ([]DiscoverItem, error) {
	rows, err := s.pool.Query(ctx, `
SELECT r.id::text, r.title, r.goal, r.subject_label,
       (SELECT count(*) FROM room_members x WHERE x.room_id = r.id)::int, o.id::text, o.display_name
  FROM study_rooms r JOIN users o ON o.id = r.owner_id
 WHERE r.visibility = 'discoverable' AND r.status = 'open'
   AND (r.university_id IS NULL OR r.university_id = (SELECT university_id FROM workspaces WHERE user_id = $1))
   AND NOT EXISTS (SELECT 1 FROM room_members m WHERE m.room_id = r.id AND m.user_id = $1)
   AND NOT EXISTS (SELECT 1 FROM room_removed d WHERE d.room_id = r.id AND d.user_id = $1)
   AND NOT EXISTS (SELECT 1 FROM user_blocks b WHERE b.blocker_id = r.owner_id AND b.blocked_id = $1)
   AND ($2 = '' OR r.title ILIKE '%' || $2 || '%' OR r.subject_label ILIKE '%' || $2 || '%')
 ORDER BY r.created_at DESC LIMIT 50`, uid, escapeLike(q))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DiscoverItem{}
	for rows.Next() {
		var d DiscoverItem
		if err := rows.Scan(&d.ID, &d.Title, &d.Goal, &d.SubjectLabel, &d.MemberCount, &d.Owner.ID, &d.Owner.DisplayName); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func escapeLike(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		if r == '%' || r == '_' || r == '\\' {
			out = append(out, '\\')
		}
		out = append(out, r)
	}
	return string(out)
}

// join adds uid to the room after the access rule has been checked in the same transaction.
func (s *PGStore) join(ctx context.Context, uid string, find func(t pgx.Tx) (roomID string, err error)) (string, *Event, error) {
	var roomID string
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		id, err := find(t)
		if err != nil {
			return err
		}
		roomID = id
		var status, owner string
		if err := t.QueryRow(ctx, `SELECT status, owner_id::text FROM study_rooms WHERE id = $1 FOR UPDATE`, id).Scan(&status, &owner); err != nil {
			return noRows(err)
		}
		var blocked, removed, member bool
		if err := t.QueryRow(ctx, `SELECT
  EXISTS (SELECT 1 FROM user_blocks WHERE blocker_id = $2::uuid AND blocked_id = $3::uuid),
  EXISTS (SELECT 1 FROM room_removed WHERE room_id = $1 AND user_id = $3),
  EXISTS (SELECT 1 FROM room_members WHERE room_id = $1 AND user_id = $3)`, id, owner, uid).Scan(&blocked, &removed, &member); err != nil {
			return err
		}
		switch {
		case blocked:
			return ErrNotFound // do not reveal the block
		case member:
			return ErrAlreadyIn
		case removed:
			return ErrRemoved
		case status != "open":
			return ErrClosed
		}
		var count, joined int
		if err := t.QueryRow(ctx, `SELECT (SELECT count(*) FROM room_members WHERE room_id = $1), (SELECT count(*) FROM room_members WHERE user_id = $2)`, id, uid).Scan(&count, &joined); err != nil {
			return err
		}
		if count >= MaxMembers {
			return ErrFull
		}
		if joined >= MaxJoinedRooms {
			return ErrLimit
		}
		if _, err := t.Exec(ctx, `INSERT INTO room_members (room_id, user_id, role) VALUES ($1,$2,'member')`, id, uid); err != nil {
			return err
		}
		ev, err = appendEvent(ctx, t, id, "members.changed", nil, "")
		return err
	})
	return roomID, ev, err
}

func (s *PGStore) RoomIDByCode(ctx context.Context, code string) (string, error) {
	var id string
	err := s.pool.QueryRow(ctx, `SELECT id::text FROM study_rooms WHERE invite_code = $1`, code).Scan(&id)
	return id, noRows(err)
}

func (s *PGStore) JoinByCode(ctx context.Context, uid, code string) (string, *Event, error) {
	return s.join(ctx, uid, func(t pgx.Tx) (string, error) {
		var id string
		return id, noRows(t.QueryRow(ctx, `SELECT id::text FROM study_rooms WHERE invite_code = $1`, code).Scan(&id))
	})
}

// JoinDiscoverable only works for discoverable rooms in the student's university scope.
func (s *PGStore) JoinDiscoverable(ctx context.Context, uid, roomID string) (string, *Event, error) {
	return s.join(ctx, uid, func(t pgx.Tx) (string, error) {
		var id string
		return id, noRows(t.QueryRow(ctx, `
SELECT r.id::text FROM study_rooms r
 WHERE r.id = $1 AND r.visibility = 'discoverable'
   AND (r.university_id IS NULL OR r.university_id = (SELECT university_id FROM workspaces WHERE user_id = $2))`, roomID, uid).Scan(&id))
	})
}

func (s *PGStore) Leave(ctx context.Context, roomID, uid string) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		tag, err := t.Exec(ctx, `DELETE FROM room_members WHERE room_id = $1 AND user_id = $2 AND role <> 'owner'`, roomID, uid)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrOwnerRules
		}
		ev, err = appendEvent(ctx, t, roomID, "members.changed", nil, "")
		return err
	})
	return ev, err
}

// RemoveMember removes target. actorRole is read by the caller; owners are never removable
// and moderators can only remove plain members. The removed student cannot rejoin alone.
func (s *PGStore) RemoveMember(ctx context.Context, roomID, actor, actorRole, target string) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		tag, err := t.Exec(ctx, `DELETE FROM room_members WHERE room_id = $1 AND user_id = $2 AND role <> 'owner' AND ($3 = 'owner' OR role = 'member')`, roomID, target, actorRole)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrBadTarget
		}
		if _, err := t.Exec(ctx, `INSERT INTO room_removed (room_id, user_id, removed_by) VALUES ($1,$2,$3) ON CONFLICT DO NOTHING`, roomID, target, actor); err != nil {
			return err
		}
		ev, err = appendEvent(ctx, t, roomID, "members.changed", nil, "")
		return err
	})
	return ev, err
}

func (s *PGStore) SetRole(ctx context.Context, roomID, target, role string) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		tag, err := t.Exec(ctx, `UPDATE room_members SET role = $3 WHERE room_id = $1 AND user_id = $2 AND role <> 'owner'`, roomID, target, role)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrBadTarget
		}
		ev, err = appendEvent(ctx, t, roomID, "members.changed", nil, "")
		return err
	})
	return ev, err
}

func (s *PGStore) UpdateRoom(ctx context.Context, roomID string, in RoomInput) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		if _, err := t.Exec(ctx, `UPDATE study_rooms SET title=$2, goal=$3, subject_label=$4, visibility=$5 WHERE id=$1`, roomID, in.Title, in.Goal, in.SubjectLabel, in.Visibility); err != nil {
			return err
		}
		var err error
		ev, err = appendEvent(ctx, t, roomID, "room.changed", nil, "")
		return err
	})
	return ev, err
}

func (s *PGStore) RegenerateCode(ctx context.Context, roomID string) (string, error) {
	for i := 0; i < 5; i++ {
		code := NewInviteCode()
		_, err := s.pool.Exec(ctx, `UPDATE study_rooms SET invite_code = $2 WHERE id = $1`, roomID, code)
		if isUnique(err) {
			continue
		}
		return code, err
	}
	return "", errors.New("could not allocate an invite code")
}

func (s *PGStore) Close(ctx context.Context, roomID string) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		if _, err := t.Exec(ctx, `UPDATE study_rooms SET status='closed', closed_at=now() WHERE id=$1`, roomID); err != nil {
			return err
		}
		// a closed room no longer runs a timer
		if _, err := t.Exec(ctx, `UPDATE room_timers SET status='idle', ends_at=NULL, remaining_seconds=NULL, duration_seconds=0 WHERE room_id=$1`, roomID); err != nil {
			return err
		}
		var err error
		ev, err = appendEvent(ctx, t, roomID, "room.closed", nil, "")
		return err
	})
	return ev, err
}

func (s *PGStore) Members(ctx context.Context, roomID string, online map[string]bool) ([]Member, error) {
	rows, err := s.pool.Query(ctx, `
SELECT m.user_id::text, u.display_name, m.role, m.joined_at FROM room_members m JOIN users u ON u.id = m.user_id
 WHERE m.room_id = $1 ORDER BY (m.role = 'owner') DESC, (m.role = 'moderator') DESC, lower(u.display_name), m.user_id`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Member{}
	for rows.Next() {
		var m Member
		if err := rows.Scan(&m.UserID, &m.DisplayName, &m.Role, &m.JoinedAt); err != nil {
			return nil, err
		}
		m.Online = online[m.UserID]
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *PGStore) IsMember(ctx context.Context, roomID, uid string) (bool, error) {
	var ok bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM room_members WHERE room_id=$1 AND user_id=$2)`, roomID, uid).Scan(&ok)
	return ok, err
}

// ---- tasks ----

const taskSelect = `SELECT t.id::text, t.title, t.status, t.assigned_to::text, a.display_name, t.created_by::text, t.created_at
  FROM room_tasks t LEFT JOIN users a ON a.id = t.assigned_to`

func scanTask(row pgx.Row) (Task, error) {
	var t Task
	err := row.Scan(&t.ID, &t.Title, &t.Status, &t.AssignedTo, &t.AssigneeName, &t.CreatedBy, &t.CreatedAt)
	return t, err
}

func (s *PGStore) ListTasks(ctx context.Context, roomID string) ([]Task, error) {
	rows, err := s.pool.Query(ctx, taskSelect+` WHERE t.room_id = $1 ORDER BY (t.status = 'done'), t.created_at LIMIT 200`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Task{}
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PGStore) GetTask(ctx context.Context, roomID, id string) (Task, error) {
	t, err := scanTask(s.pool.QueryRow(ctx, taskSelect+` WHERE t.room_id = $1 AND t.id = $2`, roomID, id))
	return t, noRows(err)
}

func (s *PGStore) CreateTask(ctx context.Context, roomID, uid string, in TaskInput) (string, *Event, error) {
	var id string
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		var n int
		if err := t.QueryRow(ctx, `SELECT count(*) FROM room_tasks WHERE room_id = $1`, roomID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxTasksPerRoom {
			return ErrLimit
		}
		if err := t.QueryRow(ctx, `INSERT INTO room_tasks (room_id, title, assigned_to, created_by) VALUES ($1,$2,$3::uuid,$4) RETURNING id::text`, roomID, in.Title, in.AssignedTo, uid).Scan(&id); err != nil {
			if isFK(err) {
				return ErrBadTarget
			}
			return err
		}
		var err error
		ev, err = appendEvent(ctx, t, roomID, "tasks.changed", nil, "")
		return err
	})
	return id, ev, err
}

// TaskPatch changes only the fields that are set. AssignSet distinguishes "leave alone" from
// "unassign" (AssignSet true with a nil AssignedTo).
type TaskPatch struct {
	Title      *string
	Status     *string
	AssignSet  bool
	AssignedTo *string
}

func (s *PGStore) UpdateTask(ctx context.Context, roomID, id string, p TaskPatch) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		tag, err := t.Exec(ctx, `
UPDATE room_tasks SET title = COALESCE($3, title), status = COALESCE($4, status),
       assigned_to = CASE WHEN $5 THEN $6::uuid ELSE assigned_to END
 WHERE room_id = $1 AND id = $2`, roomID, id, p.Title, p.Status, p.AssignSet, p.AssignedTo)
		if err != nil {
			if isFK(err) {
				return ErrBadTarget
			}
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		ev, err = appendEvent(ctx, t, roomID, "tasks.changed", nil, "")
		return err
	})
	return ev, err
}

func (s *PGStore) DeleteTask(ctx context.Context, roomID, id string) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		tag, err := t.Exec(ctx, `DELETE FROM room_tasks WHERE room_id = $1 AND id = $2`, roomID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		ev, err = appendEvent(ctx, t, roomID, "tasks.changed", nil, "")
		return err
	})
	return ev, err
}

// ---- messages ----

// ListMessages returns up to limit messages older than beforeSeq (0 = newest), oldest first,
// leaving out senders the caller has blocked.
func (s *PGStore) ListMessages(ctx context.Context, roomID, uid string, beforeSeq int64, limit int) ([]Message, error) {
	rows, err := s.pool.Query(ctx, `
SELECT * FROM (
  SELECT m.id::text, m.seq, m.sender_id::text, COALESCE(u.display_name, 'Former member'), m.content, m.created_at
    FROM room_messages m LEFT JOIN users u ON u.id = m.sender_id
   WHERE m.room_id = $1 AND ($3 = 0 OR m.seq < $3)
     AND NOT EXISTS (SELECT 1 FROM user_blocks b WHERE b.blocker_id = $2 AND b.blocked_id = m.sender_id)
   ORDER BY m.seq DESC LIMIT $4) x ORDER BY seq`, roomID, uid, beforeSeq, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		if err := rows.Scan(&m.ID, &m.Seq, &m.SenderID, &m.SenderName, &m.Content, &m.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateMessage(ctx context.Context, roomID, uid, content string) (Message, *Event, error) {
	var m Message
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		if err := t.QueryRow(ctx, `
WITH ins AS (INSERT INTO room_messages (room_id, sender_id, content) VALUES ($1,$2,$3) RETURNING id, seq, sender_id, content, created_at)
SELECT ins.id::text, ins.seq, ins.sender_id::text, u.display_name, ins.content, ins.created_at FROM ins JOIN users u ON u.id = ins.sender_id`,
			roomID, uid, content).Scan(&m.ID, &m.Seq, &m.SenderID, &m.SenderName, &m.Content, &m.CreatedAt); err != nil {
			return err
		}
		var err error
		ev, err = appendEvent(ctx, t, roomID, "message.created", m, uid)
		return err
	})
	return m, ev, err
}

// MessageSender returns who wrote a message (nil if the account is gone).
func (s *PGStore) MessageSender(ctx context.Context, roomID, id string) (*string, error) {
	var sender *string
	err := s.pool.QueryRow(ctx, `SELECT sender_id::text FROM room_messages WHERE room_id = $1 AND id = $2`, roomID, id).Scan(&sender)
	return sender, noRows(err)
}

func (s *PGStore) DeleteMessage(ctx context.Context, roomID, id string) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		tag, err := t.Exec(ctx, `DELETE FROM room_messages WHERE room_id = $1 AND id = $2`, roomID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		ev, err = appendEvent(ctx, t, roomID, "message.deleted", map[string]string{"id": id}, "")
		return err
	})
	return ev, err
}

// ---- timer ----

func (s *PGStore) GetTimer(ctx context.Context, roomID string) (TimerRow, error) {
	var r TimerRow
	err := s.pool.QueryRow(ctx, `SELECT phase, status, duration_seconds, ends_at, remaining_seconds FROM room_timers WHERE room_id = $1`, roomID).
		Scan(&r.Phase, &r.Status, &r.DurationSeconds, &r.EndsAt, &r.RemainingSeconds)
	return r, noRows(err)
}

// ApplyTimer reads the timer under a row lock, applies the change and records the event, so two
// people pressing buttons at once get a consistent result.
func (s *PGStore) ApplyTimer(ctx context.Context, roomID, uid string, now time.Time, a TimerAction) (Timer, *Event, error) {
	now = now.UTC().Truncate(time.Microsecond) // PostgreSQL keeps microseconds; keep reads and events identical
	var view Timer
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		var cur TimerRow
		if err := t.QueryRow(ctx, `SELECT phase, status, duration_seconds, ends_at, remaining_seconds FROM room_timers WHERE room_id = $1 FOR UPDATE`, roomID).
			Scan(&cur.Phase, &cur.Status, &cur.DurationSeconds, &cur.EndsAt, &cur.RemainingSeconds); err != nil {
			return noRows(err)
		}
		next, err := Apply(cur, a, now)
		if err != nil {
			return err
		}
		if _, err := t.Exec(ctx, `UPDATE room_timers SET phase=$2, status=$3, duration_seconds=$4, ends_at=$5, remaining_seconds=$6, updated_by=$7, updated_at=now() WHERE room_id=$1`,
			roomID, next.Phase, next.Status, next.DurationSeconds, next.EndsAt, next.RemainingSeconds, uid); err != nil {
			return err
		}
		view = next.View(now)
		ev, err = appendEvent(ctx, t, roomID, "timer.updated", view, "")
		return err
	})
	return view, ev, err
}

// ---- resources ----

func (s *PGStore) ListResources(ctx context.Context, roomID string) ([]Resource, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id::text, r.title, r.url, r.added_by::text, COALESCE(u.display_name, 'Former member'), r.created_at
  FROM room_resources r LEFT JOIN users u ON u.id = r.added_by WHERE r.room_id = $1 ORDER BY r.created_at LIMIT 100`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Resource{}
	for rows.Next() {
		var r Resource
		if err := rows.Scan(&r.ID, &r.Title, &r.URL, &r.AddedBy, &r.AddedByName, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) AddResource(ctx context.Context, roomID, uid string, in ResourceInput) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		var n int
		if err := t.QueryRow(ctx, `SELECT count(*) FROM room_resources WHERE room_id = $1`, roomID).Scan(&n); err != nil {
			return err
		}
		if n >= MaxResourcesRoom {
			return ErrLimit
		}
		if _, err := t.Exec(ctx, `INSERT INTO room_resources (room_id, title, url, added_by) VALUES ($1,$2,$3,$4)`, roomID, in.Title, in.URL, uid); err != nil {
			return err
		}
		var err error
		ev, err = appendEvent(ctx, t, roomID, "resources.changed", nil, "")
		return err
	})
	return ev, err
}

func (s *PGStore) ResourceAdder(ctx context.Context, roomID, id string) (*string, error) {
	var by *string
	err := s.pool.QueryRow(ctx, `SELECT added_by::text FROM room_resources WHERE room_id = $1 AND id = $2`, roomID, id).Scan(&by)
	return by, noRows(err)
}

func (s *PGStore) DeleteResource(ctx context.Context, roomID, id string) (*Event, error) {
	var ev *Event
	err := s.inTx(ctx, func(t pgx.Tx) error {
		tag, err := t.Exec(ctx, `DELETE FROM room_resources WHERE room_id = $1 AND id = $2`, roomID, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		ev, err = appendEvent(ctx, t, roomID, "resources.changed", nil, "")
		return err
	})
	return ev, err
}

// ---- reports and blocks ----

// CreateReport stores a report. A message or user target must belong to this room.
func (s *PGStore) CreateReport(ctx context.Context, roomID, uid string, in ReportInput) error {
	switch in.TargetType {
	case "message":
		var ok bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM room_messages WHERE room_id=$1 AND id=$2)`, roomID, *in.TargetID).Scan(&ok); err != nil {
			return err
		}
		if !ok {
			return ErrBadTarget
		}
	case "user":
		ok, err := s.IsMember(ctx, roomID, *in.TargetID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrBadTarget
		}
	}
	_, err := s.pool.Exec(ctx, `INSERT INTO room_reports (room_id, reporter_id, target_type, target_id, reason) VALUES ($1,$2,$3,$4::uuid,$5)`, roomID, uid, in.TargetType, in.TargetID, in.Reason)
	return err
}

func (s *PGStore) ListReports(ctx context.Context, roomID string) ([]Report, error) {
	rows, err := s.pool.Query(ctx, `SELECT r.id::text, COALESCE(u.display_name,'Former member'), r.target_type, r.target_id::text, r.reason, r.created_at
  FROM room_reports r LEFT JOIN users u ON u.id = r.reporter_id WHERE r.room_id = $1 ORDER BY r.created_at DESC LIMIT 100`, roomID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Report{}
	for rows.Next() {
		var r Report
		if err := rows.Scan(&r.ID, &r.ReporterName, &r.TargetType, &r.TargetID, &r.Reason, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *PGStore) ListBlocks(ctx context.Context, uid string) ([]Person, error) {
	rows, err := s.pool.Query(ctx, `SELECT u.id::text, u.display_name FROM user_blocks b JOIN users u ON u.id = b.blocked_id WHERE b.blocker_id = $1 ORDER BY lower(u.display_name)`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Person{}
	for rows.Next() {
		var p Person
		if err := rows.Scan(&p.ID, &p.DisplayName); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

// BlockedSet returns the ids this student has blocked.
func (s *PGStore) BlockedSet(ctx context.Context, uid string) (map[string]bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT blocked_id::text FROM user_blocks WHERE blocker_id = $1`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// Block requires that the two students share at least one room, so ids cannot be probed.
func (s *PGStore) Block(ctx context.Context, uid, target string) error {
	if uid == target {
		return ErrBadTarget
	}
	tag, err := s.pool.Exec(ctx, `
INSERT INTO user_blocks (blocker_id, blocked_id)
SELECT $1::uuid, $2::uuid WHERE EXISTS (
  SELECT 1 FROM room_members a JOIN room_members b ON a.room_id = b.room_id WHERE a.user_id = $1 AND b.user_id = $2)
ON CONFLICT DO NOTHING`, uid, target)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var already bool
		if err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM user_blocks WHERE blocker_id=$1 AND blocked_id=$2)`, uid, target).Scan(&already); err != nil {
			return err
		}
		if !already {
			return ErrNotFound
		}
	}
	return nil
}

func (s *PGStore) Unblock(ctx context.Context, uid, target string) error {
	_, err := s.pool.Exec(ctx, `DELETE FROM user_blocks WHERE blocker_id = $1 AND blocked_id = $2`, uid, target)
	return err
}

// ---- events ----

// EventsAfter returns retained events with seq > after. gap is true when events the client
// has not seen have already been trimmed, so it must reload instead of replaying.
func (s *PGStore) EventsAfter(ctx context.Context, roomID string, after int64) (evs []Event, gap bool, err error) {
	var last, oldest int64
	if err := s.pool.QueryRow(ctx, `SELECT last_seq, COALESCE((SELECT min(seq) FROM room_events WHERE room_id = $1), 0) FROM study_rooms WHERE id = $1`, roomID).Scan(&last, &oldest); err != nil {
		return nil, false, noRows(err)
	}
	if after >= last {
		return nil, false, nil
	}
	if oldest > after+1 {
		return nil, true, nil
	}
	rows, err := s.pool.Query(ctx, `SELECT seq, type, payload, created_at, COALESCE(sender_id::text,'') FROM room_events WHERE room_id = $1 AND seq > $2 ORDER BY seq LIMIT $3`, roomID, after, EventRetention)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	for rows.Next() {
		var e Event
		var raw []byte
		if err := rows.Scan(&e.Seq, &e.Type, &raw, &e.At, &e.SenderID); err != nil {
			return nil, false, err
		}
		e.Payload = raw
		evs = append(evs, e)
	}
	return evs, false, rows.Err()
}

func (s *PGStore) Audit(ctx context.Context, uid, action string) {
	_, _ = s.pool.Exec(ctx, `INSERT INTO audit_log (user_id, action) VALUES ($1::uuid, $2)`, uid, action)
}
