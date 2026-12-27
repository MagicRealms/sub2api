package service

import (
	"context"
	"fmt"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
)

// Keep this optional capability separate from the general usage repository so
// consumers that only write usage logs do not need an admin reporting API.
type userUsageDetailsRepository interface {
	GetUserUsageDetails(context.Context, int64, time.Time, time.Time, string) (*usagestats.UserUsageDetails, error)
}
type userUsageDetailsEarlierRepository interface {
	HasUserUsageBefore(context.Context, int64, time.Time) (bool, error)
}

// GetAdminUserUsageDetails returns seven calendar days (including today), plus
// cumulative usage, always following the site-wide Beijing reporting calendar.
func (s *UsageService) GetAdminUserUsageDetails(ctx context.Context, userID int64, location *time.Location) (*User, *usagestats.UserUsageDetails, error) {
	return s.GetAdminUserUsageDetailsPage(ctx, userID, location, 0)
}

// GetAdminUserUsageDetailsPage returns a seven-day calendar page. offsetDays is
// zero for the current page and increases while browsing older records.
func (s *UsageService) GetAdminUserUsageDetailsPage(ctx context.Context, userID int64, location *time.Location, offsetDays int) (*User, *usagestats.UserUsageDetails, error) {
	location = usagestats.DashboardLocation()
	if offsetDays < 0 {
		offsetDays = 0
	}
	if offsetDays > 3650 {
		offsetDays = 3650
	}
	user, err := s.userRepo.GetByID(ctx, userID)
	if err != nil {
		return nil, nil, err
	}
	repo, ok := s.usageRepo.(userUsageDetailsRepository)
	if !ok {
		return nil, nil, fmt.Errorf("user usage details repository unavailable")
	}
	now := time.Now().In(location)
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, location)
	pageEnd := today.AddDate(0, 0, -offsetDays)
	start := pageEnd.AddDate(0, 0, -6)
	end := pageEnd.AddDate(0, 0, 1)
	queryEnd := end
	if offsetDays == 0 {
		queryEnd = now
	}
	// Limit reporting time without imposing a timeout on other usage operations.
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	details, err := repo.GetUserUsageDetails(ctx, userID, start, queryEnd, location.String())
	if err != nil {
		return nil, nil, err
	}
	details.GeneratedAt = now
	details.StartDate = start.Format(time.DateOnly)
	details.EndDate = pageEnd.Format(time.DateOnly)
	details.Timezone = location.String()
	details.Daily = fillUserUsageDays(details.Daily, start)
	for i := range details.APIKeys {
		details.APIKeys[i].Daily = fillUserUsageDays(details.APIKeys[i].Daily, start)
	}
	if earlierRepo, ok := s.usageRepo.(userUsageDetailsEarlierRepository); ok {
		details.HasEarlier, err = earlierRepo.HasUserUsageBefore(ctx, userID, start)
		if err != nil {
			return nil, nil, err
		}
	}
	return user, details, nil
}

func fillUserUsageDays(days []usagestats.UserUsageDay, start time.Time) []usagestats.UserUsageDay {
	byDate := make(map[string]usagestats.UserUsageDay, len(days))
	for _, day := range days {
		byDate[day.Date] = day
	}
	result := make([]usagestats.UserUsageDay, 7)
	for i := range result {
		date := start.AddDate(0, 0, i).Format(time.DateOnly)
		result[i] = byDate[date]
		result[i].Date = date
	}
	return result
}
