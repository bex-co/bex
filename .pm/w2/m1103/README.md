# w2 · m1103 — Datadog log stream lines carry Render's `deploy:` and `build:` tags

**Worker:** worker2 **Goal:** each line a log stream sends to Datadog carries `ddtags` `deploy:<dep-id>,build:<bld-id>,level:<level>` as Render's payload example does, so a Datadog user can filter and alert by deploy; a tag bex has no id for is left out, never sent empty. **Status:** todo (t004 walks dev-2, which is up with no FAIL since 2026-12-26; then t008)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Decide how the forwarder learns a line's deploy and build, and whether every Render deploy has a build id | 45m | — — **DONE** |
| [t002](done/t002.md) | The forwarder's directory maps an instance to its deploy and build | 1h15m | t001 — **DONE** |
| [t003](done/t003.md) | Datadog's `ddtags` read `deploy:<id>,build:<id>,level:<level>`, leaving out a tag bex has no id for | 30m | t002 — **DONE** |
| [t004](t004.md) | Walk on dev-2: a deploy switch changes the tags | 30m | t003 |
| [t005](done/t005.md) | Render parity | 30m | t004 — **DONE** |
| [t006](done/t006.md) | Simplify | 20m | t005 — **DONE** |
| [t007](done/t007.md) | Test coverage | 40m | t005 — **DONE** |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, ~4h40m**.

## Definition of done

1. A Datadog payload's `ddtags` is `deploy:<id>,build:<id>,level:<level>` in Render's order, `build:` left out for a deploy bex mints no build id for, and `level:info` for a line with no level; tests cover each case.
2. Two instances of one service on different deploys tag their lines with their own deploy ids (test), and on dev-2 a redeploy's lines switch to the new deploy id, payloads recorded in ADR129 with the revision.
3. ADR129 § HTTPS providers names where each tag comes from; if `build:` is missing for some deploys, the ADR018 _Log streams (external drains)_ row says so as ◐ pending the user's sign-off, with a follow-up note for minting build ids. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-13), item 4, filed by `/pm to w2`.
- **Render:** [datadog](https://render.com/docs/datadog#stream-logs) shows each log as `{"message", "ddsource": "render", "service", "hostname", "ddtags": "deploy:dep-1,build:bld-1,level:info"}`.
- **Verified in code (`92d4cfffb2`):** `datadog.encode` sends `"ddtags": "level:" + level(l)` only (`lego/backend/internal/logforward/https.go:147`); ADR129 § HTTPS providers calls the payload "Render's own example" while it leaves out two of its three tags. Loki labels and the forwarder's directory carry no deploy; `bld-` ids exist only for Build Source builds (`lego/backend/internal/id/id.go:181`).
- **Goal linkage:** [ADR008 Render parity first](../../../docs/ADR008-vision.md#render-parity-first); [ADR129](../../../docs/ADR129-telemetry-streams.md) § HTTPS providers (w6/m1005).
- **Expected outcome:** Datadog users moving from Render keep their per-deploy facets, monitors and dashboards.
- **Why now:** w6/m1005 shipped the Datadog intake on 2026-12-12; users build monitors on tags, so the tag set should be Render's before streams carry real traffic, not changed under them later.
- **Risk:** the deploy lookup per line must not slow the forwarder or go stale mid-rollout; t001 weighs both before any code.
- **Render parity task:** included (t005). The JSON Datadog receives changes; REST, GraphQL, MCP and the dashboard do not.

## Gate correction (2026-12-26)

- **Source:** existing rule, not a user decision. AGENTS.md pre-approves local dev environments, `scripts/dev-env.sh <N>` and `scripts/mock-cluster.sh`, destructive recovery included, so this gate was never the user's: a worker runs `bash scripts/dev-env.sh 2 up` until `bash scripts/dev-env.sh 2 status` shows no FAIL, then walks.
- **State on 2026-12-26:** the shared kind cluster `bex` was up with a default StorageClass (`local-path`, `[ok]` in the status), and `dev-env.sh 2 up` refreshed dev-2's kubeconfig, whose stale API port had caused the earlier `cluster API not answering` FAIL. Its remaining FAILs were the cluster's API server timing out while the host's load average was about 150; rerun `up` when the host is quieter.

## Unblock record (2026-12-26)

- **Source:** verified finding, not a user decision. `bash scripts/dev-env.sh 2 up` exited 0, and `bash scripts/dev-env.sh 2 status` shows no FAIL: the cluster answers with every node Ready, the default StorageClass is present, and CNPG, Loki, Prometheus and bex-api are ready.
- **Decision:** none needed, and no scope change.
- **Next:** t004's walk, then t008, on dev-2. If dev-2 fails again before the walk, run `bash scripts/dev-env.sh 2 up` (pre-approved) before parking.
