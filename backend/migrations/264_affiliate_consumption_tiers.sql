ALTER TABLE redeem_codes ADD COLUMN IF NOT EXISTS exclude_from_affiliate BOOLEAN NOT NULL DEFAULT false;

ALTER TABLE user_affiliates
    ADD COLUMN IF NOT EXISTS aff_qualified_principal DECIMAL(20,8) NOT NULL DEFAULT 0,
    ADD COLUMN IF NOT EXISTS aff_rebate_debt DECIMAL(20,8) NOT NULL DEFAULT 0;

CREATE TABLE IF NOT EXISTS affiliate_funding_lots (
    id BIGSERIAL PRIMARY KEY,
    invitee_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    inviter_id BIGINT NOT NULL REFERENCES user_affiliates(user_id) ON DELETE CASCADE,
    source_kind VARCHAR(32) NOT NULL,
    source_id BIGINT NOT NULL,
    principal DECIMAL(20,8) NOT NULL CHECK (principal > 0),
    net_principal DECIMAL(20,8) NOT NULL CHECK (net_principal >= 0 AND net_principal <= principal),
    remaining DECIMAL(20,8) NOT NULL CHECK (remaining >= 0),
    consumed DECIMAL(20,8) NOT NULL DEFAULT 0 CHECK (consumed >= 0),
    unlock_percent DECIMAL(11,8) NOT NULL CHECK (unlock_percent BETWEEN 0 AND 100),
    rate_percent DECIMAL(11,8) NOT NULL CHECK (rate_percent BETWEEN 0 AND 100),
    original_rebate DECIMAL(20,8) NOT NULL CHECK (original_rebate >= 0),
    net_rebate DECIMAL(20,8) NOT NULL CHECK (net_rebate >= 0 AND net_rebate <= original_rebate),
    unlocked_at TIMESTAMPTZ,
    refunded_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (source_kind, source_id),
    CHECK (remaining + consumed <= net_principal)
);

CREATE INDEX IF NOT EXISTS idx_affiliate_funding_lots_wallet
    ON affiliate_funding_lots (invitee_id, id) WHERE remaining > 0;
CREATE TABLE IF NOT EXISTS affiliate_funding_holds (
    kind VARCHAR(16) NOT NULL CHECK (kind IN ('image', 'refund')),
    reference TEXT NOT NULL,
    user_id BIGINT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    lot_id BIGINT NOT NULL REFERENCES affiliate_funding_lots(id) ON DELETE CASCADE,
    amount DECIMAL(20,8) NOT NULL CHECK (amount > 0),
    PRIMARY KEY (kind, reference, user_id, lot_id)
);
CREATE INDEX IF NOT EXISTS idx_affiliate_funding_holds_lot ON affiliate_funding_holds (lot_id);

CREATE OR REPLACE FUNCTION affiliate_adjust_award(owner_id BIGINT, available_delta NUMERIC,
    frozen_delta NUMERIC, history_delta NUMERIC, principal_delta NUMERIC)
RETURNS VOID LANGUAGE sql AS $$
    UPDATE user_affiliates
    SET aff_quota = GREATEST(aff_quota - aff_rebate_debt + available_delta, 0),
        aff_rebate_debt = GREATEST(aff_rebate_debt - aff_quota - available_delta, 0),
        aff_frozen_quota = aff_frozen_quota + frozen_delta,
        aff_history_quota = aff_history_quota + history_delta,
        aff_qualified_principal = aff_qualified_principal + principal_delta,
        updated_at = NOW()
    WHERE user_id = owner_id;
$$;

CREATE OR REPLACE FUNCTION affiliate_apply_funded_use(funding_id BIGINT, used_amount NUMERIC)
RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE
    funding affiliate_funding_lots%ROWTYPE;
BEGIN
    UPDATE affiliate_funding_lots
    SET consumed = consumed + used_amount
    WHERE id = funding_id AND used_amount > 0
    RETURNING * INTO funding;
    IF FOUND AND funding.unlocked_at IS NULL AND funding.net_principal > 0
        AND funding.consumed * 100 >= funding.net_principal * funding.unlock_percent THEN
        UPDATE affiliate_funding_lots SET unlocked_at = NOW() WHERE id = funding.id;
        PERFORM affiliate_adjust_award(funding.inviter_id, funding.net_rebate,
            -funding.net_rebate, 0, funding.net_principal);
    END IF;
END;
$$;

