# Runbook: free a full pool of sandbox commands and file transfers

**What it is:** a sandbox's commands, run sessions and file transfers (Render's `exec`, the SDKs' `spawn()`, `sandboxes copy`) stream through `bex-system/bex-ssh-gateway`. Each gateway replica holds a fixed number of them at once, in pools that every workspace shares ([ADR104 § Concurrent commands and transfers](../ADR104-sandbox-render-parity.md#concurrent-commands-and-transfers-w22m623)):

- **Callers**, `BEX_SANDBOX_MAX_STREAMS` (400 a replica): every caller's commands, run sessions and transfers, with no share per user below the pool, as signed off on 2026-12-06 ([ADR018 § Render operation omissions](../ADR018/render-operation-omissions.md)). Past it the replica answers the next one, whichever workspace it is for, with `429 rate_limited` and "too many sandbox commands and file transfers are running at once; retry in 1 second". What runs keeps running.
- **Detached**, `BEX_SANDBOX_MAX_DETACHED_STREAMS` (100 a replica): commands whose client disconnected, which the gateway reads on to their end so that their output keeps reaching the sandbox's log ([ADR104 § Sandbox logs](../ADR104-sandbox-render-parity.md#sandbox-logs-w1m757), After a disconnect).
- bex-api's own streams (agent sessions' reads and copies, the command probe) have a third pool, which callers cannot fill.

`bex_ssh_gateway_active_sandbox_streams{pool}` counts what each replica holds and `bex_ssh_gateway_limit_rejections_total{scope}` what it refused: `sandbox_global` for the caller pool, `sandbox_detached` for the detached one. The bex-api + gateways dashboard draws both ("SSH gateway active sessions / channels / sandbox streams" and "SSH gateway rejections …"). The gateway's Service picks a replica for each request, so while one replica is full, part of the requests fail and a retry can land on the other.

**When a stream ends.** When its command ends or its transfer completes; when its sandbox is deleted; when its caller loses the workspace, which the gateway rechecks every minute (a member removed, an API key revoked or narrowed); and at the latest after `BEX_SSH_SESSION_TIMEOUT` (4 h) for a command and 5 minutes for a transfer. A command whose client disconnects moves to the detached pool. Restarting the gateway frees nothing soon: a release keeps the streams it carries for up to an hour ([ADR035 § Sessions across a gateway release](../ADR035-ssh.md#sessions-across-a-gateway-release-w6m482)), and then ends every workspace's streams, not only the holder's.

## The caller pool is full

`SandboxStreamsAtCapacity` pages when a replica has refused callers for five minutes.

1. **Which replica.** In Grafana's Explore, on Prometheus: `sum by (pod) (bex_ssh_gateway_active_sandbox_streams{pool="caller"})` against `BEX_SANDBOX_MAX_STREAMS`, and `sum by (pod) (increase(bex_ssh_gateway_limit_rejections_total{scope="sandbox_global"}[5m]))`.
2. **Who holds it.** The gauge names no caller. bex-api records every command, run session and transfer in `sandbox_executions`, and refreshes `seen_at` on a running one every 30 seconds while its client is connected. In the `bex` database, reached as [bex-db-statements](bex-db-statements.md) says:

   ```sql
   -- Streams running now, by workspace and by the person each was started for.
   SELECT workspace_id, subject, count(*) AS streams, min(started_at) AS oldest
   FROM sandbox_executions
   WHERE stopped_at IS NULL AND seen_at > now() - interval '2 minutes'
   GROUP BY workspace_id, subject
   ORDER BY streams DESC
   LIMIT 10;

   -- One workspace's, by sandbox.
   SELECT sandbox_id, type, count(*) AS streams
   FROM sandbox_executions
   WHERE workspace_id = 'tea-…' AND stopped_at IS NULL AND seen_at > now() - interval '2 minutes'
   GROUP BY sandbox_id, type
   ORDER BY streams DESC;
   ```

   `subject` is the person, also for a stream an API key started (then the key's creator, when the key records one). The rows do not say which replica carries a stream, so compare them with the pools of both replicas together.

3. **Decide.**
   - **Ordinary work:** the streams are spread over many workspaces, or one workspace runs many commands at once that do end (a fanned-out test suite, an agent framework). Render documents no limit on commands at once, so the answer is capacity: raise `replicas` in `lego/operator/config/ssh/deployment.yaml` and merge, since Argo CD's `selfHeal` reverts a `kubectl scale`. Each replica brings a full pool. When one workspace's load causes it for long, tell its owner.
   - **Abuse:** one workspace holds most of the pool with streams that do no work, or holds it again after it was contacted. End its streams by deleting the sandboxes they run in: `kubectl -n <ws>-sandbox get batchsandboxes,pods -o wide` lists them (the Pods carry `bex.co/sandbox-id`), and `kubectl -n <ws>-sandbox delete batchsandbox <name>` deletes one, which ends every stream into it. A deleted sandbox is gone with its disk, as when its owner deletes it, so this is for abuse only, as in `SandboxWorkspaceEgressHigh`. The workspace's owner can instead end one person's streams within a minute by removing the member or revoking the API key that started them.
4. **Check it cleared.** The refusals above fall to 0, and the alert resolves once five minutes pass without one.

## The detached pool is full

`SandboxDetachedStreamsAtCapacity` warns when a replica has had to stop reading commands whose client left, for five minutes. Nobody is refused: new commands still start. A command whose client leaves while the pool is full runs on unread, and once it has written about 128 KiB more, its output stops reaching the sandbox's log and it waits. The pool frees as the commands in it end, at the latest after `BEX_SSH_SESSION_TIMEOUT`.

1. **Which replica.** `sum by (pod) (bex_ssh_gateway_active_sandbox_streams{pool="detached"})`.
2. **Whose commands.** A command whose client left keeps an open record that bex-api no longer refreshes:

   ```sql
   SELECT workspace_id, subject, count(*) AS commands
   FROM sandbox_executions
   WHERE type = 'runs' AND stopped_at IS NULL
     AND seen_at < now() - interval '2 minutes' AND started_at > now() - interval '4 hours'
   GROUP BY workspace_id, subject
   ORDER BY commands DESC
   LIMIT 10;
   ```

   It counts high: a record also stays open when bex-api restarted during its stream, until a read of the sandbox's command history closes it.

3. **Decide** as for the caller pool: many workspaces' ordinary commands take replicas, and a workspace that leaves commands running unread in numbers no work needs is abuse, handled through its sandboxes.

## Checked on dev-22 (2026-12-29)

- The three SQL statements ran read-only against dev-22's `bex` database, in the shape above. The stack had run no sandbox command, so they returned no rows.
- The Prometheus queries did not run against a gateway: dev-22's Prometheus scrapes none, and the shared mock cluster's `bex-ssh-gateway` was not running. The series and labels they read are the gateway's own (`lego/backend/internal/sshgateway/metrics.go`), and the promtool cases in `deploy/gitops/base/rules/ssh_gateway_alerts_test.yml` evaluate the alerts on them.
- `kubectl -n <ws>-sandbox get batchsandboxes,pods -o wide` ran on the mock cluster. `kubectl delete batchsandbox` did not run for this runbook.
