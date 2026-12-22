# w37 · m1133 — Instrument `static-server` with Prometheus performance telemetry, alerts, and Grafana panels

**Worker:** worker37 **Goal:** make static-hosting cache hit ratio, Wasabi origin latency and egress, compression busy fallbacks, and admission/503 shedding observable per pod with low-noise alerts and Grafana panels before and after optimization work. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Add private-registry Prometheus `/metrics` listener on `:9090` in `cmd/staticserver` and `internal/staticserver`](done/t001.md) — **DONE** | 1h | — |
| t002 | [Expose `:9090` on `static-server` pods and add per-pod `bex-static-server` scrape job in `prometheus.yaml`](done/t002.md) — **DONE** | 45m | w37/m1133/t001 |
| t003 | [Add `StaticServerOriginHighErrorRate` and `StaticServerShedding` alerts, rule tests, Grafana panels, and ADR010 notes](done/t003.md) — **DONE** | 45m | w37/m1133/t002 |
| t004 | [Simplify](done/t004.md) — **DONE** | 15m | w37/m1133/t003 |
| t005 | [Test coverage](done/t005.md) — **DONE** | 30m | w37/m1133/t003 |
| t006 | [Closeout](done/t006.md) — **DONE** | 10m | w37/m1133/t004, w37/m1133/t005 |

## Definition of done

- `bex-static-server` serves Prometheus exposition on `:9090` only (in both configured and local degraded modes), while `:8080/metrics` still routes to tenant sites (`w4/m162`), using a private `prometheus.NewRegistry()` with closed label sets (never host, site, path, or object key) pre-initialized to `0`.
- Both buffered (`S3Origin.Get`) and streamed (`S3Origin.opener` / `stream.go`) Wasabi fetches, cache hit/miss/eviction/bytes/entries, compression duration & busy fallbacks, and shedding across all four gates (`reason` label separating per-client caps from shared replica-wide caps) are instrumented.
- `config/staticserver/deployment.yaml` keeps `readinessProbe: tcpSocket: 8080` unchanged and `config/staticserver/service.yaml` stays `:8080`-only; `deploy/gitops/base/prometheus.yaml` scrapes Ready `static-server` pods on `metrics` (`:9090`) with `bex_static_server_.*` keep-list.
- `StaticServerOriginHighErrorRate` (excluding `not_found`, client `context.Canceled`, suspended 503, shed 503, and external rewrites) and `StaticServerShedding` (shared/replica-wide shed reasons) pass `promtool test rules`, Grafana panels render in `deploy/gitops/base/values/grafana.values.yaml`, and `scripts/obs-coverage-check.sh`, `scripts/obs-scrape-keep-check.sh`, `python3 scripts/test_platform_metrics.py`, `scripts/gitops-validate.sh`, and `go test ./cmd/staticserver/... ./internal/staticserver/...` all pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` static-hosting performance diagnosis (`0f1c35c17efe`, verified 2026-12-14); supersedes the Oct 2026 size-budget deferral in [w3-routine/m175/t003](../../../w3-routine/blocked/m175/done/t003.md) now that `w3-routine/m177` extracted alerting rules into a ConfigMap (`prometheus.yaml` has ~711 KiB prod / ~684 KiB local headroom per `test_platform_metrics.py`).
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md) (keep origin-vs-edge SLIs honest as traffic grows) and [ADR088](../../../../docs/ADR088-platform-observability-ui.md).
- **Expected outcome:** Static hosting gains per-pod visibility matching `bex-objectgw` and `bex-s3gw`, enabling honest before/after production measurement of `w37/m1134`–`w37/m1137` and alerting on Wasabi origin faults or shared-capacity shedding.
- **Why now:** `bex-static-server` is the only high-traffic public gateway without internal `:9090` telemetry; shipping metrics first prevents flying blind through the cache, hot-path, and manifest optimizations.
- **Render parity:** Omitted — internal Prometheus telemetry, scrape config, alerts, and operator Grafana panels with no REST, GraphQL, MCP, or dashboard surface change; tenant HTTP behavior is unchanged.

## Parked 2026-12-21

t001–t005 shipped in `3128f2910b`. Every Definition of Done item that can be checked before a deploy holds: the `:9090`-only exposition in both modes, the closed labels, both fetch paths and every shed reason, the unchanged probe and Service, the scrape job, both alerts under `promtool test rules`, and the panels, with `scripts/obs-coverage-check.sh`, `scripts/obs-scrape-keep-check.sh`, `python3 scripts/test_platform_metrics.py`, `scripts/gitops-validate.sh` and `go test -race ./cmd/staticserver/... ./internal/staticserver/...` all green. Still open is t006's live check, which waits for production to run the commit.

**Next (t006):** once production's pin carries `3128f2910b`, fetch the app kubeconfig (`bash scripts/fetch-app-kubeconfig.sh <path outside the repo>`). On production Prometheus, check that `up{job="bex-static-server"}` reads 1 for each `bex-static-server` pod (two, by `pod`) and that `sum by (pod) (rate(bex_static_server_requests_total[5m]))` carries their traffic. Then check that `curl https://<a bex-canary static site>/metrics` still answers the site, not the exposition, and that the bex-api + gateways dashboard's static-server panels draw. Then close the milestone.

