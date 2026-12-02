//go:build integration

package server

import (
	"context"
	"net/http"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/google/uuid"

	"budgettracker/internal/testdb"
)

type rateEnvelope struct {
	Rate struct {
		ID               string `json:"id"`
		HouseholdID      string `json:"household_id"`
		FromCurrencyCode string `json:"from_currency_code"`
		ToCurrencyCode   string `json:"to_currency_code"`
		Rate             string `json:"rate"`
		RateDate         string `json:"rate_date"`
		IsMonthly        bool   `json:"is_monthly"`
	} `json:"rate"`
}

type ratesEnvelope struct {
	Rates []struct {
		ID               string `json:"id"`
		FromCurrencyCode string `json:"from_currency_code"`
		ToCurrencyCode   string `json:"to_currency_code"`
		Rate             string `json:"rate"`
		RateDate         string `json:"rate_date"`
		IsMonthly        bool   `json:"is_monthly"`
	} `json:"rates"`
}

type summaryEnvelope struct {
	Summary struct {
		From               string `json:"from"`
		To                 string `json:"to"`
		Scope              string `json:"scope"`
		DisplayCurrency    string `json:"display_currency"`
		IncomeMinor        int64  `json:"income_minor"`
		SpendingMinor      int64  `json:"spending_minor"`
		NetMinor           int64  `json:"net_minor"`
		Income             string `json:"income"`
		Spending           string `json:"spending"`
		Net                string `json:"net"`
		EntryCount         int    `json:"entry_count"`
		IncludedEntryCount int    `json:"included_entry_count"`
		MissingEntryCount  int    `json:"missing_entry_count"`
		Complete           bool   `json:"complete"`
		MissingRates       []struct {
			FromCurrencyCode string `json:"from_currency_code"`
			ToCurrencyCode   string `json:"to_currency_code"`
			EntryDate        string `json:"entry_date"`
		} `json:"missing_rates"`
	} `json:"summary"`
}

// ratesPath builds the nested collection path for one household.
func ratesPath(householdID uuid.UUID) string {
	return "/api/v1/households/" + householdID.String() + "/exchange-rates"
}

func createRateAPI(
	t *testing.T,
	client *testClient,
	csrf string,
	householdID uuid.UUID,
	body map[string]any,
) rateEnvelope {
	t.Helper()
	response := client.apiRequest(t, http.MethodPost, ratesPath(householdID), body, csrf)
	if !assert.Equal(t, http.StatusCreated, response.StatusCode, "create rate") {
		t.Fatalf("body:\n%s", readBody(t, response))
	}
	var created rateEnvelope
	decodeBody(t, response, &created)
	return created
}

