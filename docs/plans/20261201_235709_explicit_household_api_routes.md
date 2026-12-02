Status: Complete

# Explicit household URLs for the finance API

A client authenticated in households A and B should be able to list and create spendings in A even if its last page visit was in B, or it has never opened a household page. On `main` (`0f15a56`), `backend/internal/httpapi` takes the household from the session for both list and create on incomes, spendings and exchange rates. The report summary accepts a `household_id` query parameter but falls back to the same preference. In contrast, existing item routes already take an unambiguous resource ID and authorize against the item's stored household.

## Route contract

**Nest household collections, not individual items.** A collection needs a household before it can be listed or added to. An existing item needs only its kind and ID to locate it; knowing the ID does not grant access. The distinction applies to GET as well: a list GET is nested, an item GET stays flat.

| Methods | Path under `/api/v1` | Change |
| --- | --- | --- |
| GET, POST | `/households/{householdID}/incomes`, `/households/{householdID}/spendings`, `/households/{householdID}/exchange-rates` | Move list and create; use the path UUID only. |
| GET | `/households/{householdID}/reports/summary` | Move the household aggregate; retain `from`, `to`, `currency`, `scope`. |
| GET, PATCH, DELETE | `/incomes/{entryID}`, `/spendings/{entryID}` | Unchanged. Authorize against the stored household and ownership. |
| PATCH, DELETE | `/exchange-rates/{rateID}` | Unchanged. No new rate detail GET. |

- A successful nested POST returns `201` with the existing **top-level** item `Location`, e.g. `/api/v1/spendings/42`. Preserve response bodies, statuses, decimal-string item IDs, list filters and pagination. No changes to money, rates, reporting calculations, attribution or category semantics.
- On the new routes reject a `household_id` or `householdId` query key (even equal or empty) with `400 invalid_request`; neither is a create body field (use the existing strict decoder). Do not accept a client-supplied actor. Do not introduce nested item aliases or require a household parameter on item calls.
- Use the existing authentication and CSRF protections. Parse the household UUID in the adapter; pass it and the authenticated actor to the existing list/create/report services. Preserve service-layer membership and role checks. With otherwise valid input, a malformed, missing-in-DB or inaccessible path household returns `404`, never a fallback. On item routes preserve existing not-found and permission responses. A user who belongs only to A cannot read or change a B item by ID. An admin's ability to view another member's personal entry does not grant edit rights; keep the [entry permissions](../decisions/0006-entry-attribution-and-visibility.md) and member access to rate management.
- Keep household discovery/creation and existing household administration routes unchanged. Currencies and spending categories are global dictionaries; their authenticated top-level GETs are unchanged.
- **Compatibility:** retire only the former flat list/create and report URLs. With valid auth/CSRF these return `404` without redirects or writes, including the old report path with an explicit query selector. Existing item links continue to work. Update the [public route reference](../../README.md), examples, test helpers and smoke callers with each route family. POST moves have no affected consumers per the owner; document the GET path changes for readers. No private branch merge, importer changes or bulk endpoint.

## Session and browser behavior

Keep `sessions.active_household_id` for the [HTML landing behavior](./20261122_190603_mobile_first_ui.md): `/app` redirects to the last accessible household, a deterministic accessible fallback, or onboarding. Preserve preference updates on full-page navigation, household creation and invitation acceptance. Finance and report API requests must neither select their target from this preference nor update it. No migration or backfill.

Keep [opaque, revocable HttpOnly sessions](../decisions/0005-authentication-session-and-csrf.md). Neither a JWT nor `GET /api/v1/session` is needed for routing. The server already knows the actor, and `GET /api/v1/households` lists available targets. If a client needs its own user ID for a different purpose, such as a receipt key before the first write, address that independently rather than exposing navigation state.

HTML and HTMX already target `/app/{householdID}/…` and call the shared services, not the JSON endpoints. Keep their URLs, membership and item-to-URL-household checks, form actions, fragment validation and redirects. An HTML form addressed to A with a B item ID must still fail even for a member of both. This change does not require new item-service signatures or moving browser forms to JSON.

## Delivery and validation

