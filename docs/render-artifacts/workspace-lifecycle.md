# Render workspace lifecycle — live dashboard capture (settings · rename · delete)

Captured **2026-07-11** live from `dashboard.render.com` against a real authenticated session, driving two workspaces of that account with the Playwright MCP (their ids and names are left out; "Example Person's Workspace" stands for the second's name):

- **The first** is on the **Professional** (paid) plan.
- **The second** is on the **Hobby (legacy)** (free) plan.

This closes the gap `w6/m1/t001` left open (it was marked done without producing this file) and is the verbatim source `w6/m3`'s danger-zone/rename UX is reconciled against in `w6/m5/t002`. Screenshots: `.playwright-mcp/render-workspace-settings-general.png` (General settings), `.playwright-mcp/render-workspace-delete-modal.png` (delete confirmation modal). Supersedes the earlier docs-only guesses in [`../../.pm/w6/RESEARCH-workspaces.md`](../../.pm/w6/done/RESEARCH-workspaces.md) open question 1 ("delete/rename semantics unverified").

> **Vocabulary.** Render says **workspace** in the UI; the id prefix is `tea-` (team). Same entity bex models as `workspace`. See [`owners-api.md`](owners-api.md).

## Where the settings live

Workspace settings are at `/w/<tea-id>/settings` (page title _"Workspace settings"_). The top-left workspace dropdown (the switcher) also links **Billing** (`/w/<id>/billing`) and **Workspace settings** directly. The settings page header shows the workspace name as an `<h1>`, a plan badge linking to `/billing/update-plan`, and **Workspace ID: `tea-…`** with a **Copy** button.

Section order on the settings page (both plans, identical): **General · Team Members · Build Pipeline · Overlapping Deploy Policy · Workflows · Container Registry Credentials · Security · HIPAA Compliance · Audit Logs · Documents**. The **General** section holds the lifecycle-relevant fields.

## Rename — inline editable field, not a "rename" form

Rename is **not** a labelled "Rename" button next to a text box. In **General**, the **Name** field renders as read-only text with a small **pencil/Edit** affordance. The sequence is:

1. Click the pencil next to **Name** → the value becomes an editable textbox and two buttons appear inline: **Cancel** and **Save changes**.
2. Edit the text, click **Save changes** (or **Cancel** to abort — no-op).

There is no separate confirmation step and no character/DNS-label constraint surfaced in the UI — Render names are freeform (e.g. "Example Person's Workspace" contains spaces, capitals, and an apostrophe). The same inline-pencil pattern is reused for the **Email** ("Email address for workspace updates, such as system notifications") and **Avatar** fields in the same section.

### Workspace email

Read on 2026-12-23 from Render's public bundle (`WorkspaceSettings-CmjyiqGv.js`, `TeamPlanCard-zMYN3Crz.js`, `user-_FYWlSsJ.js`) for w39/002:

- **Order and copy.** General lists Name, **Email**, Avatar, then Plan. Email's help reads "Email address for workspace updates, such as system notifications." A failed save says "We're sorry. We weren't able to update the team's email. Refresh and try again?"
- **Write.** `updateTeamProfile(id: String!, profileInput: TeamProfileInput!)`, sent with `name`, `email` and `billingEmail`: the workspace email and the billing email are separate fields.
- **Who edits.** The row follows the server's `updateTeamEmail` permission.
- **What is sent there** beyond that help text is not stated in the bundle or in Render's notification docs.

The rule bex follows (w39/m6, 2026-12-23), from the same bundle, [render.com/docs/notifications](https://render.com/docs/notifications) and [render.com/docs/team-members](https://render.com/docs/team-members), read again that day:

| Question | Answer | Basis |
| --- | --- | --- |
| Who edits it? | Admins. The docs give "organizational settings" to Admin alone; a Billing member edits "Billing settings only". | default: the docs do not name the email |
| May a Hobby workspace? | Yes. The row has no plan check. The read-only Email w39/002 described belongs to an account with no team: there the page draws "My Workspace" with "This workspace is connected to your account email". Every bex workspace is a team (`tea-`). | the client: proven. The server's rule for a Hobby team: default |
| What does a workspace that set none answer? | Its owner's current account email. | default: as bex did before |
| Does Render verify the address? | The client has no such step: a save calls `updateTeamProfile`, and nothing in the bundle names a pending or unverified workspace email. Whether the server mails an unverified one is not known. | the client: proven. The server: unknown |
| When does bex mail it? | While the account that verified the address with Kratos is a member of the workspace, checked at each send (members only since 2026-12-24). A typo, a stranger with no account and a bex user who never joined are never mailed, and a member who leaves stops getting them. bex sends no code or link of its own: [`#AUTH-UPSTREAM`](../../.pm/DO_NOT_DO.md) forbids a verification flow beside Kratos's. So a shared mailbox joins as a member first. | bex's own rule |

The notices it gets, once each, beside everyone who already does (all defaults, since Render names no list):

- billing and usage: grace, suspension and recovery, Free instance hours, build minutes, included bandwidth, Free database expiry;
- failures: a failed deploy, an unhealthy service, a failed cron run or image pull, a failed Blueprint sync, a crash-loop suspension, disk usage. The workspace's and the service's notification settings apply; a member's own preference does not;
- a webhook that keeps failing or was disabled, also when its creator is no longer an Admin.

Not sent there: invites, two-factor reminders and automation results, which are addressed to one person.

## Delete — Hobby/free workspaces only, `sudo`-phrase confirmation

**Key finding: the "Delete Workspace" control is plan-gated.** It is **absent** from the General section (and from Billing) on the **Professional** workspace — a paid/primary workspace shows no delete affordance anywhere in Settings or Billing. On the **Hobby** workspace, a **Delete Workspace** button appears at the **bottom of the General section** (below the Documents section content, as the last control in `<main>`).

**Superseded 2026-12-14 (w10/074): the button is always drawn and disabled with a reason.** Render's dashboard bundle (the `WorkspaceSettings` chunk mapped from `index-DIMk472h.js`, read as text) makes **Delete Workspace** the page's last section for every caller. Its button (`kind: critical`, `data-testid="e2e-workspace-delete"`) is disabled with a tooltip in three cases, checked in this order:

1. The caller lacks the `deleteTeam` permission: the permission's `noPermissionMessage`, which comes from Render's server and is not in the bundle.
2. The workspace is its organization's primary: "You can’t delete your primary organization workspace. Please downgrade first."
3. The caller has one workspace (`workspacesForUser`) and it is on `TIER1` (Hobby): "You can’t delete your only workspace. If you are looking to delete your account, please visit your account settings."

A caller's only workspace on a paid plan can be deleted. bex's Workspace Settings follows this since w10/074 (`delete-workspace-card.tsx`): the danger zone and its rail link show for every caller, and the field and the button are disabled with these sentences. bex words the permission case "Only workspace admins can delete this workspace.", in the shape of Render's documented "Only workspace admins can set the workspace image." ([avatars.md](avatars.md)).

Clicking it opens a modal. Captured **verbatim**:

> **Delete Workspace**
>
> This will delete all of your workspace's resources and data! All services, datastores, and environment groups will be lost. Any unbilled charges will be processed at the end of the current billing period.
>
> Are you sure you want to delete this workspace?
>
> Type **`sudo delete workspace Example Person's Workspace`** below to confirm.

- **Confirmation field label:** _"Sudo Command"_ (a single text input, initially empty).
- **The phrase to type is `sudo delete workspace <workspace name>`** — the literal string `sudo delete workspace ` **prefixed to the workspace's own name**, not the bare name. This is the notable deviation from a plain type-the-name guard.
- **Modal buttons:** **Delete Workspace** (destructive, disabled until the phrase matches) and **Cancel**.
- **Stated resource consequences (verbatim):** _all services, datastores, and environment groups will be lost_; _any unbilled charges will be processed at the end of the current billing period_.
- **No grace period, no soft-delete, no "type DELETE"** wording — deletion is immediate on confirm. (Not confirmed live — the modal was cancelled; the copy states no grace period and offers no undo.)
- **No ownership-transfer option** anywhere in the settings/delete surface. Render has no "transfer workspace to another user" flow on this page; the only member action is the Team Members list (invite/role), gated to Pro+ for >1 member.

## Plan display (secondary observation)

The **Plan** row in General shows the plan name + tagline + an **Update Plan** link to `/billing/update-plan`:

- Professional workspace: _"Professional — For small teams and early-stage startups."_
- Hobby workspace: _"Hobby (legacy) — For hobbyists and students."_

Both carry a banner: _"We're updating our pricing on August 1, 2026."_ and an "Opt-in early / New plans, zero seat fees" nudge — the 2026-04-23 plan transition (`RESEARCH-workspaces.md` finding 1) is still mid-rollout: legacy plan names ("Professional", "Hobby (legacy)") are what the live dashboard renders today. bex clones the **new** lineup (Hobby / Pro / Scale / Enterprise), which is correct forward-looking parity — the live legacy labels are transitional.

## Switcher (secondary observation, confirms `RESEARCH-workspaces.md` findings 2–3)

The top-left dropdown is a `listbox` labelled by the current workspace. Contents, in order: **Billing**, **Workspace settings**, a **`Switch Workspace`** group listing the account's other workspaces (each with its plan as a sub-label, e.g. "Example Person's Workspace — hobby"), then **New Workspace** (`/new/workspace`). Switching is a direct click on the target workspace; **+ New Workspace** routes to the creation flow.

Where a switch lands, read 2026-12-24 from Render's public dashboard bundle (entry `index-D8BgFBVb.js`, `ShellWorkspaceSwitcher`; not walked live): picking a workspace selects it and opens `/`, from every page except `/blueprint/new`, which stays open for the new workspace. bex lands in the same places. It leaves through `/w/<tea-id>`, which selects the workspace on arrival, so a page with an unsaved edit asks first and Keep editing keeps the workspace as well as the edit.

## Parity implications for bex (feed into `w6/m5/t002`)

| Render (captured live) | bex today (`w6/m3`) | Verdict |
| --- | --- | --- |
| Rename = inline pencil → textbox + **Cancel** / **Save changes** | The same: the saved name read-only until the pencil, then **Cancel** / **Save changes**; the Email row too | **Match** since w22/162 (2026-12-29). |
| Delete confirm phrase = **`sudo delete workspace <name>`** | Type the **bare workspace name** | **Real drift** — bex's guard is weaker/different copy. Reconcile in t002. |
| Delete consequence copy names **services, datastores, environment groups** | Generic "danger zone" description | Copy drift — align wording in t002. |
| Delete only on **Hobby/free**; hidden on paid (superseded: always drawn, disabled for a non-admin, an org's primary, and an only Hobby workspace) | Since w10/074, the same three disabled reasons; before it, Delete only for a caller with another workspace | **Match** since w10/074 (2026-12-14). |
| Names are **freeform** (spaces, caps, apostrophes) | Freeform display name since **w3-routine/m246** (2026-10-30); a DNS-label slug remains as a bex-extension key | **Closed.** The old reason ("bex names become App-CR names") was stale: CR names use the workspace id. |
| **No** ownership transfer, **no** grace period | No transfer, immediate delete | Match. |
