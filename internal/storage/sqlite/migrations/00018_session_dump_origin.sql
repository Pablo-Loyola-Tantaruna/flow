-- +goose Up
-- origin tells native dumps from legacy tw-flow session notes imported as a
-- session's first dump; a legacy dump keeps its free text without the fixed
-- dump sections.
ALTER TABLE session_dumps ADD COLUMN origin TEXT NOT NULL DEFAULT 'native';

-- +goose Down
ALTER TABLE session_dumps DROP COLUMN origin;
