//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/suite"
)

type SettingRepoSuite struct {
	suite.Suite
	ctx  context.Context
	repo *settingRepository
}

func (s *SettingRepoSuite) SetupTest() {
	s.ctx = context.Background()
	tx := testEntTx(s.T())
	s.repo = NewSettingRepository(tx.Client()).(*settingRepository)
}

func TestSettingRepoSuite(t *testing.T) {
	suite.Run(t, new(SettingRepoSuite))
}

func (s *SettingRepoSuite) TestSetAndGetValue() {
	s.Require().NoError(s.repo.Set(s.ctx, "k1", "v1"), "Set")
	got, err := s.repo.GetValue(s.ctx, "k1")
	s.Require().NoError(err, "GetValue")
	s.Require().Equal("v1", got, "GetValue mismatch")
}

func (s *SettingRepoSuite) TestSet_Upsert() {
	s.Require().NoError(s.repo.Set(s.ctx, "k1", "v1"), "Set")
	s.Require().NoError(s.repo.Set(s.ctx, "k1", "v2"), "Set upsert")
	got, err := s.repo.GetValue(s.ctx, "k1")
	s.Require().NoError(err, "GetValue after upsert")
	s.Require().Equal("v2", got, "upsert mismatch")
}

func (s *SettingRepoSuite) TestGetValue_Missing() {
	_, err := s.repo.GetValue(s.ctx, "nonexistent")
	s.Require().Error(err, "expected error for missing key")
	s.Require().ErrorIs(err, service.ErrSettingNotFound)
}

func (s *SettingRepoSuite) TestSetMultiple_AndGetMultiple() {
	s.Require().NoError(s.repo.SetMultiple(s.ctx, map[string]string{"k2": "v2", "k3": "v3"}), "SetMultiple")
	m, err := s.repo.GetMultiple(s.ctx, []string{"k2", "k3"})
	s.Require().NoError(err, "GetMultiple")
	s.Require().Equal("v2", m["k2"])
	s.Require().Equal("v3", m["k3"])
}

func (s *SettingRepoSuite) TestGetMultiple_EmptyKeys() {
	m, err := s.repo.GetMultiple(s.ctx, []string{})
	s.Require().NoError(err, "GetMultiple with empty keys")
	s.Require().Empty(m, "expected empty map")
}

func (s *SettingRepoSuite) TestGetMultiple_Subset() {
	s.Require().NoError(s.repo.SetMultiple(s.ctx, map[string]string{"a": "1", "b": "2", "c": "3"}))
	m, err := s.repo.GetMultiple(s.ctx, []string{"a", "c", "nonexistent"})
	s.Require().NoError(err, "GetMultiple subset")
	s.Require().Equal("1", m["a"])
	s.Require().Equal("3", m["c"])
	_, exists := m["nonexistent"]
	s.Require().False(exists, "nonexistent key should not be in map")
}

func (s *SettingRepoSuite) TestGetAll() {
	s.Require().NoError(s.repo.SetMultiple(s.ctx, map[string]string{"x": "1", "y": "2"}))
	all, err := s.repo.GetAll(s.ctx)
	s.Require().NoError(err, "GetAll")
	s.Require().GreaterOrEqual(len(all), 2, "expected at least 2 settings")
	s.Require().Equal("1", all["x"])
	s.Require().Equal("2", all["y"])
}

func (s *SettingRepoSuite) TestDelete() {
	s.Require().NoError(s.repo.Set(s.ctx, "todelete", "val"))
	s.Require().NoError(s.repo.Delete(s.ctx, "todelete"), "Delete")
	_, err := s.repo.GetValue(s.ctx, "todelete")
	s.Require().Error(err, "expected missing key error after Delete")
	s.Require().ErrorIs(err, service.ErrSettingNotFound)
}

func (s *SettingRepoSuite) TestDelete_Idempotent() {
	// Delete a key that doesn't exist should not error
	s.Require().NoError(s.repo.Delete(s.ctx, "nonexistent_delete"), "Delete nonexistent should be idempotent")
}

func (s *SettingRepoSuite) TestSetMultiple_Upsert() {
	s.Require().NoError(s.repo.Set(s.ctx, "upsert_key", "old_value"))
	s.Require().NoError(s.repo.SetMultiple(s.ctx, map[string]string{"upsert_key": "new_value", "new_key": "new_val"}))

	got, err := s.repo.GetValue(s.ctx, "upsert_key")
	s.Require().NoError(err)
	s.Require().Equal("new_value", got, "SetMultiple should upsert existing key")

	got2, err := s.repo.GetValue(s.ctx, "new_key")
	s.Require().NoError(err)
	s.Require().Equal("new_val", got2)
}

// TestSet_EmptyValue 测试保存空字符串值
// 这是一个回归测试，确保可选设置（如站点Logo、API端点地址等）可以保存为空字符串
func (s *SettingRepoSuite) TestSet_EmptyValue() {
	// 测试 Set 方法保存空值
	s.Require().NoError(s.repo.Set(s.ctx, "empty_key", ""), "Set with empty value should succeed")

	got, err := s.repo.GetValue(s.ctx, "empty_key")
	s.Require().NoError(err, "GetValue for empty value")
	s.Require().Equal("", got, "empty value should be preserved")
}

