//go:build integration

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"budgettracker/internal/httpapi"
)

func TestSpendingCategoriesAPI(t *testing.T) {
	client := newTestClient(t)
	const catalogURL = "/api/v1/spending-categories"
	response := client.apiRequest(t, http.MethodGet, catalogURL, nil, "")
	assert.Equal(t, http.StatusUnauthorized, response.StatusCode)
	assert.NoError(t, response.Body.Close())
	csrf := client.registerHTML(t, "ada@example.com")
	response = client.apiRequest(t, http.MethodGet, catalogURL, nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var catalog struct {
		Categories []struct{ Code, Label string } `json:"spending_categories"`
	}
	decodeBody(t, response, &catalog)
	var codes []string
	for i, row := range catalog.Categories {
		codes = append(codes, row.Code)
		if i > 0 && row.Code != "other" {
			assert.Less(t, catalog.Categories[i-1].Label, row.Label)
		}
	}
	assert.Equal(t, []string{"childcare_education", "clothing_footwear", "coffee_shops", "electronics_appliances", "gifts_donations", "groceries", "home_supplies", "housing", "leisure_entertainment", "medical_care", "personal_care", "pets", "pharmacy", "restaurants", "takeaway_delivery", "taxes_contributions", "transportation", "travel", "utilities_communications", "other"}, codes)
	assert.Contains(t, catalog.Categories, struct{ Code, Label string }{"taxes_contributions", "Taxes & contributions"})

	_, err := client.pool.Exec(context.Background(), `INSERT INTO spending_categories (code) VALUES ('new_category')`)
	require.NoError(t, err)
	response = client.apiRequest(t, http.MethodGet, catalogURL, nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	decodeBody(t, response, &catalog)
	assert.Contains(t, catalog.Categories, struct{ Code, Label string }{"new_category", "new_category"})

	homeID := createAPIHousehold(t, client, csrf, "Home")
	spendings := entriesPath(homeID, "spendings")
	retiredSpendings := "/api/v1/spendings"
	for _, tc := range []struct {
		name          string
		send          bool
		value         any
		post, patch   int
		created, edit string
	}{
		{"omitted", false, nil, 201, 200, `null`, `"other"`},
		{"clear", true, nil, 201, 200, `null`, `null`},
		{"known", true, "groceries", 201, 200, `"groceries"`, `"groceries"`},
		{"unknown", true, "uncategorized", 422, 422, "", ""},
		{"blank", true, "", 422, 422, "", ""},
		{"whitespace", true, " ", 422, 422, "", ""},
		{"case", true, "Other", 422, 422, "", ""},
		{"padded", true, " other", 422, 422, "", ""},
		{"number", true, 1, 400, 400, "", ""},
		{"boolean", true, true, 400, 400, "", ""},
		{"array", true, []string{"other"}, 400, 400, "", ""},
		{"object", true, map[string]string{}, 400, 400, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]any{"amount": "12"}
			if tc.send {
				body["category_code"] = tc.value
			}
			response := client.apiRequest(t, http.MethodPost, spendings, body, csrf)
			assertCategoryResponse(t, response, tc.post, tc.created)

			entry := createEntryAPI(t, client, csrf, homeID, "spendings", map[string]any{"amount": "12", "category_code": "other"})
			path := retiredSpendings + "/" + entry.Entry.ID
			delete(body, "amount")
			body["description"] = "edited"
			response = client.apiRequest(t, http.MethodPatch, path, body, csrf)
			assertCategoryResponse(t, response, tc.patch, tc.edit)
			want := tc.edit
			if want == "" {
				want = `"other"`
			}
			assertCategoryResponse(t, client.apiRequest(t, http.MethodGet, path, nil, ""), http.StatusOK, want)
		})
	}

	incomes := entriesPath(homeID, "incomes")
	income := createEntryAPI(t, client, csrf, homeID, "incomes", map[string]any{"amount": "15"})
	incomeURL := "/api/v1/incomes/" + income.Entry.ID
	assertCategoryResponse(t, client.apiRequest(t, http.MethodGet, incomeURL, nil, ""), http.StatusOK, "")
	for _, value := range []any{nil, "other"} {
		assertCategoryResponse(t, client.apiRequest(t, http.MethodPost, incomes, map[string]any{"amount": "3", "category_code": value}, csrf), 400, "")
		assertCategoryResponse(t, client.apiRequest(t, http.MethodPatch, incomeURL, map[string]any{"category_code": value}, csrf), 400, "")
	}
}

