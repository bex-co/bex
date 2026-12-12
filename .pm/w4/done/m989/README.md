# w4 · m989 — Adding and finding custom domains works as on Render: a two-step Add with a redirect preview, both records of a pair shown together, and search, sort and pages

**Worker:** worker4 **Goal:** the Add Custom Domain flow is Render's two steps with a live preview of the pair it will create and a Verify on the DNS step, a pair's DNS details list both records, and a service's domain list has Render's search, sort and page sizes **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A two-step Add dialog with Render's labels and a live redirect preview — **DONE** | 1h15m | — |
| [t002](done/t002.md) | The DNS step verifies in place, and a pair's DNS details list both records — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Search, sort and pages for the domain list — **DONE** | 1h15m | — |
| [t004](done/t004.md) | Render parity — **DONE** | 20m | t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 30m | t004 |
| [t007](done/t007.md) | Closeout — **DONE** | 15m | t005, t006 |

7 tasks, 290m (4h50m).

## Definition of done

- Typing `www.example.com` in the Add dialog shows "bex will redirect example.com to www.example.com" before submit (and the mirror for an apex name); the dialog's steps are "Choose domain name" then "Add DNS records", with Render's field label and validation messages.
- The DNS step offers Close and Verify / Retry Verification and says the page can be returned to at any time; "View DNS details" on a paired domain lists both records with Render's "…we need you to add these two … records.".
- With 100 domains on a service, "Search domains" filters the list (with "No domains match your search." and "Reset search"), columns sort, sorting by name ignores a leading `www.` so a pair sits together, and pages of 25, 50 and 100 work; a service with no domains shows only the Add button.
- Component tests cover each point, in all eight locales.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w4` 2026-12-10, item 5 (custom domains, as Render's [custom-domains](https://render.com/docs/custom-domains) and [blueprint-spec](https://render.com/docs/blueprint-spec) pages, the pinned OpenAPI `lego/backend/internal/api/openapi/render-public-api-1.json` and Render's public dashboard bundle `index-DPzq91A4.js` (fetched signed out 2026-12-09) show; three read-only research agents, each claim re-checked by hand at `origin/main` `2420f36a7e` and the citations below re-checked at `717563c18a` before filing; deduplicated with `scripts/pm-search.py`, including w33's custom-domain items filed 2026-12-09), filed by `/pm them to w4`.
  - Render's bundle: stepper titles "Choose domain name" and "Add DNS records", the redirect preview ("Render will … redirect"), "You can return to this page at any time", the pair copy "we need you to add these two … records.", "Search domains", "No domains match your search.", "Reset search", and the sort key `replace(/^www\./, "")`.
  - bex: `dashboard/src/features/services/components/custom-domains-section.tsx:146-180` (an empty-state panel, then a plain table in server order) and `:743-835` (a one-step Add dialog with no preview that ends on "Done").
  - The API list's filters and paging are w33/022; the dashboard reads the full list from GraphQL `customDomains` (at most 100 per service), so search, sort and paging here are client-side.
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first) for the dashboard (ledger row [ADR018 § custom domains](../../../../docs/ADR018/custom-domains.md); pairing rules in [ADR005](../../../../docs/ADR005-custom-domain.md)).
- **Expected outcome:** a customer sees which pair an add will create before creating it, verifies without leaving the flow, and finds a domain quickly on a service with many.
- **Why now:** m968 rewrites the same component's rows; doing the Add flow and the list right after keeps the component consistent and the copy in one pass of the locales.
- **Render parity task:** included, because this milestone changes customer-facing dashboard behavior.

## Render parity (t004, 2026-12-11)

Compared at `origin/main` with Render's dashboard bundle `index-DPzq91A4.js` (fetched signed out 2026-12-09, re-read 2026-12-11; its entry is now `index-CyDLP_q0.js`, which still carries "Search domains"). Recorded on [ADR018 § custom domains](../../../../docs/ADR018/custom-domains.md), row "Custom Domains section: Add flow, a pair's records, search, sort and pages".

- **Add dialog, matched.** Render's `tSe`: "Add Custom Domain", "Verify a new domain for your service.", the stepper "Choose domain name" (active) / "Add DNS records", the field "Domain name" (placeholder `www.example.com`), yup's "Required" and "Must be a valid domain name", and `$xe`'s preview debounced 500 ms, "Render will redirect <from> to <to>" with "redirect" linked, for `^(?!www)label.label$` and `^www.label.label$`; Cancel and Add Domain. bex says bex, and its root pattern skips only a `www.` label, so `wwwexample.com` previews too. Like Render's, nothing previews for `example.co.uk`, which bex-api pairs.
- **The DNS step, matched.** Render's add `onSuccess` dispatches `VIEW_DNS_DETAILS` for the typed name, opening `_Se`: the same title, the stepper ("Domain setup progress") with the first step completed until the domain is verified, Close and Verify / Retry Verification, and "You can return to this page at any time to complete the verification process." while DNS waits. bex opens its `DnsDetailsDialog` the same way.
- **A pair's records, matched but for one word.** Render's `rCe`: a `www.` name directly under its apex, or an apex whose `www.` redirects to it, is the `root` kind; the redirecting apex of a `www`-canonical pair is `apexOnly`. `uSe` lists `www` then the root, each under its name, under "To verify your root domain and www subdomain, we need you to add these two CNAME records." ("We've verified … using these two …" once verified), and `VERIFY_DOMAINS_IN_VIEW` checks the root, then `www`. bex follows all of it, and says "DNS records": its apex record is the ALIAS row with the A fallback (w5/m10), not a CNAME with Render's ANAME/ALIAS/A note.
- **List, matched.** Render's `zSe`: "Search domains", "No domains match your search." with "Reset search", Name / Verified Status / Certificate Status sortable (Name ascending first, its value `name.replace(/^www\./, "")`, a status by its value as text), and `datatablePagination` with 25 first, sizes 25 / 50 / 100 trimmed to the first covering the count, the bar only past 25 rows, and the first page again on a new search, sort, page size or row count. Its `PaginationBar` reads "Items to show per page", "N per page", "start – end of total items", "Current page", "Page N", "Previous page", "Next page". With no domains Render renders no list, only the Add button.
- **Unverified:** Render's search matcher sits in a `utils` chunk its dashboard does not serve signed out; bex matches any part of the name, in any case.
- **Drift, filed as [w4/849](../../849.md):** Render's Add Custom Domain button sits under the list, where bex's is in the card header (w4/m967's refusal and usage line with it), and its preview's "redirect" links the docs' pairing section.

Verified by dashboard component and lib tests (dev-4 down, no live walk).
