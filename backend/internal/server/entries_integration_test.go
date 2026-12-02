//go:build integration

package server

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/google/uuid"

	"budgettracker/internal/testdb"
)

type entryEnvelope struct {
	Entry struct {
		ID           string  `json:"id"`
		Kind         string  `json:"kind"`
		HouseholdID  string  `json:"household_id"`
		UserID       *string `json:"user_id"`
		AmountMinor  int64   `json:"amount_minor"`
		Amount       string  `json:"amount"`
		CurrencyCode string  `json:"currency_code"`
		EntryDate    string  `json:"entry_date"`
		Description  *string `json:"description"`
		CreatedAt    string  `json:"created_at"`
		UpdatedAt    string  `json:"updated_at"`
	} `json:"entry"`
}

type entriesEnvelope struct {
	Entries []struct {
		ID           string  `json:"id"`
		Kind         string  `json:"kind"`
		UserID       *string `json:"user_id"`
		AmountMinor  int64   `json:"amount_minor"`
		Amount       string  `json:"amount"`
		CurrencyCode string  `json:"currency_code"`
		EntryDate    string  `json:"entry_date"`
		Description  *string `json:"description"`
	} `json:"entries"`
	Pagination struct {
		Page       int `json:"page"`
		PageSize   int `json:"page_size"`
		Total      int `json:"total"`
		TotalPages int `json:"total_pages"`
	} `json:"pagination"`
}

type currenciesEnvelope struct {
	Currencies []struct {
		Code       string `json:"code"`
		Name       string `json:"name"`
		MinorUnits int32  `json:"minor_units"`
	} `json:"currencies"`
}

func createAPIHousehold(t *testing.T, client *testClient, csrf, name string) uuid.UUID {
	t.Helper()
	response := client.apiRequest(t, http.MethodPost, "/api/v1/households", map[string]string{"name": name}, csrf)
	if !assert.Equal(t, http.StatusCreated, response.StatusCode, "create household") {
		t.Fatalf("body:\n%s", readBody(t, response))
	}
	var created householdEnvelope
	decodeBody(t, response, &created)
	id, err := uuid.Parse(created.Household.ID)
	require.NoError(t, err, "parse household ID")
	return id
}

// entriesPath builds the nested collection path for one entry kind.
func entriesPath(householdID uuid.UUID, kind string) string {
	return "/api/v1/households/" + householdID.String() + "/" + kind
}

func createEntryAPI(
	t *testing.T,
	client *testClient,
	csrf string,
	householdID uuid.UUID,
	kind string,
	body map[string]any,
) entryEnvelope {
	t.Helper()
	path := entriesPath(householdID, kind)
	response := client.apiRequest(t, http.MethodPost, path, body, csrf)
	if !assert.Equal(t, http.StatusCreated, response.StatusCode, "POST %s", path) {
		t.Fatalf("body:\n%s", readBody(t, response))
	}
	var created entryEnvelope
	decodeBody(t, response, &created)
	return created
}

