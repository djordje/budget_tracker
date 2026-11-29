Status: Proposed

# Transaction CSV export

## Goal and scope

Let users download transactions from Entries for analysis in Google Sheets, Excel, LibreOffice, or another tabular tool without linking an external account. The download follows the applied filters and includes all matching rows, not just the page on screen. It contains original transaction data, not converted report totals.

Scope is a manual download from Entries. The CSV is for spreadsheet use, not a backup or re-import format.

The [household URLs plan](./20261122_190603_mobile_first_ui.md) established URL-scoped Entries. Today [`Entries`](../../backend/internal/web/entry_handlers.go) shows one kind at a time, applies optional date bounds and scope, and paginates at 20 rows. Its HTML adapter normalizes member views to `mine`; [`finance.List`](../../backend/internal/finance/service.go) independently rejects unauthorized `all` requests. The [spending categories plan](./20261128_002735_spending_categories.md) established stable category codes and the distinction between `other` and no category.

## Download behavior

- Add **Download CSV** inside `#entries-content` in [`entries.html`](../../backend/web/templates/entries.html), near the filters and available for empty results. Explain that it downloads all matches for the current tab and applied filters. Use a normal link, not an HTMX request. Full-page and HTMX filter responses generate the same link; editing an unapplied form field does not change it. Keep visible keyboard focus and a mobile-friendly touch target.
- Serve `GET /app/{householdID}/entries.csv` through the existing authenticated, household-scoped web routes. Use the session actor and the path household, never the session's last-used household or a query parameter for either. A successful download does not change the last-used household. No `/api/v1` changes, database migration, or third-party integration.
- Accept `type=spending|income` (default `spending`), `scope=mine|all` (default `mine`), and optional inclusive `from` / `to` dates in `YYYY-MM-DD`, using the existing Entries parsing conventions. Blank bounds are open-ended; with neither bound, export all dates. Pagination parameters have no effect and are not generated in the link. Export one kind per file; to get both, download from both tabs.
- `mine` includes only entries attributed to the actor, for admins and members alike. `all` includes all members' entries plus household-wide entries, and requires admin access. Unlike the Entries HTML list, a direct member request for `scope=all` gets `403`, not a silent downgrade; a member's generated link always uses effective `mine` scope. Invalid or inaccessible household paths return `404`, and anonymous requests follow the existing sign-in redirect. Invalid filters, including a reversed range, return `400` for an accessible household.
- A successful response is `200`, `Content-Type: text/csv; charset=utf-8`, and `Content-Disposition: attachment; filename="transactions-<type>-<scope>.csv"` using only validated fixed tokens. Retain `Cache-Control: no-store` from the existing security middleware. No matches produce a header-only download. More than **25,000** matches yields an HTML `422` with no attachment and a message to narrow the date range; never silently truncate. Validation, authorization and server errors likewise carry no attachment. Use the usual Entries error navigation rather than an HTMX redirect to the download URL.

## CSV contract

Comma-delimited UTF-8 with a UTF-8 BOM (for spreadsheet encoding detection), LF record endings, and standard CSV quoting. No metadata preamble, totals, or footer. Header order:

```text
date,type,amount,currency_code,category_code,category,attribution,member_name,description
```

| Field | Value |
| --- | --- |
| `date` | Entry date (`YYYY-MM-DD`), not creation time or a timestamp. |
| `type` | `income` or `spending`. |
| `amount`, `currency_code` | Positive, ungrouped original amount via `Entry.AmountString()` and its original currency code. For example, `1200,JPY` and `1.250,KWD`; use `type` for cash-flow direction. Never convert amounts or suppress a row because a rate is missing. |
| `category_code`, `category` | Categorized spending: stored code and current display label, e.g. `other,Other`. Uncategorized spending: empty code and `Uncategorized` label. Income: both empty. Reuse the category presentation mapper used by Entries. |
| `attribution`, `member_name` | `household` with an empty name for household-wide entries; `member` with the current first and last names joined by a space and trimmed (empty if unavailable) for attributed entries. Use the name even for the exporting user, not `You`. No email addresses or internal IDs. |
| `description` | Stored description or an empty cell. |

