-- +goose Up
ALTER TABLE stories
ADD COLUMN excerpt_is_auto BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE users (
  user_id UUID PRIMARY KEY,
  discord_id TEXT NOT NULL UNIQUE,
  discord_username TEXT NOT NULL,
  discord_global_name TEXT,
  discord_avatar TEXT,
  role TEXT NOT NULL CHECK (role IN ('applicant', 'member', 'admin')),
  player_id UUID UNIQUE REFERENCES players (player_id) ON DELETE SET NULL,
  theme_preference TEXT CHECK (theme_preference IN ('light', 'dark')),
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE sessions (
  session_id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users (user_id) ON DELETE CASCADE,
  token_hash TEXT NOT NULL UNIQUE,
  expires_at TIMESTAMPTZ NOT NULL,
  last_seen_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_sessions_user_id ON sessions (user_id);
CREATE INDEX idx_sessions_expires_at ON sessions (expires_at);

-- +goose Down
DROP TABLE IF EXISTS sessions;
DROP TABLE IF EXISTS users;
ALTER TABLE stories
DROP COLUMN IF EXISTS excerpt_is_auto;
