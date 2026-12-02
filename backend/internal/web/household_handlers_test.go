package web

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/google/uuid"

	"budgettracker/internal/auth"
	"budgettracker/internal/households"
)

type stubSessionLookup struct {
	session auth.Session
}

func (s stubSessionLookup) SessionByToken(context.Context, string) (auth.Session, error) {
	return s.session, nil
}

func createHouseholdRequest(t *testing.T, session auth.Session, handler http.Handler, form string) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(http.MethodPost, "/app/households", strings.NewReader(form))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(&http.Cookie{Name: auth.DefaultSessionCookieName, Value: "raw"})
	recorder := httptest.NewRecorder()
	auth.NewMiddleware(stubSessionLookup{session: session}, auth.CookieConfig{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		Load(handler).ServeHTTP(recorder, request)
	return recorder
}

func TestCreateHouseholdUsesAtomicWorkflow(t *testing.T) {
	userID := uuid.New()
	tokenHash := strings.Repeat("a", 64)
	household := households.Household{ID: uuid.New(), Name: "Home", Role: households.RoleAdmin}
	var called int

	handler, err := New(Deps{
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sessions: stubSessions{},
		Households: stubHouseholds{
			createAndActivate: func(_ context.Context, params households.CreateParams) (households.Household, error) {
				called++
				assert.Equal(t, userID, params.UserID, "CreateAndActivate() actor")
				assert.Equal(t, tokenHash, params.SessionTokenHash, "CreateAndActivate() session hash")
				assert.Equal(t, "Home", params.Name, "CreateAndActivate() name")
				assert.Equal(t, "EUR", params.CurrencyCode, "CreateAndActivate() currency")
				return household, nil
			},
		},
		Entries: stubEntries{},
		Rates:   stubRates{},
		Reports: stubReports{},
	})
	require.NoError(t, err, "New()")

	recorder := createHouseholdRequest(t,
		auth.Session{UserID: userID, User: auth.User{ID: userID}, TokenHash: tokenHash},
		http.HandlerFunc(handler.CreateHousehold),
		"name=Home&currency_code=EUR")

	require.Equal(t, http.StatusSeeOther, recorder.Code, "body = %s", recorder.Body.String())
	assert.Equal(t, householdURL(household.ID, "/entries?notice=household_created"), recorder.Header().Get("Location"), "Location")
	assert.Equal(t, 1, called, "CreateAndActivate() calls")
}

func TestCreateHouseholdRendersValidationErrors(t *testing.T) {
	tests := []struct {
		name       string
		form       string
		validation households.ValidationError
	}{
		{
			name:       "missing name",
			form:       "name=&currency_code=EUR",
			validation: households.ValidationError{Field: "name", Message: "Household name is required."},
		},
		{
			name:       "unknown currency",
			form:       "name=Home&currency_code=XXX",
			validation: households.ValidationError{Field: "currency_code", Message: "Choose a supported currency."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userID := uuid.New()
			handler, err := New(Deps{
				Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
				Sessions: stubSessions{},
				Households: stubHouseholds{
					createAndActivate: func(context.Context, households.CreateParams) (households.Household, error) {
						return households.Household{}, &tt.validation
					},
				},
				Entries: stubEntries{},
				Rates:   stubRates{},
				Reports: stubReports{},
			})
			require.NoError(t, err, "New()")

			recorder := createHouseholdRequest(t,
				auth.Session{UserID: userID, User: auth.User{ID: userID}, TokenHash: strings.Repeat("a", 64)},
				http.HandlerFunc(handler.CreateHousehold),
				tt.form)

			require.Equal(t, http.StatusUnprocessableEntity, recorder.Code, "body = %s", recorder.Body.String())
			assert.Empty(t, recorder.Header().Get("Location"), "validation failure returned a redirect")
			assert.Contains(t, recorder.Body.String(), tt.validation.Message)
		})
	}
}

func TestCreateHouseholdRequiresVisibleCurrencyChoice(t *testing.T) {
	userID := uuid.New()
	var called bool
	handler, err := New(Deps{
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sessions: stubSessions{},
		Households: stubHouseholds{
			createAndActivate: func(context.Context, households.CreateParams) (households.Household, error) {
				called = true
				return households.Household{}, nil
			},
		},
		Entries: stubEntries{},
		Rates:   stubRates{},
		Reports: stubReports{},
	})
	require.NoError(t, err, "New()")

	recorder := createHouseholdRequest(t,
		auth.Session{UserID: userID, User: auth.User{ID: userID}, TokenHash: strings.Repeat("a", 64)},
		http.HandlerFunc(handler.CreateHousehold),
		"name=Home&currency_code=")

	require.Equal(t, http.StatusUnprocessableEntity, recorder.Code, "body = %s", recorder.Body.String())
	assert.False(t, called, "CreateAndActivate() was called without a currency choice")
	assert.Contains(t, recorder.Body.String(), "Choose a currency.")
}

func TestCreateHouseholdRendersActivationFailure(t *testing.T) {
	userID := uuid.New()
	handler, err := New(Deps{
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sessions: stubSessions{},
		Households: stubHouseholds{
			createAndActivate: func(context.Context, households.CreateParams) (households.Household, error) {
				return households.Household{}, auth.ErrSessionNotFound
			},
		},
		Entries: stubEntries{},
		Rates:   stubRates{},
		Reports: stubReports{},
	})
	require.NoError(t, err, "New()")

	recorder := createHouseholdRequest(t,
		auth.Session{UserID: userID, User: auth.User{ID: userID}, TokenHash: strings.Repeat("a", 64)},
		http.HandlerFunc(handler.CreateHousehold),
		"name=Home&currency_code=EUR")

	require.Equal(t, http.StatusUnauthorized, recorder.Code, "body = %s", recorder.Body.String())
	assert.Empty(t, recorder.Header().Get("Location"), "activation failure returned a redirect")
	assert.Contains(t, recorder.Body.String(), "Session expired")
}

func TestMalformedHouseholdIDRendersErrorPage(t *testing.T) {
	handler := newTestHandler(t)
	canonical := uuid.NewString()
	tests := []struct {
		name      string
		method    string
		pathValue string
		handle    http.HandlerFunc
	}{
		{name: "settings", method: http.MethodGet, pathValue: "not-a-uuid", handle: handler.HouseholdSettings},
		{name: "update", method: http.MethodPost, pathValue: "not-a-uuid", handle: handler.UpdateHousehold},
		{name: "wrapped", method: http.MethodGet, pathValue: "x" + canonical + "x", handle: handler.HouseholdSettings},
		{name: "braced", method: http.MethodPost, pathValue: "{" + canonical + "}", handle: handler.UpdateHousehold},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(tt.method, "/app/households/"+tt.pathValue+"/settings", nil)
			request.SetPathValue("householdID", tt.pathValue)
			recorder := httptest.NewRecorder()

			tt.handle(recorder, request)

			require.Equal(t, http.StatusNotFound, recorder.Code, "body = %s", recorder.Body.String())
			assert.Equal(t, "text/html; charset=utf-8", recorder.Header().Get("Content-Type"), "Content-Type")
			body := recorder.Body.String()
			assert.Contains(t, body, `<html lang="en"`, "error response is not the styled page")
			assert.Contains(t, body, "Household not found", "error response copy")
		})
	}
}

