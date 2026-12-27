package repository

import (
	"context"
	"errors"
	"strconv"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/redis/go-redis/v9"
)

const modelCheckConsumeScript = `
if redis.call('GET', KEYS[1]) ~= ARGV[1] then return 0 end
if redis.call('EXISTS', KEYS[2]) == 1 then return -1 end
if ARGV[3] ~= '' then
  if redis.call('EXISTS', KEYS[3]) == 1 then return -1 end
  redis.call('SET', KEYS[3], ARGV[3], 'EX', ARGV[4])
end
redis.call('DEL', KEYS[1])
redis.call('SET', KEYS[2], 1, 'EX', ARGV[2])
return 1`

type modelCheckStore struct {
	rdb *redis.Client
}

func NewModelCheckStore(rdb *redis.Client) service.ModelCheckStore {
	return &modelCheckStore{rdb: rdb}
}

func (s *modelCheckStore) GetMany(ctx context.Context, keys []string) (map[string]string, error) {
	values, err := s.rdb.MGet(ctx, keys...).Result()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(keys))
	for i, value := range values {
		if text, ok := value.(string); ok {
			out[keys[i]] = text
		}
	}
	return out, nil
}

func (s *modelCheckStore) ListHeads(ctx context.Context, keys []string) (map[string]string, error) {
	pipe := s.rdb.Pipeline()
	cmds := make(map[string]*redis.StringCmd, len(keys))
	for _, key := range keys {
		cmds[key] = pipe.LIndex(ctx, key, 0)
	}
	if _, err := pipe.Exec(ctx); err != nil && !errors.Is(err, redis.Nil) {
		return nil, err
	}
	out := make(map[string]string, len(keys))
	for key, cmd := range cmds {
		if value, err := cmd.Result(); err == nil {
			out[key] = value
		}
	}
	return out, nil
}

func (s *modelCheckStore) List(ctx context.Context, key string, start, stop int64) ([]string, error) {
	return s.rdb.LRange(ctx, key, start, stop).Result()
}

func (s *modelCheckStore) Put(ctx context.Context, key, value string, ttl time.Duration) error {
	return s.rdb.Set(ctx, key, value, ttl).Err()
}

func (s *modelCheckStore) Claim(ctx context.Context, ticket, cooldownKey, version string, cooldown int, activeKey, activeData string, leaseTTL time.Duration) (int, error) {
	return redis.NewScript(modelCheckConsumeScript).Run(ctx, s.rdb, []string{ticket, cooldownKey, activeKey}, version, strconv.Itoa(cooldown), activeData, int64(leaseTTL/time.Second)).Int()
}

func (s *modelCheckStore) SaveReport(ctx context.Context, privateKey string, privateData []byte, sharedKey string, sharedData []byte, latestKey, status string, ttl time.Duration, activeKey, activeData string) error {
	_, err := s.rdb.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
		add := func(key string, data []byte) {
			pipe.LPush(ctx, key, data)
			pipe.LTrim(ctx, key, 0, 5)
			pipe.Expire(ctx, key, ttl)
		}
		add(privateKey, privateData)
		if activeData != "" {
			pipe.Eval(ctx, `if redis.call('GET',KEYS[1]) == ARGV[1] then return redis.call('DEL',KEYS[1]) end return 0`, []string{activeKey}, activeData)
		}
		if sharedKey != "" && len(sharedData) > 0 {
			add(sharedKey, sharedData)
			// Only fingerprint checks own the channel's status badge.
			if latestKey != "" {
				pipe.Set(ctx, latestKey, status, ttl)
			}
		}
		return nil
	})
	return err
}

// A concurrent completion may change both the six-row window and its badge.
// Re-select on conflict. LREM preserves the original expiry of surviving rows.
func (s *modelCheckStore) RemoveReport(ctx context.Context, privateKey, sharedKey, latestKey string, selectRows service.ModelCheckSelector) (bool, error) {
	keys := []string{sharedKey}
	if privateKey != "" {
		keys = append(keys, privateKey)
	}
	if latestKey != "" {
		keys = append(keys, latestKey)
	}
	for attempt := 0; attempt < 3; attempt++ {
		removed := false
		err := s.rdb.Watch(ctx, func(tx *redis.Tx) error {
			var private []string
			shared, err := tx.LRange(ctx, sharedKey, 0, 5).Result()
			if err != nil {
				return err
			}
			if privateKey != "" {
				private, err = tx.LRange(ctx, privateKey, 0, 5).Result()
				if err != nil {
					return err
				}
			}
			row := selectRows(private, shared)
			if row.Private == "" && row.Shared == "" {
				return nil
			}
			_, err = tx.TxPipelined(ctx, func(pipe redis.Pipeliner) error {
				if privateKey != "" && row.Private != "" {
					pipe.LRem(ctx, privateKey, 1, row.Private)
				}
				if row.Shared != "" {
					pipe.LRem(ctx, sharedKey, 1, row.Shared)
					if latestKey != "" && len(shared) > 0 && shared[0] == row.Shared {
						if ttl := time.Until(row.ExpiresAt); row.NextStatus != "" && ttl > 0 {
							pipe.Set(ctx, latestKey, row.NextStatus, ttl)
						} else {
							pipe.Del(ctx, latestKey)
						}
					}
				}
				return nil
			})
			removed = err == nil
			return err
		}, keys...)
		if !errors.Is(err, redis.TxFailedErr) {
			return removed, err
		}
	}
	return false, redis.TxFailedErr
}