CREATE OR REPLACE FUNCTION affiliate_apply_wallet_debit(wallet_id BIGINT, debit NUMERIC,
    debit_kind TEXT, debit_ref TEXT DEFAULT '', refund_order_id BIGINT DEFAULT NULL,
    refund_principal NUMERIC DEFAULT 0)
RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE
    remaining_debit NUMERIC;
    balance_before NUMERIC;
    funded_available NUMERIC;
    portion NUMERIC;
    funding RECORD;
BEGIN
    debit := ROUND(debit, 8);
    IF debit <= 0 THEN RETURN; END IF;
    SELECT SUM(remaining) INTO funded_available
    FROM affiliate_funding_lots WHERE invitee_id = wallet_id AND remaining > 0;
    IF funded_available IS NULL THEN RETURN; END IF;

    SELECT GREATEST(balance + debit, 0), GREATEST(balance, 0)
      INTO balance_before, remaining_debit FROM users WHERE id = wallet_id;
    remaining_debit := balance_before - remaining_debit;

    IF debit_kind = 'refund' AND refund_principal > 0 THEN
        SELECT id, remaining INTO funding FROM affiliate_funding_lots
        WHERE invitee_id = wallet_id AND source_kind = 'balance_recharge' AND source_id = refund_order_id;
        IF FOUND THEN
            portion := LEAST(remaining_debit, funding.remaining, refund_principal);
            IF portion > 0 THEN
                UPDATE affiliate_funding_lots SET remaining = remaining - portion WHERE id = funding.id;
                INSERT INTO affiliate_funding_holds VALUES (debit_kind, debit_ref, wallet_id, funding.id, portion);
                remaining_debit := remaining_debit - portion;
                funded_available := funded_available - portion;
                balance_before := balance_before - portion;
            END IF;
        END IF;
    END IF;

    remaining_debit := remaining_debit - GREATEST(balance_before - funded_available, 0);
    IF remaining_debit <= 0 THEN RETURN; END IF;
    FOR funding IN
        SELECT id, remaining FROM affiliate_funding_lots
        WHERE invitee_id = wallet_id AND remaining > 0 ORDER BY id
    LOOP
        portion := LEAST(remaining_debit, funding.remaining);
        UPDATE affiliate_funding_lots SET remaining = remaining - portion WHERE id = funding.id;
        IF debit_kind = 'usage' THEN
            PERFORM affiliate_apply_funded_use(funding.id, portion);
        ELSIF debit_kind IN ('image', 'refund') THEN
            INSERT INTO affiliate_funding_holds VALUES (debit_kind, debit_ref, wallet_id, funding.id, portion)
            ON CONFLICT (kind, reference, user_id, lot_id) DO UPDATE SET amount = affiliate_funding_holds.amount + EXCLUDED.amount;
        END IF;
        remaining_debit := remaining_debit - portion;
        EXIT WHEN remaining_debit <= 0;
    END LOOP;
END;
$$;

CREATE OR REPLACE FUNCTION affiliate_settle_wallet_hold(wallet_id BIGINT, hold_kind TEXT,
    hold_ref TEXT, hold_total NUMERIC, actual_charge NUMERIC, restore_unused BOOLEAN)
RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE
    eligible_held NUMERIC;
    remaining_charge NUMERIC;
    portion NUMERIC;
    restorable NUMERIC;
    held RECORD;
BEGIN
    SELECT SUM(amount) INTO eligible_held FROM affiliate_funding_holds
    WHERE kind = hold_kind AND reference = hold_ref AND user_id = wallet_id;
    IF eligible_held IS NULL THEN RETURN; END IF;
    remaining_charge := GREATEST(ROUND(actual_charge, 8) - GREATEST(ROUND(hold_total, 8) - eligible_held, 0), 0);
    SELECT GREATEST(GREATEST(balance, 0) - COALESCE((SELECT SUM(remaining) FROM affiliate_funding_lots
        WHERE invitee_id = wallet_id AND remaining > 0), 0), 0)
      INTO restorable FROM users WHERE id = wallet_id;

    FOR held IN
        SELECT lot_id, amount FROM affiliate_funding_holds
        WHERE kind = hold_kind AND reference = hold_ref AND user_id = wallet_id ORDER BY lot_id
    LOOP
        portion := LEAST(remaining_charge, held.amount);
        IF portion > 0 THEN
            PERFORM affiliate_apply_funded_use(held.lot_id, portion);
            remaining_charge := remaining_charge - portion;
        END IF;
        IF restore_unused AND held.amount > portion AND restorable > 0 THEN
            UPDATE affiliate_funding_lots SET remaining = remaining + LEAST(held.amount - portion, restorable)
            WHERE id = held.lot_id;
            restorable := restorable - LEAST(held.amount - portion, restorable);
        END IF;
    END LOOP;
    DELETE FROM affiliate_funding_holds WHERE kind = hold_kind AND reference = hold_ref AND user_id = wallet_id;
