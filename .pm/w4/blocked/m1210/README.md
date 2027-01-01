# w4 · m1210 — Static sites are served from Cloudflare's edge near the visitor, as Render's are, and behave as they do today

**Worker:** worker4 **Goal:** a visitor far from Germany gets a static site's files from a Cloudflare data center nearby, a deploy still shows at once, and every other behavior of the site stays. Web services do not go through Cloudflare. **Status:** blocked (t001 done; the user answers the three questions of § Parked, then t002)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Before anything is built: the zone's plan and limits, Cloudflare's terms, and what a proxied static site gains and loses, by measurement — **DONE** | 1h30m | — |
| [t002](t002.md) | ADR029 and ADR093 say which sites go through Cloudflare, when, and what happens when it fails | 45m | t001 |
| [t003](t003.md) | The operator keeps one proxied record for each static site that qualifies, off by default | 1h15m | t002 |
| [t004](t004.md) | The origin tells Cloudflare what it may store: published files for 300 seconds, nothing else | 1h | t002 |
| [t005](t005.md) | Whatever changes what a site serves clears its copies at Cloudflare, within the purge limit | 1h15m | t003, t004 |
| [t006](t006.md) | IP rules refuse and a suspended site stops as they do today | 45m | t005 |
| [t007](t007.md) | A custom domain's proof does not count Cloudflare's shared addresses | 45m | t002 |
| [t008](t008.md) | A static site's custom domain goes through Cloudflare for SaaS; an apex `A` record and a wildcard stay on the origin | 1h15m | t005, t007 |
| [t009](t009.md) | Bandwidth counts the bytes Cloudflare sends, once | 1h30m | t003 |
| [t010](t010.md) | The token for `onbex.co` and the zone's settings (needs the user's clicks) | 45m | t002 |
| [t011](t011.md) | Live on one disposable site: today's answers, compared one by one | 1h | t006, t008, t009, t010 |
| [t012](t012.md) | Every static site in every workspace is switched by 2027-01-15, one at a time | 45m | t011 |
| [t013](t013.md) | The ADRs, the ledger and the customer docs say what is true | 45m | t012 |
| [t014](t014.md) | Render parity | 30m | t013 |
| [t015](t015.md) | Simplify | 20m | t014 |
| [t016](t016.md) | Test coverage | 30m | t014, t015 |
| [t017](t017.md) | Closeout | 10m | t016 |

Total: **17 tasks, about 14h45m**.

**Order of work.** t001 comes first, and no customer's site switches before its result is in. What cannot match today's behavior has to surface there, not after the switch. t002 to t009 ship switched off and need no credential: they are tested against a fake Cloudflare API and on dev-4. Only t010 needs the user, so finish t001 to t009 before parking on it.

## Definition of done

1. From America or Asia, a file of a `*.onbex.co` static site answers with Cloudflare's own `cf-ray` naming a nearby data center, and the second request reads `cf-cache-status: HIT`. Its time to first byte, before and after, is in t012.
2. After a deploy reads live, the next request gets the new content, on the platform host and on a custom domain. The same holds for a rollback, a changed redirect, rewrite or header rule, and the smaller images that a pass makes after the deploy. If a purge is lost, no copy is older than 300 seconds.
3. Rewrites, redirects, custom headers, the 404 page, Brotli and gzip, ranges, `cf-cache-status`, IP rules and the suspended page answer as before the switch. t011 lists each, and every difference has the user's sign-off or an open item.
4. Every static site in every workspace that qualifies is switched by the date in t012, and every new one goes through Cloudflare without anyone's action.
5. A custom domain with a CNAME to a static site is served from Cloudflare with a valid certificate. An apex on an `A` record and a wildcard domain are served from the origin as today.
6. A static site's bandwidth, on the Metrics page and on the invoice, is what its visitors received: a byte from Cloudflare's cache counts, and no byte counts twice.
7. Deleting a site, or any change that takes it off Cloudflare, removes its record, its custom hostnames and its copies.
8. A web service on `*.onbex.co` still resolves to the Hetzner load balancer, and an answer that takes longer than 125 seconds completes.
9. Nothing that runs uses the user's own Cloudflare login. The token reaches `onbex.co` alone and is not the certificates' token.

