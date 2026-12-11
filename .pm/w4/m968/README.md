# w4 · m968 — Each custom-domain row reads and acts as Render's does: DNS and certificate errors named, Verify only when needed, typed removal, and no Remove on the redirect half

**Worker:** worker4 **Goal:** a custom-domain row tells waiting from failing with Render's status words, offers Verify only when it can help, removes a domain only after Render's typed `sudo remove <name>` with its DNS-cleanup advice, and offers no Remove on the auto-added redirecting half **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Render's DNS and certificate status words, from `verificationReason` and `certificateReason` | 1h | — |
| [t002](t002.md) | Verify only when it helps, with Render's tooltips and toasts | 1h15m | t001 |
| [t003](t003.md) | Typed removal, and no Remove on the redirect half | 1h | — |
| [t004](t004.md) | Render parity | 20m | t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 15m | t005, t006 |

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
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) for the dashboard (ledger row [ADR018 § custom domains](../../../docs/ADR018/custom-domains.md)); [ADR005](../../../docs/ADR005-custom-domain.md) records dangling DNS as an accepted risk, which Render's removal advice reduces.
- **Expected outcome:** a customer can tell a domain that is waiting from one that is broken and why, and removes a domain deliberately, reminded to clean up its DNS.
- **Why now:** the backend already computes the failure reasons the rows hide, so this is copy and control work on one component; doing it before m989 avoids two passes over the same rows.
- **Render parity task:** included, because this milestone changes customer-facing dashboard behavior.
