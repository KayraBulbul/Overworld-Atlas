-- +goose Up
CREATE TABLE pending_uploads (
  upload_id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users (user_id) ON DELETE CASCADE,
  purpose TEXT NOT NULL CHECK (purpose IN ('screenshot', 'story_cover')),
  object_key TEXT NOT NULL UNIQUE,
  thumb_key TEXT NOT NULL UNIQUE,
  content_type TEXT NOT NULL,
  thumb_content_type TEXT NOT NULL DEFAULT 'image/webp',
  size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
  thumb_size_bytes BIGINT NOT NULL CHECK (thumb_size_bytes > 0),
  width INTEGER NOT NULL CHECK (width > 0),
  height INTEGER NOT NULL CHECK (height > 0),
  created_at TIMESTAMPTZ NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL
);

CREATE INDEX idx_pending_uploads_expires_at
  ON pending_uploads (expires_at ASC);

CREATE INDEX idx_pending_uploads_user_id
  ON pending_uploads (user_id, expires_at DESC);

CREATE TABLE screenshots (
  screenshot_id UUID PRIMARY KEY,
  uploader_id UUID NOT NULL REFERENCES players (player_id),
  title TEXT NOT NULL,
  caption TEXT NOT NULL DEFAULT '',
  object_key TEXT NOT NULL UNIQUE,
  thumb_key TEXT NOT NULL UNIQUE,
  content_type TEXT NOT NULL,
  size_bytes BIGINT NOT NULL CHECK (size_bytes > 0),
  width INTEGER NOT NULL CHECK (width > 0),
  height INTEGER NOT NULL CHECK (height > 0),
  taken_at TIMESTAMPTZ NOT NULL,
  dimension TEXT CHECK (dimension IN ('overworld', 'nether', 'end')),
  coord_x INTEGER,
  coord_y INTEGER,
  coord_z INTEGER,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL,
  CONSTRAINT chk_screenshots_coords_pair CHECK (
    (coord_x IS NULL AND coord_y IS NULL AND coord_z IS NULL)
    OR (coord_x IS NOT NULL AND coord_z IS NOT NULL)
  )
);

CREATE INDEX idx_screenshots_feed
  ON screenshots (created_at DESC, screenshot_id DESC);

CREATE INDEX idx_screenshots_dimension_feed
  ON screenshots (dimension, created_at DESC, screenshot_id DESC)
  WHERE dimension IS NOT NULL;

CREATE INDEX idx_screenshots_uploader
  ON screenshots (uploader_id, created_at DESC, screenshot_id DESC);

ALTER TABLE stories
  ADD COLUMN cover_object_key TEXT,
  ADD COLUMN cover_thumb_key TEXT,
  ADD COLUMN cover_width INTEGER,
  ADD COLUMN cover_height INTEGER,
  ADD CONSTRAINT chk_stories_cover_complete CHECK (
    (
      cover_object_key IS NULL
      AND cover_thumb_key IS NULL
      AND cover_width IS NULL
      AND cover_height IS NULL
    )
    OR (
      cover_object_key IS NOT NULL
      AND cover_thumb_key IS NOT NULL
      AND cover_width > 0
      AND cover_height > 0
    )
  );

-- +goose Down
ALTER TABLE stories
  DROP CONSTRAINT IF EXISTS chk_stories_cover_complete,
  DROP COLUMN IF EXISTS cover_height,
  DROP COLUMN IF EXISTS cover_width,
  DROP COLUMN IF EXISTS cover_thumb_key,
  DROP COLUMN IF EXISTS cover_object_key;

DROP TABLE IF EXISTS screenshots;
DROP TABLE IF EXISTS pending_uploads;
