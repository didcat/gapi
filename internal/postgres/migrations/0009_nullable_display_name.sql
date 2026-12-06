DROP TRIGGER users_default_display_name ON users;
DROP FUNCTION default_display_name();

ALTER TABLE users ALTER COLUMN display_name DROP NOT NULL;
