-- +goose Up
ALTER TABLE users ADD COLUMN activated_at DATETIME(3) NULL DEFAULT NULL;
UPDATE users SET activated_at=created_at;
CREATE TABLE staff_invitations (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT PRIMARY KEY,
  user_id BIGINT UNSIGNED NOT NULL,
  token_hash CHAR(64) NOT NULL,
  expires_at DATETIME(3) NOT NULL,
  used_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  UNIQUE KEY uq_staff_invitations_token (token_hash),
  KEY idx_staff_invitations_user (user_id),
  CONSTRAINT fk_staff_invitations_user FOREIGN KEY (user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
DROP TABLE staff_invitations;
ALTER TABLE users DROP COLUMN activated_at;
