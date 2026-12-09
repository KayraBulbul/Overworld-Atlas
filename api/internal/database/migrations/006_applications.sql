-- +goose Up
CREATE TABLE applications (
  application_id UUID PRIMARY KEY,
  user_id UUID NOT NULL REFERENCES users (user_id) ON DELETE CASCADE,
  minecraft_username TEXT NOT NULL,
  minecraft_uuid UUID,
  introduction TEXT NOT NULL,
  rules_accepted_at TIMESTAMPTZ NOT NULL,
  status TEXT NOT NULL CHECK (
    status IN ('pending', 'approved', 'denied', 'withdrawn')
  ),
  decision_reason TEXT,
  admin_note TEXT,
  reviewed_by UUID REFERENCES users (user_id) ON DELETE SET NULL,
  reviewed_at TIMESTAMPTZ,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE UNIQUE INDEX idx_applications_one_pending_per_user
  ON applications (user_id)
  WHERE status = 'pending';

CREATE INDEX idx_applications_user_created
  ON applications (user_id, created_at DESC);

CREATE INDEX idx_applications_status_created
  ON applications (status, created_at ASC);

-- +goose Down
DROP TABLE IF EXISTS applications;