func assertCategoryResponse(t *testing.T, response *http.Response, status int, categoryJSON string) {
	t.Helper()
	body := readBody(t, response)
	require.Equal(t, status, response.StatusCode, "%s", body)
	if status >= 400 {
		var envelope httpapi.ErrorResponse
		require.NoError(t, json.Unmarshal([]byte(body), &envelope))
		if status == http.StatusUnprocessableEntity {
			assert.Equal(t, "validation_failed", envelope.Error.Code)
			assert.Contains(t, envelope.Error.Fields, "category_code")
		} else {
			assert.Equal(t, "invalid_request", envelope.Error.Code)
		}
		return
	}
	var envelope struct {
		Entry map[string]json.RawMessage `json:"entry"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &envelope))
	require.NotEmpty(t, envelope.Entry)
	if categoryJSON == "" {
		assert.NotContains(t, envelope.Entry, "category_code")
	} else {
		assert.JSONEq(t, categoryJSON, string(envelope.Entry["category_code"]))
	}
	assert.NotContains(t, envelope.Entry, "category_label")
}

func TestCategoryReportAPIWorkedExample(t *testing.T) {
	client := newTestClient(t)
	csrf := client.registerHTML(t, "ada@example.com")
	homeID := createAPIHousehold(t, client, csrf, "Home")
	for _, body := range []map[string]any{
		{"amount": "12", "currency_code": "RSD", "category_code": "taxes_contributions"},
		{"amount": "5", "currency_code": "RSD", "category_code": "other"},
		{"amount": "1", "currency_code": "USD"},
	} {
		body["entry_date"] = "2026-10-01"
		createEntryAPI(t, client, csrf, homeID, "spendings", body)
	}
	reportURL := reportPath(homeID) + "?currency=RSD&from=2026-10-01&to="
	response := client.apiRequest(t, http.MethodGet, reportURL+"2026-10-01", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	var body struct {
		Summary map[string]json.RawMessage `json:"summary"`
	}
	decodeBody(t, response, &body)
	assert.Equal(t, `1700`, string(body.Summary["spending_minor"]))
	assert.Equal(t, `false`, string(body.Summary["complete"]))
	assert.JSONEq(t, `[{"from_currency_code":"USD","to_currency_code":"RSD","entry_date":"2026-10-01"}]`, string(body.Summary["missing_rates"]))
	assert.JSONEq(t, `[
		{"category_code":"taxes_contributions","label":"Taxes & contributions","amount_minor":1200,"amount":"12.00","entry_count":1,"included_entry_count":1,"missing_entry_count":0,"complete":true},
		{"category_code":"other","label":"Other","amount_minor":500,"amount":"5.00","entry_count":1,"included_entry_count":1,"missing_entry_count":0,"complete":true},
		{"category_code":null,"label":"Uncategorized","amount_minor":0,"amount":"0.00","entry_count":1,"included_entry_count":0,"missing_entry_count":1,"complete":false}
	]`, string(body.Summary["spending_categories"]))

	response = client.apiRequest(t, http.MethodGet, reportPath(homeID)+"?from=2026-10-02&to=2026-10-02", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode)
	decodeBody(t, response, &body)
	assert.Equal(t, `[]`, string(body.Summary["spending_categories"]))
}
