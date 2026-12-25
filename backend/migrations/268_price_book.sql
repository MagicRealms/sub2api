-- Append-only snapshots. Older binaries can continue to write usage without a quote.
CREATE TABLE IF NOT EXISTS billing_price_versions (
    id BIGSERIAL PRIMARY KEY,
    created_at TIMESTAMPTZ NOT NULL DEFAULT clock_timestamp(),
    actor_id BIGINT NOT NULL,
    reason TEXT NOT NULL,
    config JSONB NOT NULL
);
ALTER TABLE usage_logs ADD COLUMN IF NOT EXISTS price_snapshot JSONB;
INSERT INTO ops_alert_rules (name,description,metric_type,operator,threshold,window_minutes,sustained_minutes,cooldown_minutes)
VALUES ('模型定价风险','请在定价管理核查缺价、币种、参考价变动、扣费和成本异常','pricing_risk','>',0,5,1,30)
ON CONFLICT (name) DO NOTHING;

CREATE TABLE IF NOT EXISTS billing_price_references (
    provider TEXT PRIMARY KEY,
    rates JSONB NOT NULL DEFAULT '{}',
    fetched_at TIMESTAMPTZ,
    failed_at TIMESTAMPTZ
);
