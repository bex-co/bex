# w4 · m1209 — A sandbox's `/tmp` holds no bex entry, as Render's does not

**Worker:** worker4 **Goal:** in a new bex sandbox `ls -A /tmp` prints nothing, `/tmp` can be removed and made again, and files in it still survive a filesystem snapshot and a suspension, as on Render. The pool's gVisor stops mounting its own tmpfs on `/tmp` on a config key, so the read-only `/tmp/.bex-keep` mount goes. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-co/gvisor publishes `release-20261102.0-bex.2`, whose runsc leaves `/tmp` alone under `--internal-tmpfs=false` — **DONE** | 1h | — |
| [t002](done/t002.md) | git pins that release and the key for both handlers, CI proves it, and the base entrypoint makes a missing or empty `/tmp` writable by all — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The production sandbox node runs the new runsc: one replacement, new node first, no customer's session ended — **DONE** | 1h | t002 |
| [t004](done/t004.md) | The templates lose the `/tmp/.bex-keep` mount, a check refuses any mount under `/tmp`, and the ADRs say so — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Live: a new production sandbox has an empty `/tmp` that a snapshot and a suspension keep — **DONE** | 30m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 20m | t006, t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~5h15m**, plus two waits for a production deploy (t004 and t005).

## Unblocked 2026-12-30T03:00Z: the date gate passed, and the third attempt got a server

- **Finding.** Two attempts on 2026-12-29 got no cx53 in fsn1 (282 creates refused), so the item was parked with `date gate: 2026-12-30T03:00Z`. After 104 more refusals from 03:02Z on, Hetzner created one at 04:10:45Z ([t003](done/t003.md), "Attempt 3").
- **The approved replacement is used up.** The pool is one node again, a cx53 in fsn1 as before, and no session was ended. The other server types and locations the parked item listed for the user are not needed.
- **From here on, another node replacement needs a new decision by the user.** If the node dies, its replacement boots the same template.

## Definition of done

1. On production, in `bex-canary` with disposable sandboxes: in a new sandbox `ls -A /tmp` prints nothing and `mount` shows nothing on `/tmp`. `/tmp/a.txt` is there in a sandbox restored from a filesystem snapshot and after a suspension and resume. On an image that ships no `/tmp`, a non-root process can write to `/tmp`.
2. The sandbox pool is one node, as before, and it runs `release-20261102.0-bex.2` with `internal-tmpfs = "false"` in `runsc.toml` and in `runsc-docker.toml`. `scripts/capi-template-drift.sh` reads `ok` for the pool's bootstrap template.
3. Nothing in `deploy/`, `lego/` or `scripts/` mounts or names `/tmp/.bex-keep`. `scripts/gitops-validate.sh` fails a sandbox template that mounts anything under `/tmp`, and `scripts/sandbox-runsc-tmp-check.sh` fails when the pool loses the key.
4. ADR104 D4 and ADR042 describe the key instead of the mount, and `docs/ADR018/render-operation-omissions.md` no longer has the `.bex-keep` row.

**All four hold since 2026-12-30:** 1 by [t005](done/t005.md), 2 by [t003](done/t003.md), 3 and 4 by [t004](done/t004.md) and t005. Production's bex-api still runs the entrypoint that also knows the mount. The shorter one comes with the next deploy and changes nothing a sandbox shows.

## What the user approved (2026-12-27, `/unblock w4` D3), and its limits

- **Approved:** pushing the `internal-tmpfs` patch to `bex-co/gvisor` and publishing one new `-bex.N` release, and one replacement of the sandbox node, the new node first.
- **Not approved:** a second node that stays and adds a monthly cost, an upstream pull request to `gvisor/gvisor`, or any other change to the fork. A second node replacement needs a new decision.
- The user accepts that sandboxes still running on the old node end. t003 is planned so that none does.

## Limits on when production may change

- **No hour is closed any more.** 13:00–14:00 UTC was, for the registry's cutover, until [w4/m714](../../blocked/m714/README.md) t004 was done on 2026-12-29. Still leave the objects in `bex-registry` and the registry's old volume alone, and remember that a new sandbox node pulls about 2.5 GB from that registry.
- **The quietest hours** for the sandbox node were 03Z and 14Z over the seven days to 2026-12-28 ([w22/m1232/t001](../../../w22/done/m1232/done/t001.md)). Read them again before t003.

## Triage (2026-12-29, `/loopx w4`, `main` at `1d73bc81ed`)

- **The premise holds.** `sandbox-pool.yaml` pins `release-20261102.0-bex.1`, whose `runsc` has no such key, and both handlers set only `overlay2` (the Docker handler its two socket keys too). Both BatchSandbox templates still mount `/tmp/.bex-keep`.
- **The patch had to be remade.** The one in [w4/806](../806.md) is refused as corrupt: its hunk headers do not match its lines. [t001](done/t001.md) has it again, made on the fork's current branch tip `77d2e830bc0b`, where `git apply --check` accepts it. It is the same three edits.
- **Every sandbox made since 2026-12-25 runs on `runsc-docker`** ([w9-routine/m1116](../../../w9-routine/done/m1116/README.md)), so the key has to be in both `runsc.toml` and `runsc-docker.toml`, and the `/tmp` check has to run with both handlers' flags. It reads only `overlay2` today.
- **More places name the mount than the note lists:**
  - `lego/backend/internal/sandbox/sharedfs_mount.go` (`runtimeMounts`) and its test refuse a shared filesystem mounted there;
  - `scripts/sandbox-docker-spike.sh` puts the mount in the pod it makes;
  - `deploy/opensandbox/patches/server-sandbox-docker.py` has it in a test template;
  - the `gitops-validate.sh` rule now sits in `scripts/gitops-checks/hardened-opensandbox-lifecycle-server-gitops.sh`.
- **The order changed in one place.** The note ships the template and the entrypoint in one commit, because each is wrong beside the other's old half. One commit does not land them together: Argo applies `deploy/opensandbox` from `main` within minutes, and bex-api's entrypoint waits for the next pin. So t002 first ships an entrypoint that is right with and without the mount, and t004 removes the mount only once production runs that entrypoint and the new node.
- **The `/tmp` check has to change in the commit that pins the key.** Its second run expects gVisor's tmpfs to come back without the mount, which the key prevents, so `sandbox-runsc-tmp.yml` would turn red on the pin.

## Source + Goal linkage

- **Source:** [w4/806](../806.md), filed by [w4/m819](../m819/README.md)'s parity task on 2026-12-08 and promoted 2026-12-29. The user chose to fix it on 2026-12-27.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). Render's `/tmp` is an ordinary directory of the sandbox's local filesystem (render.com/docs/sandboxes-files), and nothing in its docs puts a platform file there.
- **Expected outcome:** a tool that expects an empty `/tmp`, or that removes and recreates it, works in a bex sandbox and in an agent session as it does on Render.
- **Why now:** the user's decision was the only gate. The pool has run one gVisor build for every sandbox since 2026-12-25, so the patch goes to one branch and one node.
- **Render parity task included:** no REST, GraphQL or MCP field changes, but what a command sees in every sandbox does.
