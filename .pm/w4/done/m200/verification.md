# m200 verification: mixed stdout/stderr pod-log records

All times are UTC. The first sections are from 2026-10-11, on Kubernetes v1.34.9; § Production replay and local proof is from 2026-12-22, on v1.35.12. § Production producer identity is from 2026-12-24. **Status: production serves mixed records whole, on the pinned kubelet.**

## Producer remedy (t001)

The producer is Kubernetes **v1.34.9** (`release.conf`, `bex-worker.pkr.hcl`, `cluster.yaml` pins), commit `ad7c7374b74c04d07ea041d367ecb1a526bdf758`, `staging/src/k8s.io/cri-client/pkg/logs/logs.go` `ReadLogs`. Upstream `master` (2026-10-11) still writes each partial chunk straight through, so no newer release fixes this.

**Patch:** `infra/packer/log-record-framing/kubelet-cri-records.patch`. It adds a `recordAssembler` that keeps one pending record per stream:

- It holds the first chunk's time and payload, then writes the whole record with that timestamp when the stream's `F` chunk arrives.
- It holds at most 1 MiB per stream. Past that, the record streams on as before, but is still since-filtered by its first chunk.
- It flushes an unterminated record when a finite read stops, when the tail limit is reached, or when an exited container's follow ends.
- It skips a record whose first chunk is before `sinceTime`.
- `LimitBytes` truncation is unchanged.

**Unit tests** (in the patch; the Docker build runs them before building the binary):

- the interleaved replay, both finite and follow
- split streams
- literal timestamp-looking content
- an empty `F` line
- an empty first `P` chunk
- since-by-first-chunk
- the pending bound
- unterminated flush
- over-budget plus since

All upstream `pkg/logs` tests also pass. Run against the unpatched reader, the interleaved test fails: it shows the joined prefix and the orphan suffix.

**Real pod API (kind, isolated `m200-cri` cluster, deleted afterwards).** The fixture pod `python:3.13-alpine` wrote:

- short stdout and short stderr lines
- a 48,059-byte stdout-only JSON line, written in two parts 180 ms apart
- a 48,061-byte stdout JSON line whose two parts surround a 92-byte stderr JSON line

The CRI file held `P,P,F` for the solo line and `P,P,stderr F,F` for the mixed one. The same file was read with `kubectl logs --timestamps`:

| kubelet | message bytes | solo intact | mixed intact |
| --- | --- | --- | --- |
| stock v1.34.0 | 17, 17, 48059, **32860, 15293**, 12 | yes | **no** (32,768 + 92 joined, then the orphan suffix) |
| patched v1.34.9 (arm64 `42d34fb18a02…`) | 17, 17, 48059, **92, 48061**, 12 | yes | **yes** |
| patched, `-f` follow of a fresh pod | 17, 17, 48059, 92, 48061, 12 | yes | yes |

Other checks on the patched kubelet:

- Without `--timestamps`, the same complete records come back.
- `--limit-bytes=100` returns 100 bytes.
- `--tail=2` starts at the physical line holding the mixed record's last chunk, so it returns that 15,293-byte suffix. This is the existing physical-line tail behavior, documented in ADR010, and it is unchanged by the patch.
- `--since-time` is second-granular in the API, so the nanosecond-boundary case is covered by unit tests only.

## Artifact and node-image integration (t002, partial)

**Build recipe:** `infra/packer/log-record-framing/Dockerfile`.

- Pinned `golang:1.25.11-bookworm` digest, cross gcc, upstream commit plus the patch, and tests run before the build.
- It keeps `GitVersion` at `v1.34.9` with `GitTreeState:"dirty"`, so bootstrap's `kubelet --version` pin still matches.
- The build is reproducible. Two clean amd64 builds both gave sha256 `0857047b00faf0c9c56d19450f181c5d387d2a6e02f12d852a50fa56ced13809`.

**Publishing:** `.github/workflows/kubelet-artifact.yml`.

- It refuses any bytes other than the Packer pin, treats an existing tag as immutable, and passes `--latest=false` so `bex-cli/v0.3.2` stays the latest release.
- Run 38170126323 succeeded and created release `bex-kubelet/v1.34.9-cri-records.1` with `kubelet-linux-amd64` and its `.sha256`.

**Packer recipe:** `infra/packer/bex-worker.pkr.hcl`.

