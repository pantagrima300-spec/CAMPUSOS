-- Phase 1: sessions, personal workspace, audit log.

-- Who added a shared reference row (students may add their own university,
-- department or programme). SET NULL keeps the row if the account is deleted.
ALTER TABLE universities ADD COLUMN created_by uuid REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE departments  ADD COLUMN created_by uuid REFERENCES users(id) ON DELETE SET NULL;
ALTER TABLE programmes   ADD COLUMN created_by uuid REFERENCES users(id) ON DELETE SET NULL;

-- Lets a workspace prove its programme belongs to its department.
ALTER TABLE programmes ADD CONSTRAINT programmes_id_department_key UNIQUE (id, department_id);

-- Refresh tokens are stored only as SHA-256 hashes. A "family" is one login
-- session; reuse of a rotated token revokes the whole family.
CREATE TABLE refresh_tokens (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id     uuid NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    family_id   uuid NOT NULL,
    token_hash  bytea NOT NULL UNIQUE,
    expires_at  timestamptz NOT NULL,
    revoked_at  timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX refresh_tokens_user_idx ON refresh_tokens (user_id);
CREATE INDEX refresh_tokens_family_idx ON refresh_tokens (family_id);

-- The student's own academic workspace. These values are self-reported labels,
-- not official institutional records.
CREATE TABLE workspaces (
    user_id          uuid PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    university_id    uuid NOT NULL REFERENCES universities(id),
    department_id    uuid,
    programme_id     uuid,
    current_semester smallint NOT NULL CHECK (current_semester BETWEEN 1 AND 24),
    academic_year    text NOT NULL CHECK (academic_year ~ '^\d{4}-\d{2}$'),
    created_at       timestamptz NOT NULL DEFAULT now(),
    updated_at       timestamptz NOT NULL DEFAULT now(),
    CHECK (programme_id IS NULL OR department_id IS NOT NULL),
    FOREIGN KEY (department_id, university_id) REFERENCES departments (id, university_id),
    FOREIGN KEY (programme_id, department_id)  REFERENCES programmes (id, department_id)
);
CREATE TRIGGER workspaces_updated BEFORE UPDATE ON workspaces FOR EACH ROW EXECUTE FUNCTION set_updated_at();

-- Security-relevant events. Never store passwords, tokens or document content.
CREATE TABLE audit_log (
    id         bigserial PRIMARY KEY,
    user_id    uuid REFERENCES users(id) ON DELETE SET NULL,
    action     text NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX audit_log_user_idx ON audit_log (user_id, created_at DESC);
