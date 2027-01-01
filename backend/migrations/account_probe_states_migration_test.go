package migrations

import (
	"io/fs"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAccountProbeStatesMigration(t *testing.T) {
	const probe = "462_account_probe_states.sql"
	files, err := fs.Glob(FS, "462_*.sql")
	require.NoError(t, err)
	require.Equal(t, []string{probe, "462_lottery_paid_principal_and_windows.sql"}, files)
	data, err := FS.ReadFile(probe)
	require.NoError(t, err)
	for _, clause := range []string{"CREATE TABLE IF NOT EXISTS account_probe_states", "account_id BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE", "plan_id BIGINT NOT NULL UNIQUE REFERENCES scheduled_test_plans(id) ON DELETE CASCADE", "CREATE UNIQUE INDEX IF NOT EXISTS scheduled_test_probe_account_unique", "score_history JSONB", "last_deep_at", "last_deep_reason", "last_ciallo_attempt", "direct_serial"} {
		require.Contains(t, string(data), clause)
	}
}
