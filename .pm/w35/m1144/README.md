# w35 · m1144 — A failed IP allowlist read never shows as an empty list or saves over the hidden rules

**Worker:** worker35 **Goal:** when a Key Value or Postgres IP allowlist cannot be read, the dashboard says so and refuses edits, instead of claiming there are no rules. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Key Value Networking tells an unread allowlist from an empty one, and keeps the last good list when a poll fails | 35m | — |
| [t002](t002.md) | Postgres Access Control does the same | 30m | t001 |
| [t003](t003.md) | Overlapping Deploy Policy says it could not be read instead of showing Wait | 20m | — |
| [t004](t004.md) | Render parity | 20m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 25m | t004 |
| [t007](t007.md) | Closeout | 10m | t005, t006 |

## Finding

Checked on `main` at `38461cfae0`, 2026-12-21, by rendering both panels and the policy card with a real Apollo client and failing their reads.

- A failed read becomes `[]`. The Key Value and Postgres panels then say there are no IP rules and that saving an empty list blocks external connections, while the store may be open to everyone.
- The editor still works. Adding one rule and saving sends only that rule, and the mutation replaces the whole list, so rules the page never showed are lost and working clients can be cut off. The replacement was read in the server's code, not run against a live store.
- A failed 25 s poll blanks a list that had loaded, until the next good poll.
- Overlapping Deploy Policy shows Wait selected and locked after a failed read, whatever is saved.
- How often this happens is not known. Transport, 5xx and 429 read failures are tried three times; GraphQL errors are not retried (`dashboard/src/common/apollo/retry-link.ts`).

## Definition of done

- With the allowlist read failing, the Key Value Networking and Postgres Access Control sections show an error with a retry, never the empty text, and offer nothing that can save.
- A failed poll after a good read keeps the rules and any unsaved draft on screen.
- A list that is really empty still reads as empty and can be edited.
- With the policy read failing, Overlapping Deploy Policy selects neither option and offers a retry.
- Tests with a real Apollo client prove each of these and fail against the old code. `yarn lint && yarn test` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for dashboard quality improvement` (2026-12-21, item 4), reshaped by an independent check that found the allowlist case. Filed at the user's request 2026-12-22.
- **Goal linkage:** the dashboard is the human surface of the Render alternative (`docs/ADR008-vision.md`), and it must state a store's network exposure correctly.
- **Expected outcome:** nobody is told an open store is blocked, or loses allowlist rules they could not see.
- **Why now:** [w4/m315](../../w4/done/m315/README.md) fixed the same false text for the loading state, calling it wrong in the unsafe direction, and left the failed state. Saving from that state can cut off working clients.
- **Render parity:** included. The change is on customer-facing cards, though no REST, GraphQL or MCP surface changes.
