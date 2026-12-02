-- +goose Up
CREATE TABLE departments (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, code VARCHAR(30) NOT NULL, name VARCHAR(120) NOT NULL,
  description TEXT NULL, is_active TINYINT(1) NOT NULL DEFAULT 1,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3), updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id), UNIQUE KEY uq_departments_code (code), UNIQUE KEY uq_departments_name (name), KEY idx_departments_active (is_active)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE users (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, department_id BIGINT UNSIGNED NULL,
  employee_code VARCHAR(50) NOT NULL, name VARCHAR(150) NOT NULL, email VARCHAR(190) NOT NULL, password_hash VARCHAR(255) NOT NULL,
  phone VARCHAR(30) NULL, avatar_path VARCHAR(500) NULL, job_title VARCHAR(120) NULL, bio VARCHAR(500) NULL,
  is_active TINYINT(1) NOT NULL DEFAULT 1, last_seen_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3), updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY (id), UNIQUE KEY uq_users_employee_code (employee_code), UNIQUE KEY uq_users_email (email),
  KEY idx_users_department_active (department_id,is_active), KEY idx_users_name (name),
  CONSTRAINT fk_users_department FOREIGN KEY (department_id) REFERENCES departments(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE roles (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, name VARCHAR(100) NOT NULL, guard_name VARCHAR(30) NOT NULL DEFAULT 'web', description VARCHAR(255) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3), updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), UNIQUE KEY uq_roles_name_guard(name,guard_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE permissions (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, name VARCHAR(120) NOT NULL, guard_name VARCHAR(30) NOT NULL DEFAULT 'web', description VARCHAR(255) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3), updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), UNIQUE KEY uq_permissions_name_guard(name,guard_name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE role_has_permissions (
  role_id BIGINT UNSIGNED NOT NULL, permission_id BIGINT UNSIGNED NOT NULL, PRIMARY KEY(role_id,permission_id), KEY idx_rhp_permission(permission_id),
  CONSTRAINT fk_rhp_role FOREIGN KEY(role_id) REFERENCES roles(id) ON DELETE CASCADE,
  CONSTRAINT fk_rhp_permission FOREIGN KEY(permission_id) REFERENCES permissions(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- Polymorphic assignments intentionally have no FK on model_id: future model_type
-- values may refer to tables other than users. Services constrain model_type='User'.
CREATE TABLE model_has_roles (
  role_id BIGINT UNSIGNED NOT NULL, model_type VARCHAR(100) NOT NULL, model_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY(role_id,model_type,model_id), KEY idx_mhr_model(model_type,model_id),
  CONSTRAINT fk_mhr_role FOREIGN KEY(role_id) REFERENCES roles(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE model_has_permissions (
  permission_id BIGINT UNSIGNED NOT NULL, model_type VARCHAR(100) NOT NULL, model_id BIGINT UNSIGNED NOT NULL,
  PRIMARY KEY(permission_id,model_type,model_id), KEY idx_mhp_model(model_type,model_id),
  CONSTRAINT fk_mhp_permission FOREIGN KEY(permission_id) REFERENCES permissions(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE user_sessions (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, user_id BIGINT UNSIGNED NOT NULL, token_hash CHAR(64) NOT NULL,
  device_name VARCHAR(150) NULL, ip_address VARCHAR(45) NULL, user_agent VARCHAR(500) NULL,
  expires_at DATETIME(3) NOT NULL, revoked_at DATETIME(3) NULL, created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), UNIQUE KEY uq_sessions_token_hash(token_hash), KEY idx_sessions_user_active(user_id,revoked_at,expires_at), KEY idx_sessions_expiry(expires_at),
  CONSTRAINT fk_sessions_user FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE conversations (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, type ENUM('DIRECT','GROUP','CHANNEL') NOT NULL, direct_key VARCHAR(50) NULL,
  name VARCHAR(150) NULL, description VARCHAR(500) NULL, avatar_path VARCHAR(500) NULL, is_official TINYINT(1) NOT NULL DEFAULT 0,
  created_by BIGINT UNSIGNED NOT NULL, last_message_id BIGINT UNSIGNED NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3), updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), UNIQUE KEY uq_conversations_direct_key(direct_key), KEY idx_conversations_creator(created_by), KEY idx_conversations_last_message(last_message_id), KEY idx_conversations_type_official(type,is_official),
  CONSTRAINT fk_conversations_creator FOREIGN KEY(created_by) REFERENCES users(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE conversation_members (
  conversation_id BIGINT UNSIGNED NOT NULL, user_id BIGINT UNSIGNED NOT NULL, member_role ENUM('OWNER','ADMIN','MEMBER') NOT NULL DEFAULT 'MEMBER',
  joined_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3), left_at DATETIME(3) NULL, last_read_message_id BIGINT UNSIGNED NULL,
  is_muted TINYINT(1) NOT NULL DEFAULT 0, is_archived TINYINT(1) NOT NULL DEFAULT 0,
  PRIMARY KEY(conversation_id,user_id), KEY idx_members_user_active(user_id,left_at,is_archived), KEY idx_members_last_read(last_read_message_id),
  CONSTRAINT fk_members_conversation FOREIGN KEY(conversation_id) REFERENCES conversations(id) ON DELETE CASCADE,
  CONSTRAINT fk_members_user FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE messages (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, conversation_id BIGINT UNSIGNED NOT NULL, sender_id BIGINT UNSIGNED NOT NULL,
  client_message_id CHAR(36) NOT NULL, reply_to_message_id BIGINT UNSIGNED NULL, message_type ENUM('TEXT','IMAGE','FILE','AUDIO','SYSTEM') NOT NULL DEFAULT 'TEXT',
  body TEXT NULL, edited_at DATETIME(3) NULL, deleted_at DATETIME(3) NULL, created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), UNIQUE KEY uq_messages_sender_client(sender_id,client_message_id), KEY idx_messages_conversation_cursor(conversation_id,id), KEY idx_messages_reply(reply_to_message_id), KEY idx_messages_created(created_at),
  CONSTRAINT fk_messages_conversation FOREIGN KEY(conversation_id) REFERENCES conversations(id) ON DELETE CASCADE,
  CONSTRAINT fk_messages_sender FOREIGN KEY(sender_id) REFERENCES users(id) ON DELETE RESTRICT,
  CONSTRAINT fk_messages_reply FOREIGN KEY(reply_to_message_id) REFERENCES messages(id) ON DELETE SET NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

ALTER TABLE conversations ADD CONSTRAINT fk_conversations_last_message FOREIGN KEY(last_message_id) REFERENCES messages(id) ON DELETE SET NULL;
ALTER TABLE conversation_members ADD CONSTRAINT fk_members_last_read FOREIGN KEY(last_read_message_id) REFERENCES messages(id) ON DELETE SET NULL;

CREATE TABLE message_attachments (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, message_id BIGINT UNSIGNED NOT NULL, original_name VARCHAR(255) NOT NULL, storage_path VARCHAR(500) NOT NULL,
  mime_type VARCHAR(150) NOT NULL, file_size BIGINT UNSIGNED NOT NULL, created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), UNIQUE KEY uq_attachments_storage_path(storage_path), KEY idx_attachments_message(message_id),
  CONSTRAINT fk_attachments_message FOREIGN KEY(message_id) REFERENCES messages(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE message_reactions (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, message_id BIGINT UNSIGNED NOT NULL, user_id BIGINT UNSIGNED NOT NULL, emoji VARCHAR(32) NOT NULL, created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), UNIQUE KEY uq_reactions_message_user_emoji(message_id,user_id,emoji), KEY idx_reactions_user(user_id),
  CONSTRAINT fk_reactions_message FOREIGN KEY(message_id) REFERENCES messages(id) ON DELETE CASCADE, CONSTRAINT fk_reactions_user FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE message_receipts (
  message_id BIGINT UNSIGNED NOT NULL, user_id BIGINT UNSIGNED NOT NULL, delivered_at DATETIME(3) NULL, read_at DATETIME(3) NULL,
  PRIMARY KEY(message_id,user_id), KEY idx_receipts_user_read(user_id,read_at),
  CONSTRAINT fk_receipts_message FOREIGN KEY(message_id) REFERENCES messages(id) ON DELETE CASCADE, CONSTRAINT fk_receipts_user FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE message_pins (
  conversation_id BIGINT UNSIGNED NOT NULL, message_id BIGINT UNSIGNED NOT NULL, pinned_by BIGINT UNSIGNED NOT NULL, created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY(conversation_id,message_id), KEY idx_pins_message(message_id), KEY idx_pins_user(pinned_by),
  CONSTRAINT fk_pins_conversation FOREIGN KEY(conversation_id) REFERENCES conversations(id) ON DELETE CASCADE, CONSTRAINT fk_pins_message FOREIGN KEY(message_id) REFERENCES messages(id) ON DELETE CASCADE, CONSTRAINT fk_pins_user FOREIGN KEY(pinned_by) REFERENCES users(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE message_bookmarks (
  user_id BIGINT UNSIGNED NOT NULL, message_id BIGINT UNSIGNED NOT NULL, created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY(user_id,message_id), KEY idx_bookmarks_message(message_id),
  CONSTRAINT fk_bookmarks_user FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE, CONSTRAINT fk_bookmarks_message FOREIGN KEY(message_id) REFERENCES messages(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE announcements (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, title VARCHAR(200) NOT NULL, content LONGTEXT NOT NULL, created_by BIGINT UNSIGNED NOT NULL, published_at DATETIME(3) NULL,
  created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3), updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), KEY idx_announcements_published(published_at,id), KEY idx_announcements_creator(created_by),
  CONSTRAINT fk_announcements_creator FOREIGN KEY(created_by) REFERENCES users(id) ON DELETE RESTRICT
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE audit_logs (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, actor_user_id BIGINT UNSIGNED NULL, action VARCHAR(120) NOT NULL, entity_type VARCHAR(100) NOT NULL, entity_id BIGINT UNSIGNED NULL,
  metadata LONGTEXT NULL, ip_address VARCHAR(45) NULL, created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), KEY idx_audit_actor_created(actor_user_id,created_at), KEY idx_audit_entity(entity_type,entity_id), KEY idx_audit_created(created_at),
  CONSTRAINT fk_audit_actor FOREIGN KEY(actor_user_id) REFERENCES users(id) ON DELETE SET NULL,
  CONSTRAINT chk_audit_metadata_json CHECK(metadata IS NULL OR JSON_VALID(metadata))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

CREATE TABLE system_settings (
  id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT, setting_key VARCHAR(120) NOT NULL, setting_value LONGTEXT NOT NULL, updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
  PRIMARY KEY(id), UNIQUE KEY uq_settings_key(setting_key), CONSTRAINT chk_setting_value_json CHECK(JSON_VALID(setting_value))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;

-- +goose Down
SET FOREIGN_KEY_CHECKS=0;
DROP TABLE IF EXISTS system_settings, audit_logs, announcements, message_bookmarks, message_pins, message_receipts, message_reactions, message_attachments, messages, conversation_members, conversations, user_sessions, model_has_permissions, model_has_roles, role_has_permissions, permissions, roles, users, departments;
SET FOREIGN_KEY_CHECKS=1;

