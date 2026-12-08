ALTER TABLE user_affiliates
    ADD COLUMN IF NOT EXISTS transfer_frozen BOOLEAN NOT NULL DEFAULT false;

CREATE INDEX IF NOT EXISTS idx_user_affiliates_transfer_frozen
    ON user_affiliates (updated_at DESC, user_id) WHERE transfer_frozen;

INSERT INTO settings (key, value, updated_at)
VALUES ('affiliate_transfer_frozen', 'false', NOW())
ON CONFLICT (key) DO NOTHING;

ALTER TABLE user_affiliate_ledger
    ADD COLUMN IF NOT EXISTS rebate_source VARCHAR(32),
    ADD COLUMN IF NOT EXISTS rebate_base_amount DECIMAL(20,8),
    ADD COLUMN IF NOT EXISTS source_redeem_code_id BIGINT;

CREATE UNIQUE INDEX IF NOT EXISTS idx_user_affiliate_ledger_redeem_accrue
    ON user_affiliate_ledger (source_redeem_code_id)
    WHERE action = 'accrue' AND source_redeem_code_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS idx_payment_orders_recharge_code
    ON payment_orders (recharge_code);
