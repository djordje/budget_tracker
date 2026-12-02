package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/google/uuid"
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
		{name: "zero", raw: "0"},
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

func TestParseHouseholdQuery(t *testing.T) {
	tests := []struct {
		name       string
		query      string
		wantOK     bool
		wantStatus int
	}{
		{name: "absent", query: "?scope=mine&from=2026-10-01", wantOK: true},
		{name: "pagination", query: "?page=2&page_size=5", wantOK: true},
		{name: "snake case selector", query: "?household_id=abc", wantStatus: http.StatusBadRequest},
		{name: "camel case selector", query: "?householdId=", wantStatus: http.StatusBadRequest},
		{name: "malformed escape", query: "?household_id=%ZZ", wantStatus: http.StatusBadRequest},
		{name: "malformed separator", query: "?scope=mine;all", wantStatus: http.StatusBadRequest},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, "/api/v1/households/x"+tt.query, nil)
			recorder := httptest.NewRecorder()

			query, ok := parseHouseholdQuery(recorder, request)

			require.Equal(t, tt.wantOK, ok, "ok")
			if tt.wantOK {
				assert.Equal(t, request.URL.Query(), query, "parsed filters")
				assert.Zero(t, recorder.Body.Len(), "accepted request wrote a response")
				return
			}
			assert.Nil(t, query, "rejected request returned filters")
			require.Equal(t, tt.wantStatus, recorder.Code, "body = %s", recorder.Body.String())
			var body ErrorResponse
			require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body), "decode response")
			assert.Equal(t, "invalid_request", body.Error.Code, "error code")
		})
	}
}
