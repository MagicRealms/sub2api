ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS security_protection_enabled BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN groups.security_protection_enabled IS
    'Enable additional request protection for this group';
