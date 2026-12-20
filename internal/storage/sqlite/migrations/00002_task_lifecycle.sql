-- +goose Up
ALTER TABLE tasks ADD COLUMN started_at TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN completed_at TEXT NOT NULL DEFAULT '';
ALTER TABLE tasks ADD COLUMN disposition TEXT NOT NULL DEFAULT '';

-- +goose Down
-- No schema rollback: keep the columns and their stored lifecycle data.
