package service

import (
	"github.com/stretchr/testify/require"
	"testing"
)

func TestMembershipValidation(t *testing.T) {
	rules := MembershipRules{Cycle: "rolling", CooldownMonths: 3, Budget: 15, Groups: []MembershipGroup{{GroupID: 1, Floor: 0.01, Discounts: []float64{1, 2, 3, 4, 5}}}}
	for i := 1; i <= 5; i++ {
		rules.Levels = append(rules.Levels, MembershipLevel{Name: "体验", Points: i * 10, Concurrency: i * 5})
	}
	require.True(t, rules.Valid())
	rules.Cycle = "month"
	require.True(t, rules.Valid())
	rules.Cycle = "other"
	require.False(t, rules.Valid())
	rules.Cycle = "rolling"
	rules.Groups = append(rules.Groups, rules.Groups[0])
	require.False(t, rules.Valid())
	rules.Groups = rules.Groups[:1]
	for _, rate := range []float64{-1, 101, 0.00001, 2.5} {
		rules.Groups[0].Discounts[3] = rate
		require.False(t, rules.Valid())
	}
	rules.Groups = []MembershipGroup{}
	require.True(t, rules.Valid())
	rules.Levels[2].Points = 20
	require.False(t, rules.Valid())
	rules.Levels[2].Points = 30
	rules.Levels[4].Concurrency = 10
	require.False(t, rules.Valid())
}
