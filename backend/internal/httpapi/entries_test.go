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
	"time"

	"github.com/google/uuid"

	"budgettracker/internal/auth"
	"budgettracker/internal/finance"
)

type stubEntryService struct {
	currencies func(context.Context) ([]finance.Currency, error)
	create     func(context.Context, finance.CreateParams) (finance.Entry, error)
	get        func(context.Context, uuid.UUID, finance.Kind, int64) (finance.Entry, error)
	update     func(context.Context, finance.UpdateParams) (finance.Entry, error)
	delete     func(context.Context, uuid.UUID, finance.Kind, int64) error
	list       func(context.Context, finance.ListParams) (finance.ListResult, error)
}

func (s stubEntryService) SpendingCategoryCodes(context.Context) ([]string, error) {
	return nil, nil
}

func (s stubEntryService) Currencies(ctx context.Context) ([]finance.Currency, error) {
	return s.currencies(ctx)
}

func (s stubEntryService) Create(ctx context.Context, params finance.CreateParams) (finance.Entry, error) {
	return s.create(ctx, params)
}

func (s stubEntryService) Get(ctx context.Context, actorID uuid.UUID, kind finance.Kind, id int64) (finance.Entry, error) {
	return s.get(ctx, actorID, kind, id)
}

func (s stubEntryService) Update(ctx context.Context, params finance.UpdateParams) (finance.Entry, error) {
	return s.update(ctx, params)
}

func (s stubEntryService) Delete(ctx context.Context, actorID uuid.UUID, kind finance.Kind, id int64) error {
	return s.delete(ctx, actorID, kind, id)
}

func (s stubEntryService) List(ctx context.Context, params finance.ListParams) (finance.ListResult, error) {
	return s.list(ctx, params)
}

func serveEntryRequest(t *testing.T, session auth.Session, handler http.HandlerFunc, request *http.Request) *httptest.ResponseRecorder {
	t.Helper()
	request.AddCookie(&http.Cookie{Name: auth.DefaultSessionCookieName, Value: "raw"})
	if request.ContentLength != 0 {
		request.Header.Set("Content-Type", "application/json")
	}
	recorder := httptest.NewRecorder()
	auth.NewMiddleware(stubSessionLookup{session: session}, auth.CookieConfig{}, discardLogger()).
		Load(handler).ServeHTTP(recorder, request)
	return recorder
}

// nestedHouseholdRequest builds a request for a nested household collection
// with the path value the router would have set.
func nestedHouseholdRequest(method string, householdID uuid.UUID, kind, query string, body io.Reader) *http.Request {
	request := httptest.NewRequest(method, "/api/v1/households/"+householdID.String()+"/"+kind+query, body)
	request.SetPathValue("householdID", householdID.String())
	return request
}

func activeEntrySession() auth.Session {
	userID := uuid.New()
	householdID := uuid.New()
	return auth.Session{
		UserID:            userID,
		User:              auth.User{ID: userID},
		ActiveHouseholdID: &householdID,
	}
}

func TestEntryHandlerUsesPathHousehold(t *testing.T) {
	userID := uuid.New()
	householdID := uuid.New()
	session := auth.Session{UserID: userID, User: auth.User{ID: userID}}

	var listParams finance.ListParams
	var createParams finance.CreateParams
	handler := NewEntryHandler(stubEntryService{
		list: func(_ context.Context, params finance.ListParams) (finance.ListResult, error) {
			listParams = params
			return finance.ListResult{}, nil
		},
		create: func(_ context.Context, params finance.CreateParams) (finance.Entry, error) {
			createParams = params
			return finance.Entry{ID: 9, Kind: params.Kind, HouseholdID: params.HouseholdID}, nil
		},
	}, discardLogger())

	for _, tc := range []struct {
		kind   string
		list   http.HandlerFunc
		create http.HandlerFunc
	}{
		{kind: "incomes", list: handler.ListIncome, create: handler.CreateIncome},
		{kind: "spendings", list: handler.ListSpending, create: handler.CreateSpending},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			recorder := serveEntryRequest(t, session, tc.list,
				nestedHouseholdRequest(http.MethodGet, householdID, tc.kind, "", nil))
			require.Equal(t, http.StatusOK, recorder.Code, "body = %s", recorder.Body.String())
			assert.Equal(t, householdID, listParams.HouseholdID, "params = %+v", listParams)
			assert.Equal(t, userID, listParams.ActorID, "params = %+v", listParams)

			recorder = serveEntryRequest(t, session, tc.create,
				nestedHouseholdRequest(http.MethodPost, householdID, tc.kind, "", strings.NewReader(`{"amount":"12.34"}`)))
			require.Equal(t, http.StatusCreated, recorder.Code, "body = %s", recorder.Body.String())
			assert.Equal(t, householdID, createParams.HouseholdID, "params = %+v", createParams)
			assert.Equal(t, userID, createParams.ActorID, "params = %+v", createParams)
			assert.Equal(t, "/api/v1/"+tc.kind+"/9", recorder.Header().Get("Location"), "Location")
		})
	}
}

