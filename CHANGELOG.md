## v26.3.9 (2026-12-17)
 * Log recovered handler panics through slog

## v26.3.8 (2026-12-17)
 * Leave Content-Encoding to the transport when forwarding responses
 * Delete URN mappings to channels that have moved to another interchange and ignore them when received
 * Forward request bodies and headers as received and pass on response headers
 * Fail startup if the server can't listen and return 405 for disallowed methods
 * Don't panic migrating a database that's ahead of the latest migration
 * Update gocommon to v1.102.2

## v26.3.7 (2026-12-17)
 * Limit the permissions of workflow tokens
 * Update gocommon to v1.102.1

## v26.3.6 (2026-12-17)
 * Use a GitHub App token for CLA signatures
 * Pull CI images through mirror.gcr.io
 * Update dependencies

## v26.3.5 (2026-11-20)
 * Open database pool with a write connector and a connection max lifetime

## v26.3.4 (2026-11-20)
 * Add primary keys to all tables so they work with logical replication
 * Apply each migration and its version record in one transaction
 * Stop the review workflow adding Claude Code attribution
 * Update dependencies and GitHub Action versions

## v26.3.3 (2026-10-05)
 * Make /i/{uuid}/receive the canonical public route, dropping the /vr/ mount

## v26.3.2 (2026-10-05)
 * Serve routes under /vr/ (public) and /vi/ (internal) prefixes, keeping old paths as aliases
 * Bump the review model to Opus 5.5 and disable review progress tracking

## v26.3.1 (2026-10-01)
 * Update to go 1.27
 * Update dependencies

## v26.3.0 (2026-10-01)
 * Move the module to /v26
 * Replace the built-in Sentry integration with hooks
 * Rename module and binary to clover
 * Remove codecov integration
 * Update GitHub Actions, including the CLA Assistant action, to versions that support Node.js 24
 * Use Opus 4.8 for PR reviews
 * Update .gitignore to cover .devcontainer and AI agent files

## v0.5.1 (2026-06-23)
 * Merge pull request #15 from nyaruka/update-deps
 * Update deps

## v0.5.0 (2026-06-22)
 * Require an admin password instead of shipping a default
 * Improve container-readiness

## v0.4.2 (2026-05-18)
 * Remove the transitional legacy 8081 listener

## v0.4.1 (2026-05-18)
 * Mark workspace as safe git directory before goreleaser

## v0.4.0 (2026-05-18)
 * Move default port from 8081 to 8060 with transitional dual listener
 * Update Go, deps, GitHub Actions; add review and CLA workflows

## v0.3.1 (2024-06-05)
 * Fix goreleaser action config

## v0.3.0 (2024-06-05)
 * Update go to 1.22 and update  deps

## v0.2.1 (2023-12-04)
 * Make ARM build

## v0.2.0 (2023-10-16)
 * Update deps
 * Replace logrus use by slog

## v0.1.8 (2020-08-28)
 * fix goreleaser

## v0.1.7 (2020-08-28)
 * Support matching urn with or without plus

## v0.1.6 (2018-08-28)
 * add admin interface for adding mappings

## v0.1.5 (2018-08-27)
 * change receive endpoint to be /i/uuid/receive

## v0.1.4 (2018-08-27)
 * fix tests

## v0.1.3 (2018-08-27)
 * cache interchanges for a minute
 * make sure keyword checking is case insensitive

## v0.1.2 (2018-08-24)
 * deternmine version from goreleaser

## v0.1.1 (2018-08-24)
 * fix executable name

