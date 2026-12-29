# w4 · m326 — A wildcard custom domain (`*.example.com`) is refused on every surface, though Render supports it; the refusal's own comment says Render does not, and the divergence has no sign-off

**Worker:** worker4 **Goal:** a service accepts a wildcard custom domain as Render does: the same DNS instructions, verification, a certificate, and routing for every hostname under it. Concrete hosts keep winning over a wildcard, and no workspace can capture another's hostnames. **Status:** done (2026-12-29)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Capture Render's wildcard custom-domain flow and amend ADR005 and ADR018, replacing the unsigned divergence — **DONE** | 45m | — |
| [t002](done/t002.md) | Backend: accept `*.<domain>` on add, with verification and Render's collision rules, on REST, GraphQL and MCP — **DONE** | 90m | t001 |
| [t003](done/t003.md) | Operator: route every name under the wildcard and issue its certificate by DNS-01 through the delegated `_acme-challenge` record — **DONE** | 120m | t001 |
| [t004](done/t004.md) | Dashboard: the Add Custom Domain dialog accepts a wildcard and shows both DNS records, en and zh — **DONE** | 45m | t002 |
| [t005](done/t005.md) | Blast radius: reserved hosts, public suffixes, apex/www pairing, plan limits, and existing concrete domains — **DONE** | 30m | t002, t003 |
| [t006](done/t006.md) | Live verification on a test zone bex controls — **DONE** | 30m | t004, t005, t011 |
| [t007](done/t007.md) | Render parity — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 10m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007 |
| [t012](done/t012.md) | Meter, chart and log the wildcard route with its App — **DONE** | 60m | t003 |
| [t013](done/t013.md) | Verify one of an overlapping pair across replicas, and follow Render's record rules where a wildcard is involved — **DONE** | 90m | t002 |
| [t011](done/t011.md) | Provision the ACME delegation zone and wire the wildcard DNS-01 issuer — **DONE** | 45m | t002, t003, t013 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t006, t008, t009, t011 |

Thirteen tasks, 635m (10h35m).

**Major (a Render feature is missing).** Multi-tenant apps put each customer on `<customer>.example.com`, and on Render one wildcard domain serves them all. On bex every add is refused.

## Finding

Live `/qa-find-bugs w4` loop, round 98, 2026-11-11 11:08–11:15 UTC (`muse.env`, workspace `bex-canary`; production runs the code of `7ca0227aa477`).

Fixture: Free image web service `qa-20261111-wc98` (`srv-dbq4p4a34ugc73cu1tig`, `docker.io/traefik/whoami:v1.10.1`). Deleted afterwards (DELETE 204, then GET 404). No domain was created.

### Probes

- **Dashboard.** Settings → Custom Domains → Add Custom Domain → Name `*.qa98wild.example.com` → Add Domain. The dialog stays open with `alert: Wildcard hostnames are not allowed: "*.qa98wild.example.com"`.
- **REST, from the signed-in page.** `POST /v1/services/srv-dbq4p4a34ugc73cu1tig/custom-domains {"name":"*.qa98wild.example.com"}` → `400 {"code":"CUSTOM_DOMAIN_INVALID","error":"wildcard hostnames are not allowed: \"*.qa98wild.example.com\"",…,"params":{"hostname":"*.qa98wild.example.com"}}`.
- **Nothing was created.** `GET …/custom-domains` → `[]`.

### Root cause

- **The backend refuses it.** `canonicalHostname` (`lego/backend/internal/apps/domains.go:300-302`) rejects any host containing `*`. Its comment (`:290-297`) argues a wildcard and a concrete host beneath it would both become live TLS Ingress rules, letting one tenant's wildcard capture another's host. It also says "Render offers no tenant wildcard custom domain, so nothing legitimate needs one".
- **The two records disagree.** ADR005's named divergences say the opposite of that comment (`docs/ADR005-custom-domain.md:95`): "Render supports tenant wildcards behind extra `_acme-challenge` / `_cf-custom-hostname` machinery; bex still rejects them … Revisit only as its own decision".
- **No sign-off.** ADR018's custom-domains row calls the refusal one of the "deliberate Bex security supersets" (`docs/ADR018-render-parity.md:169`) without the user's sign-off. The parity rule (AGENTS.md, ADR008 § Render parity first, 2026-10-17) lets a divergence stand only with that sign-off, and says not to park parity work on an optional decision.
- **The dashboard mirrors the refusal** in `custom-domain-name.ts:29-34` and `custom-domains-section.tsx:697`.
- **The certificate path can't issue one.** Tenant certificates are issued by HTTP-01 (ADR005 § Projection and certificates), which can't issue a wildcard. The only DNS-01 issuer bex runs is for its own `*.onbex.co` through Cloudflare (ADR093).

