# w10 · m1181 — The warning digest arrives once a day, as ADR010 promises, and its rules stop re-sending it

**Worker:** worker10 **Goal:** the `platform-digest` receiver sends at most one email a day at 08:00 Pacific; the warning rules that churned or false-fired are fixed; ADR010 states the delivery and its one gap. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The digest route sends in one 30-minute window a day, with a 12h repeat, checked by `amtool` — **DONE** | 1h30m | — |
| [t002](done/t002.md) | The Zot fill alerts key on the volume, not the node — **DONE** | 45m | — |
| [t003](done/t003.md) | `CLITelemetryIngestSilent` fires only on a day without telemetry from clients that send it — **DONE** | 1h | — |
| [t004](done/t004.md) | `LogDeliveryLokiRejected` waits 20 minutes before firing — **DONE** | 30m | — |
| [t005](done/t005.md) | ADR010 states the scheduled digest and the warning it can miss — **DONE** | 45m | t001 |
| [t006](done/t006.md) | Production: two consecutive days show one digest each at 08:00 Pacific, or none — **DONE** | 30m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 40m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~6h10m**.

## Definition of done

1. On production, `platform-digest` sends at most one email per Pacific day, inside 08:00–08:30, on two consecutive days (receiver-name metrics), while critical alerts still email at once.
2. `amtool check-config` runs in `scripts/gitops-validate.sh`; rule tests cover the Zot (or w9-routine/m1171's equivalent), `CLITelemetryIngestSilent` and `LogDeliveryLokiRejected` changes.
3. ADR010's warning tier states the scheduled delivery, the 12h repeat and that a warning which fires and clears between two checks is not emailed.

## Source + Goal linkage

- **Source:** `/pm-brainstorm how to fix those problems` (2026-12-14), item 3; the verifier confirmed the mechanism in Alertmanager v0.27.0 and corrected the config (12h repeat, window equal to `group_interval`), the rule fixes and the ADR text.
- **Verified on production:** about 18/20/10/6 digests on Dec 11–14 PT by replay; total email sends 56/52/36/36. Most digest triggers were the tenant-disk warnings (w9-routine/159, fixed) and `BillingPermanentReject` (excluded by the owner; w2/137).
- **Goal linkage:** [ADR010 § Three tiers](../../../../docs/ADR010-observability.md): "A warning is a ticket … visible every day, never six times a day."
- **Expected outcome:** one warning email a day instead of up to twenty; the real warnings in it are read.
- **Why now:** the noise buried a real warning this week (the Zot volume, now w9-routine/m1170).
- **Coordination:** w9-routine/m1171 t002 (Zot alerts), w22/m1089 (CPU throttling check until 2026-12-20).
- **Render parity task:** omitted. Operator alerting only; no customer surface.

## Unblock (2026-12-22, worker10)

- **Affected:** w10/m1181/t006 and w10/m1181/t009.
- **Source:** verified finding; every gate has cleared.
  - Production's pin `c4a373050d` (images of `ef22e67e8d9f`) carries `3c36c4b79c` (`git merge-base --is-ancestor 3c36c4b79c ef22e67e8d9f` holds).
  - The date gate 2026-12-22T17:00Z has passed (checked 2026-12-23T04:39Z).
  - The owner replaced `.env`'s `HCLOUD_TOKEN` on 2026-12-21. `bash scripts/ops/fetch-app-kubeconfig.sh <path outside the repo>` exited 0 at 2026-12-23T04:40Z, and all 19 nodes were Ready.
- **Next:** t006 reads the digest's sends on production for 2026-12-21 and 2026-12-22 Pacific, and t009 closes the milestone if the definition of done holds.

## Closeout (2026-12-22, worker10)

Done. On production, `platform-digest` emailed once on 2026-12-21 and once on 2026-12-22 Pacific, each at 08:20:44, and pages still went out within two minutes at any hour ([t006](done/t006.md)); the checks and ADR010's text are re-verified in [t009](done/t009.md).
