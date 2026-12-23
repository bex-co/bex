# w39 · m6 — A workspace has an email of its own for its notices, as on Render

**Worker:** worker39 **Goal:** a workspace's Admin chooses where its notices go, in Workspace Settings. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin who can edit Render's workspace email, on which plan, and what bex mails there — **DONE** | 30m | — |
| [t002](done/t002.md) | A workspace stores an email of its own, and every owner read answers it — **DONE** | 60m | t001 |
| [t003](done/t003.md) | The workspace's notices reach its email — **DONE** | 45m | t001, t002 |
| [t004](done/t004.md) | Workspace Settings shows and edits the email — **DONE** | 40m | t002 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t002, t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 25m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

## Definition of done

- Workspace Settings has an **Email** row under Name. A caller allowed to edit it changes it, a reload shows it, and leaving it edited asks first.
- REST and GraphQL answer the stored address as the workspace's `email`, and the owner's account email when none is stored.
- Each notice listed in t001 reaches the address once, and no member loses mail.
- The billing email is unaffected.
- `cd lego/backend && go test ./...` and `cd dashboard && yarn lint && yarn test` pass.

## Source + Goal linkage

- **Source:** [w39/002](../002.md), found by w39/m4 while reading Render's bundle.
- **Goal linkage:** [ADR008, Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): Render has the field and bex does not, with no sign-off for the difference.
- **Expected outcome:** A team sends its notices to a shared mailbox without making that mailbox a member.
- **Why now:** Nothing blocks it, and an unsigned divergence is planned rather than parked.
- **Render parity:** Included: REST and GraphQL answers and the dashboard change.

## Results (2026-12-23)

- **The rule** is recorded in [workspace-lifecycle.md](../../../../docs/render-artifacts/workspace-lifecycle.md#workspace-email), each part marked proven or default. The "read-only on Hobby" claim described Render accounts with no team, which bex does not have, so Admins edit it on every plan.
- **Who bex mails.** The address gets notices only while an active bex account has verified it with Kratos (`core.WorkspaceNoticeEmail`, checked at each send). A mailed confirmation code was built and taken out before shipping: `#AUTH-UPSTREAM` forbids a verification flow beside Kratos's. Looking an account up by its email was checked against the Kratos v26.2.0 image, for an account that signs in only with Google too.
- **What that leaves open.** Someone who has a bex account can be named by a workspace they do not know. Asking that person first needs the user's decision on `#AUTH-UPSTREAM`; the divergence is in [ADR018](../../../../docs/ADR018/identity-workspaces-account.md).
- **Definition of done, by test:**
  - the row, its save, failure, permission and reload: `workspace-email-field.test.tsx`; leaving it edited: `unsaved-fields.test.tsx`;
  - REST, GraphQL, the `?email=` filter, refusals and the untouched billing email: `TestWorkspaceEmailOnEverySurfaceE2E`, `TestAWorkspaceEmailAnswersEveryOwnerRead`, `TestSetWorkspaceEmailRefusals`;
  - each notice once: `TestABillingNoticeReachesTheWorkspaceEmailOnce`, `TestAFailedDeployReachesTheWorkspaceEmailOnce`, `TestAnAlertIsQueuedForTheWorkspaceEmailOnce`, `TestAlertEmailsReachTheWorkspaceEmail`, `TestFailureNoticesReachTheWorkspaceEmail`;
  - verification: `TestAddressVerified`; account deletion: `TestPGWorkspaceEmail`.
- No mail was sent to a real address: every test uses a recording mailer.
