package repository

import (
	"context"
	"encoding/json"

	entsql "entgo.io/ent/dialect/sql"
	"github.com/lib/pq"

	dbaccount "github.com/Wei-Shaw/sub2api/ent/account"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

// Apply display order before LIMIT/OFFSET. Unranked accounts follow the saved
// list in creation order. A new or reset preference uses the usual name order.
func accountDisplayOrderBy(owner int64) func(*entsql.Selector) {
	return func(s *entsql.Selector) {
		p := entsql.Table("admin_account_display_orders").As("display_pref")
		s.LeftJoin(p).OnP(entsql.EQ(p.C("admin_id"), owner))
		ids, id := p.C("account_ids"), s.C(dbaccount.FieldID)
		s.OrderExpr(entsql.Expr("array_position(" + ids + ", " + id + ") ASC NULLS LAST"))
		s.OrderExpr(entsql.Expr("CASE WHEN cardinality(" + ids + ") > 0 THEN " + id + " END ASC"))
		s.OrderBy(entsql.Asc(s.C(dbaccount.FieldName)), entsql.Asc(id))
	}
}

func (r *accountRepository) GetAccountDisplayOrder(ctx context.Context, adminID int64) (*service.AccountDisplayOrder, error) {
	rows, err := r.sql.QueryContext(ctx, `
SELECT COALESCE(p.version,0), COALESCE(cardinality(p.account_ids)>0,false),
       COALESCE(a.id,0), COALESCE(a.name,''), COALESCE(a.platform,''), COALESCE(a.status,''), COALESCE(a.schedulable,false),
       row_number() OVER (ORDER BY a.name,a.id),
       COALESCE((SELECT json_agg(json_build_object('id',g.id,'name',g.name,'fallback',
          COALESCE(a.extra @> '{"account_final_fallback_enabled":true}'::jsonb AND
                   (a.extra->'account_final_fallback_group_ids') @> jsonb_build_array(g.id),false))
          ORDER BY ag.priority, g.id)
          FROM account_groups ag JOIN groups g ON g.id=ag.group_id AND g.deleted_at IS NULL
          WHERE ag.account_id=a.id),'[]')
FROM (SELECT $1::bigint AS id) AS owner
LEFT JOIN admin_account_display_orders p ON p.admin_id=owner.id
LEFT JOIN accounts a ON a.deleted_at IS NULL
ORDER BY array_position(p.account_ids,a.id) ASC NULLS LAST,
         CASE WHEN cardinality(p.account_ids)>0 THEN a.id END ASC, a.name,a.id`, adminID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	order := &service.AccountDisplayOrder{Items: []service.AccountDisplayItem{}}
	for rows.Next() {
		var item service.AccountDisplayItem
		var groups []byte
		if err := rows.Scan(&order.Version, &order.Custom, &item.ID, &item.Name, &item.Platform, &item.Status, &item.Schedulable, &item.NamePosition, &groups); err != nil {
			return nil, err
		}
		if item.ID == 0 {
			continue
		}
		if err := json.Unmarshal(groups, &item.Groups); err != nil {
			return nil, err
		}
		order.Items = append(order.Items, item)
	}
	return order, rows.Err()
}

// A single compare-and-swap prevents stale tabs and partial/filtered lists
// from overwriting the preference. Keep the version even after a reset.
func (r *accountRepository) SaveAccountDisplayOrder(ctx context.Context, adminID, version int64, ids []int64) error {
	result, err := r.sql.ExecContext(ctx, `
INSERT INTO admin_account_display_orders (admin_id,account_ids,version)
SELECT $1,$2::bigint[],1
WHERE ($3::bigint=0 OR EXISTS(SELECT 1 FROM admin_account_display_orders WHERE admin_id=$1 AND version=$3))
  AND (cardinality($2::bigint[])=0 OR
       ARRAY(SELECT id FROM accounts WHERE deleted_at IS NULL ORDER BY id) =
       ARRAY(SELECT id FROM unnest($2::bigint[]) AS requested(id) ORDER BY id))
ON CONFLICT (admin_id) DO UPDATE SET account_ids=EXCLUDED.account_ids,version=admin_account_display_orders.version+1
WHERE admin_account_display_orders.version=$3`, adminID, pq.Array(ids), version)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return infraerrors.Conflict("ACCOUNT_DISPLAY_ORDER_CHANGED", "Account list or order changed. Reload and try again.")
	}
	return nil
}
