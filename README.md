# Budget Tracker

A small, multi-user household finance application for recording income and
spending, converting totals into a preferred currency, and viewing personal or
household-level summaries.

The project is a Go application with a server-rendered HTML interface, a
versioned JSON API, and PostgreSQL persistence. The implementation plan lives
in [docs/plans/20261108_201136_budget_tracker_mvp_plan.md](docs/plans/20261108_201136_budget_tracker_mvp_plan.md).

**Status:** Milestone 5 (local quality and handoff) is complete. The MVP is
ready for local use and review.

## Requirements

- [mise](https://mise.jdx.dev/) for Go, Node.js, and development tasks
- Docker with Compose for local PostgreSQL

## Current commands

Install the pinned toolchain and prepare the environment:

```sh
mise install
mise run setup
mise run dev
```

`setup` copies `.env.example` to `.env` when needed, installs dependencies,
compiles the browser assets, starts PostgreSQL, and applies migrations. The
application is available at <http://localhost:8080/app>. Health checks are
served at `/healthz` (liveness) and `/readyz` (database readiness).

`mise run dev` uses the pinned `watchexec` tool to rebuild and restart the Go
server when Go source, HTML templates, module files, or migrations change. Wait
for the server to start again, then refresh your browser. If a build fails, fix
the error and save again; the watcher keeps running.

Other development tasks:

```sh
mise run format            # format Go source
mise run format:html       # format Go HTML templates
mise run format:html:check # check template formatting without writing
mise run lint              # run static analysis
mise run test              # run unit tests
mise run build             # build bin/budget-tracker
mise run hooks:install     # enable the tracked pre-commit hook in this clone
mise run dev               # run the server and watch Go, templates, and CSS
mise run css:build         # compile Tailwind CSS
mise run assets:build      # compile CSS and copy HTMX
mise run css:watch         # watch CSS and templates without running the server
mise run db:status         # show applied and pending migrations
mise run db:down           # stop local PostgreSQL
```

`mise install` installs the pinned `gotmplfmt` tool. It formats the Go
`html/template` sources in `backend/web/templates/` using tabs, without an
editor plugin or formatting options.

`check` runs the Go and HTML formatting checks, linting, unit tests, and a
build together:

```sh
mise run check
```

With PostgreSQL running, `check:all` also runs the database integration tests:

```sh
mise run test:integration
mise run check:all
```

Configuration is read from the environment. [.env.example](.env.example)
documents the available variables; `DATABASE_URL` is required in every
environment. `mise` automatically loads a local `.env` file for every task, and
`mise run setup` copies `.env.example` when needed. Do not commit `.env`.
Running the server outside `mise` without `DATABASE_URL` fails clearly at
startup. `APP_ENV` accepts only `development` or `production`; `LOG_LEVEL`
accepts `debug`, `info`, `warn`, or `error`. `WEB_STATIC_DIR` is optional and
empty by default.

| Variable | Default | Notes |
| --- | --- | --- |
| `APP_ENV` | `development` | `development` or `production`; `production` uses JSON logs. |
| `HTTP_ADDR` | `:8080` | HTTP listen address. |
| `DATABASE_URL` | required | Required in every environment; never commit a real URL. |
| `LOG_LEVEL` | `info` | `debug`, `info`, `warn`, or `error`. |
| `WEB_STATIC_DIR` | empty | Optional absolute path for disk assets. `mise run dev` sets it; built binaries use the embedded copies. |
| `TEST_DATABASE_URL` | local Compose URL | Used by PostgreSQL integration tests. |

The Compose PostgreSQL instance binds to `127.0.0.1:5433` and uses trust
authentication for local development only. It is not intended for production.

## Testing

Unit tests do not require PostgreSQL:

```sh
mise run test
```

Integration tests run against a real database and create isolated schemas, so
they do not disturb development data:

```sh
mise run db:up
mise run test:integration
```

`mise run check` covers formatting, linting, unit tests, and a build.
`mise run check:all` adds the PostgreSQL integration tests. CI runs the same
migration and check tasks on every push and pull request.

### Editor support

Open the repository root in your editor. `go.work` points Go tooling at the
module in `backend/`. Zed's project settings tell `gopls` to include
integration tests for features like go-to-definition.

If you work on integration tests in Neovim 0.11+, you can opt in by adding
this to your existing `gopls` configuration:

```lua
vim.lsp.config("gopls", {
  settings = {
    gopls = {
      buildFlags = { "-tags=integration" },
    },
  },
})
```

This is optional and does not change which tests the mise tasks run.

## Commit checks

The repository tracks a pre-commit hook that runs the fast checks against the
tree Git will record: `format:check`, `format:html:check`, `lint` (both build
tag modes), and `test`. It exports the effective index to a private temporary
directory with `git checkout-index` and runs the mise tasks there, so the
checks use staged content rather than working-tree edits. This is a Git
checkout, not a raw copy of staged blobs: checkout attributes (including an
unstaged `.gitattributes`) and configured filters can affect the exported
bytes. The export is removed on success, failure, or interruption.

Enable the hook once per clone:

```sh
mise run hooks:install
```

The task sets `core.hooksPath` to the tracked `.githooks` directory for this
clone only; it does not copy files or change global configuration. It refuses
to overwrite a different hooks path, whether configured locally or inherited
from global configuration. While enabled, Git stops running hooks from its
default hooks directory (`.git/hooks` in a standard clone). The task does not
inspect, move, or delete those hooks.
Installation is not part of `mise run setup`, and `check`, `check:all`, and CI
are unchanged. The hook needs `mise` and the tools from `mise install`.

It deliberately skips the PostgreSQL integration tests, the asset build, and
the release build, which need Docker, `node_modules`, or much more time. Run
`mise run test:integration` and `mise run build` before committing changes that
depend on them. Documentation-only commits are checked too.

A failed commit prints the failing task and its output, for example the Go
files that need formatting or the failing test. Fix the problem, `git add` the
fix, and commit again. `git commit --no-verify` skips the hook; it proves
nothing about the staged tree, and CI still runs `check:all`. To stop using the
hook, restore Git's default hooks directory:

```sh
git config --local --unset core.hooksPath
```

## Accounts and households

A user can belong to multiple households. On HTML pages, the URL identifies
which household to read or write. The picker links directly to another
household, so forms open in other tabs keep their original household. `/app`
starts with the session's last-used accessible household (or the oldest
accessible household if none is remembered); users without memberships go to
onboarding. Finance and report JSON requests take the household from the URL
path; only the `/app` landing redirect uses the session preference.
Creating a household inserts the household, its admin membership, currency
defaults, and the session preference in one transaction. The creating admin
chooses the currency that seeds the income, spending, and display defaults;
JSON clients that omit `currency_code` keep the previous RSD default; an explicit
`null`, blank, non-string, or unsupported code is a field error.
Expired sessions are removed opportunistically after successful registration
or login, at most once per hour per process.