### Fix (target behavior)

- **Add.** A wildcard domain `*.<registrable or sub domain>` is accepted on REST `POST …/custom-domains`, GraphQL and MCP. It answers Render's `201` array.
- **DNS instructions** are Render's for a wildcard (t001 captures the exact records):
  - a CNAME for `*` to the service's `<slug>.onbex.co`;
  - the `_acme-challenge` delegation record for the certificate.
- **Verification** works like other domains: verify, then the background sweep.
- **TLS** is issued by DNS-01 through the tenant's delegated `_acme-challenge` CNAME to a bex-controlled zone. HTTP-01 stays for concrete hosts.
- **Routing.**
  - Every `x.<domain>` reaches the service, and a concrete custom domain under the wildcard keeps going to its own service.
  - Collisions follow Render's rules, which t001 captures. At least: adding a wildcard that covers another workspace's concrete or wildcard domain is refused, which keeps the hijack concern the comment names.
- **Unchanged refusals:** reserved platform hosts (`*.onbex.co` and its subdomains), bare public suffixes (`*.co.uk`), and multi-level wildcards (`*.*.example.com`).

### Blast radius

- **Host validation.** `canonicalHostname` is the shared validator. Run `grep -n "canonicalHostname(" lego/backend/internal/apps` for every add, verify and Blueprint `domains:` path; t005 lists each one.
- **Projection and certificates:** the operator's per-host Ingress and TLS projection.
- **Dashboard:** the custom-domain dialog and DNS panel.
- **The www/apex pairing** (ADR005) must not pair a wildcard.

### Unverified

- Render's exact wildcard DNS records, plan availability and collision rules, read from render.com/docs/custom-domains. ADR005:95 is the only in-repo statement of them. t001 captures them.
- The DNS-01 delegation mechanics against Cloudflare, or whichever zone bex uses to receive the `_acme-challenge` CNAMEs.

### Render

- **ADR005:95:** "Render supports tenant wildcards behind extra `_acme-challenge` / `_cf-custom-hostname` machinery".

### Dedupe

- **w4/353 (done)** and **w21/048 (done)** list the wildcard refusal as a correct refusal of their time.
- **w5/m121 (done)** called the reserved-host and wildcard refusals supersets.
- **ADR093** covers only bex's own `*.onbex.co` certificate.
- No open item proposes tenant wildcard domains: `grep -rli wildcard .pm`, open items.
- **Not deploy lag:** `domains.go:300` is unchanged on `origin/main`.

## Definition of done

Signed in to `bex-canary` after the release pins this build, on an owned Free web service and a test zone bex controls (gate: t006):

1. `POST …/custom-domains {"name":"*.qa-<date>.<test zone>"}` returns 201, and the dashboard dialog accepts the same name and shows the wildcard CNAME and the `_acme-challenge` record.
2. With both records published, the domain reads `verified`, the certificate issues, and `curl https://anything.qa-<date>.<test zone>/` and `https://other.qa-<date>.<test zone>/` both reach the service with a valid certificate.
3. A concrete domain `api.qa-<date>.<test zone>` on a second owned service keeps routing to that service.
4. Still refused: `*.qa-<date>.onbex.co`, `*.co.uk` and `*.*.<test zone>`.
5. Removing the wildcard stops routing for the names under it.

## Source + Goal linkage

- **Source:** the finding above (round 98 of the `/qa-find-bugs w4` loop, 2026-11-11). The durable evidence is the probe record.
- **Goal linkage:**
  - [ADR005](../../../../docs/ADR005-custom-domain.md) (custom domains) and [ADR093](../../../../docs/ADR093-onbex-wildcard-tls.md) (DNS-01 precedent).
  - [ADR018](../../../../docs/ADR018-render-parity.md) custom-domains row.
  - [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first).
- **Expected outcome:** a multi-tenant app moves from Render to bex with its wildcard domain intact.
- **Why now:** the divergence has no sign-off, and the code comment that justifies it misstates Render, so the next reader would wrongly treat it as settled.
- **Render parity included (t007):** REST, GraphQL, MCP and the dashboard change.

## Closeout: the pack's wildcard corrections (w4/811)

Added 2026-12-09 by w4/811's worker. While bex-api answers `CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE`, the agent skills pack says bex does not support wildcard custom domains. Once t006 passes, t010 also removes those corrections, so the pack keeps Render's wildcard guidance:

