Status: Proposed

# LLM-assisted spending categorization

## Goal

Help users categorize spending faster without giving a model control over their entries. Budget Tracker already lets users choose one category or leave spending Uncategorized; descriptions are optional and income has no categories. Preserve those behaviors and reuse the [existing spending category catalog](./20261128_002735_spending_categories.md). This work-in-progress plan records product goals and decisions to revisit, not an implementation specification.

## Proposed first experience

Start with an explicit **Suggest categories** action for existing Uncategorized spending. Recommend a small batch of the user's own entries with descriptions, rather than suggestions on every entry form or household-wide automation. Batching is worth keeping only if review is faster than categorizing manually. An eligible entry isn't sent just because it is visible or selected for another action.

The feature would be opt-in and bring-your-own-key (BYOK): users choose to configure access to a supported LLM provider and are told what text is sent and that their provider may bill them. Users without a key, or who don't want to use a provider, keep the same manual workflow. No background processing, automatic category assignment, overwrite of existing categories, or income categorization in the first version.

## Product guardrails

- A suggestion is a current catalog category or **no suggestion**. **Other** remains a deliberate choice, not the fallback for ambiguity. Users can accept, change, or skip suggestions before anything is written. If an entry is categorized or no longer editable before confirmation, don't overwrite it or bypass the normal permission check.
- Use only the minimum description text needed, with category guidance. Don't send amounts, dates, member or household information, or unrelated entries. Descriptions can themselves contain sensitive information; disclose what leaves the app before the first request. Don't log keys, raw descriptions, or provider payloads. Turning the feature off must stop new requests; storage and removal of provider credentials need a design before any implementation.
- Missing or unhelpful descriptions, invalid model output, timeouts, and provider errors must leave entries unchanged and manual categorization available. Enforce the existing household and ownership rules when selecting entries and again when applying changes; model output is not authority to change anything.

## Discovery milestones and decision gates

1. **Establish whether suggestions help.** Compare manual categorization, repeated-description grouping, and model assistance on synthetic or explicitly approved examples. Measure review time, suggestion coverage, corrections, and where the model should abstain. Proceed only if assistance saves meaningful time without a costly correction burden; agree on the threshold before the trial.
2. **Choose the first workflow and privacy boundary.** Sketch selection, the data-sharing notice, review, and opt-out. Decide provider scope, how users can see and limit usage, what happens with a partial provider response, and whether keys are session-only or retained. Review credential handling and provider retention before authorizing a prototype that sends user data.
3. **Specify a buildable slice if discovery supports it.** Write down the provider and credential contract, eligible entries, review and apply behavior, and failure states before starting implementation. Acceptance should show that suggestions are useful against the manual baseline, no categories change without consent, a later edit isn't overwritten, unauthorized entries never leave the app, and entry creation works unchanged without a provider.

Open questions: Should the first release target batches or a single spending entry? Is one provider enough to validate demand? Is grouping repeated descriptions useful without an LLM? What review time, error rate, and per-run cost would make the feature worthwhile?