- It downloads the asset, checks it against `kubelet_amd64_sha256`, and installs it over the held package binary. It then re-checks `kubelet --version`.
- The snapshot name and the `bex.co/kubelet` label carry the sha256 prefix.
- `packer fmt -check` and `validate -syntax-only` pass.

**Guard:** `scripts/clusterapi-validate.sh` now fails if the pinned install step, the patch file or the version alignment drifts. A negative test (Dockerfile at v1.34.8) failed as expected, and the validator passes on the current tree.

**Not done, gated:**

- step 3: verify the baked and non-baked install paths and a node rollover
- step 4: canary worker provisioning and fixture service
- bootstrap sha256 assertion and rollback record

These steps need a `snapshot.yml` bake, which waits on the `production-snapshot` environment approval, and then a production node roll.

## Consumer audit (t003)

- **Code paths:**
  - Both pod-log factories are `logs.NewPodLogSource` and `logs.NewPodLogStream` (`internal/logs/podlogs.go`, wired once in `cmd/api/main.go`).
  - The finite reader serves datastore collection, the App wrapper and pre-deploy reads.
  - The follower serves App and build tails.
  - The Postgres and Key Value fallback shims reuse the same finite source.
- **No bex code change is needed:**
  - Every reader parses one `Timestamps:true` line per record.
  - The finite read sorts by timestamp, so a stderr record that completed first, with a later stamp, is ordered correctly.
  - The follow's held-unstamped-first-line rule now only meets the kubelet's own answers.
- **Test:** the backend test `TestPodReadersKeepInterleavedRecordsWhole` passes the patched producer's exact output shape (stderr first with the later stamp, then the 48 KB stdout record) through `Service.Logs` and `streamContainerLogs`, and both keep each record byte-exact.
- **Unchanged:** authorization, instance selection, quotas and the refusal classes. No product code changed.
- **Not exercised:**
  - CRLF and identical repeated payloads at the producer
  - non-web resource kinds
  - WebSocket, CLI and MCP
  - the `Stream` split option in a cluster (alpha, off), which is covered only by unit tests

## Simplify and tests (t006, t007)

**Simplify** ran three reviews. Fixes applied:

- since-filtering of over-budget continuations
- first-chunk time when the first `P` is empty
- the workflow reuses the validator's `pk_var` parser, takes version notes from the tag, triggers on the pin file and keeps tags immutable
- derived version parts, and shorter comments

**Suites:**

- patched `pkg/logs` passes, in the build and locally
- `lego/backend` `internal/logs` passes, plus `ship-gates` (real-dependency backend suite)
- `make lint`: 0 issues
- `clusterapi-validate.sh` and `github-actions-validate.sh` pass
- the Packer syntax check passes

**Follow-up:** `scripts (test)` turned red on 1f3d18dd3 because the image-pin guard misread `FROM --platform=` lines from m199's and m200's recipes. Fix 7a93270cf strips the flag, adds a self-test case that fails on the old guard, and inlines the Alloy build image digest.

**Not done:** the zero-Loki live-path check through a real local stack (t007 step 3). The live path's code is unchanged.

## Production replay and local proof (2026-12-22)

**Fixture.** Free image web service `srv-dcl2027e2svs73fm0p7g` (disposable) in `bex-canary`, running the program embedded in [finding.md](finding.md). Every batch was compared with the fixture's own expected strings, byte for byte.

| batch | SSE | REST | GraphQL |
| --- | --- | --- | --- |
| 24 KB control `b1` | 72, 72, 24065, 89, 24067: exact | exact | exact |
| 48 KB `b2`, new connection | 72, 72, 48065, 89, 48067: exact | exact | exact |
| 48 KB `b1`, new connection | 72, 72, 48065, 89, 48067: exact | exact | exact |

- Ids and nanosecond timestamps are equal across SSE and REST, and timestamps across REST and GraphQL.
- In both 48 KB batches the 48,067-byte stdout record arrives after the 89-byte stderr record while carrying the earlier, first-chunk stamp. That is the patched reader's behavior; the stock v1.35.0 reader below splits the same output.
- MCP `list_logs` and the CLI's `logs` return the same five records for `b2`. After a restart, the CLI's `logs --tail` received a new `b2` batch exact.
- **Dashboard**, search `qa-a179-b2-mixed`: exactly the two complete records (48,067 and 89 bytes) at 1440×1000 and 390×844, each in history, Live tail, after reload, toggled off and toggled on. No horizontal overflow at 390. Live is now the range picker's Live tail, not a switch.
- The replay ran on whichever Free nodes the scheduler picked. It does not show that every pool holds the same binary.

