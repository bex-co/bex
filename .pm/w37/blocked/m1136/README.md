# w37 · m1136 — Decouple `static-server` binary dependencies and add a binary-diff image pin so operator deploys stop wiping its cache

**Worker:** worker37 **Goal:** eliminate unnecessary `bex-static-server` pod restarts (and cache wipes) during unrelated operator deploys by decoupling `cmd/staticserver` from `lego/types/v1alpha1` and `internal/edgecache`, then pinning `static-server` independently via binary-diff in `scripts/ops/operator-pins.sh` using the safe two-commit GitOps rollout. **Status:** blocked (t001, t002, t003, t005, t006 done; t004 waits for the deploy after pin `7c3fdbc5b3`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Decouple `cmd/staticserver` from `lego/types/v1alpha1` and `internal/edgecache` and add a binary-identity regression test](done/t001.md) — **DONE** | 1h45m | — |
| t002 | [Add `static-server` (`/staticserver`) binary-diff pin and Deployment rollout support, and land Commit 1 initializing the pin in `bex.yaml`](done/t002.md) — **DONE** | 1h30m | w37/m1136/t001 |
| t003 | [Land Commit 2 switching `config/staticserver/deployment.yaml` to `static-server:latest` and updating pin validators after Argo syncs Commit 1](done/t003.md) — **DONE** | 45m | w37/m1136/t002 |
| t004 | [Verify in production that a subsequent non-`staticserver` operator deploy holds the `static-server` pin and rolls zero pods](t004.md) | 30m | w37/m1136/t003 |
| t005 | [Simplify](done/t005.md) — **DONE** | 15m | w37/m1136/t003 |
| t006 | [Test coverage](done/t006.md) — **DONE** | 35m | w37/m1136/t003 |
| t007 | [Closeout](t007.md) | 20m | w37/m1136/t004, w37/m1136/t005, w37/m1136/t006 |

## Definition of done

- `go list -deps ./cmd/staticserver` imports neither `github.com/bex-co/bex/lego/types/v1alpha1` nor `github.com/bex-co/bex/lego/operator/internal/edgecache`, and a build-overlay test proves editing an unrelated CRD or controller field leaves `/staticserver` byte-identical.
- `scripts/ops/operator-pins.sh`, `scripts/ops/deploy-superseded.sh`, `.github/workflows/deploy.yml`, `lego/operator/config/deploy/kustomization.yaml`, `lego/operator/Makefile`, `scripts/image-pin-validate.sh`, and `scripts/gitops-validate.sh` support the `static-server` pin mapped to `/staticserver` with Deployment rollout awareness (without breaking the `DaemonSet` `wait_for_proxies` contract pinned by `gitops-validate.sh`).
- Rollout strictly follows the two-commit GitOps sequence (`docs/ADR021-keyvalue-management.md`): Commit 1 adds `static-server=ghcr.io/bex-co/bex-operator@sha256:<current>` to `deploy/gitops/base/bex.yaml` and syncs cleanly; only afterward does Commit 2 change `config/staticserver/deployment.yaml` from `controller:latest` to `static-server:latest` (zero `ImagePullBackOff`).
- Live production verification confirms a non-`staticserver` operator deploy bumps `controller` while holding `static-server` on its existing digest and keeping `bex-static-server` pods unrolled (preserving their cache across deploys).

## Triage (2026-12-22, worker37)

**Work.** The premise held on `363405b411`: `go list -deps ./cmd/staticserver` named `lego/types/v1alpha1` and `internal/edgecache`, and `config/staticserver/deployment.yaml` ran `controller:latest`, so every operator deploy rolled `bex-static-server` whatever its binary. Of the 35 production deploys from 2026-12-08 to 2026-12-22, 24 changed a non-test file of a package `/staticserver` linked, most of them `lego/types/v1alpha1`; at most 9 touch one it links after t001. Re-checked against w37/m1133, w37/m1134 and w37/m1135: w37/m1135 made a roll costlier, not cheaper. Each replica's 4 GiB disk cache is an `emptyDir`, so a roll empties both, peer ownership re-hashes onto the new pod IPs, and a roll takes two surge-and-drain cycles (10 s drain, 25 s grace). Production showed it: both pods started 2026-12-22 07:16Z, when Argo synced w37/m1135's manifest onto the old image.

Deviations from the plan, all following its intent:

- The coupling was wider than t001 named. `internal/staticserver` itself read `v1alpha1` (the resolver, the route and header types, three header rules), `internal/appwatch` and `internal/edgecache` both linked `v1alpha1`, `internal/notserving` linked `edgecache`, and w37/m1134 and w37/m1135 had added `edgecache.NoneMatch`, `Rendezvous` and `EmptyDir` to the static server's needs.
- Render's cache rules moved into `internal/cachepolicy` (status header, response TTL policy, directives, `NoneMatch`, `Rendezvous`, `EmptyDir`), which `edgecache` now builds on, instead of a header-only leaf. The App view lives in `internal/staticserver/crd.go`, beside the resolver that reads it, not in `cmd/staticserver`. The view copies the two header rules too (`ReservedStaticHeader`, `CrossTenantSetCookie`), pinned by a drift test, so the push touches neither `lego/types` nor bex-api. The SNI proxies' view checker and binary builder became `internal/pintest`, shared by both proofs.
- The SNI pins are `kv-sni-proxy`/`pg-sni-proxy`, not `postgres-proxy`/`keyvalue-proxy`.

