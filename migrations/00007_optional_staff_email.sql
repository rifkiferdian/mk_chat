-- +goose Up
ALTER TABLE users MODIFY COLUMN email VARCHAR(190) NULL;
UPDATE users SET email=NULL WHERE email='';

-- +goose Down
UPDATE users SET email=CONCAT('staff-',id,'@invalid.local') WHERE email IS NULL;
ALTER TABLE users MODIFY COLUMN email VARCHAR(190) NOT NULL;
