# w37 · m1151 — Node, Python and Ruby versions that Render builds also build on bex, and the build-image pins are current

**Worker:** worker37 **Goal:** a customer's version signal gives the release Render gives, on images that carry the current security fixes. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A Node range above the pinned release builds on the newest release that meets it — **DONE** | 1h | — |
| [t002](done/t002.md) | Ruby 4.1 builds, and the monitor reports a new Ruby or Elixir line — **DONE** | 1h | — |
| [t003](done/t003.md) | The native pins move to the current releases — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The Paketo builder, its stacks and the run image move together — **DONE** | 40m | — |
| [t005](done/t005.md) | The freshness monitor tells a release from a rebuild — **DONE** | 1h | — |
| [t006](done/t006.md) | A families run qualifies the new common image — **DONE** | 45m | t001, t002, t003 |
| [t007](done/t007.md) | Production check — **DONE** | 45m | t001, t002, t003, t004, t005, t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 20m | t001, t002, t003, t004, t005, t006, t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

Total: **11 tasks, about 7h25m**, plus about 70 minutes of CI in t006.

## Definition of done

1. On production, native services with `engines.node` `^24.24.0`, `NODE_VERSION=24`, `.python-version` `3.14` and `.ruby-version` `4.1.0` build on 24.24.0, 24.24.0, 3.14.11 and 4.1.0, or newer, and answer 200.
2. When t006 adopts the image, `python3 scripts/lib/toolchain-freshness.py resolve` shows no pin behind an upstream release and no missing line.
3. The workflow's own run closes GitHub issue 256, and its next scheduled run opens no issue for rebuilds alone.
4. `ClusterBuilderImageStale` no longer fires.

## What differs from Render

bex's column is a throwaway test at `3226883b1c`, not a production build. Render's is from its docs, read 2026-12-28.

| Customer's signal | Render | bex |
| --- | --- | --- |
| `engines.node` `^24.24.0`, `~24.24.0`, `^22.24.0`, `^26.15.0`, `>=26.14`; `NODE_VERSION=^24.24.0` | the newest release that satisfies it | refused: "is not a supported Node version" |
| `NODE_VERSION` `24`, `24.x`, `22`; `>=20` | 24.24.0, 24.24.0, 22.24.0; 26.15.1 | 24.22.3, 24.22.3, 22.23.5; 26.13.1 |
| `.python-version` `3.14`, `3.15` | "the latest corresponding patch version": 3.14.11, 3.15.3 | 3.14.10, 3.15.2 |
| `.ruby-version` `4.1.0` | a minimum (3.1.0) and no maximum; no build seen | refused; the newest line is 4.0 |

## What moved upstream

`resolve` at `3226883b1c`: 28 of 61 pins.

| Kind | Pins |
| --- | --- |
| New release (8) | `native-node` 24.22.3 → 24.24.0, `native-node-22` 22.23.5 → 22.24.0, `native-node-26` 26.13.1 → 26.15.1, `native-python-3-14` 3.14.10 → 3.14.11, `native-python-3-15` 3.15.2 → 3.15.3, and the three `native-pnpm` pins 10.34.9 → 10.34.10 |
| Same Elixir, probably a newer OTP (4) | `native-elixir`, `native-elixir-1-17`, `native-elixir-1-19`, `native-elixir-1-20` (inferred from dates; t003 reads the images) |
| Debian rebuild (10) | `native-python`, `native-python-3-11`, `native-python-3-12`, `native-ruby`, `native-ruby-3-3`, `native-ruby-4-0`, `native-go`, `native-rust`, `native-busybox`, `native-common-bookworm-source` |
| Republished by bex (3) | `cnb-run-image`, `native-common-bookworm`, `native-hugo-image` |
| Paketo (3) | `cnb-builder`, `cnb-stack-build`, `cnb-stack-run` |

## Open question for the user (blocks nothing)

Moved to [w37/106](../../106.md) on 2027-01-02.

