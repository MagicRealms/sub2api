package repository

import (
	"context"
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

// MembershipFacts reads a single user's daily principal and custom-rate flags in
// one snapshot. No order identifiers, payment details or codes leave the query.
func (r *settingRepository) MembershipFacts(ctx context.Context, userID int64, at time.Time) (service.MembershipFacts, error) {
	const query = `WITH funds AS (` + membershipFundsSQL + `)
 SELECT to_char(paid AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD') AS day, sum(principal)::numeric, 0::bigint
 FROM funds WHERE uid=$2 AND principal>0 AND paid >= LEAST(
 ((($1::timestamptz AT TIME ZONE 'Asia/Shanghai')::date-29)::timestamp AT TIME ZONE 'Asia/Shanghai'),
 date_trunc('month',$1::timestamptz,'Asia/Shanghai'))
 GROUP BY 1
 UNION ALL
 SELECT '',0::numeric,group_id FROM user_group_rate_multipliers WHERE user_id=$2 AND rate_multiplier IS NOT NULL
 ORDER BY 1`
	var f service.MembershipFacts
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, query, at, userID)
	if err != nil {
		return f, err
	}
	defer func() { _ = rows.Close() }()
	f.Custom = make(map[int64]bool)
	for rows.Next() {
		var day service.MembershipDay
		var gid int64
		if err := rows.Scan(&day.Date, &day.Amount, &gid); err != nil {
			return f, err
		}
		if gid > 0 {
			f.Custom[gid] = true
		} else {
			f.Days = append(f.Days, day)
		}
	}
	return f, rows.Err()
}

// MembershipDaysByUser loads only the current admin page, without the
// per-group pricing data used by MembershipFacts. evaluate applies the
// publication's calendar window to these same daily principal amounts.
func (r *settingRepository) MembershipDaysByUser(ctx context.Context, ids []int64, at time.Time) (map[int64][]service.MembershipDay, error) {
	const query = `WITH funds AS (` + membershipFundsSQL + `)
 SELECT uid, to_char(paid AT TIME ZONE 'Asia/Shanghai','YYYY-MM-DD'), sum(principal)
 FROM funds WHERE uid = ANY($2::bigint[]) AND principal > 0
 GROUP BY 1, 2 ORDER BY 1, 2`
	rows, err := clientFromContext(ctx, r.client).QueryContext(ctx, query, at, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	days := make(map[int64][]service.MembershipDay, len(ids))
	for rows.Next() {
		var uid int64
		var d service.MembershipDay
		if err := rows.Scan(&uid, &d.Date, &d.Amount); err != nil {
			return nil, err
		}
		days[uid] = append(days[uid], d)
	}
	return days, rows.Err()
}
