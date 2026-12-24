-- 既有优惠码继续只用于注册。每次领取写入已使用的独立余额流水，保留活动名称快照。
ALTER TABLE promo_codes ADD COLUMN IF NOT EXISTS is_gift boolean NOT NULL DEFAULT false;
ALTER TABLE redeem_codes ADD COLUMN IF NOT EXISTS gift_code varchar(32);
