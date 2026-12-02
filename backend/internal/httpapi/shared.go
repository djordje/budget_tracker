package httpapi

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/google/uuid"

	"budgettracker/internal/auth"
)

func activeHouseholdID(w http.ResponseWriter, session auth.Session) (uuid.UUID, bool) {
	if session.ActiveHouseholdID == nil {
		WriteValidationError(w, map[string]string{
			"household_id": "Select a household before managing entries.",
		})
		return uuid.Nil, false
	}
	return *session.ActiveHouseholdID, true
}

// errInvalidPathID reports a route segment that is not a canonical UUID.
var errInvalidPathID = errors.New("invalid path UUID")

// pathUUID parses a canonical UUID route segment. uuid.Parse also accepts
// braces, a urn:uuid: prefix, bare hex, and any 38-byte wrapper it trims, so
// the length check keeps a path segment to the one form clients may send.
func pathUUID(raw string) (uuid.UUID, error) {
	if len(raw) != 36 {
		return uuid.Nil, errInvalidPathID
	}
	return uuid.Parse(raw)
}

func entryIDFromPath(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("entryID"), 10, 64)
	if err != nil || id <= 0 {
		WriteError(w, http.StatusNotFound, "not_found", "Entry not found.")
		return 0, false
	}
	return id, true
}
