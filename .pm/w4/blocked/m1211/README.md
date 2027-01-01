# w4 · m1211 — Every workspace downloads bex's GDPR data processing agreement from Compliance and Documents, in the text the user approved

**Worker:** worker4 **Goal:** a customer who needs a data processing agreement (DPA) with bex gets it from the dashboard on any plan, as on Render, and what it promises is what bex does. **Status:** blocked (t001 to t005 done; the user reads the draft and answers, t006)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The facts behind the DPA, read from the code and production: who processes customers' data for bex, which data, how long, how it is deleted and protected — **DONE** | 25m | — |
| [t002](done/t002.md) | The draft and its review sheet, both outside git — **DONE** | 25m | t001 |
| [t003](done/t003.md) | The API lists the documents and hands one out, with one audit event per download; the list ships empty — **DONE** | 25m | — |
| [t004](done/t004.md) | `/documents` in the dashboard, in eight languages; nothing links to it while the list is empty — **DONE** | 30m | t003 |
| [t005](done/t005.md) | The ledgers say what bex offers and what it does not: no audit reports, signed off — **DONE** | 15m | — |
| [t006](t006.md) | **Gate: the user reads the whole draft and approves that version** | 10m | t002, t004, t005 |
| [t007](t007.md) | The approved file is published, byte for byte | 15m | t006 |
| [t008](t008.md) | Live: a Hobby workspace downloads the approved version | 20m | t007 |
| [t009](t009.md) | Render parity | 15m | t008 |
| [t010](t010.md) | Simplify | 10m | t009 |
| [t011](t011.md) | Test coverage | 15m | t009 |
| [t012](t012.md) | Closeout | 10m | t011 |

About 3h35m of a worker's own time. The user's reading, the ship gates and the wait for a deploy come on top.

## The gate: nothing of the draft is public before the user approves it

A DPA binds bex legally. Only the user can accept it, and a worker's text is not legal advice. **This repository is public, so a commit publishes, and so does a pull request, a branch, an issue or a CI log.** Until t006 is cleared:

- **The draft, its review sheet and t001's fact sheet stay out of git,** in a folder of this checkout that git ignores. Check each file with `git check-ignore -v <file>`. Not under `.pm/`, `dashboard/` or `lego/`: a local image build copies what lies there.
- **No sentence of the draft goes into** the board, an ADR, a commit message, a test, a fixture or a screenshot. The board says which step is done and names the draft's version, its page count and its SHA-256, no more.
- **The worker's report tells the user where the files lie,** with the full path. The board cannot: the pre-push hook refuses a push that names a path of the private folder.
- **The page has no download,** and nothing in the dashboard links to it (t004).
- **An approval counts for one version,** the one whose SHA-256 the user was given. Any later change, a new subprocessor included, is a new version and asks again.

**No page and no text may say or imply that bex has a SOC 2, SOC 3 or ISO 27001 report, or is about to get one.** The user decided that on 2026-12-31. It holds for the DPA too (see the first finding).

## Definition of done

1. The user has read the whole DPA and approved it in writing. The approval on this board names the version and its SHA-256.
2. A Hobby workspace's member opens **Help › Compliance and documents**, lands on `/documents`, and downloads the DPA. The file's SHA-256 is the approved one. The same holds on every plan, without an upgrade and without a non-disclosure agreement.
3. Each download adds one `DocumentDownloadEvent` to the workspace's audit log, with the person who did it.
4. The page reads in all eight dashboard languages and lists only what bex has. A search of the page, its messages and the DPA finds no claim of an audit report or a certificate.
5. Each subprocessor, period and security measure in the published version was read from the code, production or the provider's own terms, on a date the fact sheet gives.
6. ADR018's Compliance and Documents row says that the DPA is offered and that the audit reports are a signed-off divergence. `dashboard-routes.md`, ADR030 § 9 and the other ledgers of t005 and t007 agree with it.

## The user's decision (2026-12-31, `/unblock w4` D7)

The record, in Chinese, is in [w4/746](../../done/746.md). In short:

