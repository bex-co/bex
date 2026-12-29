# Runbook: the edge load balancer needs a larger type

**What it is:** every connection to bex from outside, HTTP, HTTPS, SSH, Postgres and Key Value together, crosses one Hetzner load balancer, `bex-traefik`. Its type is `lb11`, which takes 10,000 open connections. Past that, nobody's new connection to anything on bex gets through. A larger type costs more a month, so bex stays on `lb11` until one of these alerts asks for more (decided 2026-12-28, `w6/136`). **The upgrade needs the user's yes to its price.**

## The alerts

| alert | fires when | what to do |
| --- | --- | --- |
| `EdgeConnectionsOverHalf` (critical) | the edge has held more than 5,000 connections for 5 minutes | [Attack or growth?](#1-attack-or-growth), then [ask](#2-ask-the-user) |
| `KeyValuePlanCanFillEdge` (warning) | a public Key Value store runs on `pro_plus` or a larger plan | [Ask](#2-ask-the-user): `lb21` for `pro_plus`, `lb31` for `pro_max` |
| `EdgeConnectionCountMissing` (warning) | nothing has counted the edge's connections for 30 minutes | Find which of the two metrics below has no sample, and restore its scrape |

The count, `bex:edge_open_connections`, is on Grafana's **Data plane** dashboard, panel "Edge open connections". It adds up:

- `traefik_open_connections` on the entrypoints `web`, `websecure` and `ssh`;
- half of `container_sockets` of `bex-pg-sni-proxy` and `bex-kv-sni-proxy`, because a proxied connection is two sockets. The six idle proxies read as about 12 connections.

Hetzner's own count, one line per sample, from a bash shell (not zsh) at the repository's root where `HCLOUD_TOKEN` is set:

```bash
. scripts/ops/lib/curl-auth.sh # keeps the token out of curl's arguments, which ps shows
api=https://api.hetzner.cloud/v1
id=$(bex_curl_bearer HCLOUD_TOKEN -sS "$api/load_balancers?name=bex-traefik" | jq '.load_balancers[0].id')
bex_curl_bearer HCLOUD_TOKEN -sSG "$api/load_balancers/$id/metrics" -d type=open_connections \
  -d start="$(date -u -v-1H +%FT%TZ 2>/dev/null || date -u -d '1 hour ago' +%FT%TZ)" -d end="$(date -u +%FT%TZ)" |
  jq -r '.metrics.time_series.open_connections.values[] | "\(.[0] | todate) \(.[1])"'
```

## 1. Attack or growth?

Read which part grew: the panel draws each entrypoint and each proxy. Then find who holds it.

- **HTTP or HTTPS:** `topk(10, sum by (router) (rate(traefik_router_requests_total[5m])))`. Many connections with few requests, or one service far above its usual rate from many addresses, is an attack: go to [ddos-bandwidth-window.md](ddos-bandwidth-window.md), and do not buy a larger load balancer for it.
- **Postgres or Key Value:** one workspace holds at most 2,048 on each of a proxy's three replicas, 6,144 in all. `topk(10, sum by (resource_id) (rate(bex_kv_proxy_egress_bytes_total[5m])))` (and `bex_pg_proxy_…`) names the busiest datastores. A pooled Postgres URL is sold with 30,000 connections and has no alert of its own, so check for one here.

Growth that comes back every day, or a store that is entitled to what it holds, needs a larger type.

## 2. Ask the user

Give the user the count, who holds it, and this table. Prices are net, a month, in US dollars, read from Hetzner on 2026-12-29 (`GET /v1/load_balancer_types`, location `fsn1`); read them again first.

| type | takes | price | against `lb11` | enough for |
| --- | --- | --- | --- | --- |
| `lb11` | 10,000 | 7.89 | — | every plan up to Key Value `pro` |
| `lb21` | 20,000 | 24.89 | +17.00 | one `pro_plus` store (10,000), or general growth past 5,000 |
| `lb31` | 40,000 | 49.89 | +42.00, and up to +8.50 for a larger platform node | a `pro_max` store (20,000) or a full pooled Postgres URL (30,000) |

No type holds a Key Value `50g` store's 50,000. That plan is paused; selling it again takes a second load balancer.

If the answer is no, silence the alert with a comment that names the board item, and write in [ADR018](../ADR018/other-datastores-storage.md) (Datastore connection limits by plan) what the user accepted.

## 3. Change the type

Merging the Terraform line buys it: `infra.yml` applies it on the push to `main`. Hetzner changes the type in place and both addresses stay. It does not say whether open connections drop, so push at a quiet hour.

1. **Ship the proxies first**, on their own. A larger load balancer sends each proxy more than it admits today, so raise what one replica takes, in the code defaults and the memory together:

   | on each replica | today, `lb11` | `lb21` | `lb31` |
   | --- | --- | --- | --- |
   | `defaultMaxConns` | 4,096 | 8,192 | 16,384 |
   | `defaultMaxConnsPerWorkspace` | 2,048 | 4,096 | 8,192 |
   | `bex-pg-sni-proxy`: `GOMEMLIMIT`, memory limit | 700 MiB, 1.5 Gi | 1,400 MiB, 2.25 Gi | 2,800 MiB, 3.75 Gi |
   | `bex-kv-sni-proxy`: `GOMEMLIMIT`, memory limit | 900 MiB, 2 Gi | 1,800 MiB, 2.75 Gi | 3,600 MiB, 4.5 Gi |

   - The first two are in `lego/operator/cmd/pg-sni-proxy/main.go` and `lego/operator/cmd/kv-sni-proxy/main.go`; the memory is in `lego/operator/config/pg-sni-proxy/daemonset.yaml` and `lego/operator/config/kv-sni-proxy/daemonset.yaml`.
   - The figures for `lb21` and `lb31` are not measured. They scale [ADR009's measurements](../ADR009-postgresql-management.md#memory-for-what-a-proxy-admits-2026-12-28) of 4,096 streams, and keep the 714 MiB a node gives all its sockets as it is. Measure them the same way before you ship.
   - Only the limits rise, not the requests. Read the platform nodes' free memory first: `lb31`'s limits may need one platform node of a larger type, which is the +8.50 above.
   - The roll ends each stream still open an hour after it starts ([ADR021 § 10](../ADR021-keyvalue-management.md)).

2. **Then change the type**, in one push:

   - `load_balancer_type` of `hcloud_load_balancer.traefik` in `infra/terraform/main.tf`;
   - the threshold of `EdgeConnectionsOverHalf` and the plans of `KeyValuePlanCanFillEdge` in `deploy/gitops/base/rules/alerting_rules.yml`, with their test and the panel's red line;
   - the exception in ADR018, and "The edge" in [ADR009](../ADR009-postgresql-management.md#external-connection-admission-w6m457-2026-11-17).

   `bash scripts/gitops-checks/edge-connections-fit-load-balancer.sh` names the threshold, the plans or the exception that still follows the old type.

3. **Check it.** `GET /v1/load_balancers` reads the new type, a site and an external datastore connection both answer, and the alert clears.
