-- A downgrade intentionally removes Manager privileges rather than granting Admin access.
UPDATE memberships SET role = 'MEMBER', updated_at = CURRENT_TIMESTAMP WHERE role = 'MANAGER';
ALTER TABLE memberships DROP CONSTRAINT memberships_role_valid;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_valid CHECK (role IN ('ADMIN', 'MEMBER'));