func TestRevokeInvitationRejectsMalformedPathIDs(t *testing.T) {
	handler := newTestHandler(t)
	householdID := uuid.NewString()
	invitationID := uuid.NewString()
	tests := []struct {
		name       string
		household  string
		invitation string
	}{
		{name: "wrapped invitation", household: householdID, invitation: "x" + invitationID + "x"},
		{name: "braced invitation", household: householdID, invitation: "{" + invitationID + "}"},
		{name: "bare hex invitation", household: householdID, invitation: strings.ReplaceAll(invitationID, "-", "")},
		{name: "wrapped household", household: "x" + householdID + "x", invitation: invitationID},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodPost,
				"/app/households/"+tt.household+"/invitations/"+tt.invitation+"/delete", nil)
			request.SetPathValue("householdID", tt.household)
			request.SetPathValue("invitationID", tt.invitation)
			recorder := httptest.NewRecorder()

			handler.RevokeHouseholdInvitation(recorder, request)

			require.Equal(t, http.StatusNotFound, recorder.Code, "body = %s", recorder.Body.String())
			assert.Empty(t, recorder.Header().Get("Location"), "malformed IDs returned a redirect")
		})
	}
}

func TestHouseholdSettingsLabelsExpiredInvitations(t *testing.T) {
	household := households.Household{ID: uuid.New(), Name: "Home", Role: households.RoleAdmin}
	expiredAt := time.Date(2026, time.January, 5, 12, 0, 0, 0, time.UTC)
	expiresAt := time.Date(2099, time.December, 5, 12, 0, 0, 0, time.UTC)
	handler, err := New(Deps{
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Sessions: stubSessions{},
		Households: stubHouseholds{
			households: []households.Household{household},
			invitations: []households.Invitation{
				{ID: uuid.New(), HouseholdID: household.ID, Email: "expired@example.com", Role: households.RoleMember, ExpiresAt: expiredAt},
				{ID: uuid.New(), HouseholdID: household.ID, Email: "pending@example.com", Role: households.RoleMember, ExpiresAt: expiresAt},
			},
		},
		Entries: stubEntries{},
		Rates:   stubRates{},
		Reports: stubReports{},
	})
	require.NoError(t, err, "New()")

	userID := uuid.New()
	session := auth.Session{
		UserID:            userID,
		User:              auth.User{ID: userID},
		ActiveHouseholdID: &household.ID,
	}
	request := httptest.NewRequest(http.MethodGet, householdURL(household.ID, "/settings"), nil)
	request.SetPathValue("householdID", household.ID.String())
	request.AddCookie(&http.Cookie{Name: auth.DefaultSessionCookieName, Value: "raw"})
	recorder := httptest.NewRecorder()
	auth.NewMiddleware(stubSessionLookup{session: session}, auth.CookieConfig{}, slog.New(slog.NewTextHandler(io.Discard, nil))).
		Load(handler.Scoped("more", "settings", handler.HouseholdSettings)).ServeHTTP(recorder, request)

	require.Equal(t, http.StatusOK, recorder.Code, "body = %s", recorder.Body.String())
	body := recorder.Body.String()
	assert.Contains(t, body, "expired@example.com", "expired invitation is not listed")
	assert.Contains(t, body, "Expired on 5 January 2026", "expired invitation is not labelled expired")
	assert.Contains(t, body, "pending@example.com", "pending invitation is not listed")
	assert.Contains(t, body, "Expires 5 December 2099", "pending invitation is not labelled with its expiry")
}