Current HTML routes:

```text
/                                         landing page
/register, /login                         account flows
/app                                      redirect to the last-used accessible household
/app/households/new                       create a household
/app/{householdID}                        redirect to that household's Entries
/app/{householdID}/entries                filtered entry list and recording actions
/app/{householdID}/incomes/new            add income
/app/{householdID}/spendings/new          add spending
/app/{householdID}/incomes/{id}/edit      edit income
/app/{householdID}/spendings/{id}/edit    edit spending
/app/{householdID}/exchange-rates         manage exact and monthly rates
/app/{householdID}/reports                converted household summary
/app/{householdID}/preferences            personal currency overrides
/app/{householdID}/settings               admin settings, members, and invitations
/invitations/{token}                      public invitation acceptance
```

Current JSON endpoints (cookie authentication, CSRF header on unsafe methods):

```text
GET  /api/v1/households
POST /api/v1/households
GET  /api/v1/households/{id}
GET  /api/v1/households/{id}/members   admin only
GET  /api/v1/households/{id}/options   members
PUT  /api/v1/households/{id}/options   admin only
GET  /api/v1/households/{id}/my-options
PUT  /api/v1/households/{id}/my-options
GET  /api/v1/households/{id}/invitations   admin only
POST /api/v1/households/{id}/invitations   admin only
DELETE /api/v1/households/{id}/invitations/{invitation_id}
GET  /api/v1/currencies
GET  /api/v1/households/{id}/incomes
POST /api/v1/households/{id}/incomes
GET  /api/v1/incomes/{id}
PATCH /api/v1/incomes/{id}
DELETE /api/v1/incomes/{id}
GET  /api/v1/spending-categories
GET  /api/v1/households/{id}/spendings
POST /api/v1/households/{id}/spendings
GET  /api/v1/spendings/{id}
PATCH /api/v1/spendings/{id}
DELETE /api/v1/spendings/{id}
GET  /api/v1/households/{id}/exchange-rates
POST /api/v1/households/{id}/exchange-rates
PATCH /api/v1/exchange-rates/{id}
DELETE /api/v1/exchange-rates/{id}
GET  /api/v1/households/{id}/reports/summary?from=&to=&currency=&scope=
```

