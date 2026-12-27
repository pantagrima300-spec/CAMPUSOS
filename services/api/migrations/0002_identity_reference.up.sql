CREATE TABLE universities (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    name        text NOT NULL CHECK (length(btrim(name)) > 0),
    slug        text NOT NULL UNIQUE CHECK (slug ~ '^[a-z0-9]+(-[a-z0-9]+)*$'),
    country     text,
    source      text NOT NULL DEFAULT 'student' CHECK (source IN ('seed', 'student')),
    verified    boolean NOT NULL DEFAULT false,
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE departments (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    university_id  uuid NOT NULL REFERENCES universities(id) ON DELETE CASCADE,
    name           text NOT NULL CHECK (length(btrim(name)) > 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (university_id, name),
    UNIQUE (id, university_id)
);

CREATE TABLE programmes (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    university_id  uuid NOT NULL,
    department_id  uuid NOT NULL,
    name           text NOT NULL CHECK (length(btrim(name)) > 0),
    duration_terms integer CHECK (duration_terms IS NULL OR duration_terms BETWEEN 1 AND 24),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (department_id, name),
    FOREIGN KEY (department_id, university_id)
        REFERENCES departments (id, university_id) ON DELETE CASCADE
);
CREATE INDEX programmes_university_idx ON programmes (university_id);

CREATE TABLE users (
    id             uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    email          citext NOT NULL UNIQUE,
    password_hash  text NOT NULL,
    display_name   text NOT NULL CHECK (length(btrim(display_name)) > 0),
    created_at     timestamptz NOT NULL DEFAULT now(),
    updated_at     timestamptz NOT NULL DEFAULT now(),
    deleted_at     timestamptz
);

CREATE TRIGGER universities_updated BEFORE UPDATE ON universities FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER departments_updated  BEFORE UPDATE ON departments  FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER programmes_updated   BEFORE UPDATE ON programmes   FOR EACH ROW EXECUTE FUNCTION set_updated_at();
CREATE TRIGGER users_updated        BEFORE UPDATE ON users        FOR EACH ROW EXECUTE FUNCTION set_updated_at();