func TestEntryHandlerRejectsInvalidHouseholdPath(t *testing.T) {
	for _, raw := range []string{"", "abc", "0", "4d1f"} {
		t.Run(raw, func(t *testing.T) {
			handler := NewEntryHandler(stubEntryService{
				list: func(context.Context, finance.ListParams) (finance.ListResult, error) {
					assert.Fail(t, "service was called for an invalid household path")
					return finance.ListResult{}, nil
				},
				create: func(context.Context, finance.CreateParams) (finance.Entry, error) {
					assert.Fail(t, "service was called for an invalid household path")
					return finance.Entry{}, nil
				},
			}, discardLogger())

			for _, tc := range []struct {
				name    string
				handler http.HandlerFunc
				method  string
			}{
				{name: "list", handler: handler.ListIncome, method: http.MethodGet},
				{name: "create", handler: handler.CreateSpending, method: http.MethodPost},
			} {
				t.Run(tc.name, func(t *testing.T) {
					request := httptest.NewRequest(tc.method, "/api/v1/households/"+raw+"/incomes", strings.NewReader(`{"amount":"1"}`))
					request.SetPathValue("householdID", raw)
					recorder := serveEntryRequest(t, activeEntrySession(), tc.handler, request)

					require.Equal(t, http.StatusNotFound, recorder.Code, "body = %s", recorder.Body.String())
					var body ErrorResponse
					require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
					assert.Equal(t, "not_found", body.Error.Code, "error code")
				})
			}
		})
	}
}

func TestEntryHandlerRejectsHouseholdSelectors(t *testing.T) {
	householdID := uuid.New()
	handler := NewEntryHandler(stubEntryService{
		list: func(context.Context, finance.ListParams) (finance.ListResult, error) {
			assert.Fail(t, "service was called with a household selector")
			return finance.ListResult{}, nil
		},
		create: func(context.Context, finance.CreateParams) (finance.Entry, error) {
			assert.Fail(t, "service was called with a household selector")
			return finance.Entry{}, nil
		},
	}, discardLogger())

	for _, tc := range []struct {
		name    string
		handler http.HandlerFunc
		method  string
		query   string
		body    io.Reader
	}{
		{name: "list snake case", handler: handler.ListIncome, method: http.MethodGet, query: "?household_id=" + householdID.String()},
		{name: "list camel case", handler: handler.ListSpending, method: http.MethodGet, query: "?householdId="},
		{name: "list empty", handler: handler.ListIncome, method: http.MethodGet, query: "?household_id="},
		{name: "list malformed", handler: handler.ListIncome, method: http.MethodGet, query: "?scope=%ZZ"},
		{name: "create query", handler: handler.CreateIncome, method: http.MethodPost, query: "?household_id=" + householdID.String(), body: strings.NewReader(`{"amount":"1"}`)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recorder := serveEntryRequest(t, activeEntrySession(), tc.handler,
				nestedHouseholdRequest(tc.method, householdID, "incomes", tc.query, tc.body))

			require.Equal(t, http.StatusBadRequest, recorder.Code, "body = %s", recorder.Body.String())
			var body ErrorResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
			assert.Equal(t, "invalid_request", body.Error.Code, "error code")
		})
	}
}

func TestEntryHandlerRejectsHouseholdBodyField(t *testing.T) {
	householdID := uuid.New()
	handler := NewEntryHandler(stubEntryService{
		create: func(context.Context, finance.CreateParams) (finance.Entry, error) {
			assert.Fail(t, "service was called with a household body field")
			return finance.Entry{}, nil
		},
	}, discardLogger())

	recorder := serveEntryRequest(t, activeEntrySession(), handler.CreateIncome,
		nestedHouseholdRequest(http.MethodPost, householdID, "incomes", "",
			strings.NewReader(`{"amount":"1","household_id":"`+householdID.String()+`"}`)))

	require.Equal(t, http.StatusBadRequest, recorder.Code, "body = %s", recorder.Body.String())
	var body ErrorResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
	assert.Equal(t, "invalid_request", body.Error.Code, "error code")
}

