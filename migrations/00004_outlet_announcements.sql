-- +goose Up
CREATE TABLE outlets (
 id BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
 name VARCHAR(120) NOT NULL,
 address VARCHAR(500) NOT NULL DEFAULT '',
 is_active TINYINT(1) NOT NULL DEFAULT 1,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 updated_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3) ON UPDATE CURRENT_TIMESTAMP(3),
 PRIMARY KEY(id), UNIQUE KEY uq_outlets_name(name)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
CREATE TABLE outlet_members (
 outlet_id BIGINT UNSIGNED NOT NULL, user_id BIGINT UNSIGNED NOT NULL,
 is_hrd TINYINT(1) NOT NULL DEFAULT 0,
 created_at DATETIME(3) NOT NULL DEFAULT CURRENT_TIMESTAMP(3),
 PRIMARY KEY(outlet_id,user_id), KEY idx_outlet_members_user(user_id,outlet_id),
 CONSTRAINT fk_outlet_members_outlet FOREIGN KEY(outlet_id) REFERENCES outlets(id) ON DELETE CASCADE,
 CONSTRAINT fk_outlet_members_user FOREIGN KEY(user_id) REFERENCES users(id) ON DELETE CASCADE
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_unicode_ci;
ALTER TABLE announcements ADD COLUMN outlet_id BIGINT UNSIGNED NULL,
 ADD KEY idx_announcements_outlet(outlet_id,published_at,id),
 ADD CONSTRAINT fk_announcements_outlet FOREIGN KEY(outlet_id) REFERENCES outlets(id) ON DELETE RESTRICT;
INSERT IGNORE INTO permissions(name,guard_name,description) VALUES
 ('outlets.manage','web','Manage outlets and outlet HRD assignments'),
 ('announcements.manage_all','web','Manage announcements for all outlets and company-wide audiences');
INSERT IGNORE INTO roles(name,guard_name,description) VALUES ('hrd_pusat','web','Central HRD responsible for all outlets');
INSERT IGNORE INTO role_has_permissions(role_id,permission_id)
 SELECT central_role.id,assignment.permission_id FROM roles central_role JOIN roles outlet_role ON outlet_role.name='hrd' AND outlet_role.guard_name='web' JOIN role_has_permissions assignment ON assignment.role_id=outlet_role.id WHERE central_role.name='hrd_pusat' AND central_role.guard_name='web';
-- Account and organization administration belongs to central HRD. A local
-- HRD must not reset another outlet's accounts to bypass announcement audiences.
DELETE assigned FROM role_has_permissions assigned JOIN roles r ON r.id=assigned.role_id JOIN permissions p ON p.id=assigned.permission_id
 WHERE r.name='hrd' AND r.guard_name='web' AND p.name IN ('users.view','users.create','users.update','departments.manage');
INSERT IGNORE INTO role_has_permissions(role_id,permission_id)
 SELECT r.id,p.id FROM roles r JOIN permissions p WHERE (r.name IN ('super_admin','hrd_pusat') AND p.name IN ('outlets.manage','announcements.manage_all')) OR (r.name='admin_it' AND p.name='outlets.manage');

-- +goose Down
INSERT IGNORE INTO role_has_permissions(role_id,permission_id) SELECT r.id,p.id FROM roles r JOIN permissions p WHERE r.name='hrd' AND r.guard_name='web' AND p.name IN ('users.view','users.create','users.update','departments.manage');
DELETE assignment FROM role_has_permissions assignment JOIN permissions p ON p.id=assignment.permission_id WHERE p.name IN ('outlets.manage','announcements.manage_all');
DELETE assignment FROM model_has_permissions assignment JOIN permissions p ON p.id=assignment.permission_id WHERE p.name IN ('outlets.manage','announcements.manage_all');
DELETE FROM permissions WHERE name IN ('outlets.manage','announcements.manage_all');
ALTER TABLE announcements DROP FOREIGN KEY fk_announcements_outlet, DROP KEY idx_announcements_outlet, DROP COLUMN outlet_id;
DROP TABLE outlet_members;
DROP TABLE outlets;
