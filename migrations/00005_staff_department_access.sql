-- +goose Up
DELETE assigned FROM role_has_permissions assigned
JOIN roles r ON r.id = assigned.role_id
JOIN permissions p ON p.id = assigned.permission_id
WHERE r.name = 'staff' AND r.guard_name = 'web' AND p.name = 'departments.view' AND p.guard_name = 'web';

INSERT IGNORE INTO role_has_permissions(role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
WHERE r.name IN ('hrd_pusat', 'hrd') AND r.guard_name = 'web' AND p.name = 'departments.view' AND p.guard_name = 'web';

-- +goose Down
INSERT IGNORE INTO role_has_permissions(role_id, permission_id)
SELECT r.id, p.id FROM roles r JOIN permissions p
WHERE r.name = 'staff' AND r.guard_name = 'web' AND p.name = 'departments.view' AND p.guard_name = 'web';
