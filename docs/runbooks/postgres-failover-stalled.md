# Runbook: a Postgres failover held by a WAL receiver

**What it is:** a database with a standby lost its primary's node, and CloudNativePG does not promote the standby. It waits until no standby has a WAL receiver, and one is left that will never end by itself. End that one process, and the promotion follows within seconds.

A Cluster whose standbys run bex's CloudNativePG build `bex.8` or later ends such a receiver itself in about 6 s ([ADR092 § The CloudNativePG build](../ADR092-postgres-extension-supply.md#the-cloudnativepg-build-w21m606), patch `0006`). Expect this only on an older build, or on a standby whose `primary_conninfo` shows no `keepalives_idle` (the check below prints it).

## The alert

`PostgresHAWithoutPrimary` (critical) fires when a Cluster with a standby has had no primary for 3 minutes, on the platform's databases and on a tenant's. It says that a failover has not finished, whatever the cause. A failover held by a WAL receiver is the one cause seen so far, so run the check below first. When it does not match:

- **`status.targetPrimary` names the standby**, and `status.currentPrimary` does not follow. The operator has chosen, and the standby is not finishing its promotion: read its log (`kubectl -n <namespace> logs <standby pod> -c postgres --tail=100`).
- **`status.targetPrimary` still equals `status.currentPrimary`.** The operator has not started a failover. Read why in its log (`kubectl -n cnpg-system logs deploy/cnpg-operator-cloudnative-pg --tail=200`), and check that the standby's Pod is Ready: a standby that is down too cannot be promoted. For a tenant's database whose primary's node is silent, bex's operator starts the failover itself, and the Database's events say why when it did not (`NodeFailoverRefused`, [ADR009](../ADR009-postgresql-management.md#a-node-that-hangs-or-loses-its-network-w6m1094)).
- **`status.currentPrimary` changes by itself** while you look. The failover was slow, and the alert clears within 2 minutes.

The alert reads the operator's view of the Cluster through kube-state-metrics, so it is late when the lost node also ran kube-state-metrics or Prometheus: it starts counting once they run elsewhere.

## The symptom

- The Cluster has had no working primary for more than about 2 minutes, and `status.targetPrimary` is `pending`:

  ```bash
  kubectl -n <namespace> get cluster.postgresql.cnpg.io <cluster> -o jsonpath='{.status.currentPrimary} {.status.targetPrimary}{"\n"}'
  ```

- The operator (`cnpg-system`) repeats `Waiting for all WAL receivers to be down to elect a new primary` for that Cluster for more than a minute. A healthy failover logs it for a few seconds at most.

## The check

On the standby (the instance that is not `status.currentPrimary`), run this twice, 15 seconds apart:

```bash
kubectl -n <namespace> exec <standby pod> -c postgres -- psql -xc "SELECT r.pid, r.status, backend_start, last_msg_receipt_time, now(), wait_event, conninfo FROM pg_stat_wal_receiver r JOIN pg_stat_activity USING (pid)"
```

It is this failure when all of these hold:

- there is a row, with the same `pid` both times;
- `last_msg_receipt_time` does not move, and is close to `backend_start`;
- `wait_event` is `LibpqwalreceiverReceive`.

`status` says `streaming` either way, so it tells nothing.

## When not to do it

- **`last_msg_receipt_time` moves.** The primary still answers, and this is another problem.
- **The primary's node still runs.** If its Pod may still be serving, find out why the operator calls it unhealthy first. CloudNativePG waits for the receiver so that the standby has all the primary sent before it is promoted.

## The action

Ask that one process to end, on the standby:

```bash
kubectl -n <namespace> exec <standby pod> -c postgres -- bash -c 'kill -TERM "$(psql -Atqc "SELECT pid FROM pg_stat_wal_receiver")"'
```

- `pg_terminate_backend` does not work here: it answers `PID … is not a PostgreSQL backend process`, because a WAL receiver is an auxiliary process.
- PostgreSQL starts another receiver a few seconds later. It cannot reach the dead primary, so it never appears in `pg_stat_wal_receiver` and holds nothing.
- Do not restart the standby or delete its Pod: it is the only copy that can be promoted.

Then watch `status.currentPrimary` change to the standby. It took 24 s on production on 2026-12-15, and 19 s in the local drill ([ADR009](../ADR009-postgresql-management.md#a-failover-held-by-a-wal-receiver-w1m1202)).

## The cause

PostgreSQL applies `wal_receiver_timeout` only once a receiver streams. While it is still connecting (up to the answer to `IDENTIFY_SYSTEM` or `START_REPLICATION`) it waits with no limit. `tcp_user_timeout`, which CloudNativePG sets, needs unacknowledged data or a keepalive probe, and the first probe goes out after the kernel's two hours. A receiver started while the primary's node is failing can stop there: the node's kernel acknowledged its question, and nothing ever answers it. On 2026-12-15 one held production's sign-in database for 18 minutes ([w1/m1202](../../.pm/w1/done/m1202/README.md)).