- in `lego/cli/internal/skills/packgen/packgen.go`: the three `render-domains/SKILL.md` rules that rewrite `## Wildcard Domains` and drop its use case and its troubleshooting row, the `render-web-services/SKILL.md` wildcard rule, the `render-web-services/references/custom-domains.md` entry, and the `noWildcardDomains` constant. Upstream's section names Render's `renderdns.com` delegation target, so point it at bex's zone instead (the pack test refuses `renderdns.com`).
- in `lego/cli/internal/skills/packgen/overrides/shared/bex-access.md`: "or wildcard custom domains".
- in `lego/cli/internal/skills/skills_test.go`: the wildcard half of `claimProblem` and the check that the three domain files say bex refuses them.

Then regenerate with `lego/cli/hack/sync-skills.sh`.

## 解阻记录 2026-12-28（用户决定，`/unblock w4` D4）

- **涉及：** t011，以及其后的 t006、t010。**来源：** 用户决定，新买了 `bexdns.com` 并放进 Cloudflare。
- **采用：** `bexdns.com` 专门用来存放客户通配符域名的验证记录，不放任何其他内容。`BEX_ACME_DELEGATION_ZONE` 设为 `verify.bexdns.com`，客户看到的目标就是 `<slug>.verify.bexdns.com`。
- **对标依据：** Render 让客户把 `_acme-challenge` 指向 `<slug>.verify.renderdns.com`（[custom-domains](https://render.com/docs/custom-domains)，2026-12-28 复核），也与托管域名 `onrender.com` 分开。
- **已核实（2026-12-28）：** zone 状态为 active，`.com` 注册局已指向 Cloudflare 的名称服务器，没有任何 DNS 记录，注册到 2027-12-28。
- **代价：** 该域名要一直续费；一旦过期，所有客户的通配符证书都无法续期。
- **token 已就绪（2026-12-28 23:56 UTC）：** 账号 API token `bex-acme-delegation`，权限为 DNS Write 和 Zone Read，只限 `bexdns.com`，不过期。用户授权 agent 在用户自己的浏览器里创建。已验证：token 有效，只能列出 `bexdns.com`，读 `bex.co` 和 `onbex.co` 的记录都返回 403；写入并删除了一条测试 TXT，zone 恢复为空。已写入本 checkout 的 `.env` 和 `production-deploy` 环境，名称为 `BEX_ACME_DELEGATION_DNS_TOKEN`。
- **剩余条件：** 无用户动作。
- **测试域名（用户决定，D5）：** 也用 `bexdns.com`，不碰用户的其他域名。`*.bex.co` 和 `*.onbex.co` 是保留域名，不能用来测。测试记录只在测试期间存在，测完全部删除，恢复为空 zone；用户已授权 worker 为此增删 `bexdns.com` 的记录。
- **worker 下一步：** 先做 [t011](done/t011.md)，再做 [t006](done/t006.md)。
- **验收：** t011、t006 与 Definition of done 原有标准不变。

## Blocked (2026-12-29)

**Gate:** pin must carry `7f30fea98b`. It clears by itself with the next deploy, and nothing is needed from the user.

- **Why two pushes.** Only a deploy installs the token (`deploy.yml`), while Argo CD syncs bex-api's and the operator's settings from `main` within minutes. Pushed together, production would accept wildcards for hours before a certificate could issue.
- **Already true on production (read-only, 2026-12-29 00:56 UTC):** Argo CD synced `7f30fea98b`, and the ClusterIssuer `letsencrypt-dns01-delegated` is `Ready` with its ACME account registered. The token Secret is not there yet. Neither setting is on bex-api or the operator, so wildcards are still refused as `CUSTOM_DOMAIN_WILDCARD_UNAVAILABLE`.
- **Next:** [t011 § Second push](done/t011.md#second-push), then [t006](done/t006.md), then [t010](done/t010.md). w4/846 tests on `bexdns.com` too: never run both at once.

## Unblock 2026-12-29

- **Source:** verified evidence. Production's pin `d5e57e0cee5b` carries `7f30fea98b`, and the cluster holds `cert-manager/acme-delegation-dns-token`, created by that deploy at 06:43 UTC. The gate cleared.
- **Checked against what main gained since:** the three DNS-01 wildcards bex runs for itself (w4/m357) have an issuer of their own in the `traefik` namespace. cert-manager's new egress policy lets the controller reach public name servers on port 53 and Cloudflare's API, which this issuer needs too.
- **Next:** t011's second push, then t006 on names under `bexdns.com`, then t010.

## Closed 2026-12-29

Wildcard custom domains are on in production (`5c37af05a9`), and every bullet of the Definition of done held live ([record](done/t006.md)). What is left is its own item: w4/881 pages someone when bex's side of the certificates breaks.
