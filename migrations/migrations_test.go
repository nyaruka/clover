package migrations

import (
	"context"
	"testing"

	"github.com/jmoiron/sqlx"
	_ "github.com/lib/pq"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMigrateFromNewerVersion(t *testing.T) {
	ctx := context.Background()
	db, err := sqlx.Open("postgres", "postgres://clover_test:temba@postgres:5432/clover_test?sslmode=disable")
	require.NoError(t, err)
	defer db.Close()

	require.NoError(t, Migrate(ctx, db))

	// a database migrated by a newer release
	db.MustExecContext(ctx, `INSERT INTO migrations(version, applied_on) VALUES($1, NOW())`, len(migrations)+5)
	defer db.MustExecContext(ctx, `DELETE FROM migrations WHERE version > $1`, len(migrations))

	assert.NoError(t, Migrate(ctx, db))
}
