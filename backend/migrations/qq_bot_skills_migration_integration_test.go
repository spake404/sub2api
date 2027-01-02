//go:build integration

package migrations_test

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/repository"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func openIsolatedMigrationDB(t *testing.T, dbName string) *sql.DB {
	t.Helper()
	dsn := os.Getenv("QQBOT_TEST_DSN")
	if dsn == "" {
		t.Skip("QQBOT_TEST_DSN is required")
	}
	admin, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = admin.Close() })

	_, err = admin.Exec(`DROP DATABASE IF EXISTS ` + dbName)
	require.NoError(t, err)
	_, err = admin.Exec(`CREATE DATABASE ` + dbName)
	require.NoError(t, err)
	t.Cleanup(func() {
		_, _ = admin.Exec(`SELECT pg_terminate_backend(pid) FROM pg_stat_activity WHERE datname=$1 AND pid<>pg_backend_pid()`, dbName)
		_, _ = admin.Exec(`DROP DATABASE IF EXISTS ` + dbName)
	})

	u, err := url.Parse(dsn)
	require.NoError(t, err)
	u.Path = "/" + dbName
	db, err := sql.Open("postgres", u.String())
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func assertTableExists(t *testing.T, db *sql.DB, tableName string, want bool) {
	t.Helper()
	var reg sql.NullString
	require.NoError(t, db.QueryRow(`SELECT to_regclass('public.' || $1)`, tableName).Scan(&reg))
	require.Equal(t, want, reg.Valid, "table=%s", tableName)
}

func TestQQBotSkillsMigrationEmptyAndUpgrade480To481(t *testing.T) {
	ctx := context.Background()

	t.Run("empty database full migrations through 481", func(t *testing.T) {
		db := openIsolatedMigrationDB(t, "qqbot_mig_empty_481")
		require.NoError(t, repository.ApplyMigrations(ctx, db))
		require.NoError(t, repository.CheckMigrations(ctx, db))
		require.NoError(t, repository.ApplyMigrations(ctx, db)) // idempotent re-run

		assertTableExists(t, db, "qq_bot_skills", true)
		assertTableExists(t, db, "qq_bot_skill_files", true)
	})

	t.Run("upgrade from 480 baseline to 481", func(t *testing.T) {
		db := openIsolatedMigrationDB(t, "qqbot_mig_upgrade_480_481")
		// Bring DB to 480 baseline (all migrations up to 480 applied, 481 not yet applied).
		require.NoError(t, repository.ApplyMigrations(ctx, db))
		_, err := db.ExecContext(ctx, `DROP TABLE qq_bot_skill_files, qq_bot_skills`)
		require.NoError(t, err)
		_, err = db.ExecContext(ctx, `DELETE FROM schema_migrations WHERE filename='481_qq_bot_skills.sql'`)
		require.NoError(t, err)

		assertTableExists(t, db, "qq_bot_skills", false)
		// CheckMigrations must detect 481 is pending before upgrade.
		require.Error(t, repository.CheckMigrations(ctx, db))

		// Upgrade 480 -> 481 via real ApplyMigrations + CheckMigrations.
		require.NoError(t, repository.ApplyMigrations(ctx, db))
		require.NoError(t, repository.CheckMigrations(ctx, db))

		assertTableExists(t, db, "qq_bot_skills", true)
		assertTableExists(t, db, "qq_bot_skill_files", true)

		var checksum string
		err = db.QueryRowContext(ctx, `SELECT checksum FROM schema_migrations WHERE filename='481_qq_bot_skills.sql'`).Scan(&checksum)
		require.NoError(t, err)
		require.Equal(t, 64, len(strings.TrimSpace(checksum)))
	})
}
