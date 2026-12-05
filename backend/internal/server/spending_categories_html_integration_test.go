//go:build integration

package server

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSpendingCategoryHTMLForms(t *testing.T) {
	client := newTestClient(t)
	csrf := client.registerHTML(t, "ada@example.com")
	base := "/app/" + createHouseholdHTML(t, client, csrf, "Home").String()
	spendings := base + "/spendings"
	response, err := client.follow.Get(client.baseURL + spendings + "/new")
	require.NoError(t, err)
	body := readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, body, `value="" selected>Uncategorized`)
	assert.Regexp(t, `<option value="taxes_contributions"\s*>Taxes &amp; contributions</option>`, body)
	assert.Contains(t, body, `>Other</option>`)

	response, err = client.follow.Get(client.baseURL + base + "/incomes/new")
	require.NoError(t, err)
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.NotContains(t, body, `name="category_code"`)

	response = client.postForm(t, spendings, url.Values{"csrf_token": {csrf}, "amount": {"3"}})
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, body, "Entry added.")
	assert.Contains(t, body, "Uncategorized")
	assert.Contains(t, body, "-3.00 RSD")

	values := url.Values{"csrf_token": {csrf}, "amount": {"5"}, "description": {"Test purchase"}, "category_code": {"  other"}}
	response = client.postForm(t, spendings, values)
	body = readBody(t, response)
	require.Equal(t, http.StatusUnprocessableEntity, response.StatusCode)
	assert.Contains(t, body, `aria-invalid="true" aria-describedby="category-code-error"`)
	assert.Contains(t, body, `value="  other" selected>Unsupported category`)
	assert.Contains(t, body, "Test purchase")
	assert.Contains(t, body, `value="5"`)

	values.Set("amount", "nope")
	values.Set("category_code", "other")
	response = client.postFormHTMX(t, spendings, values)
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, body, `<form id="entry-form"`)
	assert.NotContains(t, body, "<!doctype html>")
	assert.Contains(t, body, `value="other" selected>Other`)
	assert.Contains(t, body, `id="amount-error"`)
	assert.Contains(t, body, "Test purchase")

	values.Set("amount", "5")
	response = client.postForm(t, spendings, values)
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, body, ">Other</p>")
	path := spendings + "/" + strconv.FormatInt(entryIDByDescription(t, client, "spendings", "Test purchase"), 10)
	response, err = client.follow.Get(client.baseURL + path + "/edit")
	require.NoError(t, err)
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, body, `value="other" selected>Other`)

	values.Set("category_code", "utilities_communications")
	values.Set("currency_code", "RSD")
	values.Set("entry_date", "2026-10-05")
	response = client.postForm(t, path, values)
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Regexp(t, `<p class="[^"<>]*wrap-anywhere[^"<>]*">Utilities &amp; communications</p>`, body)

	values.Set("category_code", "")
	response = client.postFormHTMXNoRedirect(t, path, values)
	require.Equal(t, http.StatusNoContent, response.StatusCode, "%s", readBody(t, response))
	assert.Contains(t, response.Header.Get("HX-Redirect"), "entry_updated")
	response, err = client.follow.Get(client.baseURL + path + "/edit")
	require.NoError(t, err)
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, body, `value="" selected>Uncategorized`)
}

func TestSpendingCategoryHTMLReportSmoke(t *testing.T) {
	client := newTestClient(t)
	csrf := client.registerHTML(t, "ada@example.com")
	base := "/app/" + createHouseholdHTML(t, client, csrf, "Home").String()
	const day = "2026-10-05"
	for _, row := range []struct{ description, amount, currency, category string }{
		{"Coffee", "12", "RSD", "coffee_shops"},
		{"Unsorted purchase", "6", "RSD", ""},
		{"Other purchase", "5", "RSD", "other"},
		{"Foreign travel", "3", "USD", "travel"},
		{"Foreign coffee", "2", "USD", "coffee_shops"},
	} {
		response := client.postForm(t, base+"/spendings", url.Values{
			"csrf_token": {csrf}, "description": {row.description}, "amount": {row.amount},
			"currency_code": {row.currency}, "entry_date": {day}, "category_code": {row.category},
		})
		body := readBody(t, response)
		require.Equal(t, http.StatusOK, response.StatusCode, "%s", body)
		assert.Contains(t, body, "Entry added.")
	}

	path := base + "/reports?from=" + day + "&to=" + day + "&currency=RSD"
	response, err := client.follow.Get(client.baseURL + path)
	require.NoError(t, err)
	body := readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Regexp(t, `(?s)>Coffee shops</span>\s*<span[^>]+>12\.00 RSD</span>\s*<span[^>]+>1 of 2 entries included\.</span>`, body)
	assert.Regexp(t, `(?s)>Travel</span>\s*<span[^>]+>No amount could be converted\.`, body)
	assert.Regexp(t, `>Other</span>\s*<span[^>]+>5\.00 RSD`, body)
	assert.Regexp(t, `>Uncategorized</span>\s*<span[^>]+>6\.00 RSD`, body)
	assert.Contains(t, body, ">23.00 RSD</p>")
	assert.Contains(t, body, "Totals are incomplete")

	id := entryIDByDescription(t, client, "spendings", "Unsorted purchase")
	response = client.postForm(t, base+"/spendings/"+strconv.FormatInt(id, 10), url.Values{
		"csrf_token": {csrf}, "description": {"Unsorted purchase"}, "amount": {"6"},
		"currency_code": {"RSD"}, "entry_date": {day}, "category_code": {"coffee_shops"},
	})
	body = readBody(t, response)
	assert.Contains(t, body, "Entry updated.")
	request, err := http.NewRequest(http.MethodGet, client.baseURL+path, nil)
	require.NoError(t, err)
	request.Header.Set("HX-Request", "true")
	response, err = client.follow.Do(request)
	require.NoError(t, err)
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, body, `id="reports-content"`)
	assert.Regexp(t, `>Coffee shops</span>\s*<span[^>]+>18\.00 RSD`, body)
	assert.Contains(t, body, ">23.00 RSD</p>")
	assert.NotContains(t, body, ">Uncategorized</span>")

	response, err = client.follow.Get(client.baseURL + base + "/reports?from=2026-10-06&to=2026-10-06")
	require.NoError(t, err)
	body = readBody(t, response)
	require.Equal(t, http.StatusOK, response.StatusCode)
	assert.Contains(t, body, "No spending entries in this range.")
}
