package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/google/uuid"

	"budgettracker/internal/auth"
	"budgettracker/internal/finance"
)

type stubRateService struct {
	list   func(context.Context, uuid.UUID, uuid.UUID) ([]finance.ExchangeRate, error)
	create func(context.Context, finance.CreateExchangeRateParams) (finance.ExchangeRate, error)
	update func(context.Context, finance.UpdateExchangeRateParams) (finance.ExchangeRate, error)
	delete func(context.Context, uuid.UUID, int64) error
}

func (s stubRateService) ListExchangeRates(ctx context.Context, actorID, householdID uuid.UUID) ([]finance.ExchangeRate, error) {
	return s.list(ctx, actorID, householdID)
}

func (s stubRateService) CreateExchangeRate(ctx context.Context, params finance.CreateExchangeRateParams) (finance.ExchangeRate, error) {
	return s.create(ctx, params)
}

func (s stubRateService) UpdateExchangeRate(ctx context.Context, params finance.UpdateExchangeRateParams) (finance.ExchangeRate, error) {
	return s.update(ctx, params)
}

func (s stubRateService) DeleteExchangeRate(ctx context.Context, actorID uuid.UUID, rateID int64) error {
	return s.delete(ctx, actorID, rateID)
}

// nestedRateRequest builds a request for the nested rate collection with the
// path value the router would have set.
func nestedRateRequest(method string, householdID uuid.UUID, query string, body io.Reader) *http.Request {
	request := httptest.NewRequest(method, "/api/v1/households/"+householdID.String()+"/exchange-rates"+query, body)
	request.SetPathValue("householdID", householdID.String())
	return request
}

func TestExchangeRateHandlerRejectsInvalidPathIDs(t *testing.T) {
	for _, raw := range []string{"abc", "0", "-1", "9223372036854775808"} {
		t.Run(raw, func(t *testing.T) {
			called := false
			handler := NewExchangeRateHandler(stubRateService{
				update: func(context.Context, finance.UpdateExchangeRateParams) (finance.ExchangeRate, error) {
					called = true
					return finance.ExchangeRate{}, nil
				},
			}, discardLogger())

			request := httptest.NewRequest(http.MethodPatch, "/api/v1/exchange-rates/"+raw, strings.NewReader(`{}`))
			request.SetPathValue("rateID", raw)
			recorder := serveEntryRequest(t, activeEntrySession(), handler.Update, request)

			assert.Equal(t, http.StatusNotFound, recorder.Code)
			assert.False(t, called, "service was called for an invalid rate ID")
		})
	}
}

func TestExchangeRateHandlerUsesPathHousehold(t *testing.T) {
	userID := uuid.New()
	householdID := uuid.New()
	session := auth.Session{UserID: userID, User: auth.User{ID: userID}}

	var listActor, listHousehold uuid.UUID
	var created finance.CreateExchangeRateParams
	handler := NewExchangeRateHandler(stubRateService{
		list: func(_ context.Context, actorID, household uuid.UUID) ([]finance.ExchangeRate, error) {
			listActor, listHousehold = actorID, household
			return nil, nil
		},
		create: func(_ context.Context, params finance.CreateExchangeRateParams) (finance.ExchangeRate, error) {
			created = params
			return finance.ExchangeRate{ID: 5, HouseholdID: params.HouseholdID}, nil
		},
	}, discardLogger())

	recorder := serveEntryRequest(t, session, handler.List, nestedRateRequest(http.MethodGet, householdID, "", nil))
	require.Equal(t, http.StatusOK, recorder.Code, "body = %s", recorder.Body.String())
	assert.Equal(t, userID, listActor, "list actor")
	assert.Equal(t, householdID, listHousehold, "list household")

	recorder = serveEntryRequest(t, session, handler.Create, nestedRateRequest(http.MethodPost, householdID, "",
		strings.NewReader(`{"from_currency_code":"EUR","to_currency_code":"RSD","rate":"117.5","rate_date":"2026-10-01"}`)))
	require.Equal(t, http.StatusCreated, recorder.Code, "body = %s", recorder.Body.String())
	assert.Equal(t, householdID, created.HouseholdID, "params = %+v", created)
	assert.Equal(t, userID, created.ActorID, "params = %+v", created)
	assert.Equal(t, "/api/v1/exchange-rates/5", recorder.Header().Get("Location"), "Location")
}

func TestExchangeRateHandlerRejectsInvalidHouseholdPath(t *testing.T) {
	for _, raw := range []string{"", "abc", "0"} {
		t.Run(raw, func(t *testing.T) {
			handler := NewExchangeRateHandler(stubRateService{
				list: func(context.Context, uuid.UUID, uuid.UUID) ([]finance.ExchangeRate, error) {
					assert.Fail(t, "service was called for an invalid household path")
					return nil, nil
				},
				create: func(context.Context, finance.CreateExchangeRateParams) (finance.ExchangeRate, error) {
					assert.Fail(t, "service was called for an invalid household path")
					return finance.ExchangeRate{}, nil
				},
			}, discardLogger())

			request := httptest.NewRequest(http.MethodGet, "/api/v1/households/"+raw+"/exchange-rates", nil)
			request.SetPathValue("householdID", raw)
			recorder := serveEntryRequest(t, activeEntrySession(), handler.List, request)

			require.Equal(t, http.StatusNotFound, recorder.Code, "body = %s", recorder.Body.String())
			var body ErrorResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
			assert.Equal(t, "not_found", body.Error.Code, "error code")
		})
	}
}

