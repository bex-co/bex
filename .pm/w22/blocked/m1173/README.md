# w22 · m1173 — The agent image keeps its heavy layers across deploys and is on every sandbox node before the first session after a deploy

**Worker:** worker22 **Goal:** a bex-api deploy no longer makes the next agent session wait about 85 s for a new agent image: a deploy changes only the layers whose inputs changed, the sandbox pool pulls the image before the first session, and the provision histogram counts the cold provisions it misses today. **Status:** blocked (t001, t002, t003, t005, t006 done in `8035b02327`, which bex-api and its agent image have run on production since 2026-12-15T10:08Z; t004 confirmed that the pre-pull runs on every sandbox node sessions use, counted 1 of the 5 pinned agent images, and its 7-day reading waits until 2026-12-22T10:08Z)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The profile install is its own stage keyed on `agent-profiles.json`, the driver is copied last, and apt refreshes on a date instead of every commit — **DONE** | 1h30 | — |
| [t002](done/t002.md) | A pre-pull DaemonSet on the sandbox pool, pinned in the same deploy step as the agent image — **DONE** | 1h | — |
| [t003](done/t003.md) | The provision and create histograms pre-create their label series, so a pod's first (cold) sample is counted — **DONE** | 30m | — |
| [t004](t004.md) | Production: changed layer bytes over 5 deploys, and the first dispatch after each deploy | 45m | t001, t002, t003 |
| [t005](done/t005.md) | Simplify — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Test coverage — **DONE** | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~4h50m**.

## Definition of done

1. Tests: a build that changes only driver code reuses the profile, apt and Go layers; gitops validation fails when the pre-pull DaemonSet's digest differs from bex-api's agent image; both histograms hold every series at count 0 before the first observation.
2. On production, 5 consecutive deploys after the pin each change at most 50 MB of compressed agent-image layers (before: 0.75 GB).
3. Over 7 days after the pin, no first dispatch after a deploy takes more than 10 s to reach Running (before: a median 89.2 s).
4. Over the same 7 days, the count of `bex_agent_session_provision_seconds` matches the database's dispatches within 2.

## Progress (2026-12-15)