Entry lists accept `scope=mine|all`, `from`, `to`, `page`, and `page_size`.
Members can only use `mine`; admins can view the whole household with `all`.
Household-wide entries are admin-only to create, view, edit, and delete.

Income, spending, exchange-rate, and report-summary routes are nested under the
household they read or write, so a client never depends on a session preference
to select one. Item routes stay flat: an ID already identifies its household,
and access is authorized against the stored household. A successful nested
`POST` returns `201` with the flat item `Location`, for example
`/api/v1/spendings/42`. Nested routes reject a malformed query string and a
`household_id` or `householdId` query parameter, even empty or matching, with
`400 invalid_request`; neither is a request body field. Household and invitation
path IDs must be canonical UUIDs, so a wrapped or braced value is `404`, and a
malformed or inaccessible path household returns `404`. Household discovery
through `GET /api/v1/households` needs no selected household.

## Invitations and preferences

Admins invite members by email and role and receive a one-time invitation link
to share manually; email delivery is not part of the MVP. Invitation tokens
are hashed at rest, expire after seven days, are single-use, and require the
accepting account's normalized email to match. Acceptance creates the
membership and opens Entries for the joined household.

Household currency defaults are admin-managed. Each member can override
income, spending, and display currencies for a household or inherit the
defaults. Entry forms and reports use the resolved effective values.

## Income and spending

Amounts are parsed from decimal strings into integer minor units using the
currency's exponent. The original amount and currency are preserved. New forms
preselect the effective currency, today's date, and personal attribution. The
currency list shows that default first, then currencies the member recorded
recently in this household, then the rest of the catalog; only the amount
normally needs input. The entry list offers both recording
actions and compact rows on phones. Entry type, date filters, scope, and
pagination stay in the URL, including when applying filters with HTMX. The
forms, top navigation, and picker also work without JavaScript.

Entry IDs are positive integers and JSON represents them as decimal strings.
Invalid, zero, negative, or overflowing route IDs are rejected before any
service call. Unrepresentable pagination offsets and invalid UTF-8 or NUL in
descriptions return validation feedback instead of database errors. Failed
HTMX deletes return an error fragment with the original status rather than a
success notice.

Spending can have one optional category. **Uncategorized** means no choice was
made; **Other** (`other`) is a deliberate choice. `GET /api/v1/spending-categories`
requires authentication but no active household. Its `spending_categories`
array contains objects like `{"code":"groceries","label":"Groceries"}`, in
alphabetical order by label with Other last. Labels are default English
presentation text, not database values. A new code without a label is shown
verbatim. Treat codes as stable identifiers and tolerate newly added categories
and unknown codes in responses.

Spending responses include `category_code` (a code or `null`). Resolve labels
using the catalog; entry responses do not include a category label.

| `category_code` input | Spending POST | Spending PATCH |
| --- | --- | --- |
| Omitted | Store `null` | Preserve the current category |
| `null` | Store `null` | Clear the category |
| Known code | Set category | Set category |
| Unknown, blank, wrong case, or padded string | `422 validation_failed` on `category_code` | Same |
| Non-string, non-null value | `400 invalid_request` | Same |

Income requests reject the field with `400 invalid_request`, even when null;
income responses do not include it. HTML spending forms default to Uncategorized
on create; selecting it on edit clears the category.

## Exchange rates and reports