// TestSetMultiple_WithEmptyValues 测试批量保存包含空字符串的设置
// 模拟用户保存站点设置时部分字段为空的场景
func (s *SettingRepoSuite) TestSetMultiple_WithEmptyValues() {
	// 模拟保存站点设置，部分字段有值，部分字段为空
	settings := map[string]string{
		"site_name":     "Sub2api",
		"site_subtitle": "Subscription to API",
		"site_logo":     "", // 用户未上传Logo
		"api_base_url":  "", // 用户未设置API地址
		"contact_info":  "", // 用户未设置联系方式
		"doc_url":       "", // 用户未设置文档链接
	}

	s.Require().NoError(s.repo.SetMultiple(s.ctx, settings), "SetMultiple with empty values should succeed")

	// 验证所有值都正确保存
	result, err := s.repo.GetMultiple(s.ctx, []string{"site_name", "site_subtitle", "site_logo", "api_base_url", "contact_info", "doc_url"})
	s.Require().NoError(err, "GetMultiple after SetMultiple with empty values")

	s.Require().Equal("Sub2api", result["site_name"])
	s.Require().Equal("Subscription to API", result["site_subtitle"])
	s.Require().Equal("", result["site_logo"], "empty site_logo should be preserved")
	s.Require().Equal("", result["api_base_url"], "empty api_base_url should be preserved")
	s.Require().Equal("", result["contact_info"], "empty contact_info should be preserved")
	s.Require().Equal("", result["doc_url"], "empty doc_url should be preserved")
}

// TestSetMultiple_UpdateToEmpty 测试将已有值更新为空字符串
// 确保用户可以清空之前设置的值
func (s *SettingRepoSuite) TestSetMultiple_UpdateToEmpty() {
	// 先设置非空值
	s.Require().NoError(s.repo.Set(s.ctx, "clearable_key", "initial_value"))

	got, err := s.repo.GetValue(s.ctx, "clearable_key")
	s.Require().NoError(err)
	s.Require().Equal("initial_value", got)

	// 更新为空值
	s.Require().NoError(s.repo.SetMultiple(s.ctx, map[string]string{"clearable_key": ""}), "Update to empty should succeed")

	got, err = s.repo.GetValue(s.ctx, "clearable_key")
	s.Require().NoError(err)
	s.Require().Equal("", got, "value should be updated to empty string")
}

func (s *SettingRepoSuite) TestModelCheckProfileCompareAndSet() {
	key := "test_behavior_profiles"
	ok, err := s.repo.CompareAndSetModelProfiles(s.ctx, key, "", "initial")
	s.Require().NoError(err)
	s.True(ok)
	ok, err = s.repo.CompareAndSetModelProfiles(s.ctx, key, "", "second")
	s.Require().NoError(err)
	s.False(ok)
	ok, err = s.repo.CompareAndSetModelProfiles(s.ctx, key, "initial", "added")
	s.Require().NoError(err)
	s.True(ok)
	ok, err = s.repo.CompareAndSetModelProfiles(s.ctx, key, "initial", "stale")
	s.Require().NoError(err)
	s.False(ok)
	value, err := s.repo.GetValue(s.ctx, key)
	s.Require().NoError(err)
	s.Equal("added", value)
}

