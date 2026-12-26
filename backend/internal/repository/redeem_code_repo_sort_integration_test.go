//go:build integration

package repository

import (
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

func (s *RedeemCodeRepoSuite) TestDefaultListKeepsUsedCodesThenAdminBalancesLastAcrossPages() {
	for _, code := range []service.RedeemCode{
		{Code: "UNUSED-OLD", Type: service.RedeemTypeConcurrency, Status: service.StatusUnused, Value: 15},
		{Code: "USED", Type: service.RedeemTypeBalance, Status: service.StatusUsed, Value: 10},
		{Code: "ADMIN-1", Type: service.AdjustmentTypeAdminBalance, Status: service.StatusUsed, Value: 30},
		{Code: "UNUSED", Type: service.RedeemTypeBalance, Status: service.StatusUnused, Value: 20},
		{Code: "OTHER", Type: service.RedeemTypeConcurrency, Status: service.StatusUsed, Value: 5},
		{Code: "ADMIN-2", Type: service.AdjustmentTypeAdminBalance, Status: service.StatusUsed, Value: 40},
		{Code: "USED-NEW", Type: service.RedeemTypeBalance, Status: service.StatusUsed, Value: 25},
	} {
		s.Require().NoError(s.repo.Create(s.ctx, &code))
	}

	check := func(params pagination.PaginationParams, status string, total int64, want ...string) {
		s.T().Helper()
		codes, result, err := s.repo.ListWithFilters(s.ctx, params, "", status, "")
		s.Require().NoError(err)
		s.Equal(total, result.Total)
		var got []string
		for _, code := range codes {
			got = append(got, code.Code)
		}
		s.Equal(want, got)
	}

	// The management page sends id DESC explicitly, including when exporting.
	params := pagination.PaginationParams{Page: 1, PageSize: 2, SortBy: "id", SortOrder: "desc"}
	check(params, "", 7, "UNUSED", "UNUSED-OLD")
	params.Page = 2
	check(params, "", 7, "USED-NEW", "OTHER")
	params.Page = 3
	check(params, "", 7, "USED", "ADMIN-2")
	params.Page = 4
	check(params, "", 7, "ADMIN-1")

	defaults := pagination.PaginationParams{Page: 1, PageSize: 10}
	check(defaults, "", 7, "UNUSED", "UNUSED-OLD", "USED-NEW", "OTHER", "USED", "ADMIN-2", "ADMIN-1")
	check(defaults, service.StatusUsed, 5, "USED-NEW", "OTHER", "USED", "ADMIN-2", "ADMIN-1")
	check(defaults, service.StatusUnused, 2, "UNUSED", "UNUSED-OLD")

	params.Page, params.PageSize = 1, 10
	params.SortBy = "value"
	check(params, "", 7, "ADMIN-2", "ADMIN-1", "USED-NEW", "UNUSED", "UNUSED-OLD", "USED", "OTHER")
	params.SortBy, params.SortOrder = "id", "asc"
	check(params, "", 7, "UNUSED-OLD", "USED", "ADMIN-1", "UNUSED", "OTHER", "ADMIN-2", "USED-NEW")
}

func (s *RedeemCodeRepoSuite) TestListWithFilters_SortByValueAsc() {
	s.Require().NoError(s.repo.Create(s.ctx, &service.RedeemCode{Code: "VALUE-20", Type: service.RedeemTypeBalance, Value: 20, Status: service.StatusUnused}))
	s.Require().NoError(s.repo.Create(s.ctx, &service.RedeemCode{Code: "VALUE-10", Type: service.RedeemTypeBalance, Value: 10, Status: service.StatusUnused}))

	codes, _, err := s.repo.ListWithFilters(s.ctx, pagination.PaginationParams{
		Page:      1,
		PageSize:  10,
		SortBy:    "value",
		SortOrder: "asc",
	}, "", "", "")
	s.Require().NoError(err)
	s.Require().Len(codes, 2)
	s.Require().Equal("VALUE-10", codes[0].Code)
	s.Require().Equal("VALUE-20", codes[1].Code)
}

func (s *RedeemCodeRepoSuite) TestHistoryPaginationIsolationAndOrdering() {
	user := s.createUser("history@example.com")
	other := s.createUser("other-history@example.com")
	now := time.Now().UTC().Truncate(time.Second)
	var ids []int64
	types := []string{service.RedeemTypeBalance, service.RedeemTypeConcurrency, service.RedeemTypeSubscription, "admin_balance", "admin_concurrency"}
	for i := 0; i < 105; i++ {
		usedAt := now
		if i == 0 {
			usedAt = now.Add(time.Hour)
		}
		code, err := s.client.RedeemCode.Create().SetCode(fmt.Sprintf("HISTORY-%d", i)).SetType(types[i%len(types)]).SetStatus(service.StatusUsed).SetUsedBy(user.ID).SetUsedAt(usedAt).Save(s.ctx)
		s.Require().NoError(err)
		ids = append(ids, code.ID)
	}
	_, err := s.client.RedeemCode.Create().SetCode("OTHER-HISTORY").SetType(service.RedeemTypeSubscription).SetStatus(service.StatusUsed).SetUsedBy(other.ID).SetUsedAt(now.Add(2 * time.Hour)).Save(s.ctx)
	s.Require().NoError(err)
	expected := []int64{ids[0]}
	for i := len(ids) - 1; i > 0; i-- {
		expected = append(expected, ids[i])
	}
	for _, size := range []int{20, 50, 100} {
		var got []int64
		for page := 1; page <= (105+size-1)/size+1; page++ {
			codes, result, err := s.repo.ListByUserPaginated(s.ctx, user.ID, pagination.PaginationParams{Page: page, PageSize: size}, "")
			s.Require().NoError(err)
			s.Equal(int64(105), result.Total)
			s.LessOrEqual(len(codes), size)
			for _, code := range codes {
				s.Equal(user.ID, *code.UsedBy)
				got = append(got, code.ID)
			}
		}
		s.Equal(expected, got)
	}
	codes, result, err := s.repo.ListByUserPaginated(s.ctx, other.ID, pagination.PaginationParams{Page: 1, PageSize: 20}, "")
	s.Require().NoError(err)
	s.Equal(int64(1), result.Total)
	s.Require().Len(codes, 1)
	s.Equal("OTHER-HISTORY", codes[0].Code)
	empty := s.createUser("empty-history@example.com")
	codes, result, err = s.repo.ListByUserPaginated(s.ctx, empty.ID, pagination.PaginationParams{Page: 1, PageSize: 20}, "")
	s.Require().NoError(err)
	s.Empty(codes)
	s.Zero(result.Total)
}