**w4/m96's four items**, on Starter cron `crn-dcl22sa7i63s73c2eqc0` (disposable):

1. Two scheduled runs and one manual run gave three sets of the same four lines, equal in REST and GraphQL. With six runs, the Logs page showed 18 marker rows (three per run) in history, Live tail, after reload and after toggling.
2. `qa-cron-success`, the same line with two trailing spaces, and a JSON string holding an escaped newline stayed distinct. A manual run tailed over SSE matched history exactly.
3. The successful runs read `successful`. A 300-second manual run canceled from the Runs page read `canceled`, with its start marker and no finish marker.
4. After deletion the cron's REST detail answered 404 and Overview no longer listed it.

**Cost and cleanup.** List-price total under $0.71: the web service was Free, and the cron job carries the $0.70 monthly minimum plus a few run-minutes of Starter time. Each fixture lived under 15 minutes. Both answer 404, the public URL answers 404, and the workspace inventory equals its baseline. The API key was revoked and the QA session logged out (401 afterwards).

**Live tail with Loki down, on a real kubelet.** An isolated kind cluster (deleted afterwards) ran the fixture, and a locally built bex-api read it with `BEX_LOKI_URL` pointing at a closed port. Token introspection was a loopback stub; the log path was real.

| kubelet | live SSE and `kubectl logs` |
| --- | --- |
| stock v1.35.0 | 72, 32840, 15297, 32857, 15299: corrupt |
| patched v1.35.12, arm64 `887466b01148…` | 72, 72, 48065, 89, 48067: exact |

- The arm64 kubelet came from the same Dockerfile and patch as the pinned amd64 artifact (`e7d1e31adc36…`); its build ran the patch's tests, which pass.
- The history read answered 500 with Loki unreachable. The tail was unaffected.
- **Edge records**, exact on both readers with 11 distinct ids: a Unicode record split inside a character around a stderr line, a CRLF line, a blank line, two identical stderr lines, a line that starts like a timestamp, trailing spaces, two 30 KB records interleaved across streams, and an unterminated last line.

**Interfaces checked otherwise.** The Key Value adapter answered history and a live subscription on production. The Postgres adapter is covered by its tests only, since `bex-canary` has no database. No product code changed; the `logs`, `postgres` and `keyvalue` backend packages and `clusterapi-validate.sh` pass.

**Render.** [Its logging page](https://render.com/docs/logging) documents retention and the 6,000-line limit, and nothing about stream interleaving or partial records. How Render's own producer behaves here was not probed.

**Not exercised:** node rollover, private services and workers, and build and pre-deploy tails.

**Rollback.** The 2026-12-18 rebuild left one snapshot, so there is no earlier one to re-label. Rolling back means a bake at the earlier pin.

## Production producer identity (2026-12-24)

The pin is `kubelet_amd64_sha256` in `infra/packer/bex-worker.pkr.hcl`: `e7d1e31adc36a9eff7fa51519e4fd5e2d354349ba94ca758ee5b733912762101`.

- **Snapshot.** `bex-worker-k8s-1-35-r20261218` (Hetzner image 470645022) carries `bex.co/kubelet=e7d1e31adc36`. All 19 production servers boot from that image.
- **Nodes.** The kubelet's full sha256 equals the pin on all 17 nodes read, which cover every pool:

| pool | nodes read | what was hashed |
| --- | --- | --- |
| control plane | 3 of 3 | `/usr/bin/kubelet` and the running process's `/proc/<pid>/exe` |
| tenant (`tenant-0`, `burst`, `lg`, `xl`) | 12 of 12 | `/usr/bin/kubelet` |
| platform | 1 of 3 | `/usr/bin/kubelet` |
| sandbox | 1 of 1 | `/usr/bin/kubelet` |

- **How.** Control planes over SSH with the pinned host key; tenant nodes through node-exporter's read-only host mount; platform and sandbox through one unprivileged pod each that mounted only that file. Both pods and the kubeconfig were deleted.
- **Not read:** two platform nodes, which boot the same image, and the running process outside the control plane.

m199's first-chunk history stamps are deployed and verified (w4/done/m199), which satisfies the combined-identity dependency. The 500 from history with Loki unreachable is filed as w4/864.
