# w22 · m1173 — The agent image keeps its heavy layers across deploys and is on every sandbox node before the first session after a deploy

**Worker:** worker22 **Goal:** a bex-api deploy no longer makes the next agent session wait about 85 s for a new agent image: a deploy changes only the layers whose inputs changed, the sandbox pool pulls the image before the first session, and the provision histogram counts the cold provisions it misses today. **Status:** blocked (t001, t002, t003, t005, t006 done in `8035b02327`; t004 waits for production's pin to carry it, then measures 5 deploys and 7 days)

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
  - **Pre-pull (t002).** `bex-agent-image-prewarm`, a DaemonSet on the sandbox pool, runs the agent image's `/bin/true` as an init container beside a pause container, so the kubelet pulls the image when the pod starts and its image GC keeps it. It sits beside bex-api in `lego/operator/config/api/`, not `deploy/gitops/base/`: a kustomize replacement copies its image from bex-api's `BEX_AGENT_SESSION_IMAGE`, so the deploy's write-back moves both and `deploy.yml` and `scripts/deploy-superseded.sh` are unchanged. `scripts/gitops-validate.sh` fails when the two differ, and its self-test moves the pin and pins the pre-pull by hand. It rolls with `maxSurge: 100%`, so a node keeps the previous pod and image until the new one holds the new image. Argo's `bex-operator` application tracks `main`, so it starts on the sandbox nodes with the image production already runs.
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
