Status: Complete

# One release binary with explicit migrations and a schema gate

## Goal and baseline

Ship one `budget-tracker` executable that can migrate PostgreSQL or serve HTTP. For a single-instance installation, use the same stop → migrate → start procedure on every upgrade. Accept downtime for the drain, backup (if taken offline), migration and restart rather than asking an operator to classify migrations as safe under live traffic. A normal restart must never modify the schema.

Before implementation, `mise run build` produced only the server. `backend/cmd/migrate` is a separate Go command with `up` and `status`; it already embeds the numbered SQL via `backend/db/embed.go`. Both commands require `DATABASE_URL`. The server pings PostgreSQL, but does not compare its expected history with `schema_migrations`. `/readyz` tests connectivity, not schema compatibility. A trial stripped Linux/amd64 build added about 60 KiB for the combined command versus about 9.7 MiB for a second executable; these are packaging evidence, not size targets.

Keep the [explicit SQL migration decision](../decisions/0002-postgresql-and-explicit-migrations.md) and the [isolated PostgreSQL fixture approach](./20261126_214417_migration_0009_rollback_fixture.md). No new library, database migration, down migrations, HTTP changes, live schema polling, containers, service units, backup tooling or production deploy automation in this plan. Deliver the executable contract and a host-independent runbook usable by a later deploy script.

## Command and database contracts

| Invocation | Observable behavior |
| --- | --- |
| `budget-tracker serve` | Load configuration, connect, verify migration history, then start the existing server. On check or read failure, exit nonzero **before binding the HTTP port**. |
| `budget-tracker` | Alias for `serve`, including the same check, preserving existing service invocations. |
| `budget-tracker migrate up` | Run the existing runner and exit without serving. Preserve preflight, checksum checks, advisory lock, per-file transactions, output and the successful no-op when current. |
| `budget-tracker migrate status` | Preserve the existing read-only human-readable report, including pending/modified/missing rows. A successful report is not a pass/fail schema check. |
| Unknown command, missing migration verb, extra arguments | Print usage to stderr and exit 2 before opening the database. Operational failures exit 1; successful one-shot commands exit 0. |

Use one canonical entry point, `backend/cmd/budget-tracker`, and the same embedded migration filesystem in every mode. Retain production assets, version stamping, configuration, signal handling and graceful shutdown. Keep `mise run build`, `dev`, `db:migrate`, `db:status`, `setup` and CI working; migrate repo-owned call sites rather than maintaining old `go run ./cmd/{server,migrate}` paths. Migration mode must not require a running HTTP service or a frontend build from source in CI.

**Schema gate:** compare the full set of embedded migration versions and SHA-256 checksums to the recorded history. Require exact equality of that set, not just the maximum version: reject an absent tracking table, missing expected rows (including holes), extra recorded versions, checksum mismatches and unreadable history. As in existing runner preflight, name and application timestamp are diagnostic metadata, not identity. Reuse the runner’s loading/comparison rules where they coincide; pending work is permitted by `up`, not by `serve`. Read the recorded rows consistently; do not call `Migrate`, initialize the table, take its write path or repair anything. This checks recorded migration history, **not** untracked manual DDL or data drift. The deployment process, not the startup check or migrator lock, must prevent old instances or simultaneous deploys from using the DB during an upgrade.

Identify actionable failures in stderr/logs without credentials: point a behind/empty database to this release’s `migrate up`; for unknown or changed history, advise checking the release/database pairing and investigating rather than editing the ledger. Document that `serve` needs normal runtime permissions plus read access to history, not schema ownership; `migrate up` can be invoked separately with migration credentials. Do not add an auto-migrate flag or a bypass.

## Delivery milestones (one working commit per slice)

