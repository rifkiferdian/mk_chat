-- +goose Up
INSERT INTO roles(name,guard_name,description) VALUES
('super_admin','web','System and RBAC administrator'),('admin_it','web','IT administrator'),('hrd','web','Human resources'),('manager','web','Company manager'),('staff','web','Company staff');

INSERT INTO permissions(name,guard_name,description) VALUES
('users.view','web','View staff'),('users.create','web','Create staff'),('users.update','web','Update staff'),('users.deactivate','web','Deactivate staff'),
('departments.view','web','View departments'),('departments.manage','web','Manage departments'),('roles.view','web','View roles'),('roles.manage','web','Manage roles and permissions'),
('conversations.create','web','Create conversations'),('conversations.view_own','web','View own conversations'),('conversations.manage_own','web','Manage own conversations'),
('groups.create','web','Create regular groups'),('groups.manage_own','web','Manage administered groups'),('groups.manage_official','web','Manage explicitly authorized official groups'),
('messages.send','web','Send messages'),('messages.edit_own','web','Edit own messages'),('messages.delete_own','web','Delete own messages'),
('attachments.upload','web','Upload attachments'),('attachments.download','web','Download authorized attachments'),
('announcements.view','web','View announcements'),('announcements.create','web','Create announcements'),('announcements.publish','web','Publish announcements'),
('audit_logs.view','web','View audit logs'),('settings.manage','web','Manage system settings');

-- Baseline staff permissions inherited by every operational role. Object-level
-- membership and ownership checks remain mandatory and cannot be bypassed.
INSERT INTO role_has_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p WHERE r.name IN ('staff','manager','hrd','admin_it','super_admin') AND p.name IN
('conversations.create','conversations.view_own','conversations.manage_own','groups.create','groups.manage_own','messages.send','messages.edit_own','messages.delete_own','attachments.upload','attachments.download','announcements.view');

INSERT INTO role_has_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p WHERE r.name='hrd' AND p.name IN ('departments.view','users.view','users.create','users.update','departments.manage','announcements.create','announcements.publish');
INSERT INTO role_has_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p WHERE r.name='admin_it' AND p.name IN ('departments.view','users.view','users.create','users.update','users.deactivate','departments.manage','roles.view','groups.manage_official','settings.manage');
INSERT INTO role_has_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p WHERE r.name='manager' AND p.name IN ('departments.view','users.view');
INSERT IGNORE INTO role_has_permissions(role_id,permission_id)
SELECT r.id,p.id FROM roles r JOIN permissions p WHERE r.name='super_admin';

INSERT INTO system_settings(setting_key,setting_value) VALUES
('app.name','"Company Chat"'),('uploads.max_mb','20'),('messages.edit_window_minutes','15'),('messages.delete_window_minutes','60'),('presence.enabled','true');

-- +goose Down
DELETE FROM system_settings WHERE setting_key IN ('app.name','uploads.max_mb','messages.edit_window_minutes','messages.delete_window_minutes','presence.enabled');
DELETE FROM role_has_permissions;
DELETE FROM permissions;
DELETE FROM roles;

