package migrations

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/jmoiron/sqlx"
)

type migration struct {
	version     int
	description string
	sql         string
}

var (
	migrations = []migration{
		{
			version:     1,
			description: "install migrations table",
			sql: `
			CREATE TABLE migrations (
				version INT unique NOT NULL,
				applied_on TIMESTAMP WITH TIME ZONE NOT NULL
			)`,
		},
		{
			version:     2,
			description: "install channels table",
			sql: `
			CREATE TABLE channels (
				name TEXT NOT NULL,
				uuid UUID NOT NULL UNIQUE,
				url TEXT NOT NULL,
				keywords TEXT[] NULL 
			)`,
		},
		{
			version:     3,
			description: "install interchanges table",
			sql: `
			CREATE TABLE interchanges (
				name TEXT NOT NULL UNIQUE,
				uuid UUID NOT NULL UNIQUE,
				country VARCHAR(2) NOT NULL,
				scheme VARCHAR(32) NOT NULL,
				default_channel_uuid UUID REFERENCES channels(uuid) INITIALLY DEFERRED NOT NULL
			)`,
		},
		{
			version:     4,
			description: "add interchange_uuid field",
			sql: `
			ALTER TABLE channels ADD COLUMN interchange_uuid UUID REFERENCES interchanges(uuid) ON DELETE CASCADE INITIALLY DEFERRED NOT NULL
			`,
		},
		{
			version:     5,
			description: "install urn_mappings table",
			sql: `
			CREATE TABLE urn_mappings (
				urn VARCHAR(1024) NOT NULL,
				interchange_uuid UUID REFERENCES interchanges(uuid) ON DELETE CASCADE NOT NULL,
				channel_uuid UUID REFERENCES channels(uuid) ON DELETE CASCADE NOT NULL
			)`,
		},
		{
			version:     6,
			description: "install mappings index",
			sql: `
			CREATE UNIQUE INDEX urn_mappings_idx ON urn_mappings(
				urn, 
				interchange_uuid
			)`,
		},
		{
			// logical replication can only replicate UPDATE and DELETE on tables with a primary key.
			// The existing UNIQUE constraints are kept because foreign keys depend on them, and
			// swapping them out would mean dropping and revalidating those foreign keys.
			version:     7,
			description: "add primary keys",
			sql: `
			ALTER TABLE migrations ADD PRIMARY KEY (version);
			ALTER TABLE channels ADD PRIMARY KEY (uuid);
			ALTER TABLE interchanges ADD PRIMARY KEY (uuid);
			ALTER TABLE urn_mappings ADD PRIMARY KEY USING INDEX urn_mappings_idx;
			`,
		},
	}
)

const (
	latestMigrationSQL = `
	SELECT MAX(version) FROM migrations
	`

	insertMigration = `
	INSERT INTO migrations(version, applied_on) 
	VALUES($1, NOW())
	`
)

func getVersion(ctx context.Context, db *sqlx.DB) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()

	// get our latest version,
	version := 0
	err := db.GetContext(ctx, &version, latestMigrationSQL)

	// is our table missing? if so, we are version 0
	if err != nil && strings.Contains(err.Error(), "does not exist") {
		return 0, nil
	}

	// table exists, query current version
	return version, err
}

func apply(ctx context.Context, db *sqlx.DB, mig migration) error {
	log := slog.With(
		"version", mig.version,
		"description", mig.description,
	)

	log.Info("applying migration")

	// apply the schema change and record it together, so a failure can't leave a migration
	// applied but unrecorded and retried on every startup
	tx, err := db.BeginTxx(ctx, nil)
	if err != nil {
		return fmt.Errorf("error starting migration transaction: %w", err)
	}
	defer tx.Rollback()

	if _, err := tx.ExecContext(ctx, mig.sql); err != nil {
		log.Error("error applying migration", "error", err)
		return err
	}

	if _, err := tx.ExecContext(ctx, insertMigration, mig.version); err != nil {
		log.Error("error inserting migration record", "error", err)
		return err
	}

	return tx.Commit()
}

// migrateLockID is a fixed key for the Postgres advisory lock that serializes
// migrations, so multiple instances starting concurrently (e.g. a rolling deploy
// that introduces a new migration) can't try to apply the same migration twice.
const migrateLockID int64 = 0x636c6f766572 // "clover"

// Migrate installs any missing migrations for the passed in DB
func Migrate(ctx context.Context, db *sqlx.DB) error {
	// pin a single connection and hold a session-level advisory lock for the
	// duration, so only one instance migrates at a time; others block here and
	// then find nothing to do once they acquire the lock
	conn, err := db.Connx(ctx)
	if err != nil {
		return fmt.Errorf("error acquiring connection for migration: %w", err)
	}
	defer conn.Close()

	// acquire the lock by polling, so a waiting instance logs progress instead of
	// blocking opaquely until its context deadline (e.g. while another instance
	// is mid-migration during a deploy)
	for {
		var locked bool
		if err := conn.GetContext(ctx, &locked, `SELECT pg_try_advisory_lock($1)`, migrateLockID); err != nil {
			return fmt.Errorf("error acquiring migration lock: %w", err)
		}
		if locked {
			break
		}
		slog.Info("waiting on migration lock held by another instance")
		select {
		case <-ctx.Done():
			return fmt.Errorf("timed out waiting for migration lock: %w", ctx.Err())
		case <-time.After(time.Second):
		}
	}
	defer func() {
		// the lock also releases when the connection closes, but release it
		// explicitly so a waiting instance can proceed promptly
		if _, err := conn.ExecContext(context.WithoutCancel(ctx), `SELECT pg_advisory_unlock($1)`, migrateLockID); err != nil {
			slog.Error("error releasing migration lock", "error", err)
		}
	}()

	version, err := getVersion(ctx, db)
	if err != nil {
		slog.Error("unable to get current db migration state", "error", err)
		return err
	}

	slog.Info("database at migration", "version", version)

	// a database migrated by a newer release (e.g. after a rollback) has nothing for us to apply
	latest := migrations[len(migrations)-1].version
	if version > latest {
		slog.Error("db version is greater than max migration", "version", version, "max", latest)
		return nil
	}

	for _, mig := range migrations[version:] {
		err := apply(ctx, db, mig)
		if err != nil {
			return err
		}
	}

	return nil
}
