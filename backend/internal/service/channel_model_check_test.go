//go:build unit

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/require"
)

const modelCheckTestConsumeScript = `
if redis.call('GET', KEYS[1]) ~= ARGV[1] then return 0 end
if redis.call('EXISTS', KEYS[2]) == 1 then return -1 end
if ARGV[3] ~= '' then
  if redis.call('EXISTS', KEYS[3]) == 1 then return -1 end
  redis.call('SET', KEYS[3], ARGV[3], 'EX', ARGV[4])
end
redis.call('DEL', KEYS[1])
redis.call('SET', KEYS[2], 1, 'EX', ARGV[2])
return 1`

type modelCheckTestStore struct {
	ModelCheckStore
	rdb *redis.Client
}

func (s *modelCheckTestStore) GetMany(ctx context.Context, keys []string) (map[string]string, error) {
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
func (s *modelCheckTestStore) ListHeads(ctx context.Context, keys []string) (map[string]string, error) {
	out := map[string]string{}
	for _, key := range keys {
		if v, err := s.rdb.LIndex(ctx, key, 0).Result(); err == nil {
			out[key] = v
		}
	}
	return out, nil
}
func (s *modelCheckTestStore) List(ctx context.Context, key string, start, stop int64) ([]string, error) {
	return s.rdb.LRange(ctx, key, start, stop).Result()
}
func (s *modelCheckTestStore) Put(ctx context.Context, key, value string, ttl time.Duration) error {
	return s.rdb.Set(ctx, key, value, ttl).Err()
}
func (s *modelCheckTestStore) Claim(ctx context.Context, ticket, cooldownKey, version string, cooldown int, activeKey, activeData string, leaseTTL time.Duration) (int, error) {
	return redis.NewScript(modelCheckTestConsumeScript).Run(ctx, s.rdb, []string{ticket, cooldownKey, activeKey}, version, strconv.Itoa(cooldown), activeData, int64(leaseTTL/time.Second)).Int()
}
func (s *modelCheckTestStore) SaveReport(ctx context.Context, privateKey string, privateData []byte, sharedKey string, sharedData []byte, latestKey, status string, ttl time.Duration, activeKey, activeData string) error {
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
func testRedisStore(m *modelChecks) *redis.Client { return m.store.(*modelCheckTestStore).rdb }

func checkTestStore(t *testing.T) (*modelChecks, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	r := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = r.Close() })
	return &modelChecks{store: &modelCheckTestStore{rdb: r}}, mr
}

