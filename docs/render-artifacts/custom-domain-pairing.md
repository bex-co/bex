# Capture — Render's www↔apex auto-pairing on custom-domain add/delete (w6/m23 t001)

**Captured:** 2026-07-14 (pairing semantics from Render's public docs), extended 2026-07-15 with live HTTPS probes against public Render-routed custom domains, and rechecked 2026-08-28 against Render's current custom-domain guide, Blueprint reference, and delete API reference. The live probes pin the previously unresolved status/path/query/TLS behavior in both directions without requiring access to a tenant's Render account.

## Live redirect evidence (2026-07-15)

Both probes used a deliberately nonexistent path and a percent-encoded query so the edge redirect could not be confused with application routing. `curl` performed normal certificate verification (no `-k`).

### Apex canonical: `www` redirects to apex

`www.autocentriromanord.com` is a live CNAME to `base44.onrender.com`; the apex is the serving canonical host.

```console
$ dig +short CNAME www.autocentriromanord.com
base44.onrender.com.

$ curl -sS -o /dev/null -D - 'https://www.autocentriromanord.com/m30-probe/path?alpha=one%20two&beta=3'
HTTP/2 301
location: https://autocentriromanord.com/m30-probe/path?alpha=one%20two&beta=3
server: cloudflare
```

The redirecting host's certificate was valid and hostname-specific: subject/SAN `www.autocentriromanord.com`, Google Trust Services `WE1`, valid 2026-06-18 through 2026-09-16.

### `www` canonical: apex redirects to `www`

`3sigma.it` and `www.3sigma.it` both resolve to Render's documented custom-domain load-balancer address `216.24.57.1`; the canonical response carries Render's `rndr-id` header.

```console
$ curl -sS -o /dev/null -D - 'https://3sigma.it/m30-probe/path?alpha=one%20two&beta=3'
HTTP/2 301
location: https://www.3sigma.it/m30-probe/path?alpha=one%20two&beta=3
server: cloudflare

$ curl -sS -o /dev/null -D - 'https://www.3sigma.it/m30-probe/path?alpha=one%20two&beta=3'
HTTP/2 404
rndr-id: a98c968b-b2e7-4535
server: cloudflare
```

The canonical returned 404 only because the probe path was intentionally nonexistent. The redirecting apex's certificate was valid and hostname-specific: subject/SAN `3sigma.it`, Google Trust Services `WE1`, valid 2026-06-17 through 2026-09-15.

### Pinned redirect contract

- Status is **301 Moved Permanently** in both directions for `GET` and `HEAD`, and **307 Temporary Redirect** for every other method (2026-12-11, below).
- Plain HTTP takes two hops: first to `https` on the same host, then to the canonical host. HTTPS takes one.
- `Location` switches only the hostname, forces `https`, names the host in lower case, drops any port, and preserves the path and query byte-for-byte (including percent encoding and parameter order).
- The redirecting sibling terminates valid TLS before returning the 301; it therefore needs its own certificate just like the canonical host.

## The redirecting half's full answer (2026-12-11, w4/m966)

Read-only `curl` from outside both edges, with the probe path `/m966-probe/path?alpha=one%20two&beta=3`. `3sigma.it`, the www-canonical pair above, no longer reaches Render: on 2026-12-11 it answered `308` with `server: Vercel`. The www-canonical capture below is a static site found through its public `render.yaml`, which declares only its `www` host, with its apex on `216.24.57.1`. Its name is withheld because the board is public. The apex-canonical pair is `www.autocentriromanord.com`, whose canonical answers `x-render-origin-server: uvicorn`, a web service.

### Render

| Request to the redirecting half | Web service (apex canonical) | Static site (www canonical) |
| --- | --- | --- |
| `GET http://` | `301` to `https://` on the **same host**; Go's `http.Redirect` HTML body; `Content-Type: text/html; charset=utf-8`; `cf-cache-status: DYNAMIC` | the same `301` and body, `vary: accept-encoding`, and the static-site redirect's stored copy: `MISS`, then `HIT` with an `Age`, `BYPASS` with a query; since 2026-12-26 every static site's plain-HTTP `301` reads `BYPASS` with no `Age` ([edge-headers.md](edge-headers.md#every-answers-cf-cache-status-w4m703), w8-routine/539) |
| `HEAD http://` | `301` to the same host, the same `Content-Type`, no body | the same, as the `GET`; the first of a path names the body's `Content-Length` ([edge-headers.md](edge-headers.md#a-redirects-content-length-to-a-head-w8-routine556), 2026-12-29) |
| `POST`/`PUT http://` | `307` to the same host, `Content-Length: 0`, no `Content-Type`, `DYNAMIC` | the same (`PUT` adds `vary: accept-encoding`) |
| `GET https://` | `301` to the **canonical host**, Go's body, `DYNAMIC` | the same `301` and body, `cf-cache-status: BYPASS` with or without a query, `vary: accept-encoding` |
| `HEAD https://` | `301`, the `Content-Type`, no body, `DYNAMIC` | `301`, `BYPASS`, `vary: accept-encoding`; the first of a path names the body's `Content-Length`, as over `http://` |
| `POST`/`PUT`/`OPTIONS`/`DELETE https://` | `307`, no body, `DYNAMIC` | `307`, no body, `DYNAMIC` (`PUT` adds `vary: accept-encoding`) |
| `Host: WWW.AutoCentriRomanord.COM` | `http`: `301` to `https://www.autocentriromanord.com/…`, in lower case; `https`: `301` to the canonical host | `https`: `301` to the canonical host |
| `Host: …:443` (https), `Host: …:80` (http) | the port is dropped; the same hops. Any other port is dropped on the `https://` hop and kept on the `http://` one, `:443` too (2026-12-30, [edge-headers.md](edge-headers.md#a-requests-host-w8-routine573)) | — |
| `/a%2Fb/c;d?x=%zz&y=1+2&&z` | kept byte for byte | — |

Every redirect carries `server: cloudflare` and a `cf-ray`, and none carries `rndr-id`. The order of its fields, and the lower-case `location` of the `https://` hop, are in [edge-headers.md § A redirect's `Vary`](edge-headers.md#a-redirects-vary-w8-routine549). Render's unpaired HTTP→HTTPS redirect also names the host in lower case: `Host: HTTPBIN.OnRender.COM` on `http://httpbin.onrender.com/headers?Q=1` answered `301` to `https://httpbin.onrender.com/headers?Q=1`.

### bex

Before w4/m966 the redirecting half was Traefik's `redirectRegex` with `permanent: true`. It took plain HTTP to the canonical host in one hop, and answered `HEAD` and every other method with `308`. Its answer carried the sanitizer's `Rndr-Id` and no `cf-cache-status`. Now the redirect Ingress's chain is the inbound IP allowlists, then the edge plugin's redirect for every sibling (`hostRedirectsSpec`, `redirectHosts`, with `staticSite` for a static site). The `redirectRegex` stayed behind it as a fallback for an edge pod on the older plugin until every edge pod mounted the new one, and it remains only where `BEX_HTTPS_REDIRECT=false` (w4/846, 2026-12-11).

`TestHostRedirectOnTheDeployedTraefik` (`lego/operator/internal/controller/host_redirect_traefik_test.go`, `BEX_TRAEFIK_INTEGRATION=1`, Docker) runs that chain in the deployed Traefik release, `v3.7.17`, behind the production entrypoint sanitizer, on 2026-12-11, and again without the fallback (w4/846):

| Request to `www.example.com` (canonical `example.com`) | bex |
| --- | --- |
| `GET`/`HEAD http://` | `301` to `https://www.example.com/…`, Go's body on `GET`, `Content-Type: text/html; charset=utf-8`, `DYNAMIC`, a `cf-ray`, `server: cloudflare`, no `rndr-id` |
| `POST http://` | `307` to the same host, no body, no `Content-Type` |
| `GET`/`HEAD https://` | `301` to `https://example.com/…`, the same answer |
| `POST`/`PUT`/`OPTIONS https://` | `307` to the canonical host, no body |
| `Host: WWW.Example.COM` | `http`: `301` to `https://www.example.com/…`; `https`: `301` to the canonical host |
| `Host: www.example.com:443` | `301` to the canonical host |
| `/m966/a%20b/c;d?x=%zz&y=1+2&&z` | kept byte for byte |
| static site | `https`: `301` reading `BYPASS` twice, `vary: accept-encoding`; `http`: `MISS`, then `HIT`, and `BYPASS` twice since w8-routine/539 (2026-12-27) |
| the redirect turned off (`BEX_HTTPS_REDIRECT=false`) | `http` and `https`: the `redirectRegex`'s `301` to the canonical host in one hop, never the app |
| a caller an inbound IP rule refuses | `403` on `http` and `https`, before any redirect |

The two matrices match, including a static site's `PUT` `307`, which alone adds `vary: accept-encoding`, with or without a body (w4/845).

### bex on production (2026-12-29, w4/846)

A pair bex owns, `bexdns.com` (canonical) and `www.bexdns.com` (redirecting), on a Free web service in `bex-canary`, deleted afterwards with its DNS records. The three edge pods ran the tenant edge build's `bex.42` index and mounted the plugin ConfigMap `traefik.values.yaml` names, `bex-client-ip-headers-plugin-dbdbk2ggdg`. The redirect Ingress chained the inbound IP allowlist, then `<app>-host-redirects` alone, with no `redirectRegex`. Both hosts verified about two minutes after their records were published, and each had a Let's Encrypt certificate of its own within 40 seconds more.

The probes above went to `www.bexdns.com` and, within the same minute, to Render's apex-canonical pair:

| Request to `www.bexdns.com` | bex on production |
| --- | --- |
| `GET`/`HEAD http://` | `301` to `https://www.bexdns.com/…`, Go's body on `GET`, `Content-Type: text/html; charset=utf-8`, `DYNAMIC`, a `cf-ray`, `server: cloudflare`, no `rndr-id` |
| `POST`/`PUT`/`OPTIONS`/`DELETE http://` | `307` to the same host, `Content-Length: 0`, no `Content-Type`, `DYNAMIC` |
| `GET`/`HEAD https://` | `301` to `https://bexdns.com/…`, the same answer; also over HTTP/1.1 |
| `POST`/`PUT`/`OPTIONS`/`DELETE https://` | `307` to the canonical host, `content-length: 0`, no `content-type`, `DYNAMIC` |
| `Host: WWW.BexDNS.COM` | `http`: `301` to `https://www.bexdns.com/…`; `https`: `301` to the canonical host, with `:443` too |
| `Host: …:443` (https), `Host: …:80` (http) | the port is dropped; the same hops |
| `/a%2Fb/c;d?x=%zz&y=1+2&&z` | kept byte for byte |

Every answer has Render's status, body, fields and field order. The one difference is Render's `alt-svc: h3=":443"; ma=86400`, a signed-off one ([ADR018 deploys](../ADR018/deploys.md), w8-routine/211). Followed from `http://www.bexdns.com`, the two hops end at the app's `200` on `bexdns.com` with the path and query intact. A static site's pair was not probed on production; `TestHostRedirectOnTheDeployedTraefik` covers it.

## What Render does

### Add apex (`example.com`)

Render's docs: "If you add a root domain (e.g., `example.org`), Render automatically adds the corresponding www subdomain and redirects it to the root domain." So:

- `example.com` is added as given (serves the app).
- `www.example.com` is **auto-added** as a second custom domain on the same service.
- `www.example.com` **redirects to** `example.com` with 301, preserving path and query; it is not a second independently-serving host.

### Add www (`www.example.com`)

Symmetric: "If you add a www subdomain (e.g., `www.example.org`), Render automatically adds the corresponding root domain and redirects it to the www subdomain."

- `www.example.com` is added as given (serves the app).
- `example.com` is **auto-added**.
- `example.com` **redirects to** `www.example.com`.

**Rule:** whichever half the tenant explicitly adds becomes the "canonical" (serving) host; the other half is auto-added and redirects to the canonical one. Direction is not configurable after the fact — it's fixed by which half was added first.

### Delete semantics — still undocumented

Render's public docs and Blueprint reference say which half is automatically added and which direction it redirects. The current delete API reference only says it deletes the named custom domain and returns `204`; none says whether deleting one member cascades the generated sibling. Rechecked 2026-12-31. Rather than invent Render's internals, bex defines its own honest, documented delete semantics (see below), which still wait for a measurement or the user's sign-off ([the four rules](#the-four-rules-bex-defined-itself-w33023)).

### Bex pair-deletion rule

- The row with `redirectForName` is the platform-generated half; the direct row it names is the canonical claim the tenant added.
- Deleting the canonical claim atomically deletes its generated redirecting sibling too. A generated claim never survives by silently becoming directly served.
- Deleting only the generated redirecting sibling preserves the canonical claim unchanged.
- Explicitly adding the generated sibling clears `redirectForName`. Both rows are then explicit, independent claims, so deleting either preserves the other.
- The rule is identical for pending and verified claims and for apex-first and `www`-first adds.

### Non-www subdomains — no pairing

The docs only ever describe www ⇄ apex pairing. A multi-label host like `app.example.com` gets no auto-added sibling and no redirect — it's a plain independent custom domain, same as any subdomain. bex mirrors this using its public-suffix-based registrable-domain check.

### Public-suffix apexes (`example.co.uk`)

Not explicitly demonstrated in Render's docs, but implied by the general behavior: Render must resolve the _registrable domain_ (eTLD+1), not just "the two-label form," to correctly pair `www.example.co.uk` ⇄ `example.co.uk` rather than misfiring on `co.uk` itself. bex's w6/m23 implementation uses `golang.org/x/net/publicsuffix` for the same reason.

## What bex will mirror vs. diverge on

| Behavior | Render | bex |
| --- | --- | --- |
| Add apex → auto-add www | ✅ auto-added, redirects to apex | ✅ mirrored: auto-add `www.<host>` as a second entry in `spec.hosts[]` |
| Add www → auto-add apex | ✅ auto-added, redirects to www | ✅ mirrored: auto-add the apex as a second entry in `spec.hosts[]` |
| Sibling redirect (3xx) | ✅ 301 for `GET`/`HEAD`, 307 otherwise; plain HTTP to HTTPS on the same host first; path/query preserved; Go's `http.Redirect` body, no `rndr-id` | ✅ mirrored by w6/m30 and w4/m966: a dedicated TLS-bearing Ingress chains the edge plugin's `redirectHosts` redirect (a per-sibling `RedirectRegex` where `BEX_HTTPS_REDIRECT=false`) to the explicitly added canonical host |
| Add one half when the other is already served directly | The docs describe creating the missing partner as a redirect and leave this existing-partner case unspecified | The pre-existing partner stays direct. The response lists only the host just added, and deleting it preserves the other host (w33/m918). |
| Re-adding the already-auto-added sibling | not documented and not measured ([rule 2](#the-four-rules-bex-defined-itself-w33023)); Render's UI shows it as already present | makes the sibling explicit: clears its redirect so both hosts serve directly, without adding a duplicate |
| Delete one half of a pair | undocumented as of 2026-12-31, and not measured ([rule 1](#the-four-rules-bex-defined-itself-w33023)) | **bex-defined:** deleting the canonical/direct claim also removes its generated redirecting sibling; deleting the generated sibling preserves the canonical claim; two explicitly claimed direct siblings are independent |
| Non-www subdomain pairing (`app.example.com`) | none | none — mirrored (no sibling, no redirect) |
| Public-suffix apex (`example.co.uk`) | (inferred) correctly paired via eTLD+1 | mirrored via `golang.org/x/net/publicsuffix` (t002) |
| Cross-app collision guard covers the sibling | (Render's collision guard is unspecified but the pairing implies the sibling is "claimed" the moment the pair is created) | ✅ mirrored: registering `www.foo.com` on app A reserves `foo.com` against app B too (t004) — closes the blind spot documented in `docs/ADR005-custom-domain.md` § www↔apex sibling pairing and the ADR018 domains row |
| Blueprint `domains:` & service create `hosts` | ✅ declaring apex or `www` auto-adds its redirecting sibling; declaring both explicitly serves both directly ([blueprint-spec](https://render.com/docs/blueprint-spec)) | ✅ mirrored by w22/m830 (`expandPairedDomains`, `configuredDomainSpec`, `sameDomainDeclarations`): create-time and Blueprint declarations pair identically, repeat plans/syncs stay `noop` across pending/half-verified/verified states (preserving API-added pairs), and `GenerateBlueprint` omits auto-paired redirecting siblings so exports round-trip as `noop` |

## The four rules bex defined itself (w33/023)

On 2026-12-30 the user decided how these rules are settled: measure each on Render, change bex where Render differs, and count as signed off only what cannot be measured. As of 2026-12-31 none has been measured. The API key set aside for it opens a workspace that also holds real services, so nothing was created there.

| Rule | bex | Status |
| --- | --- | --- |
| 1. Deleting a domain | also deletes its auto-added partner; deleting only the partner keeps the domain | not measured, not signed off |
| 2. Adding the auto-added partner by hand | clears its redirect, and both serve directly | not measured, not signed off |
| 3. Counting toward the plan's included domains, which decides what a customer pays | a domain counts once verified, a `www`/apex pair once, a wildcard once | not measured, not signed off |
| 4. An unverified claim older than 48 hours | another service's add can take it | **signed off by the user, 2026-12-30**: measuring it needs a second workspace and 48 hours |

What Render publishes, read on 2026-12-31, points one way on some of this but shows none of it:

- **Docs.** [custom-domains](https://render.com/docs/custom-domains), [delete-custom-domain](https://api-docs.render.com/reference/delete-custom-domain) and [create-custom-domain](https://api-docs.render.com/reference/create-custom-domain) still say nothing on the four. No REST response carries a domain count. The add documents a `402`.
- **Rule 1, the dashboard bundle** (entry `index-Df17s-O2.js`, read signed out). "Remove domain" is not drawn on a row whose `redirectForName` is set. Removing the other half sends one `deleteCustomDomain(id)` and reads the list again, and neither the dialog nor the toast mentions the partner. Were the partner to stay, the dashboard would offer no way to remove it. That suggests Render deletes both. It says nothing about deleting only the partner through REST.
- **Rule 1, the Terraform provider** ([render-oss/terraform-provider-render](https://github.com/render-oss/terraform-provider-render), `e98b5cf`). It deletes only the domains its configuration names, and keeps the "auto-generated redirect domains" out of that list. None of its recorded API traffic holds a pair.
- **Rule 3, the same bundle.** The usage line shows a number the server counts (`owner.usage.customDomains.used`). On the plan-change page, "Choose custom domains" asks for `customDomainsForOwner(includeRedirects: false)` and takes one place of the new plan's limit for each domain chosen. So there a pair takes one place, and a wildcard, one row, takes one. The page does not filter on `verified`, so an unverified domain the server returns takes a place too, where bex counts none. Whether the billed count works the same way is not shown.

To measure rules 1 to 3 at no cost, in a workspace with no real services and no payment method: add a made-up apex to a Free service, list, delete the apex, list; add it again, delete only the `www` half, list; add it again, add the `www` half by hand, list, delete one, list. Then add domains past the plan's two and note which add first answers `402`, with a pair, with a wildcard and with unverified domains alone.

## Sources

- [Custom Domains on Render – Render Docs](https://render.com/docs/custom-domains)
- [Add custom domain - API Reference - Render](https://api-docs.render.com/reference/create-custom-domain)
- `docs/render-artifacts/custom-domain-dns-instructions.md` (w5/m10) — prior capture that first flagged this gap
- `docs/ADR005-custom-domain.md` (pre-w6/m23) — "Not done (conscious divergence): Render's automatic www↔apex pairing... bex has no public-suffix list, so the collision guard is per-host; the paired sibling stays independently claimable." — the gap this milestone closes
