package finance

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5"
)

// CategoryChange distinguishes omission from clearing (Present with nil Code).
type CategoryChange struct {
	Present bool
	Code    *string
}

// SpendingCategoryCodes returns the codes in the global dictionary.
func (s *Service) SpendingCategoryCodes(ctx context.Context) ([]string, error) {
	rows, err := s.pool.Query(ctx, `SELECT code FROM spending_categories ORDER BY code`)
	if err != nil {
		return nil, fmt.Errorf("list spending categories: %w", err)
	}
	categories, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("scan spending categories: %w", err)
	}
	return categories, nil
}

func (s *Service) validateCategory(ctx context.Context, kind Kind, change CategoryChange, validation *ValidationError) error {
	if !change.Present {
		return nil
	}
	if kind == KindIncome {
		validation.add("category_code", "Only spending entries can have a category.")
		return nil
	}
	if change.Code == nil {
		return nil
	}
	if !utf8.ValidString(*change.Code) || strings.ContainsRune(*change.Code, 0) {
		validation.add("category_code", "Choose a supported spending category.")
		return nil
	}
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM spending_categories WHERE code = $1)`, *change.Code).Scan(&exists)
	if err != nil {
		return fmt.Errorf("validate spending category: %w", err)
	}
	if !exists {
		validation.add("category_code", "Choose a supported spending category.")
	}
	return nil
}

func (k Kind) categoryProjection() string {
	if k == KindSpending {
		return "e.category_code"
	}
	return "NULL::text AS category_code"
}