func TestModelCheckSingleUseAndViewerIsolation(t *testing.T) {
	m, mr := checkTestStore(t)
	ctx := context.Background()
	ticket := checkTicket(10, "test")
	require.NoError(t, testRedisStore(m).Set(ctx, ticket, "original", time.Minute).Err())
	require.ErrorIs(t, m.claim(ctx, 11, "test", "original", 10, ModelCheckTarget{}, ""), errCheckChanged)
	require.ErrorIs(t, m.claim(ctx, 10, "test", "changed", 10, ModelCheckTarget{}, ""), errCheckChanged)
	var n atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if m.claim(ctx, 10, "test", "original", 10, ModelCheckTarget{}, "") == nil {
				n.Add(1)
			}
		}()
	}
	wg.Wait()
	require.Equal(t, int32(1), n.Load())
	require.NoError(t, testRedisStore(m).Set(ctx, ticket, "next", time.Minute).Err())
	require.Error(t, m.claim(ctx, 10, "test", "next", 10, ModelCheckTarget{}, ""))
	mr.FastForward(11 * time.Second)
	require.NoError(t, m.claim(ctx, 10, "test", "next", 10, ModelCheckTarget{}, ""))
	require.NoError(t, testRedisStore(m).Set(ctx, ticket, "expired", time.Minute).Err())
	mr.FastForward(2 * time.Minute)
	require.ErrorIs(t, m.claim(ctx, 10, "test", "expired", 10, ModelCheckTarget{}, ""), errCheckChanged)
}
func TestModelCheckVersion(t *testing.T) {
	p := checkPlan{key: &APIKey{Key: "demo"}, config: DefaultModelCheckSettings(), quote: ModelCheckQuote{Estimate: .05}}
	input := ModelCheckInput{KeyID: 10, ModelCheckTarget: ModelCheckTarget{GroupID: 5, Model: "gpt-test", Kind: fingerprintKind}}
	valid := p.version(input)
	input.Confirm = true
	input.QuoteID = "abc"
	require.Equal(t, valid, p.version(input))
	for _, change := range []func(*checkPlan, *ModelCheckInput){
		func(_ *checkPlan, i *ModelCheckInput) { i.KeyID++ },
		func(_ *checkPlan, i *ModelCheckInput) { i.Kind = svgKind },
		func(_ *checkPlan, i *ModelCheckInput) { i.Model = "another" },
		func(_ *checkPlan, i *ModelCheckInput) { i.GroupID++ },
		func(p *checkPlan, _ *ModelCheckInput) { p.quote.Estimate += .01 },
		func(p *checkPlan, _ *ModelCheckInput) { p.config.SVGPrompt = "new prompt" },
		func(p *checkPlan, _ *ModelCheckInput) { p.key = &APIKey{Key: "rotated"} },
	} {
		copy, req := p, input
		change(&copy, &req)
		require.NotEqual(t, valid, copy.version(req))
	}
}
func TestModelCheckHistoryAndPrivacy(t *testing.T) {
	m, mr := checkTestStore(t)
	ctx := context.Background()
	group := int64(42)
	r := ModelCheckReport{ID: "personal-reference", At: time.Now(), ModelCheckTarget: ModelCheckTarget{GroupID: group, Model: "gpt-6-luna", Kind: svgKind}, SVG: "private drawing", Status: "ready"}
	for range 9 {
		require.NoError(t, m.save(ctx, 7, r))
	}
	require.Equal(t, int64(6), testRedisStore(m).LLen(ctx, r.mine(7)).Val())
	require.Zero(t, testRedisStore(m).LLen(ctx, r.mine(6)).Val())
	require.Zero(t, testRedisStore(m).LLen(ctx, r.shared()).Val())
	r.Kind = fingerprintKind
	r.Status = "matched"
	r.Valid = 3
	require.NoError(t, m.save(ctx, 7, r))
	summary, err := testRedisStore(m).LIndex(ctx, r.shared(), 0).Result()
	require.NoError(t, err)
	require.NotContains(t, summary, "personal-reference")
	require.NotContains(t, summary, "private drawing")
	cards := &ChannelMonitorV2GroupCards{ModelItems: []ChannelMonitorV2GroupCard{{ChannelMonitorV2MatrixRow: ChannelMonitorV2MatrixRow{GroupID: &group, Model: r.Model}}}}
	require.Equal(t, map[string]string{"42/gpt-6-luna": "matched"}, m.statuses(ctx, cards))
	group++
	require.Empty(t, m.statuses(ctx, cards))
	mr.FastForward(checkTTL + time.Second)
	require.Empty(t, mr.Keys())
}

func TestModelCheckSVG(t *testing.T) {
	svg := `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><g><circle cx="20" cy="20" r="14"/><animateTransform attributeName="transform" type="rotate" from="0 20 20" to="360 20 20" dur="1.5s" repeatCount="indefinite"/></g></svg>`
	art, ok := checkAnimation("Here is your result:\n" + svg + "\n")
	require.True(t, ok)
	require.Equal(t, svg, art)
	for _, snippet := range []string{`<script/>`, `<image href="https://example.invalid"/>`, `<path onload="x"/>`, `<foreignObject/>`, `<use/>`, `<animate attributeName="href" dur="1s"/>`, `<path fill="url(//example.invalid)"/>`, `<style/>`} {
		_, ok := checkAnimation(strings.Replace(svg, "<g>", snippet+"<g>", 1))
		require.False(t, ok, snippet)
	}
	for _, bad := range []string{svg + svg, svg[:len(svg)-8], `<svg xmlns="http://www.w3.org/2000/svg"></svg>`, strings.Replace(svg, "1.5s", "0.001s", 1)} {
		_, ok := checkAnimation(bad)
		require.False(t, ok)
	}
}

func TestModelCheckBlindEvidence(t *testing.T) {
	cfg := DefaultModelCheckSettings()
	require.True(t, cfg.valid())
	require.True(t, cfg.permits(svgKind))
	prompt, c, limit := makeCheckPrompt(fingerprintKind, cfg)
	require.Equal(t, cfg.FingerprintTokens, limit)
	require.Contains(t, prompt, c.tag)
	good := fmt.Sprintf(`{"tag":"%s","calc":"%s","reverse":"%s","phrase":"%s"}`, c.tag, c.number, c.order, c.phrase)
	for _, tc := range []struct{ model, text, status string }{
		{"gpt-test", good, "matched"}, {"claude-test", good, "different"}, {"gpt-test", "not json", "limited"},
		{"gpt-test", strings.Replace(good, c.tag, "incorrect", 1), "different"}, {"", good, "limited"},
	} {
		b, err := json.Marshal(map[string]any{"model": tc.model, "system_fingerprint": "test-marker", "choices": []any{map[string]any{"message": map[string]string{"content": tc.text}}}})
		require.NoError(t, err)
		report := ModelCheckReport{ModelCheckTarget: ModelCheckTarget{Model: "gpt-test", Kind: fingerprintKind}}
		sample, _ := readCheckSample(strings.NewReader(string(b)), report.ModelCheckTarget, c)
		report.Samples = []CheckSample{sample, sample, sample}
		if sample.Valid {
			report.Valid = 3
		}
		report.summarize([]CheckReference{{Model: "gpt-test", Signature: sample.signature}}, false)
		require.Len(t, report.Evidence, 5)
		require.Equal(t, tc.status, report.Status)
	}
	cfg.Cooldown = 0
	require.False(t, cfg.valid())
	cfg.Enabled = false
	require.False(t, cfg.permits(fingerprintKind))
}