func TestExchangeRateAPI(t *testing.T) {
	pool := testdb.New(t)
	admin := newTestClientWithPool(t, pool)
	member := newTestClientWithPool(t, pool)
	outsider := newTestClientWithPool(t, pool)
	adminCSRF := admin.registerHTML(t, "admin@example.com")
	memberCSRF := member.registerHTML(t, "member@example.com")
	outsider.registerHTML(t, "outsider@example.com")
	homeID := createAPIHousehold(t, admin, adminCSRF, "Home")
	memberID := userIDByEmail(t, pool, "member@example.com")
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO household_memberships (household_id, user_id, role)
		VALUES ($1, $2, 'member')`, homeID, memberID,
	); err != nil {
		require.NoError(t, err, "add member")
	}

	response := admin.apiRequest(t, http.MethodGet, ratesPath(homeID), nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode, "list rates")
	var empty ratesEnvelope
	decodeBody(t, response, &empty)
	assert.Empty(t, empty.Rates, "initial rates")

	exact := createRateAPI(t, admin, adminCSRF, homeID, map[string]any{
		"from_currency_code": "eur",
		"to_currency_code":   "rsd",
		"rate":               "117.25",
		"rate_date":          "2026-10-15",
	})
	assert.Equal(t, "EUR", exact.Rate.FromCurrencyCode, "exact rate = %+v", exact.Rate)
	assert.Equal(t, "RSD", exact.Rate.ToCurrencyCode, "exact rate = %+v", exact.Rate)
	assert.False(t, exact.Rate.IsMonthly, "exact rate = %+v", exact.Rate)

	monthly := createRateAPI(t, admin, adminCSRF, homeID, map[string]any{
		"from_currency_code": "USD",
		"to_currency_code":   "RSD",
		"rate":               "100",
		"rate_date":          "2026-10-22",
		"is_monthly":         true,
	})
	assert.True(t, monthly.Rate.IsMonthly, "monthly rate = %+v", monthly.Rate)
	assert.Equal(t, "2026-10-01", monthly.Rate.RateDate, "monthly rate = %+v", monthly.Rate)

	response = admin.apiRequest(t, http.MethodPost, ratesPath(homeID), map[string]any{
		"from_currency_code": "EUR",
		"to_currency_code":   "RSD",
		"rate":               "118",
		"rate_date":          "2026-10-15",
	}, adminCSRF)
	assert.Equal(t, http.StatusConflict, response.StatusCode, "duplicate rate")
	var conflict errorEnvelope
	decodeBody(t, response, &conflict)
	assert.Equal(t, "rate_exists", conflict.Error.Code, "conflict code")

	response = admin.apiRequest(t, http.MethodGet, ratesPath(homeID), nil, "")
	var listed ratesEnvelope
	decodeBody(t, response, &listed)
	assert.Len(t, listed.Rates, 2, "rate count")

	// Another household keeps an independent list for the same pair and date,
	// addressed by path rather than by a remembered session preference.
	otherHomeID := createAPIHousehold(t, admin, adminCSRF, "Other home")
	response = admin.apiRequest(t, http.MethodPost, ratesPath(otherHomeID), map[string]any{
		"from_currency_code": "EUR",
		"to_currency_code":   "RSD",
		"rate":               "117.25",
		"rate_date":          "2026-10-15",
	}, adminCSRF)
	require.Equal(t, http.StatusCreated, response.StatusCode, "create in the other household")
	location := response.Header.Get("Location")
	var otherRate rateEnvelope
	decodeBody(t, response, &otherRate)
	assert.Equal(t, "/api/v1/exchange-rates/"+otherRate.Rate.ID, location, "Location")
	assert.Equal(t, otherHomeID.String(), otherRate.Rate.HouseholdID, "rate = %+v", otherRate.Rate)

	response = admin.apiRequest(t, http.MethodGet, ratesPath(otherHomeID), nil, "")
	var otherList ratesEnvelope
	decodeBody(t, response, &otherList)
	require.Len(t, otherList.Rates, 1, "other household rates = %+v", otherList.Rates)
	assert.Equal(t, otherRate.Rate.ID, otherList.Rates[0].ID, "other household rates = %+v", otherList.Rates)

	response = admin.apiRequest(t, http.MethodGet, ratesPath(homeID), nil, "")
	var homeList ratesEnvelope
	decodeBody(t, response, &homeList)
	assert.Len(t, homeList.Rates, 2, "home rates = %+v", homeList.Rates)

	rateID := exact.Rate.ID
	response = admin.apiRequest(t, http.MethodPatch, "/api/v1/exchange-rates/"+rateID, map[string]any{
		"rate": "120.50",
	}, adminCSRF)
	var updated rateEnvelope
	decodeBody(t, response, &updated)
	assert.Equal(t, http.StatusOK, response.StatusCode, "update rate = %+v", updated.Rate)
	assert.Equal(t, "120.5", updated.Rate.Rate, "update rate")

	response = admin.apiRequest(t, http.MethodPost, ratesPath(homeID), map[string]any{
		"from_currency_code": "EUR",
		"to_currency_code":   "EUR",
		"rate":               "1",
		"rate_date":          "2026-10-15",
	}, adminCSRF)
	assert.Equal(t, http.StatusUnprocessableEntity, response.StatusCode, "same currency rate")
	assert.NoError(t, response.Body.Close(), "close response body")

	// Any member manages rates by their flat ID.
	response = member.apiRequest(t, http.MethodPatch, "/api/v1/exchange-rates/"+monthly.Rate.ID, map[string]any{
		"rate": "101",
	}, memberCSRF)
	var memberUpdated rateEnvelope
	decodeBody(t, response, &memberUpdated)
	assert.Equal(t, http.StatusOK, response.StatusCode, "member update = %+v", memberUpdated.Rate)
	assert.Equal(t, "101", memberUpdated.Rate.Rate, "member update")

	response = member.apiRequest(t, http.MethodDelete, "/api/v1/exchange-rates/"+monthly.Rate.ID, nil, memberCSRF)
	assert.Equal(t, http.StatusNoContent, response.StatusCode, "member delete")
	assert.NoError(t, response.Body.Close(), "close response body")

	outsiderCSRF := outsider.registerHTML(t, "outsider@example.com")
	response = outsider.apiRequest(t, http.MethodPatch, "/api/v1/exchange-rates/"+rateID, map[string]any{
		"rate": "1",
	}, outsiderCSRF)
	assert.Equal(t, http.StatusNotFound, response.StatusCode, "outsider update")
	assert.NoError(t, response.Body.Close(), "close response body")

	rateIDInt, err := strconv.ParseInt(rateID, 10, 64)
	require.NoError(t, err, "parse rate ID")
	var storedRate string
	require.NoError(t, pool.QueryRow(t.Context(), `
		SELECT rate::text FROM exchange_rates WHERE id = $1`, rateIDInt).Scan(&storedRate), "read rate")
	assert.Equal(t, "120.50000000", storedRate, "outsider update changed the rate")

	response = admin.apiRequest(t, http.MethodDelete, "/api/v1/exchange-rates/"+rateID, nil, adminCSRF)
	assert.Equal(t, http.StatusNoContent, response.StatusCode, "delete rate")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = admin.apiRequest(t, http.MethodPost, ratesPath(homeID), map[string]any{
		"from_currency_code": "EUR",
		"to_currency_code":   "RSD",
		"rate":               "1",
		"rate_date":          "2026-10-15",
	}, "")
	assert.Equal(t, http.StatusForbidden, response.StatusCode, "rate without CSRF")
	assert.NoError(t, response.Body.Close(), "close response body")

	// The retired flat collection is gone without a redirect or a write.
	var before, after int
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM exchange_rates").Scan(&before), "count rates")
	for _, retired := range []struct {
		method string
		body   map[string]any
		csrf   string
	}{
		{method: http.MethodGet},
		{method: http.MethodPost, body: map[string]any{
			"from_currency_code": "EUR", "to_currency_code": "GBP",
			"rate": "1", "rate_date": "2026-10-15",
		}, csrf: adminCSRF},
	} {
		response := admin.apiRequest(t, retired.method, "/api/v1/exchange-rates", retired.body, retired.csrf)
		assert.Equal(t, http.StatusNotFound, response.StatusCode, "%s retired collection", retired.method)
		assert.Empty(t, response.Header.Get("Location"), "%s retired collection Location", retired.method)
		assert.NoError(t, response.Body.Close(), "close response body")
	}
	require.NoError(t, pool.QueryRow(t.Context(), "SELECT count(*) FROM exchange_rates").Scan(&after), "count rates")
	assert.Equal(t, before, after, "retired collection wrote a rate")
}

// reportPath builds the nested summary path for one household.
func reportPath(householdID uuid.UUID) string {
	return "/api/v1/households/" + householdID.String() + "/reports/summary"
}

func TestSummaryAPI(t *testing.T) {
	pool := testdb.New(t)
	admin := newTestClientWithPool(t, pool)
	member := newTestClientWithPool(t, pool)
	outsider := newTestClientWithPool(t, pool)
	adminCSRF := admin.registerHTML(t, "admin@example.com")
	memberCSRF := member.registerHTML(t, "member@example.com")
	outsider.registerHTML(t, "outsider@example.com")
	homeID := createAPIHousehold(t, admin, adminCSRF, "Home")

	memberID := userIDByEmail(t, pool, "member@example.com")
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO household_memberships (household_id, user_id, role)
		VALUES ($1, $2, 'member')`, homeID, memberID,
	); err != nil {
		require.NoError(t, err, "add member")
	}
	member.visitHouseholdEntries(t, homeID)

	createRateAPI(t, admin, adminCSRF, homeID, map[string]any{
		"from_currency_code": "EUR", "to_currency_code": "RSD",
		"rate": "117.5", "rate_date": "2026-10-15",
	})
	createRateAPI(t, admin, adminCSRF, homeID, map[string]any{
		"from_currency_code": "USD", "to_currency_code": "RSD",
		"rate": "100", "rate_date": "2026-10-01", "is_monthly": true,
	})

	createEntryAPI(t, admin, adminCSRF, homeID, "incomes", map[string]any{
		"amount": "100", "entry_date": "2026-10-15",
	})
	createEntryAPI(t, admin, adminCSRF, homeID, "spendings", map[string]any{
		"amount": "10", "currency_code": "EUR", "entry_date": "2026-10-15",
	})
	createEntryAPI(t, member, memberCSRF, homeID, "incomes", map[string]any{
		"amount": "20", "currency_code": "USD", "entry_date": "2026-10-15",
	})

	summary := reportPath(homeID) + "?scope=all&from=2026-10-01&to=2026-10-31&currency=RSD"
	response := admin.apiRequest(t, http.MethodGet, summary, nil, "")
	if !assert.Equal(t, http.StatusOK, response.StatusCode, "summary") {
		t.Fatalf("body:\n%s", readBody(t, response))
	}
	var all summaryEnvelope
	decodeBody(t, response, &all)
	assert.Equal(t, int64(210000), all.Summary.IncomeMinor, "summary = %+v", all.Summary)
	assert.Equal(t, int64(117500), all.Summary.SpendingMinor, "summary = %+v", all.Summary)
	assert.Equal(t, int64(92500), all.Summary.NetMinor, "summary = %+v", all.Summary)
	assert.True(t, all.Summary.Complete, "summary = %+v", all.Summary)
	assert.Equal(t, 3, all.Summary.EntryCount, "summary = %+v", all.Summary)
	assert.Equal(t, "2100.00", all.Summary.Income, "summary = %+v", all.Summary)
	assert.Equal(t, "925.00", all.Summary.Net, "summary = %+v", all.Summary)

	response = admin.apiRequest(t, http.MethodGet,
		reportPath(homeID)+"?scope=mine&from=2026-10-01&to=2026-10-31&currency=RSD", nil, "")
	var mine summaryEnvelope
	decodeBody(t, response, &mine)
	assert.Equal(t, int64(10000), mine.Summary.IncomeMinor, "admin mine = %+v", mine.Summary)
	assert.Equal(t, int64(117500), mine.Summary.SpendingMinor, "admin mine = %+v", mine.Summary)

	response = member.apiRequest(t, http.MethodGet,
		reportPath(homeID)+"?scope=all&from=2026-10-01&to=2026-10-31", nil, "")
	assert.Equal(t, http.StatusForbidden, response.StatusCode, "member all summary")
	assert.NoError(t, response.Body.Close(), "close response body")

	createEntryAPI(t, admin, adminCSRF, homeID, "spendings", map[string]any{
		"amount": "5", "currency_code": "GBP", "entry_date": "2026-10-15",
	})
	response = admin.apiRequest(t, http.MethodGet,
		reportPath(homeID)+"?scope=all&from=2026-10-01&to=2026-10-31&currency=RSD", nil, "")
	var incomplete summaryEnvelope
	decodeBody(t, response, &incomplete)
	assert.False(t, incomplete.Summary.Complete, "incomplete summary = %+v", incomplete.Summary)
	assert.Equal(t, 1, incomplete.Summary.MissingEntryCount, "incomplete summary = %+v", incomplete.Summary)
	require.Len(t, incomplete.Summary.MissingRates, 1, "incomplete summary = %+v", incomplete.Summary)
	assert.Equal(t, "GBP", incomplete.Summary.MissingRates[0].FromCurrencyCode, "missing rate")
	assert.Equal(t, "2026-10-15", incomplete.Summary.MissingRates[0].EntryDate, "missing rate")

	// Two more households prove the path selects the aggregate: distinct data,
	// then no data at all. Creating them last also moves the session preference.
	otherHomeID := createAPIHousehold(t, admin, adminCSRF, "Other home")
	createEntryAPI(t, admin, adminCSRF, otherHomeID, "incomes", map[string]any{
		"amount": "50", "entry_date": "2026-10-15",
	})
	response = admin.apiRequest(t, http.MethodGet,
		reportPath(otherHomeID)+"?scope=all&from=2026-10-01&to=2026-10-31&currency=RSD", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode, "other summary")
	var other summaryEnvelope
	decodeBody(t, response, &other)
	assert.Equal(t, int64(5000), other.Summary.IncomeMinor, "other summary = %+v", other.Summary)
	assert.Zero(t, other.Summary.SpendingMinor, "other summary = %+v", other.Summary)
	assert.Equal(t, 1, other.Summary.EntryCount, "other summary = %+v", other.Summary)

	emptyHomeID := createAPIHousehold(t, admin, adminCSRF, "Empty home")
	response = admin.apiRequest(t, http.MethodGet,
		reportPath(emptyHomeID)+"?scope=all&from=2026-10-01&to=2026-10-31&currency=RSD", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode, "empty summary")
	var empty summaryEnvelope
	decodeBody(t, response, &empty)
	assert.Zero(t, empty.Summary.EntryCount, "empty summary = %+v", empty.Summary)
	assert.True(t, empty.Summary.Complete, "empty summary = %+v", empty.Summary)

	response = outsider.apiRequest(t, http.MethodGet, summary, nil, "")
	assert.Equal(t, http.StatusNotFound, response.StatusCode, "nonmember summary")
	assert.NoError(t, response.Body.Close(), "close response body")

	// The retired flat report fails with and without its former selector.
	for _, retired := range []string{
		"/api/v1/reports/summary?scope=all&from=2026-10-01&to=2026-10-31",
		"/api/v1/reports/summary?household_id=" + homeID.String() + "&scope=all&from=2026-10-01&to=2026-10-31",
	} {
		response := admin.apiRequest(t, http.MethodGet, retired, nil, "")
		assert.Equal(t, http.StatusNotFound, response.StatusCode, "retired report")
		assert.Empty(t, response.Header.Get("Location"), "retired report Location")
		assert.NoError(t, response.Body.Close(), "close response body")
	}

	// Conflicting selectors on the nested route are rejected.
	for _, selector := range []string{"&household_id=" + homeID.String(), "&householdId="} {
		response := admin.apiRequest(t, http.MethodGet,
			reportPath(homeID)+"?from=2026-10-01&to=2026-10-31"+selector, nil, "")
		assert.Equal(t, http.StatusBadRequest, response.StatusCode, "summary selector")
		assert.NoError(t, response.Body.Close(), "close response body")
	}

	response = admin.apiRequest(t, http.MethodGet, reportPath(homeID)+"?scope=all", nil, "")
	assert.Equal(t, http.StatusUnprocessableEntity, response.StatusCode, "missing summary dates")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = admin.apiRequest(t, http.MethodGet, reportPath(homeID)+"?scope=team&from=2026-10-01&to=2026-10-31", nil, "")
	assert.Equal(t, http.StatusBadRequest, response.StatusCode, "invalid summary scope")
	assert.NoError(t, response.Body.Close(), "close response body")

	// Discovery and the global catalogs need no selected household.
	noHousehold := newTestClientWithPool(t, pool)
	noHousehold.registerHTML(t, "no-household@example.com")
	response = noHousehold.apiRequest(t, http.MethodGet, "/api/v1/households", nil, "")
	assert.Equal(t, http.StatusOK, response.StatusCode, "household discovery")
	assert.NoError(t, response.Body.Close(), "close response body")
	response = noHousehold.apiRequest(t, http.MethodGet, "/api/v1/currencies", nil, "")
	assert.Equal(t, http.StatusOK, response.StatusCode, "currency catalog")
	assert.NoError(t, response.Body.Close(), "close response body")
	response = noHousehold.apiRequest(t, http.MethodGet,
		reportPath(homeID)+"?from=2026-10-01&to=2026-10-31", nil, "")
	assert.Equal(t, http.StatusNotFound, response.StatusCode, "summary without membership")
	assert.NoError(t, response.Body.Close(), "close response body")
}
