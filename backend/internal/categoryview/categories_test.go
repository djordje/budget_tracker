package categoryview

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"budgettracker/internal/reporting"
)

func TestChoicesAndTotalsUsePresentationOrder(t *testing.T) {
	other, pharmacy, pets, unknown := "other", "pharmacy", "pets", "new_category"
	assert.Equal(t, []Choice{
		{unknown, unknown}, {pets, "Pets"}, {pharmacy, "Pharmacy"}, {other, "Other"},
	}, Choices([]string{other, pharmacy, pets, unknown}))

	petTotal := reporting.SpendingCategoryTotal{CategoryCode: &pets, AmountMinor: 123, EntryCount: 1, IncludedEntryCount: 1}
	otherTotal := reporting.SpendingCategoryTotal{CategoryCode: &other}
	unknownTotal := reporting.SpendingCategoryTotal{CategoryCode: &unknown}
	nullTotal := reporting.SpendingCategoryTotal{EntryCount: 1, MissingEntryCount: 1}
	assert.Equal(t, []Total{
		{unknownTotal, unknown}, {petTotal, "Pets"}, {otherTotal, "Other"}, {nullTotal, "Uncategorized"},
	}, Totals([]reporting.SpendingCategoryTotal{nullTotal, otherTotal, petTotal, unknownTotal}))
}
