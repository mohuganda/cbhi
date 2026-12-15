-- Roles the app lists and assigns: the two system roles and roles created in
-- Roles & Privileges. Roles from before #82 stay hidden.
ALTER TABLE role ADD COLUMN IF NOT EXISTS is_assignable BOOLEAN NOT NULL DEFAULT FALSE;
UPDATE role SET is_assignable = TRUE WHERE role_code IN ('SCHEME_ADMINISTRATOR', 'SCHEME_USER');
