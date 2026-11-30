ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS security_content_audit_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS security_prompt_audit_enabled BOOLEAN NOT NULL DEFAULT TRUE,
    ADD COLUMN IF NOT EXISTS security_cyber_session_block_enabled BOOLEAN NOT NULL DEFAULT TRUE;