func TestEntryHandlerRejectsInvalidPathIDs(t *testing.T) {
	for _, raw := range []string{"abc", "0", "-1", "9223372036854775808"} {
		t.Run(raw, func(t *testing.T) {
			called := false
			handler := NewEntryHandler(stubEntryService{
				get: func(context.Context, uuid.UUID, finance.Kind, int64) (finance.Entry, error) {
					called = true
					return finance.Entry{}, nil
				},
			}, discardLogger())

			request := httptest.NewRequest(http.MethodGet, "/api/v1/incomes/"+raw, nil)
			request.SetPathValue("entryID", raw)
			recorder := serveEntryRequest(t, activeEntrySession(), handler.GetIncome, request)

			assert.Equal(t, http.StatusNotFound, recorder.Code)
			assert.False(t, called, "service was called for an invalid entry ID")
		})
	}
}

func TestEntryHandlerParsesQuery(t *testing.T) {
	var got finance.ListParams
	handler := NewEntryHandler(stubEntryService{
		list: func(_ context.Context, params finance.ListParams) (finance.ListResult, error) {
			got = params
			return finance.ListResult{Page: params.Page, PageSize: params.PageSize}, nil
		},
	}, discardLogger())

	session := activeEntrySession()
	recorder := serveEntryRequest(t, session, handler.ListIncome,
		nestedHouseholdRequest(http.MethodGet, *session.ActiveHouseholdID, "incomes",
			"?scope=all&from=2026-10-01&to=2026-10-31&page=2&page_size=5", nil))

	require.Equal(t, http.StatusOK, recorder.Code, "body = %s", recorder.Body.String())
	assert.Equal(t, finance.ScopeAll, got.Scope, "params = %+v", got)
	assert.Equal(t, 2, got.Page, "params = %+v", got)
	assert.Equal(t, 5, got.PageSize, "params = %+v", got)
	require.NotNil(t, got.From, "from")
	assert.Equal(t, "2026-10-01", got.From.Format("2006-01-02"), "from")
	require.NotNil(t, got.To, "to")
	assert.Equal(t, "2026-10-31", got.To.Format("2006-01-02"), "to")
}

func TestEntryHandlerRejectsInvalidQuery(t *testing.T) {
	tests := []struct {
		name  string
		query string
	}{
		{name: "scope", query: "scope=everyone"},
		{name: "from date", query: "from=yesterday"},
		{name: "padded from date", query: "from=%202026-10-01"},
		{name: "whitespace-only from date", query: "from=+"},
		{name: "to date", query: "to=2026-13-01"},
		{name: "page", query: "page=many"},
		{name: "page size", query: "page_size=lots"},
		{name: "negative page", query: "page=-1"},
		{name: "negative page size", query: "page_size=-1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewEntryHandler(stubEntryService{
				list: func(context.Context, finance.ListParams) (finance.ListResult, error) {
					assert.Fail(t, "service was called for an invalid query")
					return finance.ListResult{}, nil
				},
			}, discardLogger())
			session := activeEntrySession()
			recorder := serveEntryRequest(t, session, handler.ListIncome,
				nestedHouseholdRequest(http.MethodGet, *session.ActiveHouseholdID, "incomes", "?"+tt.query, nil))
			require.Equal(t, http.StatusBadRequest, recorder.Code, "body = %s", recorder.Body.String())

			var body ErrorResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
			assert.Equal(t, "invalid_request", body.Error.Code, "error code")
		})
	}
}

func TestEntryHandlerTreatsZeroPaginationAsDefault(t *testing.T) {
	var got finance.ListParams
	handler := NewEntryHandler(stubEntryService{
		list: func(_ context.Context, params finance.ListParams) (finance.ListResult, error) {
			got = params
			return finance.ListResult{Page: params.Page, PageSize: params.PageSize}, nil
		},
	}, discardLogger())

	session := activeEntrySession()
	recorder := serveEntryRequest(t, session, handler.ListIncome,
		nestedHouseholdRequest(http.MethodGet, *session.ActiveHouseholdID, "incomes", "?page=0&page_size=0", nil))

	require.Equal(t, http.StatusOK, recorder.Code, "body = %s", recorder.Body.String())
	assert.Zero(t, got.Page, "params = %+v", got)
	assert.Zero(t, got.PageSize, "params = %+v", got)
}