## Blocked (2026-12-22)

t004 needs two production deploys that have not run yet. The first deploy carrying `aee70216d9` moves `static-server=` once: its `/staticserver` holds w37/m1133, w37/m1134, w37/m1135 and w37/m1136/t001, and the static server's first roll since then lands them. Production's newest pin, for `882ad4b76eee`, came at 04:52Z and predates all of them. The next deploy after it must then log `static-server: kept … /staticserver is byte-identical`, and both pods must keep their UIDs, start times and 0 restarts. The resumed worker checks the deploy log and the pods with `scripts/ops/fetch-app-kubeconfig.sh` (outside the repo) and records the evidence here. If the newest pin is still the first one carrying `aee70216d9`, it parks again with that pin's producer commit as the gate. The decoupling holds for any deploy that leaves the 10 allowlisted packages, `lego/Dockerfile` and the dependencies in `go.mod` alone, so most deploys qualify.

## Evidence

**First deploy (gate check 2026-12-22T21:25Z, worker37).** Production pin `7c3fdbc5b3` (images of `d5815b32e711`, deploy run 51067071664) is the first carrying `aee70216d9`. Its write-back logged `moved: /staticserver changed (59acb705… → 1e6f2260…)` and `static-server: moved to sha256:3d8d35d6df20…`, and `bex-static-server` rolled out once. Live afterwards: the Deployment runs `bex-operator@sha256:3d8d35d6df20…` (generation 13, 2/2 ready), the same digest `deploy/gitops/base/bex.yaml` pins for both `controller=` and `static-server=`; its two pods `bex-static-server-65fdd97f68-6qpsz` (started 15:39:07Z) and `-9b786` (15:39:43Z) are ready with 0 restarts. The deploy before it, run 51037406250 for `b83c0c07cd7f`, failed its write-back as expected: `production input deploy/gitops/base/bex.yaml changed beyond its generated digest; refusing stale digest write-back`, because w37/m1136/t002 and w37/m1136/t003 edited that file after its images were built. Every deploy run since 15:34Z concluded success with build and deploy skipped (the pin was under 6 h old; 40 deployable commits wait) or was cancelled by a newer push, so no second pin exists yet. Since `d5815b32e711`, `/staticserver`'s inputs changed only in `lego/Dockerfile` (a new `static-publish` build step, `f330631eb8`) and a `_test.go` file, so the next deploy should hold the pin.

**Next:** the first pin whose producer carries `7c3fdbc5b3`. Its deploy log must say `static-server: kept … /staticserver is byte-identical`, and both pods above must keep their names, UIDs, start times and 0 restarts. If that deploy moved `static-server=` instead, park again naming its pin commit.

## Source + Goal linkage

- **Source:** `/pm-brainstorm` static-hosting performance diagnosis (`0f1c35c17efe`, agent-verified 2026-12-14 — diffing 19 consecutive production operator deploys on 2026-12-09–2026-12-14 proved 17/19 changed `/staticserver` SHA-256 solely via `lego/types/v1alpha1` and `internal/edgecache`): [main.go](../../../../lego/operator/cmd/staticserver/main.go), [cachestatus.go](../../../../lego/operator/internal/staticserver/cachestatus.go), [crd.go](../../../../lego/operator/internal/sniproxy/crd.go), [operator-pins.sh](../../../../scripts/ops/operator-pins.sh), [deploy-superseded.sh](../../../../scripts/ops/deploy-superseded.sh), [image-pin-validate.sh](../../../../scripts/image-pin-validate.sh), [gitops-validate.sh](../../../../scripts/gitops-validate.sh), [deploy.yml](../../../../.github/workflows/deploy.yml), [bex.yaml](../../../../deploy/gitops/base/bex.yaml), [deployment.yaml](../../../../lego/operator/config/staticserver/deployment.yaml), [ADR021](../../../../docs/ADR021-keyvalue-management.md).
- **Goal linkage:** [ADR008](../../../../docs/ADR008-vision.md) (consistently fast static hosting) and [ADR029](../../../../docs/ADR029-static-sites.md) (avoiding deploy-induced cache wipes and Wasabi egress spikes).
- **Expected outcome:** Routine operator, Postgres, Key Value, and API-type deploys stop restarting `bex-static-server`, so the RAM/disk cache built in [m1135](../../done/m1135/README.md) stays warm for days/weeks instead of wiping multiple times per day.
- **Why now:** Pinning `static-server` alone without decoupling `v1alpha1`/`edgecache` would hold on only 2/19 (11%) deploys; pairing dependency decoupling with the binary-diff pin unlocks ~90%+ deploy survival and protects `m1135`'s 4 GiB disk cache from constant cold-start thrash.
- **Render parity:** Omitted — internal build/deploy packaging and GitOps pin hygiene with zero customer-facing API, MCP, or dashboard changes.
