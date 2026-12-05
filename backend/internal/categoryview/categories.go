// Package categoryview supplies display labels and ordering for spending categories.
package categoryview

import (
	"cmp"
	"slices"
	"strings"

	"budgettracker/internal/reporting"
)

// englishLabels provides display text only. The database determines valid codes.
var englishLabels = map[string]string{
	"childcare_education":      "Childcare & education",
	"clothing_footwear":        "Clothing & footwear",
	"coffee_shops":             "Coffee shops",
	"electronics_appliances":   "Electronics & appliances",
	"gifts_donations":          "Gifts & donations",
	"groceries":                "Groceries",
	"home_supplies":            "Home supplies",
	"housing":                  "Housing",
	"leisure_entertainment":    "Leisure & entertainment",
	"medical_care":             "Medical care",
	"other":                    "Other",
	"personal_care":            "Personal care",
	"pets":                     "Pets",
	"pharmacy":                 "Pharmacy",
	"restaurants":              "Restaurants",
	"takeaway_delivery":        "Takeaway & delivery",
	"taxes_contributions":      "Taxes & contributions",
	"transportation":           "Transportation",
	"travel":                   "Travel",
	"utilities_communications": "Utilities & communications",
}

// Label returns the display label, falling back to the code for new categories.
func Label(code *string) string {
	if code == nil {
		return "Uncategorized"
	}
	if label, ok := englishLabels[*code]; ok {
		return label
	}
	return *code
}

// Choice is a labeled code from the database dictionary.
type Choice struct {
	Code  string
	Label string
}

// Choices labels and orders the supplied codes without adding or removing any.
func Choices(codes []string) []Choice {
	choices := make([]Choice, 0, len(codes))
	for _, code := range codes {
		choices = append(choices, Choice{Code: code, Label: Label(&code)})
	}
	slices.SortFunc(choices, func(a, b Choice) int {
		return compare(&a.Code, &b.Code, a.Label, b.Label)
	})
	return choices
}

// Total is a report bucket with its display label.
type Total struct {
	reporting.SpendingCategoryTotal
	Label string
}

// Totals labels and orders the supplied report buckets without changing amounts.
func Totals(buckets []reporting.SpendingCategoryTotal) []Total {
	totals := make([]Total, 0, len(buckets))
	for _, bucket := range buckets {
		totals = append(totals, Total{SpendingCategoryTotal: bucket, Label: Label(bucket.CategoryCode)})
	}
	slices.SortFunc(totals, func(a, b Total) int {
		return compare(a.CategoryCode, b.CategoryCode, a.Label, b.Label)
	})
	return totals
}

func rank(code *string) int {
	switch {
	case code == nil:
		return 2
	case *code == "other":
		return 1
	default:
		return 0
	}
}

func compare(a, b *string, labelA, labelB string) int {
	if order := cmp.Compare(rank(a), rank(b)); order != 0 {
		return order
	}
	if order := cmp.Compare(strings.ToLower(labelA), strings.ToLower(labelB)); order != 0 {
		return order
	}
	if a == nil { // Equal rank means both codes are nil.
		return 0
	}
	return cmp.Compare(*a, *b)
}