func TestEntryAPIContractsAndAuthorization(t *testing.T) {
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

	response := admin.apiRequest(t, http.MethodGet, "/api/v1/currencies", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode, "currencies")
	var currencies currenciesEnvelope
	decodeBody(t, response, &currencies)
	assert.GreaterOrEqual(t, len(currencies.Currencies), 3, "currency count")

	adminIncome := createEntryAPI(t, admin, adminCSRF, homeID, "incomes", map[string]any{
		"amount": "10.50", "entry_date": "2026-10-01", "description": "Admin salary",
	})
	assert.Equal(t, "RSD", adminIncome.Entry.CurrencyCode, "default income = %+v", adminIncome.Entry)
	assert.Equal(t, "10.50", adminIncome.Entry.Amount, "default income = %+v", adminIncome.Entry)
	assert.Equal(t, "income", adminIncome.Entry.Kind, "income metadata = %+v", adminIncome.Entry)
	assert.NotNil(t, adminIncome.Entry.UserID, "income metadata = %+v", adminIncome.Entry)

	memberIncome := createEntryAPI(t, member, memberCSRF, homeID, "incomes", map[string]any{
		"amount": "20", "currency_code": "EUR", "entry_date": "2026-10-02",
	})
	assert.Equal(t, int64(2000), memberIncome.Entry.AmountMinor, "member income = %+v", memberIncome.Entry)
	assert.Equal(t, "20.00", memberIncome.Entry.Amount, "member income = %+v", memberIncome.Entry)

	sharedIncome := createEntryAPI(t, admin, adminCSRF, homeID, "incomes", map[string]any{
		"amount": "30", "entry_date": "2026-10-03", "household_wide": true,
	})
	assert.Nil(t, sharedIncome.Entry.UserID, "shared income user_id")

	response = admin.apiRequest(t, http.MethodGet, entriesPath(homeID, "incomes")+"?scope=all&page_size=2", nil, "")
	require.Equal(t, http.StatusOK, response.StatusCode, "admin all list")
	var adminAll entriesEnvelope
	decodeBody(t, response, &adminAll)
	assert.Equal(t, 3, adminAll.Pagination.Total, "admin all pagination = %+v", adminAll.Pagination)
	assert.Equal(t, 2, adminAll.Pagination.TotalPages, "admin all pagination = %+v", adminAll.Pagination)
	require.Len(t, adminAll.Entries, 2, "admin all entries")
	assert.Equal(t, int64(3000), adminAll.Entries[0].AmountMinor, "newest amount")

	response = admin.apiRequest(t, http.MethodGet, entriesPath(homeID, "incomes")+"?scope=mine", nil, "")
	var adminMine entriesEnvelope
	decodeBody(t, response, &adminMine)
	require.Equal(t, 1, adminMine.Pagination.Total, "admin mine = %+v", adminMine)
	require.Len(t, adminMine.Entries, 1)
	assert.Equal(t, int64(1050), adminMine.Entries[0].AmountMinor, "admin mine = %+v", adminMine)

	response = member.apiRequest(t, http.MethodGet, entriesPath(homeID, "incomes")+"?scope=all", nil, "")
	assert.Equal(t, http.StatusForbidden, response.StatusCode, "member all list")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = member.apiRequest(t, http.MethodGet, entriesPath(homeID, "incomes")+"?scope=mine", nil, "")
	var memberMine entriesEnvelope
	decodeBody(t, response, &memberMine)
	require.Equal(t, 1, memberMine.Pagination.Total, "member mine = %+v", memberMine)
	require.Len(t, memberMine.Entries, 1)
	assert.Equal(t, int64(2000), memberMine.Entries[0].AmountMinor, "member mine = %+v", memberMine)

	response = admin.apiRequest(t, http.MethodGet, entriesPath(homeID, "incomes")+"?scope=all&from=2026-10-02&to=2026-10-02", nil, "")
	var filtered entriesEnvelope
	decodeBody(t, response, &filtered)
	require.Equal(t, 1, filtered.Pagination.Total, "date filter = %+v", filtered)
	require.Len(t, filtered.Entries, 1)
	assert.Equal(t, int64(2000), filtered.Entries[0].AmountMinor, "date filter = %+v", filtered)

	adminEntryID := adminIncome.Entry.ID
	memberEntryID := memberIncome.Entry.ID
	sharedEntryID := sharedIncome.Entry.ID

	response = admin.apiRequest(t, http.MethodGet, "/api/v1/incomes/"+memberEntryID, nil, "")
	assert.Equal(t, http.StatusOK, response.StatusCode, "admin get member entry")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = outsider.apiRequest(t, http.MethodGet, "/api/v1/incomes/"+adminEntryID, nil, "")
	assert.Equal(t, http.StatusNotFound, response.StatusCode, "outsider get entry")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = member.apiRequest(t, http.MethodGet, "/api/v1/incomes/"+adminEntryID, nil, "")
	assert.Equal(t, http.StatusNotFound, response.StatusCode, "member get other entry")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = admin.apiRequest(t, http.MethodPatch, "/api/v1/incomes/"+memberEntryID, map[string]any{"amount": "99"}, adminCSRF)
	assert.Equal(t, http.StatusForbidden, response.StatusCode, "admin patch member entry")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = member.apiRequest(t, http.MethodPatch, "/api/v1/incomes/"+adminEntryID, map[string]any{"amount": "99"}, memberCSRF)
	assert.Equal(t, http.StatusNotFound, response.StatusCode, "member patch other entry")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = member.apiRequest(t, http.MethodPatch, "/api/v1/incomes/"+memberEntryID, map[string]any{"amount": "25.50"}, memberCSRF)
	if !assert.Equal(t, http.StatusOK, response.StatusCode, "member patch own entry") {
		t.Fatalf("body = %s", readBody(t, response))
	}
	var updated entryEnvelope
	decodeBody(t, response, &updated)
	assert.Equal(t, int64(2550), updated.Entry.AmountMinor, "member patch own entry = %+v", updated.Entry)

	response = admin.apiRequest(t, http.MethodPatch, "/api/v1/incomes/"+sharedEntryID, map[string]any{"quantity": 1}, adminCSRF)
	assert.Equal(t, http.StatusBadRequest, response.StatusCode, "unknown patch field")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = admin.apiRequest(t, http.MethodDelete, "/api/v1/incomes/"+memberEntryID, nil, adminCSRF)
	assert.Equal(t, http.StatusForbidden, response.StatusCode, "admin delete member entry")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = member.apiRequest(t, http.MethodDelete, "/api/v1/incomes/"+memberEntryID, nil, memberCSRF)
	assert.Equal(t, http.StatusNoContent, response.StatusCode, "member delete own entry")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = admin.apiRequest(t, http.MethodDelete, "/api/v1/incomes/"+sharedEntryID, nil, adminCSRF)
	assert.Equal(t, http.StatusNoContent, response.StatusCode, "admin delete shared entry")
	assert.NoError(t, response.Body.Close(), "close response body")
}

