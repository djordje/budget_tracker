Status: Proposed

# Spending categories MVP

No category behavior is implemented yet.

## Context and goal

The [MVP baseline](./20261108_201136_budget_tracker_mvp_plan.md) already records income and spending in separate tables and provides a converted date-range summary. [`0005_incomes_spendings.sql`](../../backend/db/migrations/0005_incomes_spendings.sql) gives entries their amounts, currencies, dates, descriptions, and attribution; [`0009_entry_membership_and_name_limits.sql`](../../backend/db/migrations/0009_entry_membership_and_name_limits.sql) protects membership at the database layer. [`finance`](../../backend/internal/finance/service.go) owns entry rules and shared reads, while [`reporting`](../../backend/internal/reporting/service.go) converts entries in one read-only `REPEATABLE READ` snapshot.

Answer “how much did I spend on groceries, coffee shops, or transportation over this period?” by extending that existing entry flow and summary. Do not infer intent from descriptions or add a separate analytics dashboard.

## Product decisions and scope

- A spending entry has zero or one category, and its whole amount belongs to that category. Description remains optional and independent. There are no splits, tags, overlapping Dining choice, or income categories.
- **Other** is a deliberate final choice meaning that nothing fits. **Uncategorized** means no choice was made. Store Other as `other`; store Uncategorized as SQL `NULL`, never as a seeded pseudo-category. Reports show both, and neither removes an entry from spending totals or counts.
- Existing spending remains Uncategorized. Do not backfill it or create a review queue.
- Use one fixed global catalog. Codes are stable public identifiers. Labels may be corrected only through a later migration; there is no runtime catalog editing.
- A new spending form defaults to Uncategorized, so amount-only capture with the existing date, currency, and attribution defaults still works. Do not add category recents or automatic suggestions in this pass. If finding a category later becomes tedious, revisit the [currency recents pattern](./20261124_223027_household_currency_choices.md) without automatically changing the selection.
- Non-goals are household-specific categories or ordering, automatic classification, category filtering/search, per-category budgets, exports, income categories, parent-category storage, and a new dashboard.

## Proposed launch catalog

The following codes and labels are the seed contract, subject to the approval gate below. The picker and catalog endpoint sort named categories alphabetically by label and pin Other last. The discussion areas are not stored parent categories.

| Area | Code | Label | Boundary |
| --- | --- | --- | --- |
| Food and drink | `groceries` | Groceries | Food and household grocery purchases; mixed receipts use their best overall fit. |
| Food and drink | `coffee_shops` | Coffee shops | Cafés and coffee-shop purchases. |
| Food and drink | `restaurants` | Restaurants | Dine-in restaurants; no additional Dining category. |
| Food and drink | `takeaway_delivery` | Takeaway & delivery | Prepared food collected or delivered. |
| Home and bills | `home_supplies` | Home supplies | Consumables and small household goods. |
| Home and bills | `electronics_appliances` | Electronics & appliances | Durable devices and appliances. |
| Home and bills | `housing` | Housing | Rent, mortgage payments treated as spending, and home repairs. |
| Home and bills | `utilities_communications` | Utilities & communications | Utility, phone, and internet bills. |
| Health and personal | `pharmacy` | Pharmacy | Medicine and pharmacy purchases. |
| Health and personal | `medical_care` | Medical care | Appointments, treatment, and care services. |
| Health and personal | `personal_care` | Personal care | Toiletries, haircuts, and similar personal care. |
| Health and personal | `clothing_footwear` | Clothing & footwear | Clothing and shoes. |
| Getting around | `travel` | Travel | Airfare and lodging; meals on trips still use food categories. |
| Getting around | `transportation` | Transportation | Public transit, fuel, registration, vehicle insurance, and maintenance. |
| Discretionary | `leisure_entertainment` | Leisure & entertainment | Streaming, hobbies, fitness, and sports; no separate subscription or Fitness category now. |
| Discretionary | `gifts_donations` | Gifts & donations | Gifts and charitable donations. |
| Household care | `pets` | Pets | Pet food, supplies, and veterinary care. |
| Household care | `childcare_education` | Childcare & education | Childcare, school, tuition, and education supplies. |
| No fit | `other` | Other | A deliberate choice when no named purpose fits; no description is required. |

**Approval gate:** confirm the 18 named purposes plus Other before seeding. This proposal recommends including Pets and Childcare & education because they are distinct, recurring household expenses that would otherwise make Other a routine catch-all. Fitness & sports remains within Leisure & entertainment. After launch, inspect repeated types of purchases intentionally marked Other where descriptions are available, rather than expanding the catalog based on Other's total value alone.

## Schema and catalog architecture