func (s *SettingRepoSuite) TestMembershipPreview() {
	c, ctx := s.repo.client, s.ctx
	u := mustCreateUser(s.T(), c, &service.User{})
	g := mustCreateGroup(s.T(), c, &service.Group{Name: "trial-only", RateMultiplier: 0.2})
	key := mustCreateApiKey(s.T(), c, &service.APIKey{UserID: u.ID})
	acc := mustCreateAccount(s.T(), c, &service.Account{Name: "trial-account"})
	svc := service.NewSettingService(s.repo, nil)
	draft, err := svc.MembershipPreview(ctx)
	s.Require().NoError(err)
	s.Nil(draft.Rules)
	r := service.MembershipRules{Cycle: "rolling", CooldownMonths: 3, Budget: 15, Groups: []service.MembershipGroup{{GroupID: g.ID, Floor: 0.19, Discounts: []float64{1, 5, 10, 15, 20}}}}
	for i := 1; i <= 5; i++ {
		r.Levels = append(r.Levels, service.MembershipLevel{Name: "level", Points: i * 10, Concurrency: 10 + i})
	}
	input := service.MembershipDraft{Rules: &r}
	saved, err := svc.SaveMembershipPreview(ctx, input)
	s.Require().NoError(err)
	s.Equal(int64(1), saved.Version)
	_, err = svc.SaveMembershipPreview(ctx, input)
	s.ErrorIs(err, service.ErrMembershipConflict)
	saved, err = svc.SaveMembershipPreview(ctx, saved)
	s.Require().NoError(err)
	s.Equal(int64(2), saved.Version)
	exec := func(q string, args ...any) {
		_, err := c.ExecContext(ctx, q, args...)
		s.Require().NoError(err)
	}
	exec(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at,exclude_from_affiliate) VALUES
  ('member-principal','balance',30,'used',$1,'2026-04-25 23:00:00+08',false),
  ('member-away','balance',100,'used',$1,'2026-05-22 10:00:00+08',true)`, u.ID)
	exec(`INSERT INTO usage_logs(user_id,group_id,api_key_id,account_id,request_id,model,actual_cost,rate_multiplier,billing_type,billing_mode,created_at)
  VALUES ($1,$2,$3,$4,'trial-1','demo',10,0.2,0,'token','2026-05-24 23:59:59+08'),
  ($1,$2,$3,$4,'trial-2','demo',10,0.2,0,'token','2026-05-25 00:00:00+08'),
  ($1,$2,$3,$4,'trial-3','demo',20,0.2,1,'token','2026-05-24 10:00:00+08')`, u.ID, g.ID, key.ID, acc.ID)
	run := func() map[string]service.MembershipImpact {
		rows, err := s.repo.EstimateMembership(ctx, r, time.Date(2026, 5, 25, 1, 0, 0, 0, time.UTC))
		s.Require().NoError(err)
		sums := map[string]service.MembershipImpact{}
		for _, row := range rows {
			if row.GroupID == g.ID {
				sums[row.Cycle] = row
			}
		}
		return sums
	}
	result := run()
	s.Equal(20.0, result["rolling"].Cost)
	s.InDelta(0.5, result["rolling"].Savings, 1e-8)
	s.Zero(result["month"].Savings)
	exec(`INSERT INTO user_group_rate_multipliers(user_id,group_id,rate_multiplier) VALUES ($1,$2,0.12)`, u.ID, g.ID)
	s.Empty(run())
	facts, err := s.repo.MembershipFacts(ctx, u.ID, time.Date(2026, 5, 24, 15, 59, 59, 0, time.UTC))
	s.Require().NoError(err)
	s.True(facts.Custom[g.ID])
	s.Require().Len(facts.Days, 1)
	s.Equal("2026-04-25", facts.Days[0].Date)
	s.Equal("30", facts.Days[0].Amount.String())
	other := mustCreateUser(s.T(), c, &service.User{})
	exec(`INSERT INTO redeem_codes(code,type,value,status,used_by,used_at) VALUES
  ('second-principal','balance',12.5,'used',$1,'2026-05-24 10:00:00+08'),
  ('second-topup','balance',7.5,'used',$1,'2026-05-24 11:00:00+08')`, other.ID)
	at := time.Date(2026, 5, 24, 15, 59, 59, 0, time.UTC)
	days, err := s.repo.MembershipPageFacts(ctx, []int64{u.ID, other.ID}, at)
	s.Require().NoError(err)
	s.Equal(facts.Days, days[u.ID].Days)
	s.Require().Len(days[other.ID].Days, 1)
	s.Equal("20", days[other.ID].Days[0].Amount.String())
	page, err := s.repo.MembershipPageFacts(ctx, []int64{other.ID}, at)
	s.Require().NoError(err)
	s.NotContains(page, u.ID)
	facts, err = s.repo.MembershipFacts(ctx, u.ID, time.Date(2026, 5, 24, 16, 0, 0, 0, time.UTC))
	s.Require().NoError(err)
	s.Empty(facts.Days)
	published, err := svc.PublishMembership(ctx, saved.Version, "preview", true)
	s.Require().NoError(err)
	s.Nil(published.Live)
	s.NotNil(published.Preview)
	_, err = svc.PublishMembership(ctx, saved.Version, "live", true)
	s.ErrorIs(err, service.ErrMembershipConflict)

	_, err = svc.PublishMembership(ctx, published.Version, "live", true)
	s.Require().NoError(err)
	const settingsKey = "admin_membership_preview_v1"
	raw, err := s.repo.GetValue(ctx, settingsKey)
	s.Require().NoError(err)
	pref := service.MembershipChoice{Cycle: "month", Version: 1, ConfirmedAt: at}
	ok, err := s.repo.SaveMembershipChoice(ctx, u.ID, settingsKey, "stale", pref)
	s.Require().NoError(err)
	s.False(ok)
	ok, err = s.repo.SaveMembershipChoice(ctx, u.ID, settingsKey, raw, pref)
	s.Require().NoError(err)
	s.True(ok)
	pref.Cycle = "rolling"
	ok, err = s.repo.SaveMembershipChoice(ctx, u.ID, settingsKey, raw, pref)
	s.Require().NoError(err)
	s.False(ok)
	single, err := s.repo.MembershipFacts(ctx, u.ID, at)
	s.Require().NoError(err)
	s.Equal("month", single.Choice.Cycle)
	s.True(single.Choice.ConfirmedAt.Equal(at))
	many, err := s.repo.MembershipPageFacts(ctx, []int64{u.ID, other.ID}, at)
	s.Require().NoError(err)
	s.Equal(single.Choice, many[u.ID].Choice)
	s.Zero(many[other.ID].Choice)
	pref.Version = 2
	ok, err = s.repo.SaveMembershipChoice(ctx, u.ID, settingsKey, raw, pref)
	s.Require().NoError(err)
	s.True(ok)
}