func TestEntryAPIValidationAndCSRF(t *testing.T) {
	pool := testdb.New(t)
	admin := newTestClientWithPool(t, pool)
	csrf := admin.registerHTML(t, "admin@example.com")
	homeID := createAPIHousehold(t, admin, csrf, "Home")
	incomes := entriesPath(homeID, "incomes")

	response := admin.apiRequest(t, http.MethodPost, incomes, map[string]any{"amount": "1.234"}, csrf)
	assert.Equal(t, http.StatusUnprocessableEntity, response.StatusCode, "invalid amount")
	var validation errorEnvelope
	decodeBody(t, response, &validation)
	assert.NotEmpty(t, validation.Error.Fields["amount"], "amount validation = %+v", validation.Error)

	response = admin.apiRequest(t, http.MethodPost, incomes, map[string]any{
		"amount": "10", "entry_date": "not-a-date",
	}, csrf)
	assert.Equal(t, http.StatusUnprocessableEntity, response.StatusCode, "invalid date")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = admin.apiRequest(t, http.MethodPost, incomes, map[string]any{
		"amount": "10", "currency_code": "XXX",
	}, csrf)
	assert.Equal(t, http.StatusUnprocessableEntity, response.StatusCode, "invalid currency")
	var currencyValidation errorEnvelope
	decodeBody(t, response, &currencyValidation)
	assert.NotEmpty(t, currencyValidation.Error.Fields["currency_code"], "currency validation = %+v", currencyValidation.Error)

	response = admin.apiRequest(t, http.MethodPost, incomes, map[string]any{"amount": "10"}, "")
	assert.Equal(t, http.StatusForbidden, response.StatusCode, "missing CSRF")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = admin.apiRequest(t, http.MethodGet, entriesPath(homeID, "incomes")+"?scope=team", nil, "")
	assert.Equal(t, http.StatusBadRequest, response.StatusCode, "invalid scope")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = admin.apiRequest(t, http.MethodGet, entriesPath(homeID, "incomes")+"?page=abc", nil, "")
	assert.Equal(t, http.StatusBadRequest, response.StatusCode, "invalid page")
	assert.NoError(t, response.Body.Close(), "close response body")

}