func TestModelCheckUserProbeOwnership(t *testing.T) {
	key := &APIKey{ID: 7, UserID: 9, User: &User{ID: 9, Role: RoleUser}}
	ctx := context.WithValue(context.Background(), internalMonitorProbeKey{}, internalMonitorProbe{keyID: 7, groupID: 2})
	require.False(t, CanUsePinnedMonitorRoute(ctx, key))
	paid := context.WithValue(ctx, paidProbeKey{}, int64(9))
	require.True(t, CanUsePinnedMonitorRoute(paid, key))
	require.False(t, CanUsePinnedMonitorRoute(CopyChannelMonitorProbeLogContext(paid, context.Background()), key))
	require.True(t, isChannelMonitorProbeLog(paid))
	key.User.Role = RoleAdmin
	require.True(t, CanUsePinnedMonitorRoute(ctx, key))
	require.False(t, CanUsePinnedMonitorRoute(context.WithValue(ctx, paidProbeKey{}, int64(8)), key))
	key.ID++
	require.False(t, CanUsePinnedMonitorRoute(paid, key))
}

func TestModelCheckPublicAnimation(t *testing.T) {
	m, mr := checkTestStore(t)
	ctx := context.Background()
	target := ModelCheckTarget{GroupID: 42, Model: "gpt-test", Kind: svgKind}
	const source = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 400 300"><!-- secret --><title>secret</title><desc>secret</desc><circle aria-label="secret" r="2"><animate attributeName="cx" dur="1s" values="10;20;10"/></circle></svg>`
	r := ModelCheckReport{ID: "owner-job", ModelCheckTarget: target, Status: "ready", Valid: 1, At: time.Now(), SVG: source, KeyID: 64, Reference: "secret", RequestedEffort: "max", Samples: []CheckSample{{Valid: true, Charges: []CheckCharge{{Cost: 1, RequestID: "private-request"}}}}}
	client := testRedisStore(m)
	badge := checkPrefix + "latest:" + checkPair(target.GroupID, target.Model)
	require.NoError(t, m.store.Put(ctx, badge, "matched", checkTTL))
	for range 7 {
		require.NoError(t, m.save(ctx, 7, r))
	}
	require.Equal(t, int64(6), client.LLen(ctx, target.shared()).Val())
	require.Equal(t, "matched", client.Get(ctx, badge).Val())
	require.False(t, mr.Exists(""))
	require.Zero(t, client.LLen(ctx, target.mine(8)).Val())
	require.Contains(t, client.LIndex(ctx, target.mine(7), 0).Val(), "private-request")
	public, err := client.LIndex(ctx, target.shared(), 0).Result()
	require.NoError(t, err)
	for _, field := range []string{"owner-job", "secret", "private-request", "charges", "samples", "reference", "key_id", "requested_effort"} {
		require.NotContains(t, public, field)
	}
	var result ModelCheckReport
	require.NoError(t, json.Unmarshal([]byte(public), &result))
	require.NotEmpty(t, result.ID)
	require.Equal(t, target, result.ModelCheckTarget)
	require.Contains(t, result.SVG, "animate")
	_, ok := checkAnimation(result.SVG)
	require.True(t, ok)
	r.GroupID++
	require.Zero(t, client.LLen(ctx, r.shared()).Val())
	r.SVG = strings.Replace(source, "<circle", "<script/><circle", 1)
	require.NoError(t, m.save(ctx, 7, r))
	r.Status, r.SVG = "incomplete", source
	require.NoError(t, m.save(ctx, 7, r))
	require.Zero(t, client.LLen(ctx, r.shared()).Val())
	mr.FastForward(checkTTL + time.Second)
	require.Empty(t, mr.Keys())
}
