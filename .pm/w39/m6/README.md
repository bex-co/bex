# w39 · m6 — A workspace has an email of its own for its notices, as on Render

**Worker:** worker39 **Goal:** a workspace's Admin chooses where its notices go, in Workspace Settings. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Pin who can edit Render's workspace email, on which plan, and what bex mails there | 30m | — |
| [t002](t002.md) | A workspace stores an email of its own, and every owner read answers it | 60m | t001 |
| [t003](t003.md) | The workspace's notices reach its email | 45m | t001, t002 |
| [t004](t004.md) | Workspace Settings shows and edits the email | 40m | t002 |
| [t005](t005.md) | Render parity | 20m | t002, t003, t004 |
| [t006](t006.md) | Simplify | 15m | t005 |
| [t007](t007.md) | Test coverage | 25m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

## Definition of done

- Workspace Settings has an **Email** row under Name. A caller allowed to edit it changes it, a reload shows it, and leaving it edited asks first.
- REST and GraphQL answer the stored address as the workspace's `email`, and the owner's account email when none is stored.
- Each notice listed in t001 reaches the address once, and no member loses mail.
- The billing email is unaffected.
- `cd lego/backend && go test ./...` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** [w39/002](../done/002.md), found by w39/m4 while reading Render's bundle.
- **Goal linkage:** [ADR008, Render parity first](../../../docs/ADR008-vision.md#render-parity-first): Render has the field and bex does not, with no sign-off for the difference.
- **Expected outcome:** A team sends its notices to a shared mailbox without making that mailbox a member.
- **Why now:** Nothing blocks it, and an unsigned divergence is planned rather than parked.
- **Render parity:** Included: REST and GraphQL answers and the dashboard change.
