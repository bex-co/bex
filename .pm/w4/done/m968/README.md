# w4 · m968 — Each custom-domain row reads and acts as Render's does: DNS and certificate errors named, Verify only when needed, typed removal, and no Remove on the redirect half

**Worker:** worker4 **Goal:** a custom-domain row tells waiting from failing with Render's status words, offers Verify only when it can help, removes a domain only after Render's typed `sudo remove <name>` with its DNS-cleanup advice, and offers no Remove on the auto-added redirecting half **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Render's DNS and certificate status words, from `verificationReason` and `certificateReason` — **DONE** | 1h | — |
| [t002](done/t002.md) | Verify only when it helps, with Render's tooltips and toasts — **DONE** | 1h15m | t001 |
| [t003](done/t003.md) | Typed removal, and no Remove on the redirect half — **DONE** | 1h | — |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | t005, t006 |

7 tasks, 275m (4h35m).

## Definition of done

- A domain with a leftover AAAA record, or a CAA record that refuses the issuer, shows "Verification Error" or "Certificate Error" in its row instead of "Pending"; a domain still waiting shows "Waiting for DNS" / "Waiting for Verification"; a failed list load shows Render's "We're sorry, we weren't able to load custom domains…".
- The Verify / Retry Verification control appears only on a row that is unverified or whose certificate failed, with Render's tooltips and toasts, and a failed verify opens the DNS dialog.
- A row whose `redirectForName` is set has no Remove item; removing any other row needs the typed `sudo remove <name>` and shows Render's state-dependent body and its advice to remove the domain's DNS records.
- Component tests cover each point, in all eight locales.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 4 (custom domains, as Render's [custom-domains](https://render.com/docs/custom-domains) and [blueprint-spec](https://render.com/docs/blueprint-spec) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle `index-DPzq91A4.js` (fetched signed out 2026-12-09) show; three read-only research agents, each claim re-checked by hand at `origin/main` `2420f36a7e` and the citations below re-checked at `717563c18a` before filing; deduplicated with `scripts/pm-search.py`, including w33's custom-domain items filed 2026-12-09), filed by `/pm them to w4`.
  - Render's bundle: DNS words "Waiting for DNS / Verified / Verification Error / Unknown", certificate words "Waiting for Verification / Certificate Pending / Certificate Issued / Certificate Error", toasts "Verified …", "Certificate refresh requested for …", "We weren't able to verify … Try again?", the load error "weren't able to load custom domains", and the removal dialog `title: "Remove Custom Domain"`, `sudoCommand = "sudo remove " + name`, "Are you sure you want to remove this domain?" and "For security reasons, we recommend that you also remove any DNS records for this domain that point to Render".
  - bex: `dashboard/src/features/services/components/custom-domains-section.tsx`: `StatusBadge` (`:590`) and `CertificateStatusBadge` (`:648`) show only Pending, Verified and Active, though the API already returns `verificationReason` and `certificateReason`; the DNS panel's Re-check (`:524`) is always shown; every row has a Delete `PermissionMenuItem` (`:349`) and a plain `ConfirmDialog` (`:360`).
  - The API keeps deleting a redirect half on its own (w33/023 asks for the user's sign-off on that rule); only the dashboard hides the item, as Render's does.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) for the dashboard (ledger row [ADR018 § custom domains](../../../../docs/ADR018/custom-domains.md)); [ADR005](../../../../docs/ADR005-custom-domain.md) records dangling DNS as an accepted risk, which Render's removal advice reduces.
- **Expected outcome:** a customer can tell a domain that is waiting from one that is broken and why, and removes a domain deliberately, reminded to clean up its DNS.
- **Why now:** the backend already computes the failure reasons the rows hide, so this is copy and control work on one component; doing it before m989 avoids two passes over the same rows.
- **Render parity task:** included, because this milestone changes customer-facing dashboard behavior.

## Render parity (t004, 2026-12-11)

Compared at `origin/main` with Render's dashboard bundle (entry `index-DLMllpdv.js`, read signed out 2026-12-11; the strings the filing cited from `index-DPzq91A4.js` are all still there). Recorded on [ADR018 § custom domains](../../../../docs/ADR018/custom-domains.md), row "Custom Domains section: status words, Verify, DNS details and removal".

- **Status words, matched.** Render's `G2e` (Verified Status: `verified`, else `error` once a check ran from the page, else `pending`) and `K2e` (Certificate Status: `issued`, `error` on an `upstreamError`, `pending`, `waiting` while DNS is unverified) map onto bex's fields in `lib/custom-domain-status.ts`. bex adds `verificationReason` to the DNS error and reads `certificateReason` for the certificate error (cert-manager's progress messages stay pending); both reasons are the badges' tooltips. Render's "Unknown" shows only while its separate certificate read loads, which bex has no equivalent of.
- **Verify, matched.** Shown when `!verified || certificateError` and only to a role that may run it; tooltip and accessible name "Verify", "Retry Verification", "Verifying..." (bex's name also names the domain, w4/540). Toasts as Render's `u4e`: "Verified <name>", "Certificate refresh requested for <name>", nothing when still unverified, "We weren't able to verify <name>. Try again?" / "… refresh the certificate for …" (bex adds bex-api's reason beneath). A check that leaves the domain unverified opens its DNS details unless they are open; one that verifies it closes them.
- **DNS details, matched.** "View DNS details" opens Render's `E2e`: title by state, the `C2e`/`w2e` notices with the AAAA and CAA instructions, Close and Verify / Retry Verification while a check can help. The records themselves are bex's (w5/m10); a pair's two records together and the Add flow's two steps are w4/m989's.
- **Removal, matched.** No "Remove domain" on a row with `redirectForName`; Render's `p2e` dialog: "Remove Custom Domain", `sudo remove <name>`, the body for `verifying` / `issuing-certificate` / `ready`, and the DNS advice. bex adds the line naming the redirecting half bex-api removes with it.
- **Load error, matched.** Render's sentence.
- **Drift, filed as [w4/848](../../done/848.md):** "contact support" is plain text and the docs links have no anchors, and a redirecting half's partner is a line under the name instead of Render's tag.

Verified by dashboard component, hook and lib tests (dev-4 down, no live walk).