## The user's decision (2026-12-31, `/unblock w4` D6)

The record, in Chinese, is in [w4/742](../../done/742.md). In short:

- Static sites go through Cloudflare's network. Web services do not, because a plan below Enterprise cuts an answer at 125 seconds and an upload at 100 MB. No Enterprise plan.
- **Accepted:** an apex domain on an `A` record and a wildcard custom domain are still served from Germany, since Cloudflare offers both to Enterprise alone. ADR018 records it as signed off (t013).
- **Approved spending:** the custom-hostname fee past the first 100 ($0.10 each a month), and nothing else. A higher plan or any other fee parks the milestone with a question for the user.
- **Credentials:** a new token for `onbex.co` alone with the fewest permissions. Not the certificates' token, and not the user's `cf` login.
- **Test domain:** `bexdns.com`. No record of the account's other domains may be touched.
- DDoS protection for web services stays the user's separate decision ([w21/126](../../../w21/blocked/126.md)).

## Findings from triage (2027-01-01, `035d0fea64`)

Cloudflare's pages were read on 2027-01-01, before t001 measured. Where the two differ, [t001's result](done/t001.md#result) holds.

- **A Free zone as young as `onbex.co` holds 200 DNS records.** [Cloudflare's quota](https://developers.cloudflare.com/dns/manage-dns-records/#dns-records-quota) is 200 for a Free zone created on or after 2024-09-01 and 3,500 on Pro. `onbex.co` was registered on 2026-06-29 (RDAP). With one record a site, a Free plan stops short of 200 sites. Production had 5 on 2026-12-31. t001 reads the plan.
- **The purge rate is enough if purges are batched.** [Free allows](https://developers.cloudflare.com/cache/how-to/purge-cache/#availability-and-limits) 5 requests a minute, 25 in a burst, and up to 100 hostnames in one request. The limit is for the whole account, shared by every zone on the same plan.
- **Images are the likely loss on Free.** Since w8-routine/m1002 a PNG, JPEG or GIF goes out as WebP to a browser that accepts it, under `Vary: accept, accept-encoding`. Cloudflare keeps variants by `Accept` [on Pro and above only](https://developers.cloudflare.com/cache/advanced-configuration/vary-for-images/). On Free, one client's WebP could reach a client that cannot read it. t001 measures it, and t002 chooses a way that never does that. **Corrected by t001:** a Cache Rule's `vary` setting does this on every plan.
- **HTML is not cached by default.** Cloudflare [decides by file extension](https://developers.cloudflare.com/cache/concepts/default-cache-behavior/), so pages need one Cache Rule (10 on Free).
- **The terms limit large files.** Below Enterprise, [Cloudflare's CDN terms](https://www.cloudflare.com/service-specific-terms-application-services/) ask for a paid service "to serve video and other large files via the CDN", and let Cloudflare limit a user who serves "video or a disproportionate percentage of pictures, audio files, or other large files". Render's customers do publish such files: [static-site-large-files.md](../../../../docs/render-artifacts/static-site-large-files.md) has `.mp4` files of 40 and 64 MB.
- **The 125 seconds and 100 MB change nothing for a static site.** Its only requests that reach an app are external rewrites, which bex already ends at 60 seconds and 32 MiB (`proxyTimeout`, `maxProxyBodyBytes`, `lego/operator/internal/staticserver/proxy.go`).
- **The domain proof would become too weak.** A domain with no CNAME verifies when every address it resolves to belongs to the platform host (`pointsAt`, branch (b), `lego/backend/internal/apps/domains.go`). Once that host resolves to Cloudflare's addresses, which unrelated zones share, the match proves nothing. t007 has to ship before the first switch.
- **IP rules would refuse everyone.** They match the TCP source at Traefik, which is then a Cloudflare address, and a stored copy never reaches Traefik at all (t006).
- **A customer's wildcard CNAME follows the platform host.** `*.example.com` points at `<slug>.onbex.co`. If that host is proxied, the wildcard lands at Cloudflare, which serves wildcard hostnames to Enterprise alone. A site with one therefore keeps its platform host off Cloudflare (t008).
- **bex never changes a service's type.** `refuseServiceTypeChange` (`lego/backend/internal/apps/blueprint_plan.go`) refuses it, and the `service_slugs` ledger never gives a slug to another service. So the record's check "the same host, once a web service" cannot be run as written. Point 8 above checks a web service in the same zone instead. The operator still removes a record if an App's type ever differs, as `reconcileStaticSite` cleans up for one today.
- **Old pointers:** `defaultCacheControl`'s comment ("bex puts no shared cache in front of static sites"), `AppCustomDomains`' comment (the platform host "can never be proxied") and [ADR005](../../../../docs/ADR005-custom-domain.md)'s "bex does not register Cloudflare for SaaS custom hostnames" stop being true. `scripts/domain-add.sh` registered such hostnames until `ed5c0c6e3a` removed it, and git still has it.

## Source + Goal linkage

- **Source:** [w4/742](../../done/742.md), promoted on 2027-01-01 by `/loopx w4` under the user's decision of 2026-12-31. The note came from w4/m688/t002, a full read of four Render docs pages on 2026-11-27.
- **Render:** "Render serves your site over a blazing-fast, reliable, and secure global CDN", which caches "on network edges around the world" and is invalidated on every deploy ([static-sites](https://render.com/docs/static-sites) § Global CDN). `sveltekit-static.onrender.com` answered from the Cloudflare data center nearest the client (2026-11-27).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). ADR018's Static site row reads ◐ for this on every surface.
- **Expected outcome:** pages and assets of a static site start to arrive from a nearby city, not from Falkenstein, with no setting for the customer to find.
- **Why now:** the user decided it, and all static sites on production are in one workspace with no custom domain (read 2026-12-31), so each can be switched and checked alone. Each new site or domain makes the switch harder.
- **Render parity task included:** custom-domain DNS answers, domain verification, and bandwidth on REST, GraphQL, MCP and the dashboard are touched.

## Parked (2027-01-01, `/loopx w4`)

t001 is done, and two of its stop conditions hold, so nothing was built. The speed is worth it: from the US and Singapore a stored file arrives in 46 ms instead of 340 and 552. The record quota holds too. What is left is the user's:

1. **The plan of `onbex.co`.** Cloudflare's agreement forbids collecting card details on a site that is on the Free plan, and any bex customer can publish a checkout page. Free also loses the `cf-polished` response header. Choose: (a) **Pro for `onbex.co`, $25 a month or $20 billed yearly (recommended)**; (b) stay on Free, accept that risk and sign off the lost header; (c) keep static sites in Germany, and ADR018 records it as signed off.
2. **Video.** Below Enterprise, video may go through Cloudflare only with its paid video product. Confirm that a static site with a video file stays in Germany as a whole (recommended), and that ADR018 records it.
3. **The other terms.** Accept our reading that custom hostnames are allowed for a hosting platform, and the risk that Cloudflare may act against bex's account over one customer's page. Or ask Cloudflare for a written yes first.

The sentences, what is unclear in them and all measurements are in [t001](done/t001.md#the-terms).

**Next, after the answers:** with 1 (a), the user changes the plan ([steps](https://developers.cloudflare.com/billing/manage/change-plan/): dash.cloudflare.com → `onbex.co` → **Overview** → Active Subscriptions → **Change** → Pro → **Continue** → **Confirm**). Then a worker starts at t002. t002 to t009 need nothing more from the user, and t010 asks for the token. t001's corrections are already in t002, t003, t004 and t010. t012's date, 2027-01-15, is also the day Cloudflare's new agreement starts, so set it again at the start. `/unblock w4`.