// createEntryWithLocation creates an entry and returns the flat item location
// the response advertises.
func createEntryWithLocation(
	t *testing.T,
	client *testClient,
	csrf string,
	householdID uuid.UUID,
	kind string,
	body map[string]any,
) (entryEnvelope, string) {
	t.Helper()
	response := client.apiRequest(t, http.MethodPost, entriesPath(householdID, kind), body, csrf)
	if !assert.Equal(t, http.StatusCreated, response.StatusCode, "POST %s", kind) {
		t.Fatalf("body:\n%s", readBody(t, response))
	}
	location := response.Header.Get("Location")
	var created entryEnvelope
	defer func() {
		assert.NoError(t, response.Body.Close(), "close response body")
	}()
	require.NoError(t, json.NewDecoder(response.Body).Decode(&created), "decode response body")
	return created, location
}

func TestEntryAPIUsesPathHousehold(t *testing.T) {
	pool := testdb.New(t)
	client := newTestClientWithPool(t, pool)
	csrf := client.registerHTML(t, "ada@example.com")
	ownerID := userIDByEmail(t, pool, "ada@example.com")

	// A membership with no remembered household: the paths alone are enough.
	homeA := createAPIHousehold(t, client, csrf, "Home A")
	noPreference := newTestClientWithPool(t, pool)
	noPreferenceCSRF := noPreference.registerHTML(t, "grace@example.com")
	graceID := userIDByEmail(t, pool, "grace@example.com")
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO household_memberships (household_id, user_id, role)
		VALUES ($1, $2, 'member')`, homeA, graceID,
	); err != nil {
		require.NoError(t, err, "add member")
	}

	// Creating B last leaves it as the remembered session preference.
	homeB := createAPIHousehold(t, client, csrf, "Home B")

	for _, kind := range []string{"incomes", "spendings"} {
		t.Run(kind, func(t *testing.T) {
			created, location := createEntryWithLocation(t, client, csrf, homeA, kind, map[string]any{
				"amount": "12.34", "entry_date": "2026-10-05",
			})
			assert.Equal(t, homeA.String(), created.Entry.HouseholdID, "entry = %+v", created.Entry)
			require.NotNil(t, created.Entry.UserID, "entry owner")
			assert.Equal(t, ownerID.String(), *created.Entry.UserID, "entry owner")
			assert.Equal(t, "/api/v1/"+kind+"/"+created.Entry.ID, location, "Location")

			response := client.apiRequest(t, http.MethodGet, location, nil, "")
			require.Equal(t, http.StatusOK, response.StatusCode, "flat item GET")
			var fetched entryEnvelope
			decodeBody(t, response, &fetched)
			assert.Equal(t, created.Entry.ID, fetched.Entry.ID, "fetched = %+v", fetched.Entry)

			response = client.apiRequest(t, http.MethodGet, entriesPath(homeB, kind), nil, "")
			require.Equal(t, http.StatusOK, response.StatusCode, "list B")
			var other entriesEnvelope
			decodeBody(t, response, &other)
			assert.Zero(t, other.Pagination.Total, "B list = %+v", other.Pagination)

			// The same calls work for a member whose session remembers nothing.
			createdByMember := createEntryAPI(t, noPreference, noPreferenceCSRF, homeA, kind, map[string]any{
				"amount": "5", "entry_date": "2026-10-06",
			})
			assert.Equal(t, homeA.String(), createdByMember.Entry.HouseholdID, "entry = %+v", createdByMember.Entry)
			require.NotNil(t, createdByMember.Entry.UserID, "entry owner")
			assert.Equal(t, graceID.String(), *createdByMember.Entry.UserID, "entry owner")

			response = noPreference.apiRequest(t, http.MethodGet, entriesPath(homeA, kind)+"?scope=mine", nil, "")
			require.Equal(t, http.StatusOK, response.StatusCode, "list A without a preference")
			var listed entriesEnvelope
			decodeBody(t, response, &listed)
			assert.Equal(t, 1, listed.Pagination.Total, "A list = %+v", listed.Pagination)
		})
	}

	// A browser visit remembers B; a JSON write to A must not move the landing page.
	client.visitHouseholdEntries(t, homeB)
	createEntryAPI(t, client, csrf, homeA, "incomes", map[string]any{
		"amount": "7", "entry_date": "2026-10-07",
	})
	response, err := client.noRedirect.Get(client.baseURL + "/app")
	require.NoError(t, err, "GET /app")
	readBody(t, response)
	require.Equal(t, http.StatusSeeOther, response.StatusCode, "GET /app")
	assert.Equal(t, "/app/"+homeB.String(), response.Header.Get("Location"), "landing household")
}

func TestEntryAPINestedRouteRejections(t *testing.T) {
	pool := testdb.New(t)
	client := newTestClientWithPool(t, pool)
	csrf := client.registerHTML(t, "ada@example.com")
	home := createAPIHousehold(t, client, csrf, "Home")
	incomes := entriesPath(home, "incomes")
	spendings := entriesPath(home, "spendings")

	outsider := newTestClientWithPool(t, pool)
	outsiderCSRF := outsider.registerHTML(t, "bob@example.com")
	createAPIHousehold(t, outsider, outsiderCSRF, "Elsewhere")

	response := outsider.apiRequest(t, http.MethodGet, incomes, nil, "")
	assert.Equal(t, http.StatusNotFound, response.StatusCode, "nonmember list")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = outsider.apiRequest(t, http.MethodPost, spendings, map[string]any{"amount": "1"}, outsiderCSRF)
	assert.Equal(t, http.StatusNotFound, response.StatusCode, "nonmember create")
	assert.NoError(t, response.Body.Close(), "close response body")

	for _, raw := range []string{"not-a-uuid", "00000000-0000-0000-0000-000000000000"} {
		response = client.apiRequest(t, http.MethodGet, "/api/v1/households/"+raw+"/incomes", nil, "")
		assert.Equal(t, http.StatusNotFound, response.StatusCode, "path household %s", raw)
		assert.NoError(t, response.Body.Close(), "close response body")
	}

	for _, query := range []string{"?household_id=" + home.String(), "?householdId="} {
		response = client.apiRequest(t, http.MethodGet, incomes+query, nil, "")
		assert.Equal(t, http.StatusBadRequest, response.StatusCode, "selector %s", query)
		assert.NoError(t, response.Body.Close(), "close response body")
	}

	response = client.apiRequest(t, http.MethodPost, incomes+"?household_id="+home.String(), map[string]any{"amount": "1"}, csrf)
	assert.Equal(t, http.StatusBadRequest, response.StatusCode, "create selector")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = client.apiRequest(t, http.MethodPost, incomes, map[string]any{"amount": "1", "household_id": home.String()}, csrf)
	assert.Equal(t, http.StatusBadRequest, response.StatusCode, "create body field")
	assert.NoError(t, response.Body.Close(), "close response body")

	guest := newTestClientWithPool(t, pool)
	response = guest.apiRequest(t, http.MethodGet, incomes, nil, "")
	assert.Equal(t, http.StatusUnauthorized, response.StatusCode, "unauthenticated list")
	assert.NoError(t, response.Body.Close(), "close response body")

	response = client.apiRequest(t, http.MethodPost, spendings, map[string]any{"amount": "1"}, "")
	assert.Equal(t, http.StatusForbidden, response.StatusCode, "missing CSRF")
	assert.NoError(t, response.Body.Close(), "close response body")

	// The retired collections are gone without a redirect or a write.
	for _, retired := range []struct {
		method string
		path   string
		body   map[string]any
		csrf   string
	}{
		{method: http.MethodGet, path: "/api/v1/incomes"},
		{method: http.MethodGet, path: "/api/v1/spendings"},
		{method: http.MethodPost, path: "/api/v1/incomes", body: map[string]any{"amount": "1"}, csrf: csrf},
		{method: http.MethodPost, path: "/api/v1/spendings", body: map[string]any{"amount": "1"}, csrf: csrf},
	} {
		response := client.apiRequest(t, retired.method, retired.path, retired.body, retired.csrf)
		assert.Equal(t, http.StatusNotFound, response.StatusCode, "%s %s", retired.method, retired.path)
		assert.Empty(t, response.Header.Get("Location"), "%s %s Location", retired.method, retired.path)
		assert.NoError(t, response.Body.Close(), "close response body")
	}
	var written int
	require.NoError(t, pool.QueryRow(t.Context(), `
		SELECT (SELECT count(*) FROM incomes) + (SELECT count(*) FROM spendings)`).Scan(&written), "count entries")
	assert.Zero(t, written, "retired collections wrote entries")
}
