package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

func (r *settingRepository) SaveMembershipDraft(ctx context.Context, key, previous, next string) (bool, error) {
	return r.compareAndSet(ctx, key, previous, next)
}

// Estimate on demand only. Use the actual charge at the time of each request,
// not the current list rate. Both policies count the deposit date as day one.
// Only aggregate counts and amounts leave this query.
func (r *settingRepository) EstimateMembership(ctx context.Context, rules service.MembershipRules, at time.Time) ([]service.MembershipImpact, error) {
	config, err := json.Marshal(rules)
	if err != nil {
		return nil, err
	}
	const query = `
 WITH eligible AS MATERIALIZED (
  SELECT id FROM users WHERE role='user' AND status='active' AND deleted_at IS NULL
 ), plan AS (
  SELECT p.group_id,p.floor,p.discounts FROM jsonb_to_recordset($2::jsonb->'groups')
  AS p(group_id bigint,floor numeric,discounts numeric[]) JOIN groups g ON g.id=p.group_id
  WHERE g.status='active' AND g.deleted_at IS NULL AND g.subscription_type='standard' AND NOT g.is_exclusive
 ), funds AS MATERIALIZED (
 ` + membershipFundsSQL + `
 ), observations AS (
  SELECT id uid,$1::timestamptz happened,0::bigint gid,0::numeric cost,0::numeric rate,0::bigint lid FROM eligible
  UNION ALL
  SELECT ul.user_id,ul.created_at,ul.group_id,ul.actual_cost,ul.rate_multiplier,ul.id
  FROM usage_logs ul JOIN eligible u ON u.id=ul.user_id JOIN plan p ON p.group_id=ul.group_id
  WHERE ul.created_at>$1::timestamptz-interval '7 days' AND ul.created_at<=$1
   AND ul.billing_type=0 AND ul.subscription_id IS NULL AND ul.billing_mode='token' AND ul.actual_cost>0
   AND ul.rate_multiplier>0 AND COALESCE(ul.image_count,0)=0 AND COALESCE(ul.image_output_tokens,0)=0
   AND COALESCE(ul.video_count,0)=0 AND ` + channelMonitorV2NotUsageProbe + `
   AND NOT EXISTS(SELECT 1 FROM user_group_rate_multipliers ur WHERE ur.user_id=ul.user_id AND ur.group_id=ul.group_id AND ur.rate_multiplier IS NOT NULL)
 ), scores AS (
  SELECT o.uid,o.gid,o.lid,o.cost,o.rate,
   COALESCE(SUM(f.principal) FILTER(WHERE f.paid >= ((o.happened AT TIME ZONE 'Asia/Shanghai')::date - 29)::timestamp AT TIME ZONE 'Asia/Shanghai'),0) AS rolling,
   COALESCE(SUM(f.principal) FILTER(WHERE f.paid >= date_trunc('month',o.happened,'Asia/Shanghai')),0) AS monthly
  FROM observations o LEFT JOIN funds f ON f.uid=o.uid AND f.paid<=o.happened
  GROUP BY o.uid,o.gid,o.lid,o.cost,o.rate
 ), tiers AS (
  SELECT s.*,v.cycle,width_bucket(v.score,ARRAY(SELECT (lvl->>'points')::numeric FROM jsonb_array_elements($2::jsonb->'levels') lvl)) AS tier
  FROM scores s CROSS JOIN LATERAL (VALUES ('rolling',s.rolling),('month',s.monthly)) v(cycle,score)
 ), priced AS (
  SELECT t.cycle,t.uid,t.gid,t.tier,t.cost,
  CASE WHEN t.gid>0 AND t.tier>0 THEN t.cost*least(p.discounts[t.tier]/100,greatest(0,1-p.floor/t.rate)) ELSE 0 END AS saved
  FROM tiers t LEFT JOIN plan p ON t.gid=p.group_id
 )
 SELECT cycle,COALESCE(gid,-1) AS group_id,COALESCE(tier,-1) AS level,COUNT(DISTINCT uid),
 COUNT(DISTINCT uid) FILTER(WHERE saved>0),SUM(cost),SUM(saved)
 FROM priced GROUP BY GROUPING SETS ((cycle,gid,tier),(cycle,gid),(cycle))
 HAVING (gid=0 AND tier IS NOT NULL) OR (gid>0 AND tier IS NULL) OR gid IS NULL`
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, query, at, string(config))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	result := []service.MembershipImpact{}
	for rows.Next() {
		var item service.MembershipImpact
		if err := rows.Scan(&item.Cycle, &item.GroupID, &item.Level, &item.Users, &item.Beneficiaries, &item.Cost, &item.Savings); err != nil {
			return nil, err
		}
		result = append(result, item)
	}
	return result, rows.Err()
}

