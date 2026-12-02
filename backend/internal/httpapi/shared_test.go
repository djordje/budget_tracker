package httpapi

import (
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
