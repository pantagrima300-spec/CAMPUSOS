-- Extensions required across the platform.
-- vector : embeddings for the AI Study Assistant (Phase 5)
-- citext : case-insensitive email addresses
CREATE EXTENSION IF NOT EXISTS vector;
CREATE EXTENSION IF NOT EXISTS citext;

-- Shared trigger to keep updated_at accurate.
CREATE OR REPLACE FUNCTION set_updated_at() RETURNS trigger AS $$
BEGIN
    NEW.updated_at = now();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;