1. **Read-only history verification in `backend/internal/store`.** Introduce the comparison without changing either command's behavior. Add table-driven mismatch cases and PostgreSQL integration coverage for fresh, current, behind, ahead, hole and modified histories; demonstrate no table is created on a fresh schema and rows remain unchanged on rejection. Retain all `Migrate` regression tests, including rejection of edited and out-of-order files. Run `mise run lint`, `mise run test`, `mise run test:integration`, `mise run build` (start disposable PostgreSQL with `mise run db:up` as needed).
2. **Unified executable and build/dev integration.** Move the two command paths and their tests into the canonical executable, wire dispatch, and atomically update build, watch and migration tasks and the README CLI/project layout. For this commit only, serving retains its prior startup behavior. Test argument dispatch and exit codes without needing a database for usage errors; retain status rendering tests. Run `mise run check:all`; on a disposable DB run `mise run db:migrate` and `mise run db:status`, then run the built executable’s `migrate status` and `migrate up` from outside the checkout with configuration supplied via environment. Verify the latter is a no-op and both exit rather than listening. Smoke the dev watcher against the migrated DB.
3. **Enforce the gate at server startup.** Wire slice 1 into both serve invocations, not the HTTP request path. Include diagnostics, README startup requirements, and integration coverage at the command boundary. Against isolated PostgreSQL, exercise fresh/behind and newer-than-binary histories, a checksum mismatch and current history. Failed starts must exit nonzero without listening or modifying the ledger. Verify `migrate up` on a fresh DB followed by `serve` reaches `/readyz`, and graceful termination still works. Include a permissions check: a non-owner with schema usage and ledger SELECT can pass the check without DDL rights; a denied ledger read fails closed. Run `mise run check:all` and smoke the built executable’s startup/refusal paths (not just a constructed handler).
4. **Document and rehearse the upgrade contract.** Update [operations](../operations.md) with the procedure below and link it from the README. On an isolated disposable DB, rehearse first install and an upgrade from a populated prior schema. Verify data survives, re-running `up` is a no-op, and a simulated later migration failure leaves the service offline and earlier committed files recorded. Use synthetic failing SQL only in a test fixture, not release migrations. Review docs/commands against the shipped CLI and record the actual rehearsal results; do not claim a target host, reverse proxy or backup system was validated.

### Operator procedure to document

- First install: provision the database and roles, run the release’s `migrate up`, start that release with `serve` only after success, then admit traffic once ready.
- Upgrade: serialize the **whole deploy**; stage the new binary/image before downtime. Drain and stop the old service and wait for all its processes to exit; keep PostgreSQL running. Establish a tested recoverable pre-upgrade point (if taking a dump for lossless fallback, do it after writes stop). Run the **new** artifact’s `migrate up`, even if no migrations are expected. Only on success start `serve` from that same artifact, check readiness and reopen traffic. No deploy-time compatibility classification or manual approval on the happy path.
- Failure: do not proceed or automatically restart the old release. A failed file rolls back but prior files in the same release may already be committed. Keep traffic off, inspect `migrate status` and logs, then correct the cause and retry/fix forward or restore the tested pre-upgrade state before reverting the app. A restore after traffic resumes may discard new writes. Never use local `db:reset` on production data.

## Acceptance and approval

From one artifact on a host without Go, source or SQL files, an operator can inspect and apply migrations and start the matching server. Neither normal startup nor a failure mutates migration history. Even a reachable database with an unexpected history cannot cause the server to listen. Normal scripted upgrades require no decision about backward compatibility. Preserve buildable intermediate commits; after all slices run `mise run check:all`, review the runbook links and record the actual checks, smoke results and commits before marking complete.

## Delivery and validation

- `56d897b`: read-only history verification. Lint, unit tests, real PostgreSQL integration tests and build passed. Integration cases compared history before and after verification and checked that no ledger was created on a fresh schema.
- `3cc47be`: unified executable and task updates. `mise run check:all` passed. Against a disposable DB, the migration tasks applied and reported all 12 migrations, the built binary reported status and a no-op `up`, and the development watcher served `/readyz`.
- `c3041d0`: startup gate. `mise run check:all` passed. Standalone executable smoke: refused fresh and changed histories and a denied ledger read before listening. With schema usage and ledger SELECT, a non-owner reached `/readyz` using the no-argument alias and shut down cleanly on SIGTERM.
- `38ccac6`: [release runbook](../operations.md#single-instance-release-procedure). A disposable DB populated at 0011 with the preceding release's migrator retained its user row after upgrading to 0012. Repeating `up` was a no-op; the server reached readiness and stopped. In a temporary test build, fixture 0013 committed and fixture 0014 failed: `up` exited 1, `status` reported 0013 applied and 0014 pending, and the gated start did not run. No fixture migrations shipped.

Final `mise run check:all` passed on the delivered code. No production host, proxy, service supervision or backup/restore system was exercised; those remain deployment work.
