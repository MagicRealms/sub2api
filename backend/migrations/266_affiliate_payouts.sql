-- 申请时从可用返利中预留。只有已打款的申请记为 withdraw，驳回则释放。
CREATE TABLE IF NOT EXISTS affiliate_payouts (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES user_affiliates(user_id),
    amount NUMERIC(20,8) NOT NULL CHECK (amount > 0),
    method VARCHAR(16) NOT NULL CHECK (method IN ('alipay', 'wechat')),
    encrypted_code TEXT,
    operation_id VARCHAR(64) NOT NULL UNIQUE,
    request_hash VARCHAR(64) NOT NULL,
    status VARCHAR(16) NOT NULL DEFAULT 'pending' CHECK (status IN ('pending','approved','rejected','paid')),
    reviewer_id BIGINT REFERENCES users(id),
    reviewed_at TIMESTAMPTZ,
    closed_at TIMESTAMPTZ,
    rejection_reason VARCHAR(300) NOT NULL DEFAULT '',
    payment_reference VARCHAR(100) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    CHECK ((status IN ('pending','approved')) = (encrypted_code IS NOT NULL)),
    CHECK ((status IN ('paid','rejected')) = (closed_at IS NOT NULL)),
    CHECK ((status = 'pending') = (reviewer_id IS NULL)),
    CHECK (status <> 'rejected' OR length(rejection_reason) > 0),
    CHECK (status <> 'paid' OR length(payment_reference) > 0)
);
CREATE UNIQUE INDEX IF NOT EXISTS affiliate_payouts_open ON affiliate_payouts(user_id) WHERE status IN ('pending','approved');
CREATE UNIQUE INDEX IF NOT EXISTS affiliate_payouts_paid_ref ON affiliate_payouts(method,payment_reference) WHERE status='paid';
CREATE INDEX IF NOT EXISTS affiliate_payouts_user ON affiliate_payouts(user_id,id DESC);
CREATE INDEX IF NOT EXISTS affiliate_payouts_queue ON affiliate_payouts(status,id DESC);

ALTER TABLE user_affiliate_ledger
    ADD COLUMN IF NOT EXISTS payout_id BIGINT REFERENCES affiliate_payouts(id),
    ADD COLUMN IF NOT EXISTS operator_id BIGINT REFERENCES users(id),
    ADD COLUMN IF NOT EXISTS adjustment_reason VARCHAR(300);
CREATE UNIQUE INDEX IF NOT EXISTS affiliate_payouts_ledger ON user_affiliate_ledger(payout_id,action) WHERE payout_id IS NOT NULL;
