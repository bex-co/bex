# w8-routine · m1003 — A static site's images past the publish's five seconds get their smaller forms after the deploy is live

**Worker:** worker8 **Goal:** every image of a site goes out smaller a few minutes after a deploy, however many it has, and no deploy takes longer for it. **Status:** done 2027-01-01 (walked on production pin `6a7307d2dd9f`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | ADR029 says how the images left over are named, made, bounded and found — **DONE** | 30m | — |
| [t002](done/t002.md) | A deleted static site's purge starts once no Job that writes to the store is left — **DONE** | 45m | — |
| [t003](done/t003.md) | A publish says which images it did not reach — **DONE** | 1h | t001 |
| [t004](done/t004.md) | One pod makes the forms left over, and decodes away from the store's credential — **DONE** | 1h30m | t003 |
| [t005](done/t005.md) | The operator starts that pod once the revision is live, one per site, and only when images are left — **DONE** | 1h15m | t002, t004 |
| [t006](done/t006.md) | The static server sends the late forms without a restart or a new deploy — **DONE** | 1h | t003 |
| [t007](done/t007.md) | Render parity, with a production walk — **DONE** | 45m | t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 45m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, about 8h**.

## Definition of done

1. On production, in `bex-canary`, a static site whose build writes 200 photos of about 1.1 MB goes live in the time it takes today. Within five minutes each photo comes as `image/webp`, smaller than published, to a browser's `Accept`, and as a JPEG no larger than published to `*/*`.
2. A site with no image left over starts nothing after its publish.
3. A site has at most one such pass at a time. A deploy or a rollback during one ends with every image of the new revision in its smaller forms.
4. A site deleted during the pass leaves no Job, no pod and no object in the store.
5. The container that decodes images holds no store credential. A pass that fails, or stops at a bound, leaves the site live and the other images as they were.

## Findings from triage (2026-12-31, `c9e198ea53`)

- **The premise holds.** `publish.go` passes no `-max-image-duration`, so the step's default of 5 s applies, and nothing runs after the publish.
- **What the whole site costs.** `static-variants`, built as the image builds it, ran over 200 generated photos of 2.7 megapixels and 1.18 MB with its time raised to ten minutes, on an ARM64 workstation:

  | Cores | Photos | Time | Forms |
  | --- | --- | --- | --- |
  | 2 | 200 | 47 s | 200 WebP and 200 JPEG, 323 MB |
  | 1 | 40 | 19 s, so about 94 s for 200 | 40 and 40, 65 MB |

  So time is no obstacle, even on one core. Bytes are: today's bound of 512 MiB for a publish's variants is spent at about 315 such photos.

- **The note was wrong on one point: the purge does not wait for publish Jobs.** `handleAppDeletion` deletes them and creates the purge Job in the same pass. A test on the fake client, with a publish pod held terminating, found the purge Job beside it on the first pass. The finalizer waits for both to be gone, but by then the purge may have listed the store before the last write. The window is as long as the pod takes to end: short as a rule, and longer when its node stops answering. A pass that writes for minutes makes it likelier to be hit, so w8-routine/m1003/t002 closes it first, for publishes too.
- **The publish knows what it left, but does not say.** The process that encodes is killed at its deadline, and its parent sees only the forms it placed. An image it never opened and one whose forms were no smaller look the same.
- **The static server keeps a revision's manifest for good,** a missing one too (`manifestOf`). It looks names up, so a record it does not know is harmless to a server of an older version.
- **Labels and names other code reads:** `appArtifactOwned` (`internal/build/artifacts.go`) reclaims a deleted App's Jobs by a fixed list of component labels, and `isPublishObject` (`plane_wake.go`) wakes the App for `publish`. Admission lets only `extract` and `upload` add a capability.

## Shipped (2026-12-31)

- `2a713cd2b3`: t002, the purge of a deleted site waits for its publishes.
- `970ba703d3`: t001, t003 to t006, t008 and t009. The design and its bounds are in [ADR029 § Images left](../../../../docs/ADR029-static-sites.md#images-left-w8-routinem1003).

## Unblocked and walked (2027-01-01)

The gate cleared by itself: production runs pin `6a7307d2dd9f`, which carries `970ba703d3`. The definition of done holds there ([t007](done/t007.md)). This host has no cluster access, so what only the cluster shows (that no Job starts for a site with nothing left, and which container holds the credential) rests on the tests.

- **200 photos of 1.1 MB** are live in the time they took before, and all in their smaller forms about a minute later.
- **For [w8-routine/611](../../611.md):** a deploy waits about the five seconds for its images, even for 14 of them that weigh 2.7 MB, and the pass after it has a small site's forms stored 6 to 7 s after live.
- **Left:** a site of several hundred large photos does not fit the pass's 15 minutes: [w8-routine/620](../../620.md).

## Source + Goal linkage

- **Source:** promoted from [w8-routine/608](../608.md) on 2026-12-31 by `/loopx w8-routine`, itself from the measurements of [w8-routine/m1002](../m1002/README.md).
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). ADR018's Static site row lists the difference as unsigned, and this milestone owns it.
- **Expected outcome:** a photographer's or a shop's site weighs on bex what it weighs on Render, not only its largest 20 to 34 photos.
- **Why now:** the encoder, the forms and the serving rules are on `main` since `5f4c021231`, and each deploy of such a site starts again with the same largest images.
- **Severity:** minor. Every image shows.
- **Render parity is included:** a tenant's site is what visitors see. REST, GraphQL, MCP, the CLI and the dashboard do not change.
- **Not in this milestone:** the kinds of image bex leaves alone ([w8-routine/609](../609.md)), and carrying unchanged images' forms over from the last publication, which would save work but is not needed for the result.
