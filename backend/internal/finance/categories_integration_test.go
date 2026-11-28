//go:build integration

package finance

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpendingCategoryCodesReadFromDictionary(t *testing.T) {
	f := newFinanceFixture(t)
	ctx := context.Background()
	_, err := f.pool.Exec(ctx, `INSERT INTO spending_categories (code) VALUES ('test_category')`)
	require.NoError(t, err)
	codes, err := f.service.SpendingCategoryCodes(ctx)
	require.NoError(t, err)
	assert.Contains(t, codes, "test_category")
	assert.Contains(t, codes, "other")
}

func TestSpendingCategoryRoundTripAndPermissions(t *testing.T) {
	f := newFinanceFixture(t)
	ctx := context.Background()
	other := CategoryChange{Present: true, Code: strPtr("other")}
	clear := CategoryChange{Present: true}
	create := CreateParams{Kind: KindSpending, HouseholdID: f.householdID, ActorID: f.member.User.ID, Amount: "12", Category: other}
	entry, err := f.service.Create(ctx, create)
	require.NoError(t, err)
	assert.Equal(t, other.Code, entry.CategoryCode)

	got, err := f.service.Get(ctx, f.member.User.ID, KindSpending, entry.ID)
	require.NoError(t, err)
	assert.Equal(t, other.Code, got.CategoryCode)
	list, err := f.service.List(ctx, ListParams{Kind: KindSpending, HouseholdID: f.householdID, ActorID: f.member.User.ID})
	require.NoError(t, err)
	require.Len(t, list.Entries, 1)
	assert.Equal(t, other.Code, list.Entries[0].CategoryCode)

	edit := UpdateParams{Kind: KindSpending, ID: entry.ID, ActorID: f.member.User.ID, Description: strPtr("edited")}
	got, err = f.service.Update(ctx, edit)
	require.NoError(t, err)
	assert.Equal(t, other.Code, got.CategoryCode)

	edit.Category = clear
	edit.ActorID = f.outsider.User.ID
	_, err = f.service.Update(ctx, edit)
	assert.ErrorIs(t, err, ErrNotFound)
	edit.ActorID = f.admin.User.ID
	_, err = f.service.Update(ctx, edit)
	assert.ErrorIs(t, err, ErrForbidden)
	edit.ActorID = f.member.User.ID
	got, err = f.service.Update(ctx, edit)
	require.NoError(t, err)
	assert.Nil(t, got.CategoryCode)

	create.ActorID = f.admin.User.ID
	create.HouseholdWide = true
	entry, err = f.service.Create(ctx, create)
	require.NoError(t, err)
	edit.ID = entry.ID
	_, err = f.service.Update(ctx, edit)
	assert.ErrorIs(t, err, ErrNotFound)
	edit.ActorID = f.admin.User.ID
	edit.Category = CategoryChange{Present: true, Code: strPtr("housing")}
	got, err = f.service.Update(ctx, edit)
	require.NoError(t, err)
	assert.Equal(t, edit.Category.Code, got.CategoryCode)

	for _, code := range []string{"uncategorized", "Other", " other", "", "\x00"} {
		bad := CategoryChange{Present: true, Code: strPtr(code)}
		create.Category, edit.Category = bad, bad
		_, err := f.service.Create(ctx, create)
		var validation *ValidationError
		require.ErrorAs(t, err, &validation)
		assert.Contains(t, validation.Fields, "category_code")
		_, err = f.service.Update(ctx, edit)
		require.ErrorAs(t, err, &validation)
		assert.Contains(t, validation.Fields, "category_code")
	}
}

func TestIncomeCategoryIsNeverWritable(t *testing.T) {
	f := newFinanceFixture(t)
	ctx := context.Background()
	create := CreateParams{Kind: KindIncome, HouseholdID: f.householdID, ActorID: f.member.User.ID, Amount: "12"}
	entry, err := f.service.Create(ctx, create)
	require.NoError(t, err)
	assert.Nil(t, entry.CategoryCode)
	edit := UpdateParams{Kind: KindIncome, ID: entry.ID, ActorID: f.member.User.ID, Description: strPtr("edited")}
	got, err := f.service.Update(ctx, edit)
	require.NoError(t, err)
	assert.Nil(t, got.CategoryCode)
	for _, change := range []CategoryChange{{Present: true}, {Present: true, Code: strPtr("other")}} {
		create.Category, edit.Category = change, change
		_, err := f.service.Create(ctx, create)
		var validation *ValidationError
		require.ErrorAs(t, err, &validation)
		assert.Contains(t, validation.Fields, "category_code")
		_, err = f.service.Update(ctx, edit)
		require.ErrorAs(t, err, &validation)
		assert.Contains(t, validation.Fields, "category_code")
	}
}
