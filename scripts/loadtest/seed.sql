-- Synthetic volume for the load test. Run against a THROW-AWAY database only (scripts/loadtest/run.sh does).
-- Adds background students (never log in) and gives every student the same synthetic study data.
--   psql -v bg_users=300 -v subjects=3 -v topics=30 -v questions=150 -v sessions=4 -f seed.sql
\set ON_ERROR_STOP on
BEGIN;

INSERT INTO users (id, email, password_hash, display_name)
SELECT gen_random_uuid(), 'bg' || g || '@load.test', 'not-a-real-hash', 'Background ' || g
FROM generate_series(1, :bg_users) g
ON CONFLICT (email) DO NOTHING;

-- Only students that have no subjects yet, so the script can be re-run after adding load users.
CREATE TEMP TABLE targets AS
SELECT u.id FROM users u WHERE NOT EXISTS (SELECT 1 FROM subjects s WHERE s.user_id = u.id);

INSERT INTO subjects (id, user_id, name, semester)
SELECT gen_random_uuid(), t.id, 'Subject ' || s, 4 FROM targets t, generate_series(1, :subjects) s;

INSERT INTO topics (id, user_id, subject_id, title, difficulty, estimated_minutes, status, sort_order)
SELECT gen_random_uuid(), s.user_id, s.id, 'Topic ' || n, 1 + (n % 5), 30 + (n % 6) * 15,
       (ARRAY['not_started','in_progress','done'])[1 + (n % 3)], n
FROM subjects s JOIN targets t ON t.id = s.user_id, generate_series(1, :topics) n;

INSERT INTO questions (id, user_id, subject_id, topic_id, kind, prompt, difficulty, source_kind, model_answer, tags)
SELECT gen_random_uuid(), tp.user_id, tp.subject_id, tp.id, 'conceptual', 'Explain ' || tp.title || ' (' || q || ')',
       1 + (q % 3), 'own', 'A model answer.', ARRAY['unit' || (q % 4)]
FROM topics tp JOIN targets t ON t.id = tp.user_id, generate_series(1, GREATEST(1, :questions / :topics / :subjects)) q;

CREATE TEMP TABLE new_sessions AS
SELECT gen_random_uuid() AS id, t.id AS user_id, n
FROM targets t, generate_series(1, :sessions) n;

INSERT INTO practice_sessions (id, user_id, filters, status, created_at, completed_at)
SELECT id, user_id, '{}'::jsonb, 'completed', now() - (n || ' days')::interval, now() - (n || ' days')::interval + interval '30 minutes'
FROM new_sessions;

INSERT INTO practice_session_questions (session_id, user_id, position, question_id)
SELECT ns.id, ns.user_id, row_number() OVER (PARTITION BY ns.id ORDER BY q.id), q.id
FROM new_sessions ns JOIN questions q ON q.user_id = ns.user_id;

INSERT INTO question_attempts (id, user_id, session_id, question_id, self_correct, is_correct, seconds, created_at, confidence)
SELECT gen_random_uuid(), ns.user_id, ns.id, q.id, (random() < 0.6), (random() < 0.6), 20 + (random() * 100)::int,
       now() - (ns.n || ' days')::interval + (random() * interval '30 minutes'), 1 + (random() * 2)::int
FROM new_sessions ns JOIN questions q ON q.user_id = ns.user_id;

COMMIT;
ANALYZE;
SELECT (SELECT count(*) FROM users) AS users, (SELECT count(*) FROM topics) AS topics,
       (SELECT count(*) FROM questions) AS questions, (SELECT count(*) FROM question_attempts) AS attempts;