Use the Entries sort order: date descending, then creation time descending, then entry ID descending. Those tie-breakers need not be exported. Use Go's `encoding/csv`; do not build rows by joining strings or strip commas, quotes, or embedded line breaks. Before CSV encoding, prefix an apostrophe to `description` or `member_name` if they start with a tab/CR/LF or if the first character after leading Unicode whitespace and format characters is a formula introducer (`=`, `+`, `-`, `@`, or their full-width equivalents). CSV quoting alone does not make spreadsheet text inert. Leave other cells unchanged. Document the protective prefix, that spreadsheet apps may reinterpret data on open or re-save, and that exact text/large amounts should be imported as text when precision matters. This is a spreadsheet view, not a lossless interchange contract. Keep existing column meanings stable; append compatible columns rather than adding a version row.

## Read path and delivery

1. **Finance read.** Add a bounded, unpaginated export read for one entry kind. Share the existing list's filter validation, household/owner predicates, projection and ordering where practical without changing list pagination or the reporting range behavior. Check membership and scope in the service and read rows in the same read-only repeatable-read snapshot. Fetch at most 25,001 rows in one ordered query; fail with a distinct limit error if the extra row exists. Do not loop through list pages or query report conversions. Use the request context; finish the database read before formatting the response. With no route changes yet, the app still builds and existing consumers are unaffected. PostgreSQL tests cover both kinds, mine/all and household-wide visibility, no membership/cross-household access, optional and inclusive dates, order and ties, more than one list page, and the exact limit versus one extra row. Run `mise run format:check`, `mise run lint`, `mise run test`, and `mise run test:integration`.
2. **Web download and format documentation.** Register the protected route, share list filter parsing for kind/scope/dates without sharing the member downgrade, and map service errors to the download contract. Encode the bounded result and check writer errors before committing attachment headers so a database or encoding failure cannot send a partial success; for a response write failure after headers, log the failure without logging financial values or appending HTML to the file. Add the route, column and spreadsheet import notes to the [root README](../../README.md). Unit-test exact header, BOM, line endings, non-ASCII text, CSV quoting, formula-like text (including leading whitespace/control characters and full-width prefixes), and zero-/two-/three-decimal amounts. Server integration tests cover real download headers and content, empty results, both kinds, defaults, inclusive date filters, malformed filters, permission and cross-household failures, and filename/token safety. Test limit error mapping without sending an attachment. Existing UI is unchanged and the route can be exercised directly. Run `mise run format:check`, `mise run lint`, `mise run test`, and `mise run test:integration`.
3. **Entries link.** Wire the new endpoint into Entries and document the user workflow in the README. Test the link on full pages and HTMX-rendered filter updates, including type tabs, admin `all`, member links, date changes, clear filters, pagination, and empty results. Verify the link is a normal navigation and carries no page parameter. Run `mise run format:check`, `mise run format:html:check`, `mise run lint`, `mise run test`, `mise run test:integration`, and `mise run build` (including assets).

Land and verify each slice in its own local commit before starting the next. Use `mise run db:up` for the local PostgreSQL prerequisite if it is not already running. After delivery, run `mise run check:all` and the smoke check below before marking the plan complete.

## Acceptance and smoke check

- With synthetic data spread across two households, two member accounts, and multiple pages, download filtered spending from Entries. Compare row counts and original totals **by currency** against the matching data, not the converted report. Repeat on the Income tab; confirm a date range with no matches produces only the header.
- As an admin, compare mine versus whole household, including a household-wide row. As a member, confirm only personal rows download and a direct `all` request is denied. Change the last-used household in another tab and confirm the original tab's download still targets its path household.
- With HTMX on, apply filters and change tabs before downloading; with JavaScript off, repeat via the same link. Check narrow layout and keyboard focus. Open a synthetic download in Google Sheets and at least one desktop spreadsheet (Excel or LibreOffice); confirm UTF-8 names, quoted multiline descriptions, currency columns, and formula-like cells import as data rather than executing.

## Approval

A request to implement this plan accepts the proposed defaults: applied filters, a single kind per download, and a 25,000-row cap. No separate approval gate is proposed.
