ALTER TABLE groups
    ADD COLUMN IF NOT EXISTS balanced_scheduling_enabled BOOLEAN NOT NULL DEFAULT FALSE;

COMMENT ON COLUMN groups.balanced_scheduling_enabled IS
    'OpenAI 文本请求按并发、剩余额度和轮次均衡调度';