Each numbered slice is a buildable commit with its README updates and relevant unit and PostgreSQL integration tests. For each run `mise run format:check`, `mise run lint`, `mise run test` and `mise run test:integration` before committing. No schema, query-layer or UI redesign slice is needed.

1. **Income and spending collections.** Switch the shared list/create handlers and route registrations, update category and MVP smoke callers, and replace the test requiring an active household. With one session test both kinds with a nil preference and with B remembered: create in A, assert household and owner, read back via the flat `Location`, and verify B's list is unchanged. Cover invalid/nonmember paths, redundant selectors, authentication, CSRF and retired collections. Exercise the unchanged flat item GET/PATCH/DELETE as owner, nonmember and admin of another user's personal entry. Keep the HTML two-tab regression; add a mixed JSON/browser case proving a JSON write to A leaves `/app` pointing to B.
2. **Exchange-rate collection.** Move list/create only. Verify independent A/B lists and creates for the same currency pair and date, with no session selection required. Check unchanged flat `Location`, member PATCH/DELETE by ID, denied mutations by a nonmember with no row change, CSRF failure and removal of the flat collection. Retain HTML/HTMX scoped rate checks.
3. **Report summary.** Replace optional query/session selection with the nested report route and remove the now-unused API session-scope helper. Compare summaries in two households with distinct data and include an empty result. Assert the old URL fails with and without its former selector, the new URL rejects conflicting selectors, and membership is enforced. Verify household discovery and global catalogs still work without any selected household.

**Final acceptance:** run `mise run check:all` with PostgreSQL. With `mise run dev` and disposable households, authenticate, discover A/B, create a monthly rate and spending in A without visiting a household page, follow the spending's flat `Location`, and confirm B's lists/report do not change. Visit B and submit an A form: verify its plain/HTMX error and success destinations stay in A. Keep the existing two-tab, mismatched item, fallback and onboarding tests passing. Record actual results before marking complete.

A request to implement accepts the collection/report cutover described above. No token, session endpoint or item-route redesign is part of that approval.

## Delivery record

Delivered on `avoid-infering-household` after a prerequisite fix:

- `cccb5f9` makes path UUIDs canonical in both adapters, so a wrapped or braced
  value is a missing resource instead of the real one. It predates this plan, so
  the slices below were written against strict parsing.
- `0a7e29d` entry collections, `0ba4353` exchange-rate collection, `1f79653` report
  XX
  the remaining families on their previous behavior.
- The first slice also parses the query once per nested request and returns the
  filters it validated, so a handler reads exactly what that guard checked
  instead of calling `url.Query()` again and silently dropping decode errors.
  That is why the malformed-query rejection belongs there.
- No migration, model, query or UI change was needed.

Every step was revalidated on the re-cut history. For each slice
`mise run format:check`, `mise run format:html:check`, `mise run lint`,
`mise run test` and `mise run test:integration` passed against that slice's
tree, the tracked pre-commit hook re-ran formatting, lint and unit tests on
each staged tree, and each commit builds and vets on its own. `mise run
check:all` passed on the final tree.

Final smoke on a disposable PostgreSQL database with the built server:

- Registered, listed households with none selected, then created A and B
  through `/api/v1/households`; the session preference ended on B.
- Without opening any household page, created a monthly EUR/RSD rate and an RSD
  spending in A. The spending returned `Location: /api/v1/spendings/1` and that
  flat read-back returned the entry.
- A's spendings list held the entry and B's stayed empty. A's summary reported
  spending 1234 and one complete entry; B's reported zero entries.
- `/app` still redirected to B after the JSON writes and after plain and HTMX
  A-form submissions. A-form validation failure and success stayed in A (422,
  then 303 and 204 redirects to A).
- Rejections: retired `/api/v1/spendings` and `/api/v1/reports/summary` 404, a
  redundant `household_id` 400, a malformed query string 400 (previously
  dropped silently), and `not-a-uuid`, `x<uuid>x`, `{<uuid>}`, a wrapped
  invitation ID or a wrapped HTML page 404. Canonical IDs and paginated list
  filters behave as before.
