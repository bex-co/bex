# w22 · m1173 — The agent image keeps its heavy layers across deploys and is on every sandbox node before the first session after a deploy

**Worker:** worker22 **Goal:** a bex-api deploy no longer makes the next agent session wait about 85 s for a new agent image: a deploy changes only the layers whose inputs changed, the sandbox pool pulls the image before the first session, and the provision histogram counts the cold provisions it misses today. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The profile install is its own stage keyed on `agent-profiles.json`, the driver is copied last, and apt refreshes on a date instead of every commit | 1h30 | — |
| [t002](t002.md) | A pre-pull DaemonSet on the sandbox pool, pinned in the same deploy step as the agent image | 1h | — |
| [t003](t003.md) | The provision and create histograms pre-create their label series, so a pod's first (cold) sample is counted | 30m | — |
| [t004](t004.md) | Production: changed layer bytes over 5 deploys, and the first dispatch after each deploy | 45m | t001, t002, t003 |
| [t005](t005.md) | Simplify | 15m | t004 |
| [t006](t006.md) | Test coverage | 40m | t004 |
| [t007](t007.md) | Closeout | 10m | t006 |

Total: **7 tasks, ~4h50m**.

## Definition of done

1. Tests: a build that changes only driver code reuses the profile, apt and Go layers; gitops validation fails when the pre-pull DaemonSet's digest differs from bex-api's agent image; both histograms hold every series at count 0 before the first observation.
2. On production, 5 consecutive deploys after the pin each change at most 50 MB of compressed agent-image layers (before: 0.75 GB).
3. Over 7 days after the pin, no first dispatch after a deploy takes more than 10 s to reach Running (before: a median 89.2 s).
4. Over the same 7 days, the count of `bex_agent_session_provision_seconds` matches the database's dispatches within 2.

## Source + Goal linkage

- **Source:** `/pm-brainstorm for w22 diagnose where we need performance optimization`, 2026-12-14 (third run), item 2. From a read-only investigation of production the same day, filed by `/pm`.
- **Evidence (production, 8 days to 2026-12-15):**
  - The first dispatch after a bex-api deploy reached Running in a median 89.2 s, and 24 of 35 deploys took over 30 s. Every other dispatch took 3.6 s.
  - That is 8.6% of first turns, and it raises their mean from about 3.8 s to 13.0 s.
  - In the OpenSandbox controller's log for 2026-12-14T21:00Z, the pod got its IP at +1.3 s and reached Running at +89 s.
  - Each deploy changes 12 of 39 agent image layers, 0.75 of 2.40 GB compressed, the same ones across the last 4 deploys: the agent CLI install (523 MB), the apt layer (150 MB) and the Go toolchain copy (71 MB). `AGENT_REBUILD=${{ github.sha }}` in `.github/workflows/deploy.yml` rebuilds every layer after it.
  - Nothing pre-pulls the agent image on sandbox nodes; `deploy/gitops/base/build-image-prewarm.yaml` covers only the tenant pool.
  - The dashboards hide it: the 7-day provision histogram shows 1 sample over 60 s, the database 24, because a series appears only on its first observation and `increase()` drops a new pod's first sample, the cold one.
- **Goal linkage:** pillar 5, [ADR047](../../../docs/ADR047-cloud-coding-agent-sessions.md), and observability ([ADR010](../../../docs/ADR010-observability.md)): the provision histogram is where a cold start should show, and it hides exactly that one. [ADR059](../../../docs/ADR059-agent-sandbox-hibernation.md) expected a cold pull to take about 23 s.
- **Expected outcome:** no session waits for an image pull after a deploy, a deploy ships tens of megabytes of agent image instead of 750, and the histogram shows cold provisions.
- **Why now:** bex-api deploys several times a day (35 times in 8 days), and each deploy costs the next session about 85 s that no dashboard shows.
- **Render parity omitted:** an image layout, a DaemonSet and a metric. No REST, GraphQL, MCP or dashboard field, semantic or error shape changes.
