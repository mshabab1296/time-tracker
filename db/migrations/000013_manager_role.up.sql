ALTER TABLE memberships DROP CONSTRAINT memberships_role_valid;
ALTER TABLE memberships ADD CONSTRAINT memberships_role_valid CHECK (role IN ('ADMIN', 'MANAGER', 'MEMBER'));
