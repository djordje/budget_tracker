//go:build integration

package reporting

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"budgettracker/internal/finance"
	"budgettracker/internal/households"
)

func TestSpendingBreakdownReconcilesWithinScopeAndDateRange(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	actor := f.admin.User.ID
	day := reportDate(2026, time.October, 15)
	f.rate(t, "EUR", "RSD", "0.1", day, false)
	second, err := households.NewService(f.pool).CreateAndActivate(ctx, households.CreateParams{
		UserID: actor, SessionTokenHash: f.admin.TokenHash, Name: "Elsewhere", CurrencyCode: "RSD",
	})
	require.NoError(t, err)
	groceries, other := "groceries", "other"
	for _, row := range []struct {
		amount, currency string
		code             *string
		day              time.Time
		wide, elsewhere  bool
	}{
		{"1", "USD", nil, day, false, false},
		{"5", "RSD", &other, day, true, false},
		{"25.45", "EUR", &groceries, day, false, false}, // 254.5 rounds to 254.
		{"25.45", "EUR", &groceries, day, false, false}, // No rounding of the unrounded sum.
		{"1", "EUR", &groceries, day.AddDate(0, 0, 1), false, false},
		{"100", "RSD", &groceries, day.AddDate(0, 0, -1), false, false},
		{"100", "RSD", &groceries, day, false, true},
	} {
		householdID := f.householdID
		if row.elsewhere {
			householdID = second.ID
		}
		_, err := f.finance.Create(ctx, finance.CreateParams{
			HouseholdID: householdID, ActorID: actor, Kind: finance.KindSpending,
			Amount: row.amount, CurrencyCode: row.currency, EntryDate: row.day, HouseholdWide: row.wide,
			Category: finance.CategoryChange{Present: true, Code: row.code},
		})
		require.NoError(t, err)
	}
	f.entry(t, actor, finance.KindIncome, "20", "RSD", day, false)
	f.entry(t, actor, finance.KindIncome, "10", "GBP", day, false)

	groceryBucket := SpendingCategoryTotal{CategoryCode: &groceries, AmountMinor: 508, EntryCount: 3, IncludedEntryCount: 2, MissingEntryCount: 1}
	otherBucket := SpendingCategoryTotal{CategoryCode: &other, AmountMinor: 500, EntryCount: 1, IncludedEntryCount: 1}
	uncategorized := SpendingCategoryTotal{EntryCount: 1, MissingEntryCount: 1}
	for _, tc := range []struct {
		name                       string
		scope                      finance.Scope
		from, to                   time.Time
		spending, income           int64
		entries, included, missing int
		buckets                    []SpendingCategoryTotal
	}{
		{"all", finance.ScopeAll, day, day.AddDate(0, 0, 1), 1008, 2000, 7, 4, 3, []SpendingCategoryTotal{groceryBucket, otherBucket, uncategorized}},
		{"mine", finance.ScopeMine, day, day.AddDate(0, 0, 1), 508, 2000, 6, 3, 3, []SpendingCategoryTotal{groceryBucket, uncategorized}},
		{"empty", finance.ScopeAll, day.AddDate(0, 0, 2), day.AddDate(0, 0, 2), 0, 0, 0, 0, 0, []SpendingCategoryTotal{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			summary, err := f.reporting.Summary(ctx, SummaryParams{HouseholdID: f.householdID, ActorID: actor, Scope: tc.scope, From: tc.from, To: tc.to})
			require.NoError(t, err)
			assert.Equal(t, tc.spending, summary.SpendingMinor)
			assert.Equal(t, tc.income, summary.IncomeMinor)
			assert.Equal(t, tc.entries, summary.EntryCount)
			assert.Equal(t, tc.included, summary.IncludedEntryCount)
			assert.Equal(t, tc.missing, summary.MissingEntryCount)
			assert.Equal(t, tc.buckets, summary.SpendingCategories)
		})
	}
}

func TestSpendingBreakdownTotalOverflowAbortsReport(t *testing.T) {
	f := newReportFixture(t)
	ctx := context.Background()
	day := reportDate(2026, time.October, 15)
	actor := f.admin.User.ID
	other := "other"
	for _, amount := range []string{"92233720368547758.07", "0.01"} {
		_, err := f.finance.Create(ctx, finance.CreateParams{
			HouseholdID: f.householdID, ActorID: actor, Kind: finance.KindSpending,
			Amount: amount, CurrencyCode: "RSD", EntryDate: day, Category: finance.CategoryChange{Present: true, Code: &other},
		})
		require.NoError(t, err)
	}
	got, err := f.reporting.Summary(ctx, SummaryParams{HouseholdID: f.householdID, ActorID: actor, From: day, To: day})
	assert.ErrorContains(t, err, "summary amount is too large")
	assert.Equal(t, Summary{}, got)
}
