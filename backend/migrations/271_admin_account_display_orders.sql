-- A private management view. Never change accounts.priority or account_groups.
CREATE TABLE IF NOT EXISTS admin_account_display_orders (
    admin_id BIGINT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
    account_ids BIGINT[] NOT NULL DEFAULT '{}',
    version BIGINT NOT NULL DEFAULT 1
);
