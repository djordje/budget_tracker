---
name: implementation-plan
description: Write or substantially revise implementation plans in docs/plans, turning product decisions, reviews, and code inspection into scoped contracts and buildable, tested delivery milestones. Use when asked to create, write, consolidate, or rework a feature or architecture plan.
---

# Implementation plan

Write a plan a future session can implement without chat history. Two implementers should agree on observable behavior without having to choose the same helper names. For a small status, milestone, or validation update, use `docs/plans/README.md` directly.

## 1. Establish context

Read `AGENTS.md`, `docs/plans/README.md`, related plans, and supplied reviews. Follow the plans README for naming, status, and index updates. Revise living plans in place. A follow-up links back to the completed plan without changing it; supersession is for explicit replacements.

Inspect the relevant implementation and tests. Reconcile review findings against the repository rather than copying them into the plan. Distinguish observed behavior, confirmed decisions, proposals, and open questions. When a product choice is unresolved, recommend an option, explain why, and identify what needs approval. State whether a request to implement the plan accepts the recommendation or whether separate confirmation is required before a named slice.

## 2. Define the change

Start with the problem, the smallest useful outcome, and explicit non-goals. Describe how the change fits the existing workflow. Specify each consequential choice once, with an observable way to verify it. Use only the prompts that apply:

- **Persistence:** Identify schema changes, constraints, the source of truth for shared data, and behavior for legacy rows. Name the expected migration (subject to renumbering) and how to test it against existing data. Justify new indexes with actual queries.
- **Services and permissions:** Put rules shared by HTML and JSON in the service. Specify who can act on which resources, including household and ownership boundaries. Identify shared reads or projections at risk and data that must come from the same transaction.
- **API:** Specify routes, access, fields, stable identifiers, ordering, and compatibility for existing clients. If field presence matters, use a small matrix: for example, distinguish omitted from explicit `null` on PATCH and say which inputs preserve, clear, set, or reject a value. Distinguish decode errors from field validation errors when clients can observe the difference.
- **Reports and money:** Define grouping, order, empty results, and how totals reconcile. Distinguish genuine zero from missing or unconvertible data. Use a small worked example to pin down rate dates, rounding, or partial results where they matter.
- **HTML:** Specify visible defaults, minimum required input, and how optional values are cleared. Preserve submitted values on full-page and HTMX validation errors. Address permission-dependent controls, mobile layout, and accessible error states where affected.

## 3. Slice delivery

Order commits by dependency: for a full-stack change, compatible migration → queries → service → API and contract docs → UI. Skip unaffected layers. For each slice, state what it delivers, why the application still works, and which tests and documentation land **with that behavior**. Give the command or observable check that verifies each commit slice before the next begins. List final-only checks separately.

Choose tests for the risk: real PostgreSQL for migrations and transactions where practical, table-driven cases for arithmetic and boundaries, ownership and cross-household cases for access, and HTML (full-page and HTMX) and JSON against the same service. A final smoke check complements those tests; it does not replace them.

## 4. Validate and hand off

Give observable acceptance criteria for the goal and relevant regression cases. Verify planned commands against `mise.toml`; write “run” rather than “passed” unless the check actually ran. A proposed plan is not evidence of implementation or approval.

Reread the plan as its next implementer: which observable choice could still go two ways? Resolve it from evidence or flag the decision. Check examples against the contracts, verify relative links and index status, and review the diff for whitespace and unintended changes. Application tests are not required for planning-only edits.

Return the plan path, major decisions, and any remaining approval gates.
