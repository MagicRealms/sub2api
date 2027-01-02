-- Only explicit confirmations for live membership are persisted.
CREATE TABLE user_membership_cycles (
    user_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    cycle TEXT NOT NULL CHECK (cycle IN ('rolling', 'month')),
    confirmed_at TIMESTAMPTZ NOT NULL,
    version BIGINT NOT NULL CHECK (version > 0)
);
