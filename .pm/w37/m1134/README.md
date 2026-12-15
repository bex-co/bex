# w37 · m1134 — Fix `static-server` hot-path waste: `304` fast-path before compression/leases, exact-size S3 reads, tuned Wasabi HTTP transport, and realistic CPU/concurrency bounds

**Worker:** worker37 **Goal:** eliminate wasted Brotli CPU, Wasabi stored-variant GETs, and live-body leases on `304 Not Modified` revalidations, cut buffered-fetch transient heap churn, tune the Wasabi HTTP connection pool, and right-size `fetchGate`, encode, and CPU bounds so cold multi-asset page loads stop degrading to uncompressed identity or `503`. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Short-circuit `If-None-Match` (`304`) in `serveObject` before `leaseBody` and `encodeBody`](t001.md) | 1h | — |
| t002 | [Read exact-size slices from known `ContentLength` in `s3origin.go` and tune the Wasabi HTTP transport via `awshttp.NewBuildableClient()`](t002.md) | 45m | — |
| t003 | [Implement two-phase header/actual-size `fetchGate` byte reservation and raise concurrency, encode, and CPU bounds within the 50% cgroup ceiling](t003.md) | 1h30m | w37/m1134/t002 |
| t004 | [Simplify](t004.md) | 15m | w37/m1134/t001, w37/m1134/t003 |
| t005 | [Test coverage](t005.md) | 30m | w37/m1134/t001, w37/m1134/t003 |
| t006 | [Closeout](t006.md) | 10m | w37/m1134/t004, w37/m1134/t005 |

## Definition of done

- Conditional `If-None-Match` `GET`/`HEAD` requests (including `If-None-Match: *` even when `tag == ""`) return Render's exact `304` headers (strong `ETag`, `Last-Modified`, `Cache-Control`, `Vary`, `CF-Cache-Status`, HSTS, `nosniff`, custom headers; no `Content-Type`/`Content-Length`/`Content-Encoding`/`Accept-Ranges`) with zero `liveBodies` leases, zero on-the-fly Brotli/gzip encodes, and zero `storedVariant` Wasabi S3 GETs — even when `liveBodies` has 0 bytes free — while non-304 `liveBodies` 503 sheds still strip generated `ETag` and default `Cache-Control`.
- `S3Origin.Get` pre-allocates exact-size slices (`cap == len`) when `out.ContentLength != nil` (distinguishing `nil` vs `0` and rejecting truncated or overlong streams), and `NewS3Origin` uses `awshttp.NewBuildableClient()` with `MaxIdleConnsPerHost >= defaultMaxConcurrentFetches + defaultMaxStreams`, `ResponseHeaderTimeout: 10s`, and `DialTimeout: 10s`.
- Two-phase `fetchGate` reserves exact `*out.ContentLength` (or `maxOriginObjectBytes` when unknown/negative, `0` when streamed) non-blockingly before draining; `defaultMaxClientFetches < defaultMaxSiteFetches < defaultMaxConcurrentFetches`, `encodeWorkingSet <= defaultMaxLiveBodyBytes/2`, and `cache + liveBodies + inflightBytes <= cgroupLimitBytes/2` (`1024 MiB`) all hold in `budget_test.go`, and `config/staticserver/deployment.yaml` raises CPU to `requests: 100m`, `limits: "2"`.
- A simulated cold 40-asset page load (20 ms origin RTT) completes with zero `503`s and 100% Brotli for eligible assets, and `go test -race ./internal/staticserver/... ./cmd/staticserver/...` + `scripts/gitops-validate.sh` pass.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` static-hosting performance diagnosis (`0f1c35c17efe`, agent-verified 2026-12-14): [staticserver.go](../../../lego/operator/internal/staticserver/staticserver.go), [s3origin.go](../../../lego/operator/internal/staticserver/s3origin.go), [fetchgate.go](../../../lego/operator/internal/staticserver/fetchgate.go), [encoding.go](../../../lego/operator/internal/staticserver/encoding.go), [clientkey.go](../../../lego/operator/internal/staticserver/clientkey.go), [budget_test.go](../../../lego/operator/internal/staticserver/budget_test.go), [deployment.yaml](../../../lego/operator/config/staticserver/deployment.yaml).
- **Goal linkage:** [ADR008](../../../docs/ADR008-vision.md) (Render-grade static-site speed and reliability) and [ADR029](../../../docs/ADR029-static-sites.md) (Wasabi fair-use egress protection).
- **Expected outcome:** Near-zero CPU/S3 cost on repeat-visit `304` revalidations (which fire on every visit under Render's `max-age=0` default), ~2–2.5× lower peak transient heap churn on buffered misses, zero TLS handshake churn on Wasabi bursts `> 10` conns, and cold multi-asset pages loading without `503`s or uncompressed fallback.
- **Why now:** `w8-routine/358` made `max-age=0` the default for all static sites, putting `304` on the critical path for every returning visitor; these fixes are surgical, self-contained, and require no architectural migration.
- **Render parity:** Omitted — internal `static-server` request/origin optimization with no REST, GraphQL, MCP, or dashboard surface change; all Render static-site wire contracts (`ETag`, `Last-Modified`, `304`, `Cache-Control`, `CF-Cache-Status`) remain byte-identical.
