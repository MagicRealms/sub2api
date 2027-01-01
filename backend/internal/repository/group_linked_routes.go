package repository

import (
	"context"
	"database/sql"
	"errors"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

// Read configuration and opt-outs together. Availability means that a regular
// account was assigned, independent of cooldowns, rate limits and failures.
func (r *groupRepository) GroupLinks(ctx context.Context, ids []int64, key int64) ([]service.GroupLink, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT l.group_id,coalesce(l.image_group_id,0),coalesce(l.luna_group_id,0),l.catalog_models,
 coalesce(p.disable_image,false),coalesce(p.disable_luna,false),
 EXISTS (SELECT 1 FROM account_groups ag JOIN accounts a ON a.id=ag.account_id
 WHERE ag.group_id=l.luna_group_id AND a.deleted_at IS NULL AND a.platform='openai'
 AND NOT coalesce(a.extra @> '{"account_final_fallback_enabled":true}'::jsonb AND (a.extra->'account_final_fallback_group_ids') @> jsonb_build_array(ag.group_id),false))
 FROM group_linked_routes l JOIN groups g ON g.id=l.group_id AND g.deleted_at IS NULL
 LEFT JOIN api_key_link_preferences p ON p.api_key_id=$2
 WHERE $1::bigint[] IS NULL OR l.group_id=ANY($1) OR l.image_group_id=ANY($1) OR l.luna_group_id=ANY($1)
 ORDER BY l.group_id`, pq.Array(ids), key)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := []service.GroupLink{}
	for rows.Next() {
		var l service.GroupLink
		if err := rows.Scan(&l.GroupID, &l.ImageID, &l.LunaID, pq.Array(&l.Catalog), &l.Disabled.Image, &l.Disabled.Luna, &l.LunaReady); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func (r *groupRepository) SetGroupLink(ctx context.Context, link service.GroupLink) error {
	db, ok := r.sql.(*sql.DB)
	if !ok {
		return errors.New("group link transaction unavailable")
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	// Serialize graph edits so simultaneous A→B and B→A cannot both be accepted.
	if _, err = tx.ExecContext(ctx, "LOCK TABLE group_linked_routes IN SHARE ROW EXCLUSIVE MODE"); err != nil {
		return err
	}
	ids := []int64{link.GroupID}
	for _, id := range []int64{link.ImageID, link.LunaID} {
		if id != 0 {
			ids = append(ids, id)
		}
	}
	if err = lockLiveGroups(ctx, tx, ids); err != nil {
		return err
	}
	if link.ImageID == 0 && link.LunaID == 0 && len(link.Catalog) == 0 {
		if _, err = tx.ExecContext(ctx, "DELETE FROM group_linked_routes WHERE group_id=$1", link.GroupID); err != nil {
			return err
		}
	} else {
		var valid bool
		err = tx.QueryRowContext(ctx, `SELECT
 NOT EXISTS (SELECT 1 FROM groups WHERE id=ANY($4) AND
 (platform<>'openai' OR status<>'active' OR is_exclusive OR subscription_type<>'standard' OR (id=$2 AND NOT allow_image_generation)))
 AND NOT EXISTS (SELECT 1 FROM group_linked_routes l JOIN groups g ON g.id=l.group_id AND g.deleted_at IS NULL
 WHERE l.group_id<>$1 AND ($1 IN (l.image_group_id,l.luna_group_id) OR l.group_id IN ($2,$3) OR l.image_group_id=$3 OR l.luna_group_id=$2))`, link.GroupID, link.ImageID, link.LunaID, pq.Array(ids)).Scan(&valid)
		if err != nil {
			return err
		}
		if !valid {
			return service.ErrInvalidGroupLink
		}
		if _, err = tx.ExecContext(ctx, `INSERT INTO group_linked_routes(group_id,image_group_id,luna_group_id,catalog_models)
 VALUES ($1,NULLIF($2::bigint,0),NULLIF($3::bigint,0),coalesce($4::text[],'{}'))
 ON CONFLICT (group_id) DO UPDATE SET image_group_id=EXCLUDED.image_group_id,luna_group_id=EXCLUDED.luna_group_id,catalog_models=EXCLUDED.catalog_models`, link.GroupID, link.ImageID, link.LunaID, pq.Array(link.Catalog)); err != nil {
			return err
		}
	}
	return tx.Commit()
}

func (r *groupRepository) KeyLinkPreferences(ctx context.Context, user int64) (map[int64]service.KeyLinkPreference, error) {
	rows, err := r.sql.QueryContext(ctx, `SELECT p.api_key_id,p.disable_image,p.disable_luna FROM api_key_link_preferences p
 JOIN api_keys k ON k.id=p.api_key_id WHERE k.user_id=$1 AND k.deleted_at IS NULL`, user)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]service.KeyLinkPreference{}
	for rows.Next() {
		var id int64
		var pref service.KeyLinkPreference
		if err := rows.Scan(&id, &pref.Image, &pref.Luna); err != nil {
			return nil, err
		}
		out[id] = pref
	}
	return out, rows.Err()
}

func (r *groupRepository) SetKeyLinkPreference(ctx context.Context, user, key int64, pref service.KeyLinkPreference) error {
	res, err := r.sql.ExecContext(ctx, `INSERT INTO api_key_link_preferences(api_key_id,disable_image,disable_luna)
 SELECT id,$3,$4 FROM api_keys WHERE id=$1 AND user_id=$2 AND deleted_at IS NULL
 ON CONFLICT (api_key_id) DO UPDATE SET disable_image=EXCLUDED.disable_image,disable_luna=EXCLUDED.disable_luna`, key, user, pref.Image, pref.Luna)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return service.ErrAPIKeyNotFound
	}
	return nil
}