END;
$$;

CREATE OR REPLACE FUNCTION affiliate_finalize_funding_refund(wallet_id BIGINT, order_id BIGINT,
    refund_fraction NUMERIC)
RETURNS VOID LANGUAGE plpgsql AS $$
DECLARE
    funding affiliate_funding_lots%ROWTYPE;
    new_principal NUMERIC;
    new_rebate NUMERIC;
    new_consumed NUMERIC;
    new_remaining NUMERIC;
    remaining_held NUMERIC;
    kept NUMERIC;
    held RECORD;
    qualifies BOOLEAN;
    old_qualified NUMERIC;
    new_qualified NUMERIC;
    available_delta NUMERIC;
    frozen_delta NUMERIC;
BEGIN
    PERFORM id FROM users WHERE id = wallet_id FOR NO KEY UPDATE;
    PERFORM affiliate_settle_wallet_hold(wallet_id, 'refund', order_id::TEXT, 0, 0, false);
    SELECT * INTO funding FROM affiliate_funding_lots
    WHERE source_kind = 'balance_recharge' AND source_id = order_id AND invitee_id = wallet_id;
    IF NOT FOUND OR funding.refunded_at IS NOT NULL THEN RETURN; END IF;

    new_principal := ROUND(funding.principal * (1 - LEAST(GREATEST(refund_fraction, 0), 1)), 8);
    new_rebate := ROUND(funding.original_rebate * new_principal / funding.principal, 8);
    new_consumed := LEAST(funding.consumed, new_principal);
    new_remaining := LEAST(funding.remaining, new_principal - new_consumed);
    remaining_held := new_principal - new_consumed - new_remaining;
    FOR held IN SELECT kind, reference, user_id, amount FROM affiliate_funding_holds
        WHERE lot_id = funding.id ORDER BY kind, reference
    LOOP
        kept := LEAST(remaining_held, held.amount);
        IF kept = 0 THEN
            DELETE FROM affiliate_funding_holds WHERE lot_id = funding.id
              AND kind = held.kind AND reference = held.reference AND user_id = held.user_id;
        ELSIF kept < held.amount THEN
            UPDATE affiliate_funding_holds SET amount = kept WHERE lot_id = funding.id
              AND kind = held.kind AND reference = held.reference AND user_id = held.user_id;
        END IF;
        remaining_held := remaining_held - kept;
    END LOOP;

    qualifies := new_principal > 0 AND (funding.unlocked_at IS NOT NULL
        OR new_consumed * 100 >= new_principal * funding.unlock_percent);
    old_qualified := CASE WHEN funding.unlocked_at IS NOT NULL THEN funding.net_principal ELSE 0 END;
    new_qualified := CASE WHEN qualifies THEN new_principal ELSE 0 END;
    available_delta := CASE WHEN qualifies THEN new_rebate ELSE 0 END
        - CASE WHEN funding.unlocked_at IS NOT NULL THEN funding.net_rebate ELSE 0 END;
    frozen_delta := (new_rebate - funding.net_rebate) - available_delta;
    UPDATE affiliate_funding_lots SET net_principal = new_principal, net_rebate = new_rebate,
        consumed = new_consumed, remaining = new_remaining,
        unlocked_at = CASE WHEN qualifies THEN COALESCE(funding.unlocked_at, NOW()) END, refunded_at = NOW()
    WHERE id = funding.id;
    PERFORM affiliate_adjust_award(funding.inviter_id, available_delta, frozen_delta,
        new_rebate - funding.net_rebate, new_qualified - old_qualified);
    IF new_rebate <> funding.net_rebate THEN
        INSERT INTO user_affiliate_ledger (user_id, action, amount, source_user_id, source_order_id,
            rebate_source, rebate_base_amount)
        VALUES (funding.inviter_id, 'rebate_reversal', new_rebate - funding.net_rebate,
            wallet_id, order_id, 'balance_recharge', new_principal);
    END IF;
END;
$$;
