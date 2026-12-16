-- +goose Up
ALTER TABLE messages ADD COLUMN is_forwarded TINYINT(1) NOT NULL DEFAULT 0;

-- +goose Down
ALTER TABLE messages DROP COLUMN is_forwarded;
