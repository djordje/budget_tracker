//go:build integration

package main

import (
	"net/url"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"budgettracker/internal/testdb"
)

func TestServeChecksHistoryBeforeListen(t *testing.T) {
	for _, tc := range []struct{ name, setup, want string }{
		{"fresh", "DROP TABLE schema_migrations", "migrate up"},
		{"behind", "DELETE FROM schema_migrations WHERE version=(SELECT MAX(version) FROM schema_migrations)", "is pending"},
		{"ahead", "INSERT INTO schema_migrations(version,name,checksum) SELECT MAX(version)+1,'next','unknown' FROM schema_migrations", "release/database pairing"},
		{"modified", "UPDATE schema_migrations SET checksum='changed' WHERE version=1", "was changed"},
		{"current", "", "serve HTTP"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			pool := testdb.New(t)
			dsn, err := url.Parse(os.Getenv("TEST_DATABASE_URL"))
			require.NoError(t, err)
			params := dsn.Query()
			params.Set("search_path", pool.Config().ConnConfig.RuntimeParams["search_path"])
			dsn.RawQuery = params.Encode()
			t.Setenv("DATABASE_URL", dsn.String())
			// A current history reaches ListenAndServe; the invalid address
			// ensures this test cannot accidentally serve or hang.
			t.Setenv("HTTP_ADDR", "invalid-address-without-port")
			if tc.setup != "" {
				_, err = pool.Exec(t.Context(), tc.setup)
				require.NoError(t, err)
			}
			assert.ErrorContains(t, serve(), tc.want)
		})
	}
}