How should Node and Python keep up after this? Recommended: a bump workflow like the ones ADR060 D7 already accepts for Go and Rust. Looking up the newest release at build time would follow Render sooner, but builds would leave the reviewed images.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement for w37`, 2026-12-28, item 2, reshaped by its verification against Render and bex the same day. The proposal was a pin refresh; the check found builds that Render accepts and bex refuses. Precedents: [w6/m291](../../../w6/done/m291/README.md) and [w3-routine/m635](../../../w3-routine/done/m635/README.md).
- **Goal linkage:** [ADR008 § Render parity first](../../../../docs/ADR008-vision.md#render-parity-first), and build freshness ([ADR060 D7](../../../../docs/ADR060-build-worker-reliability-and-performance.md)).
- **Expected outcome:** those version signals build instead of failing, new builds carry the December security releases, and the freshness issue means something when it opens.
- **Why now:** the Node security releases are three weeks old, Ruby 4.1 has been out since 2026-12-25, `ClusterBuilderImageStale` is firing, and issue 256 has been open since 2026-11-26 with no owner on the board.
- **Render parity included:** no API or dashboard field changes, but which versions build does.

## Parked — 2026-12-28 (the production check waits for the deploy, and the monitor's next scheduled run)

**Shipped:** `53c8e26b7b` (w37/m1151/t001 to w37/m1151/t005: Node ranges past a pin, the Ruby 4.1 line, every native pin on its current release, the agent image's 3.14.10 bake, the monitor's release, rebuild and own classes, the `families-tag` job) and `718e51003d` (w37/m1151/t006: the common image of families run [52381385500](https://github.com/bex-co/bex/actions/runs/52381385500), `sha256:fcbb5510bf20…`). The details are in [t001](done/t001.md) to [t006](done/t006.md); w37/m1151/t004 was already met by [w9-routine/185](../../../w9-routine/done/185.md).

**Met:**

- **DoD 2:** `toolchain-freshness.py resolve` at 21:50Z, with the adopted image: 63 entries, none reported, no `missing_line`, `newer_line` or `version_mismatch`. The one moved digest is `native-hugo-image`, bex's own republish (`movement` `own`).
- **DoD 3, first half:** the workflow's own dispatched run [52381459394](https://github.com/bex-co/bex/actions/runs/52381459394) on `53c8e26b7b` closed GitHub issue 256 at 2026-12-28T20:43:19Z (`issue-action` close). No commit message names the issue.
- **DoD 4:** `ClusterBuilderImageStale` has had no series since 16:18:52Z ([w9-routine/185](../../../w9-routine/done/185.md)).
- In tests: the six refused ranges resolve to the newest release that meets them, and `NODE_VERSION=24`, `.python-version` `3.14` and `.ruby-version` `4.1.0` select 24.24.0, 3.14.11 and 4.1.0. Families run 52381385500 built and ran every family case on the adopted image, `ruby/ruby41` included.

**Gate (clears by itself):** production's operator image carries the native pins (`native.go`, `lego/types/toolchains/python.go`, `nativebases.go`) only after a deploy carrying `718e51003d`, and the monitor's next scheduled run is Thursday 2026-12-31 at 06:17Z.

**Check that releases it:**

1. w37/m1151/t007 in `bex-canary`, as the QA user (`bash scripts/qa-login.sh`), with Free services created for the walk and deleted after it, each marked `(disposable)`: native services with `engines.node` `^24.24.0`, `NODE_VERSION=24`, `.python-version` `3.14` and `.ruby-version` `4.1.0`, whose build logs name 24.24.0, 24.24.0, 3.14.11 and 4.1.0 (or newer) and which answer 200; one `buildpack` service that answers 200; then each deleted and checked `404`. Read `ALERTS{alertname="ClusterBuilderImageStale"}` again.
2. DoD 3, second half: the scheduled `build-toolchain-freshness.yml` run of 2026-12-31 ends `noop` and opens no issue labelled `build-toolchain-stale`.
3. w37/m1151/t008: compare each signal with Render's version pages again, and read on Render itself, if the user's rules for that account allow it, whether Ruby 4.1.0 builds and how a partial Ruby version resolves; update the rows in [ADR018 § services lifecycle](../../../../docs/ADR018/services-lifecycle.md). Then w37/m1151/t009, w37/m1151/t010 and w37/m1151/t011.

## Unblocked — 2027-01-02

Both parts of the gate held. Production's pin `c711b4595f5b` contains `718e51003d` (`git merge-base --is-ancestor`), and the scheduled monitor run of 2026-12-31 had ended at 06:28Z.

## Closed — 2027-01-02

1. **Met.** On pin `c711b4595f5b` the four native services built on 24.24.0, 24.24.0, 3.14.11 and 4.1.0 and answered 200 ([t007](done/t007.md)).
2. **Met** on 2026-12-28 (above). Read again on 2027-01-02: no line, patch or pnpm pin is behind, and no line is missing. The inventory has since gained the Key Value images, whose pins are behind: [w37/107](../../blocked/107.md).
3. **Met, and the parked check read it too strictly.** The workflow closed issue 256 on 2026-12-28. Its scheduled run of 2026-12-31 ([52915836912](https://github.com/bex-co/bex/actions/runs/52915836912)) did open an issue, [741](https://github.com/bex-co/bex/issues/741), where "Check that releases it" asked for none. It lists two pins, both moved by pnpm 10.34.11, which was published 8 hours earlier: a release, which rule 1 reports at once, and no rebuild. `9c81ebbaed` moved the pnpm pins the next day, and production runs them. The next scheduled run, 2027-01-07, rewrites the issue for the Key Value images.
4. **Met.** `ClusterBuilderImageStale` has no series on 2027-01-02, nor in the four days before it.

Render parity is settled as far as public pages go; what stays unread is in [t008](done/t008.md).