func TestEntryHandlerMapsServiceErrors(t *testing.T) {
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
	}{
		{name: "validation", err: &finance.ValidationError{Fields: map[string]string{"amount": "Required."}}, wantStatus: http.StatusUnprocessableEntity, wantCode: "validation_failed"},
		{name: "not found", err: finance.ErrNotFound, wantStatus: http.StatusNotFound, wantCode: "not_found"},
		{name: "forbidden", err: finance.ErrForbidden, wantStatus: http.StatusForbidden, wantCode: "forbidden"},
		{name: "internal", err: errors.New("database unavailable"), wantStatus: http.StatusInternalServerError, wantCode: "internal_error"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			handler := NewEntryHandler(stubEntryService{
				get: func(context.Context, uuid.UUID, finance.Kind, int64) (finance.Entry, error) {
					return finance.Entry{}, tt.err
				},
			}, discardLogger())
			request := httptest.NewRequest(http.MethodGet, "/api/v1/incomes/42", nil)
			request.SetPathValue("entryID", "42")
			recorder := serveEntryRequest(t, activeEntrySession(), handler.GetIncome, request)

			require.Equal(t, tt.wantStatus, recorder.Code, "body = %s", recorder.Body.String())

			var body ErrorResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
			assert.Equal(t, tt.wantCode, body.Error.Code, "error code")
		})
	}
}

func TestEntryHandlerCreateResponse(t *testing.T) {
	session := activeEntrySession()
	householdID := *session.ActiveHouseholdID
	entry := finance.Entry{
		ID:                 42,
		Kind:               finance.KindIncome,
		HouseholdID:        householdID,
		AmountMinor:        1234,
		CurrencyCode:       "RSD",
		CurrencyMinorUnits: 2,
		EntryDate:          time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC),
		CreatedAt:          time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC),
		UpdatedAt:          time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC),
	}
	var got finance.CreateParams
	handler := NewEntryHandler(stubEntryService{
		create: func(_ context.Context, params finance.CreateParams) (finance.Entry, error) {
			got = params
			return entry, nil
		},
	}, discardLogger())

	recorder := serveEntryRequest(t, session, handler.CreateIncome,
		nestedHouseholdRequest(http.MethodPost, householdID, "incomes", "", strings.NewReader(`{"amount":"12.34"}`)))

	require.Equal(t, http.StatusCreated, recorder.Code, "body = %s", recorder.Body.String())
	assert.Equal(t, householdID, got.HouseholdID, "params = %+v", got)
	assert.Equal(t, session.User.ID, got.ActorID, "params = %+v", got)
	assert.Equal(t, "/api/v1/incomes/42", recorder.Header().Get("Location"), "Location")
	var body entryResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
	assert.Equal(t, "42", body.Entry.ID, "entry = %+v", body.Entry)
	assert.Equal(t, "12.34", body.Entry.Amount, "entry = %+v", body.Entry)
	assert.Nil(t, body.Entry.UserID, "user_id should be null")
	assert.Nil(t, body.Entry.Description, "description should be null")
}

func TestEntryHandlerListEnvelope(t *testing.T) {
	householdID := uuid.New()
	handler := NewEntryHandler(stubEntryService{
		list: func(context.Context, finance.ListParams) (finance.ListResult, error) {
			return finance.ListResult{
				Entries: []finance.Entry{{
					ID:                 7,
					Kind:               finance.KindSpending,
					HouseholdID:        householdID,
					AmountMinor:        500,
					CurrencyCode:       "RSD",
					CurrencyMinorUnits: 2,
					EntryDate:          time.Date(2026, 10, 2, 0, 0, 0, 0, time.UTC),
				}},
				Page:       1,
				PageSize:   20,
				Total:      1,
				TotalPages: 1,
			}, nil
		},
	}, discardLogger())

	session := activeEntrySession()
	recorder := serveEntryRequest(t, session, handler.ListSpending,
		nestedHouseholdRequest(http.MethodGet, *session.ActiveHouseholdID, "spendings", "", nil))

	require.Equal(t, http.StatusOK, recorder.Code, "body = %s", recorder.Body.String())

	var body entriesResponse
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
	require.Len(t, body.Entries, 1)
	assert.Equal(t, "7", body.Entries[0].ID, "entries = %+v", body.Entries)
	assert.Equal(t, 1, body.Pagination.Total, "pagination = %+v", body.Pagination)
	assert.Equal(t, 1, body.Pagination.TotalPages, "pagination = %+v", body.Pagination)
}