1. Add `0011_spending_categories.sql`, or renumber it if another migration lands first. Create `spending_categories` with a lowercase snake-case `code text` primary key and a nonblank `label text`. Runtime timestamps are unnecessary because the catalog has no runtime editing. Seed the approved rows with `INSERT … ON CONFLICT (code) DO NOTHING`, following [`0004_currencies.sql`](../../backend/db/migrations/0004_currencies.sql).
2. Add nullable `spendings.category_code text` with no default and a foreign key to the catalog using `ON UPDATE CASCADE ON DELETE RESTRICT`, consistent with existing reference keys. Immutability is a product and migration policy: never repurpose a launched code. Add future categories with new migrations, and never seed `uncategorized`. Leave `incomes` untouched.
3. Do not add a category index in this milestone. Reporting groups rows already returned by the household/date/scope range query in Go, and category filtering is out of scope.
4. Make PostgreSQL the sole runtime source of truth for codes and labels; do not mirror a second catalog in Go constants. Add `finance.SpendingCategory{Code, Label}` plus pool and `Querier`-based catalog reads. Return categories in the shared display order. Service writes validate codes against this catalog.
5. Add only `CategoryCode *string` to `finance.Entry`; resolve labels through a catalog map in HTML adapters rather than embedding labels in every entry. Spending get, list, create/update returns, and report-range reads must all retain the code. Keep one safe scanning contract: spending projections select `e.category_code`, while income projections select `NULL::text AS category_code`, so no income query references a nonexistent column.
6. Represent update intent explicitly in the service. A plain `*string` is insufficient for JSON PATCH: use a small optional-field representation that distinguishes omitted, explicit null/clear, and set. Omission must never clear an existing category. The service rejects any explicit category assignment or clearing operation for income, independently of the adapters.

## Reporting contract

Extend the existing summary loop rather than running a second aggregation query. Read the catalog through the same transaction so entries, rates, currencies, options, and labels share one snapshot. Create a spending bucket before conversion, count every entry in it, and accumulate the exact same already-converted minor units used for the spending total. Missing-rate entries increment their bucket's missing count even when no entry in that bucket converts. Conversion and bucket-total overflow abort the report as they do for the existing total; do not perform a second rounding step.

Add `Summary.SpendingCategories`, emitted as an array with these fields:

| Field | Meaning |
| --- | --- |
| `category_code` | Stable code, or JSON `null` only for Uncategorized. |
| `label` | Catalog label, or `Uncategorized` for the null bucket. |
| `amount_minor`, `amount` | Successfully converted spending in the summary display currency and precision. |
| `entry_count` | All spending entries in the bucket, including entries missing rates. |
| `included_entry_count` | Entries converted into `amount_minor`. |
| `missing_entry_count` | Entries omitted from the converted amount because a rate is missing. |
| `complete` | `missing_entry_count == 0`; false distinguishes an all-missing bucket from genuine zero spending. |

Omit unused categories and return `[]` for an empty range. Order present named categories by the shared catalog order, then Uncategorized last. For every report, bucket amounts sum to `spending_minor`; bucket entry, included, and missing counts reconcile with the spending-only portions of the summary. Income remains in the overall totals and missing-rate behavior but never appears in this breakdown.

### Worked example

A report in RSD contains Groceries 12.00, Other 5.00, and one Uncategorized USD spending with no exchange rate. Known spending is 17.00, not 0.00 and not a complete 17.00. The relevant JSON is:

```json
{
  "spending_minor": 1700,
  "spending": "17.00",
  "entry_count": 3,
  "included_entry_count": 2,
  "missing_entry_count": 1,
  "complete": false,
  "spending_categories": [
    {
      "category_code": "groceries",
      "label": "Groceries",
      "amount_minor": 1200,
      "amount": "12.00",
      "entry_count": 1,
      "included_entry_count": 1,
      "missing_entry_count": 0,
      "complete": true
    },
    {
      "category_code": "other",
      "label": "Other",
      "amount_minor": 500,
      "amount": "5.00",
      "entry_count": 1,
      "included_entry_count": 1,
      "missing_entry_count": 0,
      "complete": true
    },
    {
      "category_code": null,
      "label": "Uncategorized",
      "amount_minor": 0,
      "amount": "0.00",
      "entry_count": 1,
      "included_entry_count": 0,
      "missing_entry_count": 1,
      "complete": false
    }
  ]
}
```

The summary still includes the USD → RSD missing-rate detail. The Uncategorized row's zero means “no amount could be converted,” as shown by its counts and `complete: false`; it must not be presented as zero actual spending.

## JSON entry and catalog contract

Expose `GET /api/v1/spending-categories`. It requires authentication but no active household because the catalog is global. Its response is:

