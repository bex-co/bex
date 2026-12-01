# w4 · m736 — A public instance id ends in its 5-character slug, `srv-…-abcde`, as Render's does

**Worker:** worker4 **Goal:** every surface that names a service instance (`GET /v1/services/{id}/instances`, GraphQL `serviceInstances`, the SSH gateway, the log `instance` label, the metrics `INSTANCE` label, `RENDER_INSTANCE_ID`, the dashboard) answers `<service-id>-<5 characters>`, as Render's instance ids do, while every 20-character id already issued keeps resolving to the same pod and two instances whose slugs collide both stay reachable by id. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Derive a 5-character instance id, lengthen only the ids that collide, and keep every issued form resolving (`id`, `renderenv`) | 1h | — |
| [t002](t002.md) | The admission webhook stamps the 5-character id, unique among the service's live pods | 45m | t001 |
| [t003](t003.md) | REST, GraphQL, MCP, SSH, logs, metrics and event facts answer the new id; two colliding pods both stay listed | 1h15m | t001 |
| [t004](t004.md) | Already-issued ids resolve to the same pod on SSH, logs and metrics | 45m | t003 |
| [t005](t005.md) | The dashboard shows the id's own suffix as the slug | 30m | t003 |
| [t006](t006.md) | Live walk on dev-4 with a two-instance service, and the ADR018/ADR035 amendments | 45m | t002, t004, t005 |
| [t007](t007.md) | Render parity | 20m | t006 |
| [t008](t008.md) | Simplify | 15m | t007 |
| [t009](t009.md) | Test coverage | 30m | t007 |
| [t010](t010.md) | Closeout | 10m | t008, t009 |

Total: **10 tasks, about 6h15m**.

## Definition of done

1. For a new read, `GET /v1/services/{id}/instances`, GraphQL `serviceInstances`, the MCP metrics tools, the log `instance` label, the metrics `INSTANCE` label and the `RENDER_INSTANCE_ID` of a pod started after the change all answer `srv-…-<5 characters>` for the same pod.
2. An id issued before the change (the 20-character name-derived id, the legacy UID-derived id, a raw pod name, and any 5-to-19-character prefix of the old suffix) still resolves to the same pod on SSH, the logs `instance` filter and the metrics instance filter.
3. Two running pods of one service whose 5-character ids collide both stay listed and both stay reachable by the id the listing gives them (SSH, logs, metrics). Neither is dropped, and the bare 5-character form that names both is refused, never routed to either.
4. Tests pin each of the three points above, and `TestServiceInstanceIDMatchesTheInPodDerivation` pins the backend and in-pod derivations together.
5. The ADR018 "SSH into a running instance" row and ADR035 no longer describe a 20-character suffix.

## Source + Goal linkage

- **Source:** [w4/767](../done/767.md), filed by w4/m733 t004's Render parity check on 2026-12-01. It was promoted here by `/loopx w4` on 2026-12-01, after triage at `origin/main` `9b9345a31f`.
- **Evidence:**
  - Render: an instance id is `<service-id>-<slug>`. Its docs name the 5-character slug as the SSH user's suffix ([ssh § Connecting to a specific instance](https://render.com/docs/ssh)). The dashboard's Copy instance ID copies `${serviceId}-${slug}`, and its Shell URL takes the id's last `-` part as the instance ([metrics-page.md § Instance actions](../../../docs/render-artifacts/metrics-page.md#instance-actions-and-ssh-from-memory-and-cpu-charts-w4717-2026-11-23)). The pinned CLI accepts any `^srv-[a-z0-9]{20}-[a-z0-9]+$` (`pkg/validate/id.go:65`, render-oss/cli at `09b7802aa379`), so a 5-character suffix needs no CLI change.
  - bex: `DeriveServiceInstance` (`lego/backend/internal/id/id.go:288`) and the in-pod copy `renderenv.PublicInstanceID` (`lego/types/renderenv/instance.go`) emit `<service-id>-<20 base32-hex characters of sha256(podName)>`. `ids.ServiceInstanceID` feeds the listing (`lego/backend/internal/apps/service.go:1898`), the SSH targets (`service.go:2166`), logs (`projectLogInstance`, `lego/backend/internal/logs/service.go:2834`; `logs/filterpattern.go:147`), metrics (`lego/backend/internal/metrics/service.go:143`, `:950`, `:1188`, `:1769`–`:1810`; `metrics/select.go:101`–`:111`) and event facts (`lego/backend/internal/store/reconciler.go:1807`). The operator's `InstanceIDStamper` (`lego/operator/internal/webhook/instance_id.go`) stamps the annotation that `RENDER_INSTANCE_ID` reads.
  - Since w4/m733, `ids.MatchInstanceSlug` (`lego/backend/internal/id/instance.go:85`) accepts a 5-to-19-character prefix of a running instance's suffix, and `dashboard/src/common/lib/instance-slug.ts` shows the first 5 characters everywhere. The ADR018 row (`docs/ADR018/services-lifecycle.md:50`) says bex ids carry a 20-character suffix where Render's slug is the whole suffix, with no user sign-off.
  - `readySSHInstances` (`service.go:2151`) drops both pods when their ids collide. At 20 characters a collision is negligible, but at 5 characters (25 bits per service) it is real, so the collision rule is part of this work.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); SSH into running services ([ADR035](../../../docs/ADR035-ssh.md)).
- **Expected outcome:** the id a user copies from the API, a log line, a metrics chart or `RENDER_INSTANCE_ID` is the same `srv-…-abcde` that Render's docs and CLI examples use. Old bookmarks keep working.
- **Why now:** w4/m733 made the slug work everywhere, so the 20-character tail is the last visible drift in instance naming. w1/m691 t003 puts `/services/{id}/shell/{suffix}` in the URL and t005 puts the instance in the `ssh` command. With 5-character ids, the suffix and the slug are one string.
- **Design choice the worker settles (recommendation, not a user gate):** the new suffix is the first 5 characters of today's 20-character suffix. That is the slug every surface has shown since w4/m733, so a slug a user already copied is the new id. Only ids that collide within one answer's set are lengthened, to the shortest unique prefix. Render parity is reached either way, so per ADR008 this is not a gate.
- **Coordination:** w1/m691 (todo) builds its Shell URL and `ssh` command on `instanceSlugId`. Agree the form with whichever of the two lands second.
- **Render parity task:** included (t007), since the change touches REST, GraphQL, MCP, the SSH gateway and the dashboard.