- Every workspace can download bex's GDPR DPA from a compliance documents page in the dashboard.
- bex has no SOC 3, SOC 2 Type 2 or ISO 27001 report. The page claims none, now or soon. ADR018 records that difference from Render as signed off.
- The text starts from [Common Paper's standard DPA](https://commonpaper.com/standards/data-processing-agreement/) (CC BY 4.0, with the attribution kept), with the cover page filled in.
- The user reviews the full text before it is published.

## Findings from triage (2027-01-01, `46e9f30b8d`)

- **Common Paper's standard terms claim audits that bex does not have.** The current version is [1.2](https://commonpaper.com/standards/data-processing-agreement/1.2/). Its § 5.2 has the customer acknowledge that the provider "is regularly audited … by independent third-party auditors", and it offers a summary of their report. Incorporated unchanged, the DPA would say what the user has forbidden. Common Paper asks for changes to its terms on the cover page, so the cover page has to replace § 5.2, and its Security Policy field must tick no certificate.
- **The standard terms promise things that someone has to do.** At least 10 business days' written notice before a new subprocessor, with 30 days to object (§ 2.6); a written agreement with each subprocessor that carries the same duties (§ 2.6); notice of a security incident within 72 hours (§ 4); deletion when the agreement ends (§ 7). t002 names who or what does each in bex, and puts what nobody does to the user.
- **A download alone concludes nothing.** The standard terms start when both sides sign or accept (§ 10). Render's [Terms](https://render.com/terms) make [its DPA](https://render.com/dpa) part of every customer's agreement, so a Render customer signs nothing. bex.co's Terms name no DPA, and bex.co is built from a private repository where a worker may push only with the user's permission ([w10/065](../../../w10/blocked/065.md)). So the draft has to work on the day it is published without a change to bex.co, and Render's way is a question for the user.
- **Render's list has three columns:** entity, purpose, country ([render.com/security](https://render.com/security) § Subprocessors). Common Paper asks for the same three.
- **Render's page,** read without signing in from its dashboard bundle (`Documents-CCiO9J5j.js`): title "Compliance and Documents", a short introduction, a **Documents** section of cards (name, date, description, a **View document** button that opens the file in a new tab) and a **Compliance** section that holds only HIPAA. It calls `documents(ownerId)` and `documentDownloadURL(ownerId, documentId)`. A failure reads "We weren’t able to load this document. Try again?". A person without the permission `viewDocuments` gets Render's no-access page; neither the bundle nor Render's [roles page](https://render.com/docs/team-members) says which roles have it.
- **Not covered by the decision:** Render also gives Pro and higher its security policy, under a non-disclosure agreement. The user decided about the DPA and the audit reports only, so t002 asks about it.
- **Help menu:** Render puts **Compliance and documents** after the divider, above Contact support. Its search shortcut of that name goes to `/documents` ([search-shortcuts.md](../../../../docs/render-artifacts/search-shortcuts.md)). bex has neither.
- **Cloudflare already carries bex's own hosts, and not customers' sites** (corrected 2027-01-01 by w4/m1211/t001; the triage said DNS only). `dashboard`, `api`, `auth`, `oauth` and `oidc` on `bex.co` answer through Cloudflare's proxy. `*.onbex.co` and customers' own domains answer from Hetzner. Tell them apart by address (`dig`), not by header: bex's own edge also answers `server: cloudflare` and a `cf-ray`, as a Render app does. [w4/m1210](../m1210/README.md), parked on the user's answers, would put it in front of static sites, where it would process visitors' data. What changes on 2027-01-15 is Cloudflare's [Self-Serve Subscription Agreement](https://www.cloudflare.com/terms-update/), which brings in [Cloudflare's own DPA](https://www.cloudflare.com/cloudflare-customer-dpa/) (version 6.4 of 2026-04-03 when read). So:
  - The draft describes Cloudflare as it is used on the day of the draft. It does not say that static sites go through it until they do.
  - A sentence that rests on Cloudflare's agreement is read again on or after 2027-01-15 before it is published.
  - Once the DPA is out, w4/m1210 may switch its first customer's site only after the new version is approved and the notice period for a new subprocessor is over. t007 writes that into w4/m1210.
- **An open decision changes one period:** [w6/524](../../../w6/blocked/524.md) asks the user how long an audit row keeps a person's address. The draft states what runs on its day.

## Source + Goal linkage

- **Source:** [w4/746](../../done/746.md), promoted on 2027-01-01 by `/loopx w4` under the user's decision of 2026-12-31. The note came from w4/m688/t002, a full read of Render's [certifications-compliance](https://render.com/docs/certifications-compliance) page on 2026-11-27.
- **Render:** "All workspaces can access" the GDPR DPA on the dashboard's Compliance and Documents page, which the help menu opens.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). ADR018's Compliance and Documents row reads ✖ on GraphQL and the dashboard.
- **Expected outcome:** a company that may not use a host without a DPA can use bex, and gets the document by itself.
- **Why now:** the user decided it. Each new provider that touches customers' data makes the list harder to write afterwards, and w4/m1210 is about to add one.
- **Render parity task included:** GraphQL, the audit log and the dashboard change. Render has no documents in its REST API or MCP server, so bex adds none there.
