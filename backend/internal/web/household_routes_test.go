package web

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"budgettracker/internal/auth"
	"budgettracker/internal/households"
)

func TestPathUUID(t *testing.T) {
	canonical := uuid.NewString()
	tests := []struct {
		name  string
		raw   string
		valid bool
	}{
		{name: "canonical", raw: canonical, valid: true},
		{name: "canonical uppercase", raw: strings.ToUpper(canonical), valid: true},
		{name: "braces", raw: "{" + canonical + "}"},
		{name: "urn prefix", raw: "urn:uuid:" + canonical},
		{name: "bare hex", raw: strings.ReplaceAll(canonical, "-", "")},
		{name: "wrapped", raw: "x" + canonical + "x"},
		{name: "trailing", raw: canonical + "x"},
		{name: "padded", raw: " " + canonical},
		{name: "empty", raw: ""},
		{name: "placeholder", raw: "not-a-uuid"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := pathUUID(tt.raw)
			if !tt.valid {
				require.ErrorIs(t, err, errInvalidPathID, "pathUUID(%q)", tt.raw)
				assert.Equal(t, uuid.Nil, id, "pathUUID(%q)", tt.raw)
				return
			}
			require.NoError(t, err, "pathUUID(%q)", tt.raw)
			assert.Equal(t, canonical, id.String(), "pathUUID(%q)", tt.raw)
		})
	}
}

func TestHouseholdLanding(t *testing.T) {
	a, b, stale := uuid.New(), uuid.New(), uuid.New()
	memberships := []households.Household{{ID: a}, {ID: b}}
	for _, tc := range []struct {
		name string
		list []households.Household
		pref *uuid.UUID
		want string
	}{
		{"no memberships", nil, nil, "/app/households/new"},
		{"no preference", memberships, nil, householdURL(a, "")},
		{"stale preference", memberships, &stale, householdURL(a, "")},
		{"accessible preference", memberships, &b, householdURL(b, "")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t)
			h.households = stubHouseholds{households: tc.list}
			rec := httptest.NewRecorder()
			h.App(rec, householdRequest(h, http.MethodGet, "/app", tc.pref))
			require.Equal(t, http.StatusSeeOther, rec.Code)
			assert.Equal(t, tc.want, rec.Header().Get("Location"))
		})
	}
}

func TestHouseholdScope(t *testing.T) {
	a, b := uuid.New(), uuid.New()
	h := newTestHandler(t)
	h.households = stubHouseholds{households: []households.Household{{ID: a, Name: "First"}, {ID: b, Name: "Second"}}}
	h.sessions = stubSessions{err: errors.New("preference store unavailable")}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /app/{householdID}", h.Scoped("entries", "", h.HouseholdHome))
	mux.HandleFunc("GET /app/{householdID}/entries", h.Scoped("entries", "entries", h.Entries))
	mux.HandleFunc("POST /app/{householdID}/spendings", h.Scoped("entries", "", h.CreateSpending))
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, householdURL(a, ""), http.StatusSeeOther},
		{http.MethodGet, householdURL(a, "/entries"), http.StatusOK},
		{http.MethodGet, "/app/not-a-uuid/entries", http.StatusNotFound},
		{http.MethodGet, householdURL(uuid.New(), "/entries"), http.StatusNotFound},
		{http.MethodPost, householdURL(uuid.New(), "/spendings"), http.StatusNotFound},
	} {
		t.Run(tc.method+" "+tc.path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, householdRequest(h, tc.method, tc.path, &b))
			require.Equal(t, tc.want, rec.Code)
			if tc.want == http.StatusSeeOther {
				assert.Equal(t, householdURL(a, "/entries"), rec.Header().Get("Location"))
			}
			if tc.want == http.StatusOK {
				assert.Contains(t, rec.Body.String(), "First")
			}
		})
	}
}

func TestScopedRequiresSignInBeforeResolvingHousehold(t *testing.T) {
	h := newTestHandler(t)
	h.households = stubHouseholds{households: []households.Household{{ID: uuid.New()}}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /app/{householdID}/entries", h.Scoped("entries", "entries", h.Entries))

	for _, path := range []string{"/app/not-a-uuid/entries", householdURL(uuid.New(), "/entries")} {
		recorder := httptest.NewRecorder()
		mux.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, path, nil))

		require.Equal(t, http.StatusSeeOther, recorder.Code, "body = %s", recorder.Body.String())
		assert.Equal(t, "/login?next="+url.QueryEscape(path), recorder.Header().Get("Location"), "Location")
	}
}

func TestHouseholdRememberSkipsPrefetch(t *testing.T) {
	selected := uuid.New()

	for _, tc := range []struct {
		name    string
		headers map[string]string
		want    int
	}{
		{name: "visit", want: 1},
		{
			name:    "prefetch",
			headers: map[string]string{"Sec-Purpose": "prefetch;prerender"},
		},
		{
			name:    "legacy prefetch",
			headers: map[string]string{"Purpose": "prefetch"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := newTestHandler(t)
			h.households = stubHouseholds{households: []households.Household{{ID: selected, Name: "Home"}}}
			sessions := &recordingSessions{}
			h.sessions = sessions
			mux := http.NewServeMux()
			mux.HandleFunc("GET /app/{householdID}/entries", h.Scoped("entries", "entries", h.Entries))

			request := householdRequest(h, http.MethodGet, householdURL(selected, "/entries"), nil)
			for name, value := range tc.headers {
				request.Header.Set(name, value)
			}
			recorder := httptest.NewRecorder()
			mux.ServeHTTP(recorder, request)

			require.Equal(t, http.StatusOK, recorder.Code, "body = %s", recorder.Body.String())
			assert.Equal(t, tc.want, sessions.remembered, "SetActiveHousehold() calls")
		})
	}
}

// recordingSessions counts landing-preference writes.
type recordingSessions struct {
	stubSessions
	remembered int
}

func (s *recordingSessions) SetActiveHousehold(context.Context, string, uuid.UUID, *uuid.UUID) error {
	s.remembered++
	return nil
}

func householdRequest(h *Handler, method, path string, preferred *uuid.UUID) *http.Request {
	r := httptest.NewRequest(method, path, nil)
	r.AddCookie(&http.Cookie{Name: auth.DefaultSessionCookieName, Value: "raw"})
	session := auth.Session{User: auth.User{ID: uuid.New()}, ActiveHouseholdID: preferred}
	auth.NewMiddleware(stubSessionLookup{session: session}, h.cookies, h.logger).
		Load(http.HandlerFunc(func(_ http.ResponseWriter, loaded *http.Request) { r = loaded })).ServeHTTP(httptest.NewRecorder(), r)
	return r
}