## Unblocked and closed 2026-12-22

- **Gate (verified evidence):** production's pin `d5815b32e711` (`7c3fdbc5b3`) carries `3128f2910b` (`git merge-base --is-ancestor 3128f2910b d5815b32e711`). Since w37/m1136 the static server has its own pin, `static-server=` in `deploy/gitops/base/bex.yaml`. That pin commit moved it to `sha256:3d8d35d6df20…`, and both `bex-static-server` pods (`-6qpsz` and `-9b786`, started 15:39Z) run that digest, Ready.
- **Live check (t006), 21:03–21:14 UTC:** on production Prometheus (`prometheus-server` in `monitoring`), `up{job="bex-static-server"}` reads 1 for both pods, and `bex_static_server_peers` reads 2 on each. The pods had carried no traffic for the past hour. So a free static site `qa-20261222-m1133-static` (`srv-dclec416g8gc73asrbbg`) (disposable) was created in `bex-canary`, from `examples/static-site` with publish path `.` and a `/* → /index.html` rewrite, and was live 30 s later. 212 requests to it moved `sum by (pod) (rate(bex_static_server_requests_total[5m]))` to 0.46 and 0.18 req/s. The hits and misses rose on both pods (`-6qpsz` +159/+2, `-9b786` +50/+1), and the replica that did not own a path counted it in `bex_static_server_peer_forwards_total{result="forwarded"}` (w37/m1135).
- **`/metrics` is the site's:** `curl https://qa-20261222-m1133-static.onbex.co/metrics` answered 200 `text/html` with the same ETag and `<title>bex static site</title>` as `/`, the site's own headers (HSTS, `nosniff`, `public, max-age=0, s-maxage=300`) and no `# HELP` line. The `bex-static-server` Service and the headless `bex-static-server-peers` Service expose only `http=8080`. The readiness probe is still `tcpSocket: 8080`.
- **Panels and alerts:** Grafana's provisioned `grafana-dashboards-platform` ConfigMap holds `bex-api-gateways.json` (uid `bex-api-gateways`) with its eight static-server panels, and Grafana logs no provisioning error. Each of the panels' 15 queries answered `success` with series on production Prometheus. The counters with no events read 0: evictions, sheds and fallbacks. `StaticServerOriginHighErrorRate` and `StaticServerShedding` are loaded with `health: ok`, both `inactive`. Grafana's own UI was not opened: its basic auth is off and its login goes through OAuth.
- **Fixture:** `srv-dclec416g8gc73asrbbg` (disposable, Free plan, $0 at list price) lived 9 minutes (21:05:20–21:14:28Z). After the delete, `GET /v1/services/srv-dclec416g8gc73asrbbg` answers 404 and its host answers 404. The run's API key was revoked and its QA session logged out.
- **Next:** none. Every Definition of Done item holds, so t006 closes the milestone.