```json
{
  "spending_categories": [
    {"code": "childcare_education", "label": "Childcare & education"},
    {"code": "groceries", "label": "Groceries"},
    {"code": "other", "label": "Other"}
  ]
}
```

The example is abbreviated; the real response contains the full approved catalog in display order. Clients must tolerate additive categories and unknown codes in responses.

Every spending response additively includes `category_code`, including `"category_code": null` for legacy and otherwise Uncategorized entries. Do not add `category_label`; clients resolve labels from the catalog. Income response shapes remain unchanged.

| Request input | Spending create | Spending PATCH |
| --- | --- | --- |
| Field omitted | Store NULL | Preserve the current category, including an already categorized entry |
| `category_code: null` | Store NULL | Clear to NULL |
| Known code string | Set that category | Set that category |
| Unknown code | `422 validation_failed` on `category_code` | Same |
| Blank or whitespace-only string | `422 validation_failed` on `category_code`; do not silently convert it to NULL | Same |
| Non-string, non-null value | Existing `400 invalid_request` decode error | Same |

Codes are exact lowercase identifiers; surrounding whitespace and case variants are unknown codes rather than input to normalize. Any `category_code` key on an income create or PATCH, even with a null value, retains the existing unknown-field `400 invalid_request` behavior. Income HTML forms do not submit the field. Document the endpoint, fields, matrix, and report contract in the root [`README.md`](../../README.md).

## HTML behavior

- Add an optional spending-only select with a visible empty-value **Uncategorized** choice and explicit **Other**. New forms select Uncategorized; edit forms select the stored value. Submitting the empty HTML choice on create stores NULL and on update clears the category, unlike an omitted JSON PATCH field.
- Preserve the submitted category on full-page and HTMX validation errors. Unknown submitted codes return a category field error without discarding other form values. Income forms and their requests remain unchanged.
- Load labels through the shared catalog and show the category on spending list rows, including explicit Other and Uncategorized states. Long labels must wrap within the compact mobile layout rather than truncating their meaning or overflowing the row.
- Render the labeled breakdown on the existing report below the overall totals. Each incomplete row shows its converted amount and included/total entry count; an all-missing row says that no amount could be converted instead of presenting a bare zero. Retain the existing summary-level missing-rate alert. An empty range shows an empty-breakdown message, not a list of zero-valued categories.

## Delivery milestones

Deliver these slices in order, with each commit buildable and accompanied by its relevant tests.

1. **Compatible migration.** Implement the schema, seed, nullable FK, and no-index decision above. Using `testdb.NewWithMigrations` and the version-pinned fixture pattern from [migration 0009](./20261126_214417_migration_0009_rollback_fixture.md), start at the preceding schema, insert legacy spending, and apply the new migration. Verify its category is NULL and financial data is unchanged, a new insert omitting the column still works, and an unknown code violates the FK. This is a forward-compatibility test, not a fictitious down-migration test.
2. **Finance queries and service.** Add catalog reads and the explicit update tri-state, then thread the nullable code through spending create, update, get, list, and report-range projections without changing income SQL or behavior. Integration tests cover round trips, clearing Other, description-only edits preserving a category, invalid codes, member ownership, admin household-wide edits, cross-household denial, and income get/list/create/update regressions.
3. **Reporting service.** Aggregate buckets in the existing snapshot and conversion loop. Table-driven tests cover Other versus NULL, mixed currencies, rounding reconciliation, all-missing and partially missing buckets, overflow, date boundaries, empty ranges, deterministic order, and income exclusion. Confirm `mine` excludes household-wide spending and admin/all reports neither leak across households nor change existing totals.
4. **JSON API.** Add the catalog route, additive spending field, tri-state PATCH decoding, and summary rows. Test legacy payloads, every matrix row against an already categorized entry where relevant, income field rejection including null, deterministic empty/nonempty arrays, and the worked example. Update the root API documentation in the same slice.
5. **HTML and smoke check.** Add the picker, list labels, and accessible report breakdown for full-page and HTMX paths. Test default Uncategorized, explicit Other, clearing on edit, validation preservation, long-label mobile-safe markup, amount-only spending, and unchanged income forms. Manually record a coffee purchase, one untouched entry, and one Other entry; verify all three buckets, then reclassify the untouched entry and confirm only the distribution changes. Include an all-missing-rate bucket in the smoke check.

Run the relevant `mise` checks per slice and `mise run check:all` with local PostgreSQL for final validation. Update this plan in place when the catalog is approved, decisions change, or milestones complete.

## Open questions

- Approve the exact code/label table, especially the proposed inclusion of Pets and Childcare & education and the Travel, Housing, and Leisure boundaries. No technical contract is intentionally left for ad hoc implementation decisions.