func TestExchangeRateHandlerRejectsHouseholdSelectors(t *testing.T) {
	householdID := uuid.New()
	handler := NewExchangeRateHandler(stubRateService{
		list: func(context.Context, uuid.UUID, uuid.UUID) ([]finance.ExchangeRate, error) {
			assert.Fail(t, "service was called with a household selector")
			return nil, nil
		},
		create: func(context.Context, finance.CreateExchangeRateParams) (finance.ExchangeRate, error) {
			assert.Fail(t, "service was called with a household selector")
			return finance.ExchangeRate{}, nil
		},
	}, discardLogger())

	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		method  string
		query   string
		body    io.Reader
	}{
		{name: "list snake case", handler: handler.List, method: http.MethodGet, query: "?household_id=" + householdID.String()},
		{name: "list camel case", handler: handler.List, method: http.MethodGet, query: "?householdId="},
		{name: "create query", handler: handler.Create, method: http.MethodPost, query: "?household_id=", body: strings.NewReader(`{"rate":"1"}`)},
		{name: "list malformed", handler: handler.List, method: http.MethodGet, query: "?rate=%ZZ"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := serveEntryRequest(t, activeEntrySession(), tc.handler,
				nestedRateRequest(tc.method, householdID, tc.query, tc.body))

			require.Equal(t, http.StatusBadRequest, recorder.Code, "body = %s", recorder.Body.String())
			var body ErrorResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
			assert.Equal(t, "invalid_request", body.Error.Code, "error code")
		})
	}
}

func TestExchangeRateHandlerCreateResponse(t *testing.T) {
	session := activeEntrySession()
	rate := finance.ExchangeRate{
		ID:               5,
		HouseholdID:      *session.ActiveHouseholdID,
		FromCurrencyCode: "EUR",
		ToCurrencyCode:   "RSD",
		Rate:             "117.50000000",
	}
	handler := NewExchangeRateHandler(stubRateService{
		create: func(context.Context, finance.CreateExchangeRateParams) (finance.ExchangeRate, error) {
			return rate, nil
		},
	}, discardLogger())

	recorder := serveEntryRequest(t, session, handler.Create,
		nestedRateRequest(http.MethodPost, *session.ActiveHouseholdID, "",
			strings.NewReader(`{"from_currency_code":"EUR","to_currency_code":"RSD","rate":"117.5","rate_date":"2026-10-01"}`)))

	require.Equal(t, http.StatusCreated, recorder.Code, "body = %s", recorder.Body.String())
	assert.Equal(t, "/api/v1/exchange-rates/5", recorder.Header().Get("Location"), "Location")

	var body exchangeRateResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
	assert.Equal(t, "5", body.Rate.ID, "rate = %+v", body.Rate)
	assert.Equal(t, "117.5", body.Rate.Rate, "rate = %+v", body.Rate)
}

func TestExchangeRateHandlerPreservesValidationCopy(t *testing.T) {
	handler := NewExchangeRateHandler(stubRateService{
		create: func(context.Context, finance.CreateExchangeRateParams) (finance.ExchangeRate, error) {
			return finance.ExchangeRate{}, &finance.ValidationError{
				Fields: map[string]string{"rate": "Enter a smaller rate."},
			}
		},
	}, discardLogger())

	session := activeEntrySession()
	recorder := serveEntryRequest(t, session, handler.Create,
		nestedRateRequest(http.MethodPost, *session.ActiveHouseholdID, "",
			strings.NewReader(`{"from_currency_code":"EUR","to_currency_code":"RSD","rate":"1000000000000","rate_date":"2026-10-01"}`)))

	require.Equal(t, http.StatusUnprocessableEntity, recorder.Code, "body = %s", recorder.Body.String())

	var body ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
	assert.Equal(t, "validation_failed", body.Error.Code, "error code")
	assert.Equal(t, "Enter a smaller rate.", body.Error.Fields["rate"], "validation copy")
}

func TestExchangeRateHandlerMapsServiceErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "validation", err: &finance.ValidationError{Fields: map[string]string{"rate": "Required."}}, wantStatus: http.StatusUnprocessableEntity, wantCode: "validation_failed"},
		{name: "conflict", err: finance.ErrRateExists, wantStatus: http.StatusConflict, wantCode: "rate_exists"},
		{name: "not found", err: finance.ErrNotFound, wantStatus: http.StatusNotFound, wantCode: "not_found"},
		{name: "forbidden", err: finance.ErrForbidden, wantStatus: http.StatusForbidden, wantCode: "forbidden"},
		{name: "internal", err: errors.New("database unavailable"), wantStatus: http.StatusInternalServerError, wantCode: "internal_error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewExchangeRateHandler(stubRateService{
				list: func(context.Context, uuid.UUID, uuid.UUID) ([]finance.ExchangeRate, error) {
					return nil, tt.err
				},
			}, discardLogger())
			session := activeEntrySession()
			recorder := serveEntryRequest(t, session, handler.List,
				nestedRateRequest(http.MethodGet, *session.ActiveHouseholdID, "", nil))

			require.Equal(t, tt.wantStatus, recorder.Code, "body = %s", recorder.Body.String())

			var body ErrorResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
			assert.Equal(t, tt.wantCode, body.Error.Code, "error code")
		})
	}
}