// Shared principal eligibility for retrospective simulation and live tiers.
const membershipFundsSQL = `
  SELECT c.used_by uid,c.used_at AS paid,c.value AS principal FROM redeem_codes c
  WHERE c.used_at >= $1::timestamptz - interval '37 days' AND c.used_at <= $1
  AND c.status='used' AND c.type='balance' AND c.value>0 AND NOT c.exclude_from_affiliate
  AND COALESCE(c.gift_code,'')='' AND NOT EXISTS(SELECT 1 FROM payment_orders o WHERE o.recharge_code=c.code)
  UNION ALL
  SELECT user_id,completed_at,GREATEST(amount-COALESCE(bonus_amount,0),0)
  FROM payment_orders WHERE status='COMPLETED' AND order_type='balance' AND COALESCE(refund_amount,0)=0
  AND completed_at >= $1::timestamptz - interval '37 days' AND completed_at <= $1
`

// Both the gateway and Profile read the selected period and principal in the
// same statement. Only the gateway/profile query needs custom group flags.
func (r *settingRepository) MembershipFacts(ctx context.Context, userID int64, at time.Time) (service.MembershipFacts, error) {
	page, err := r.membershipFacts(ctx, []int64{userID}, at, true)
	return page[userID], err
}

func (r *settingRepository) MembershipPageFacts(ctx context.Context, ids []int64, at time.Time) (map[int64]service.MembershipFacts, error) {
	return r.membershipFacts(ctx, ids, at, false)
}

func (r *settingRepository) membershipFacts(ctx context.Context, ids []int64, at time.Time, custom bool) (map[int64]service.MembershipFacts, error) {
	const query = `WITH funds AS (` + membershipFundsSQL + `), facts(uid, day, amount, gid) AS (
     SELECT uid, to_char(paid AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'), sum(principal), 0::bigint
     FROM funds WHERE uid=ANY($2::bigint[]) AND principal>0 AND paid >= LEAST(
      ((($1::timestamptz AT TIME ZONE 'Asia/Shanghai')::date-29)::timestamp AT TIME ZONE 'Asia/Shanghai'),
      date_trunc('month',$1::timestamptz,'Asia/Shanghai'))
     GROUP BY 1, 2
     UNION ALL
     SELECT user_id, '',0::numeric,group_id FROM user_group_rate_multipliers
     WHERE $3::boolean AND user_id=ANY($2::bigint[]) AND rate_multiplier IS NOT NULL
    )
    SELECT u.id, COALESCE(f.day,''),COALESCE(f.amount,0),COALESCE(f.gid,0),
           COALESCE(c.cycle,''), COALESCE(c.version,0), c.confirmed_at
    FROM unnest($2::bigint[]) AS u(id)
    LEFT JOIN facts f ON f.uid=u.id
    LEFT JOIN user_membership_cycles c ON c.user_id=u.id ORDER BY 1,2`
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, query, at, pq.Array(ids), custom)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	page := make(map[int64]service.MembershipFacts, len(ids))
	for rows.Next() {
		var uid, gid int64
		var day service.MembershipDay
		var choice service.MembershipChoice
		var at sql.NullTime
		if err := rows.Scan(&uid, &day.Date, &day.Amount, &gid, &choice.Cycle, &choice.Version, &at); err != nil {
			return nil, err
		}
		choice.ConfirmedAt = at.Time
		f := page[uid]
		f.Choice = choice
		if gid > 0 {
			if f.Custom == nil {
				f.Custom = make(map[int64]bool)
			}
			f.Custom[gid] = true
		} else if day.Date != "" {
			f.Days = append(f.Days, day)
		}
		page[uid] = f
	}
	return page, rows.Err()
}

// Hold a shared lock on the exact publication validated by the service and
// check the account again. A concurrent confirmation cannot reset the lockout.
func (r *settingRepository) SaveMembershipChoice(ctx context.Context, uid int64, key, raw string, next service.MembershipChoice) (bool, error) {
	const query = `WITH eligible AS MATERIALIZED (
        SELECT u.id FROM users u CROSS JOIN settings s
        WHERE s.key=$2 AND s.value=$3 AND u.id=$1 AND u.role='user' AND u.status='active' AND u.deleted_at IS NULL
        FOR SHARE OF u,s
    )
    INSERT INTO user_membership_cycles(user_id,cycle,confirmed_at,version)
    SELECT id,$4,$5,$6 FROM eligible
    WHERE $6::bigint=1 OR EXISTS (SELECT 1 FROM user_membership_cycles WHERE user_id=$1 AND version=$6::bigint-1)
    ON CONFLICT (user_id) DO UPDATE SET cycle=excluded.cycle, confirmed_at=excluded.confirmed_at, version=excluded.version
    WHERE user_membership_cycles.version=excluded.version-1 AND user_membership_cycles.cycle<>excluded.cycle`
	res, err := clientFromContext(ctx, r.client).ExecContext(ctx, query, uid, key, raw, next.Cycle, next.ConfirmedAt, next.Version)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