- **t001, t002, t003, t005, t006 done.**
  - **Layers (t001).** The agent CLIs are the `agent-profiles` stage, built from `agent-profiles.json`, the profile installer (`install-profiles.ts` and the two modules it imports, compiled in `profile-installer`), the native binaries and Node 24, and copied into the image as one linked layer. The Go toolchain and the driver's runtime packages (`driver-deps`) are linked too. The driver's `dist/` and the manifest come last, followed by `install-profiles.js --check`, which verifies the agent CLIs layer without installing anything. [lego/agent-image/README.md § Layers across deploys](../../../../lego/agent-image/README.md#layers-across-deploys-w22m1173) describes it.
  - **Apt, not on a date.** `deploy.yml` passes the commit as `AGENT_APT_CHECK` to the `apt-plan` stage, which lists the `.deb` files apt would fetch (URI, size, SHA-256). The apt layer is cached on that list, so it is rebuilt by the first deploy after Debian ships an update and by no other. A date key would rebuild 150 MB a day with no update and hold an update back up to a day.
  - **Measured locally.** Two BuildKit v0.30.0 builds, the second with one driver file changed and a new `AGENT_APT_CHECK`, shared 35 of 37 layers; the two new ones total 0.2 MB compressed. The Go, Python and tool stages were stubbed to fit the shared VM's disk. Production's last five pins each changed 12 of 39 layers, 752 MB.
  - **Pre-pull (t002).** `bex-agent-image-prewarm`, a DaemonSet on the sandbox pool, runs the agent image's `/bin/true` as an init container beside a pause container, so the kubelet pulls the image when the pod starts and its image GC keeps it. It sits beside bex-api in `lego/operator/config/api/`, not `deploy/gitops/base/`: a kustomize replacement copies its image from bex-api's `BEX_AGENT_SESSION_IMAGE`, so the deploy's write-back moves both and `deploy.yml` and `scripts/ops/deploy-superseded.sh` are unchanged. `scripts/gitops-validate.sh` fails when the two differ, and its self-test moves the pin and pins the pre-pull by hand. It rolls with `maxSurge: 100%`, so a node keeps the previous pod and image until the new one holds the new image. Argo's `bex-operator` application tracks `main`, so it starts on the sandbox nodes with the image production already runs.
  - **Histograms (t003).** `bex_agent_session_provision_seconds{outcome}` and `bex_sandbox_create_seconds{outcome}` create every outcome's series at startup, at count 0.
  - **t005, t006.** `/simplify` changed two comments. `TestADriverChangeRebuildsOnlyTheDriversLayers` reads the Dockerfile as BuildKit's cache does for a build with no change, a driver change, a profile change and a Debian update, catches five edits that put a heavy layer back on the deploy path, and fails on the Dockerfile before this milestone. The histogram tests fail with their series loops removed.
- **Not run:** t002's `dev-N` check. A `dev-N` environment runs bex-api outside the cluster and has no sandbox pool; t004 checks the pre-pull on production.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 2. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 8 days to 2026-12-15):**
  - The first dispatch after a bex-api deploy reached Running in a median 89.2 s, and 24 of 35 deploys took over 30 s. Every other dispatch took 3.6 s.
  - That is 8.6% of first turns, and it raises their mean from about 3.8 s to 13.0 s.
  - In the OpenSandbox controller's log for 2026-12-14T21:00Z, the pod got its IP at +1.3 s and reached Running at +89 s.
  - Each deploy changes 12 of 39 agent image layers, 0.75 of 2.40 GB compressed, the same ones across the last 4 deploys: the agent CLI install (523 MB), the apt layer (150 MB) and the Go toolchain copy (71 MB). `AGENT_REBUILD=${{ github.sha }}` in `.github/workflows/deploy.yml` rebuilds every layer after it.
  - Nothing pre-pulls the agent image on sandbox nodes; `deploy/gitops/base/build-image-prewarm.yaml` covers only the tenant pool.
  - The dashboards hide it: the 7-day provision histogram shows 1 sample over 60 s, the database 24, because a series appears only on its first observation and `increase()` drops a new pod's first sample, the cold one.
- **Goal linkage:** pillar 5, [ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md), and observability ([ADR010](../../../../docs/ADR010-observability.md)): the provision histogram is where a cold start should show, and it hides exactly that one. [ADR059](../../../../docs/ADR059-agent-sandbox-hibernation.md) expected a cold pull to take about 23 s.
- **Expected outcome:** no session waits for an image pull after a deploy, a deploy ships tens of megabytes of agent image instead of 750, and the histogram shows cold provisions.
- **Why now:** bex-api deploys several times a day (35 times in 8 days), and each deploy costs the next session about 85 s that no dashboard shows.
- **Render parity omitted:** an image layout, a DaemonSet and a metric. No REST, GraphQL, MCP or dashboard field, semantic or error shape changes.

## Unblock record (2026-12-15T22:05Z)

- **Finding (verified on production, affects t004):** pin `6891292baf61` (commit `196bbabe0e`) carries `8035b02327`, and so did the pin before it, `e65ee82b85b8` (commit `02e4a6c9e7`, 10:00Z). The pin before that, `8332ebf9be91`, does not. The pin gate is clear.
  - **It reached production at 2026-12-15T10:08Z**, with m1172's `9bcfb28684`. bex-api's ReplicaSet created at 10:07:20Z was the first to start sessions from an agent image built from `e65ee82b85b8` (`fc7aab23…`), and its pods were ready by 10:07:41Z. Since 16:40:08Z bex-api starts them from `72496d02…`, built from `6891292baf61`.
  - The pre-pull DaemonSet was created at 06:36:53Z, when `8035b02327` reached `main` (Argo's `bex-operator` application tracks `main`), with the agent image production ran then.
- **The pre-pull runs on every sandbox node sessions use (t004 step 1).** `bex-system/bex-agent-image-prewarm` has 1 pod desired, ready and up to date, on `bex-sandbox-625vp-vqhxm`. Its init container ran bex-api's `BEX_AGENT_SESSION_IMAGE`, `bex-agent-sandbox@sha256:72496d02…`, and exited 0.
  - The pool's other node, `bm-bex-3121194`, carries w6/m331's `bex.co/metal-trial` taint, which neither the pre-pull nor the agent sandbox template (`deploy/opensandbox/batchsandbox-template.yaml`) tolerates. In the 16 h to 22:03Z, 39 pods outside the system namespaces ran on the Cloud node and none on the metal node. When m331's t010 removes the trial taint, the pre-pull schedules there unchanged; a template given the trial toleration instead would need it in the pre-pull too.
  - Each revision's pod, from kube-state-metrics' created and ready times: revision 1 (`469b807d…`, already on the node) was ready in 2 s at 06:36Z. Revision 2 (`fc7aab23…`, the first build of the new layout, 752 MB of new layers) pulled from 10:04:19Z to 10:05:48Z, 89 s, before bex-api's ReplicaSet with that image existed (10:07:20Z). Revision 3 (`72496d02…`) was ready in 3 s at 16:40:07Z, a second before bex-api's ReplicaSet with it. The node holds both images.
- **Layer bytes (definition of done point 2): 1 of the 5 pinned agent images counted.** Compressed layer sizes from `ghcr.io/bex-co/bex-agent-sandbox`'s linux/amd64 manifests, each image against the one the pin before it named:
  - `8332ebf9be91` (`469b807d…`, before the change): 12 of 39 layers new, 751.98 MB, as in the before figure.
  - `e65ee82b85b8` (`fc7aab23…`, the first build with `8035b02327`): 11 of 39 layers new, 751.89 MB. This is the one rebuild of the new stages the task expects, and it is not counted.
  - `6891292baf61` (`72496d02…`): 0 of 39 layers new, 0 MB, the first counted. Nothing between the two pins changes `lego/agent-image/` and Debian shipped no update, so the `apt-plan` list matched and every layer, the driver's included, was reused.
  - Still needed: the next 4 pins after `6891292baf61` (pin commit `196bbabe0e`), each at most 50 MB. Production pinned about 4 times a day this week.
- **First dispatch after each deploy (early read, not the 7-day figure).** Read from a `bex-db` replica in a read-only transaction (a turn's `created_at` to its `started_at`) and from Prometheus.
  - After the 10:07Z deploy, the first turn (10:55:05Z) reached Running in 3.3 s. After the 16:40Z deploy, the first (17:00:12Z) took 4.4 s. Before: a median 89.2 s.
  - From 10:08Z to 22:03Z the database has 19 turns, all in bex's own workspace, each Running in 3.2 to 4.5 s. `bex_agent_session_provision_seconds` counted 19 `running`, 0 `failed` and 0 `waiting`, all 19 at or under 5 s. Every bex-api pod's series starts at 0: pod `bex-api-659676b6b8-k5ln2` (since 16:43Z) has taken a single sample, and `increase()` counts it.
- **Remaining gate:** `date gate: 2026-12-22T10:08Z`, 7 days after `8035b02327` reached production. At about 4 pins a day, the 4 pins still needed come well before it. Prometheus keeps 30 days.
- **Next (t004, then t007):** at or after 2026-12-22T10:08Z, count the compressed layer bytes of the 4 pinned agent images after `6891292baf61` against definition of done point 2. Over 2026-12-15T10:08Z to 2026-12-22T10:08Z, list each deploy that moved bex-api's agent image and the first turn after it (at most 10 s from `created_at` to `started_at`), and compare the count of `bex_agent_session_provision_seconds` with the database's turns (within 2), against points 3 and 4. Check again that the pre-pull has a pod on every sandbox node that takes sessions. Then t007.
