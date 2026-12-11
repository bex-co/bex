# w4 · m989 — Adding and finding custom domains works as on Render: a two-step Add with a redirect preview, both records of a pair shown together, and search, sort and pages

**Worker:** worker4 **Goal:** the Add Custom Domain flow is Render's two steps with a live preview of the pair it will create and a Verify on the DNS step, a pair's DNS details list both records, and a service's domain list has Render's search, sort and page sizes **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | A two-step Add dialog with Render's labels and a live redirect preview | 1h15m | — |
| [t002](t002.md) | The DNS step verifies in place, and a pair's DNS details list both records | 1h | t001 |
| [t003](t003.md) | Search, sort and pages for the domain list | 1h15m | — |
| [t004](t004.md) | Render parity | 20m | t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 30m | t004 |
| [t007](t007.md) | Closeout | 15m | t005, t006 |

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
- **Goal linkage:** [Render parity first](../../../docs/ADR008-vision.md#render-parity-first) for the dashboard (ledger row [ADR018 § custom domains](../../../docs/ADR018/custom-domains.md); pairing rules in [ADR005](../../../docs/ADR005-custom-domain.md)).
- **Expected outcome:** a customer sees which pair an add will create before creating it, verifies without leaving the flow, and finds a domain quickly on a service with many.
- **Why now:** m968 rewrites the same component's rows; doing the Add flow and the list right after keeps the component consistent and the copy in one pass of the locales.
- **Render parity task:** included, because this milestone changes customer-facing dashboard behavior.