Households maintain exact-date and monthly exchange rates. Exact-date rates
apply only on their date; monthly rates apply across their calendar month.
Direct rates take precedence over inferred inverses, and conversion never
chains currencies. All members can manage rates, and the new-rate form starts
with both currencies unselected. Rate collections are nested under the
household; update and delete use the flat rate ID. Exchange-rate IDs use the
same positive integer route and decimal-string JSON representation as entries.

The report page and `GET /api/v1/households/{id}/reports/summary` convert
entries into a chosen display currency. Each summary is one database snapshot:
display options, currencies, rates, and entries (including category codes) are
read in a read-only `REPEATABLE READ` transaction. When a required rate is
unavailable, totals are incomplete and the summary lists the missing currency
pairs and entry dates; affected entries are never treated as zero. Admins can
switch between their data and the whole household; members see only their own
data.

The summary's `spending_categories` array includes only categories with spending
in the selected range and scope, in catalog order with Uncategorized last. An
empty breakdown is `[]`. Each row has `category_code` (`null` for Uncategorized),
`label`, `amount_minor` and `amount` in the display currency, `entry_count`,
`included_entry_count`, `missing_entry_count`, and `complete` (no missing
entries). Bucket amounts sum to `spending_minor` using the same rounded amounts
as the overall total. Income does not appear in this breakdown. A bucket with
zero included entries represents an unknown amount, not zero actual spending.

## Frontend assets

Tailwind CSS is compiled at build time from
`backend/web/assets/input.css` into `backend/web/static/css/app.css`, and
HTMX is copied from `node_modules` into `backend/web/static/js/htmx.min.js`;
the small hand-written confirmation script lives in `backend/web/static/js/app.js`.
Generated assets are ignored by git and embedded in the Go executable.
`mise run dev` and `mise run build` build these assets first. `mise run dev`
also runs the Tailwind watcher alongside the server, so CSS changes are served
from disk on refresh without a server restart or a second terminal. Production
builds use the embedded copies.

## Database migrations

`mise run build` produces one executable with embedded migrations and web
assets. With `DATABASE_URL` configured, run `bin/budget-tracker migrate up`
(apply pending SQL), `bin/budget-tracker migrate status` (report history), or
`bin/budget-tracker serve` (start HTTP; also the default with no arguments).
Neither Go nor a source checkout is needed to run the built executable.
Before opening its HTTP port, the server reads `schema_migrations` and
requires every recorded version and checksum to match the embedded history
exactly. It never applies migrations. Run `migrate up` on a fresh or behind
database; investigate the release/database pairing for divergent history.
`/readyz` still checks connectivity, not ongoing schema compatibility.
Follow the [single-instance release procedure](docs/operations.md#single-instance-release-procedure)
for upgrade ordering, privileges, and recovery after a failed migration.

Migrations are numbered SQL files in `backend/db/migrations` named
`NNNN_description.sql`, applied in version order. Applied versions and their
checksums are tracked in `schema_migrations`; never edit a migration that has
already been applied. Add a new migration instead.

```sh
mise run db:migrate  # apply pending migrations
mise run db:status   # list applied and pending migrations
mise run db:reset    # destroy and recreate the local database
```

## Project structure

```text
.githooks/             tracked pre-commit hook (opt-in)
backend/
  cmd/budget-tracker/  server and migration commands
  db/migrations/       numbered SQL migrations
  internal/auth/       credentials, sessions, cookies, and middleware
  internal/config/     environment configuration
  internal/finance/    currencies, money, entries, and exchange rates
  internal/households/ household services and authorization
  internal/httpapi/    JSON handlers, health, CSRF, and middleware
  internal/logging/    structured logging setup
  internal/reporting/  exact conversion and summary reports
  internal/server/     HTTP composition and route registration
  internal/store/      PostgreSQL pool, transactions, and migration runner
  internal/testdb/     isolated PostgreSQL schemas for integration tests
  internal/web/        HTML handlers and template rendering
  web/                 templates, Tailwind source, and static assets
docs/
  decisions/           architecture decision records
  plans/               implementation plan and planning conventions
```

## Documentation

- [Implementation plan](docs/plans/20261108_201136_budget_tracker_mvp_plan.md)
- [Local operations and known limitations](docs/operations.md)
- [Architecture decision records](docs/decisions/README.md)
- [Agent guidance](AGENTS.md)
