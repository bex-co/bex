# w6 · m771 — A build log opens with Render's clone lines, and a lost GitHub grant reads Render's notice

**Worker:** worker6 **Goal:** every Git deploy's build log on bex opens as Render's does, with `==> Cloning from https://github.com/<owner>/<repo>` and `==> Checking out commit <sha> in branch <branch>` written by the clone step at the moment it happens, instead of bex's own `==> Building from <repo>@<sha7>`; a service whose repository the workspace's GitHub installation no longer grants first reads Render's `==> It looks like we don't have access to your repo, but we'll try to clone it anyway.` **Status:** done (2026-12-05: t001–t006, t009 and t010 shipped in `b00f1134d4`; the clone lines held on production pin `34931b9411e2` on REST, GraphQL, MCP, the dashboard and `bex logs`; follow-ups w6/222–w6/226)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin Render's clone lines from public build logs — **DONE** | 30m | — |
| [t002](done/t002.md) | The build plane's clone step writes Render's two clone lines — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The static publish plane's clone writes the same two lines — **DONE** | 45m | t002 |
| [t004](done/t004.md) | The progress narrator stops inventing `Building from` for a deploy whose clone narrates — **DONE** | 1h | t002 |
| [t005](done/t005.md) | A repository the installation no longer grants reads Render's lost-access notice — **DONE** | 1h | t002 |
| [t006](done/t006.md) | ADR018 and the capture artifact record the clone lines — **DONE** | 20m | t003, t004, t005 |
| [t007](done/t007.md) | Ship it and read the lines on production on every surface — **DONE** | 40m | t006 |
| [t008](done/t008.md) | Render parity — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](done/t011.md) | Closeout — **DONE** | 10m | t009, t010 |

Total: **11 tasks, about 6h30m**.

## Definition of done

1. On production, a new Git deploy of a native service, a Docker service and a static site each has a build log whose first narration lines are `==> Cloning from https://github.com/<owner>/<repo>` and then `==> Checking out commit <40-hex sha> in branch <branch>`, in the order and ANSI form t001 pinned (the blue `renderlog.BuildShell` form of w32/m576 unless t001 finds otherwise), at the moments the clone starts and the checkout ends.
2. No deploy created after the change carries `==> Building from`; deploys from before keep the lines they had.
3. A service whose recorded `github_repo_id` the workspace's installation no longer grants logs Render's lost-access notice before `Cloning from`. A public repository then clones anonymously and goes live; a private one fails with the clone's existing error.
4. REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs`, the dashboard's deploy log and `bex logs` read the same lines.
5. The Build logs row of `docs/ADR018/logs.md` and `docs/render-artifacts/live-deploy-following.md` record the lines with their public-log evidence, and no longer say clone and checkout arrive as BuildKit output.

## Production check (2026-12-05, t007, pin `34931b9411e2`)

Pin `34931b9411e2` (`d5946b6034`, carries `b00f1134d4`; its `deploy.yml` run 47475877868 succeeded): `bex-api`, the controller and the activator ran `bex-operator@sha256:3e23c632f84b…` and the dashboard `bex-dashboard@sha256:fb25de853354…`. Walked 05:46–05:56 UTC as the QA user (`scripts/qa-login.sh`) with a run-minted key (`scripts/qa-mcp.py`) in `bex-canary`, on three Free services created for it over REST with `autoDeploy: no` (all disposable):

- `qa-20261205-m771-native` (`srv-dc9qaeg8a4ks738emej0`, Node, `bex-co/bex` `main`, root `examples/hello-node`, `npm install` / `node main.js`).
- `qa-20261205-m771-docker` (`srv-dc9qagdmr0hc7393id90`, Docker, `bex-co/bex` `main`, root `examples/hello-go`).
- `qa-20261205-m771-static` (`srv-dc9qaglmr0hc7393idb0`, static site, `bex-co/bex-canary-static` `main`, publish `.`, no build command: the direct publish).

| Service | First build lines (REST `GET /v1/logs?type=build`, forward) | Verdict |
| --- | --- | --- |
| Native, `dep-dc9qaeg8a4ks738emejg` | `==> Build queued` 05:46:34.25, `Cloning from https://github.com/bex-co/bex` 05:46:36.73, `Checking out commit cfdcfd2ac2f00d9ad65efd3e95bb01bc203d7b05 in branch main` 05:46:57.89 (the 21 s fetch between), then `Requesting Node.js version >=20` and the version lines; live 05:49:12 | holds |
| Docker, `dep-dc9qagdmr0hc7393id9g` | `==> Build queued` 05:46:41.70, `Cloning from https://github.com/bex-co/bex` 05:46:47.41, `Checking out commit cfdcfd2a… in branch main` 05:47:20.07, then BuildKit's `#1 [internal] load build definition from ./Dockerfile`, as Render's Docker logs do; live 05:49:09 | holds |
| Static, `dep-dc9qaglmr0hc7393idbg` | `==> Build queued` 05:46:42.77, then `Cloning from https://github.com/bex-co/bex-canary-static`, `Checking out commit 06b142ed5be3a95548e32e39e5dd37cd8ddfe402 in branch main` and `Empty build command; skipping build`, all three at the row's start 05:46:45.091901, then `Your site is live 🎉` 05:46:57.25 | holds, with the narrated lines sharing one instant (w6/225) |

Both clone lines carried the `BuildShell` bytes t001 pinned from tretta's capture (`\x1b[34m\x1b[1m==>\x1b(B\x1b[m \x1b[1mCloning from …\x1b(B\x1b[m`) on every service.

- **Surfaces:** the same lines, order and bytes on REST `GET /v1/logs` (forward), GraphQL `logs` (newest first by default; the same rows in reverse, and a `startTime`/`endTime` window read oldest first), MCP `list_logs` (forward), `bex` v0.9.0 (the signed release, `logs -r <id> --type build --direction forward -o text`, raw bytes to a file) and the dashboard's deploy page (headless Chrome, the log region scrolled to its top: `==> Build queued`, `==> Cloning from …`, `==> Checking out commit … in branch main`, the `==>` blue `oklch(0.488 0.243 264.376)` and the text bold).
- **No `Building from`:** a paged REST read of each whole build log (23, 173 and 5 lines) held none. A deploy from before the change, `hello-go`'s `dep-dc64378leehs73a0jk50` (2026-11-29, a `bex-canary` fixture, read only), kept `==> Building from https://github.com/bex-co/bex@6ab4a6d`.
- **A cached build:** a second deploy of the native service (`dep-dc9qdd08a4ks738emevg`, commit `6196c9c5bb`, live 05:55:38) read `Cloning from` 05:52:53.72, `Checking out commit` 05:53:13.00, then `Downloading cache...` 05:53:15.00: the cache-order drift t008 files (w6/222).
- **Lost access:** not produced live. `bex-canary` has no GitHub installation (GraphQL `gitConnections` answers `[]`), so no service there has a grant to lose, and changing another installation's grant would touch another tenant. The unit evidence holds at `cfdcfd2ac2`: `TestCloneWithALostGrantSaysSoAndClonesAnyway` (the real clone script: notice, `Cloning from`, `Checking out commit` at lines 0, 1, 2, exit 0), `TestRedeployRecordsALostGrantInTheCloneSecret`, `TestCloneWritesRendersCloneLines`, `TestCloneThatCannotFetchSaysCloningFromOnly` and `TestProgressLinesFollowHowTheReleaseWasCloned` pass.

**Cleanup:** the three services were deleted by id (`DELETE` 204 at 05:55:49–52, by-id `GET` 404), and within two minutes the tenant namespace held no App, Deployment or Pod of them. The run's key was revoked, both QA sessions were logged out, and their jars, the storage state and the kubeconfig were deleted.

## Render parity (2026-12-05, t008)

Every surface reads the same lines in the same order and bytes, as above, and they match Render's from the census and tretta's capture: the https address with no `.git` or credential, the full 40-hex commit, `in branch <branch>`, both in `BuildShell`, `Checking out commit` after the fetch, and a Docker build's BuildKit lines straight after the checkout. Drift, each filed with its evidence:

- **w6/222:** Render's `Downloading cache...` precedes `Cloning from`; bex's cache restore runs after the clone, seen on the native service's second deploy.
- **w6/223:** a direct publish writes no lost-access notice; its row records no grant verdict.
- **w6/224:** Render printed the notice for a Deploy to Render of another owner's repository; bex writes it only for a recorded `github_repo_id`. The worker first finds Render's condition from public logs.
- **w6/225:** a direct publish's two narrated lines carry the row's start instant, where Render's checkout follows the clone by 0.5–12 s.
- **w6/226:** bex's own `==> Build queued` still precedes `Cloning from` on every Git deploy; none of the 156 public issues that hold both phrases pairs a Render `==> Cloning from` with it.

`docs/ADR018/logs.md` (Build logs) and `docs/render-artifacts/live-deploy-following.md` § The clone lines record the production check and name the follow-ups. Related, filed elsewhere before this walk: w34-routine/489 (a Blueprint source switch or a build-source link leaves a stale `github_repo_id`, which since this milestone reads as a lost grant).

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-04 (build and deploy log narration lines), item 1, proposed at `c1abc041de`, re-verified at `a37e8aebd5` and filed by `/pmx`.
- **Render evidence:** a census of 300 public GitHub issues that paste Render build logs (`gh api search/issues`, the technique w8-routine/395 and w32/m576 used) found 1,917 `==>` lines. `==> Cloning from` appears 174 times and `==> Checking out commit … in branch …` 164 times, for example [dukens11-create/Gud-express-#25](https://github.com/dukens11-create/Gud-express-/issues/25) and [Kontyra/learnloop-backend#3](https://github.com/Kontyra/learnloop-backend/issues/3) (with timestamps). The lost-access notice appears 19 times, for example [Jlore-Studios/JackiOh#236](https://github.com/Jlore-Studios/JackiOh/issues/236): "Every Render deploy today started like this … Your service is live".
- **bex today:**
  - The clone init container's script in `lego/operator/internal/build/build.go` (~2122–2133) runs `git fetch -q` and `git checkout -q FETCH_HEAD` and prints nothing.
  - The progress narrator synthesizes `==> Building from <repo>@<sha7>` (`buildingFromLine`, `lego/backend/internal/logs/progress.go:531`, used at 566 and 613). Its comment at line 501 says clone and checkout stages "arrive as real BuildKit stdout once the pod runs"; nothing prints them, so the reason is stale.
  - The static publish plane names the phase after Render's line (`PhaseCloning`, `lego/operator/internal/publish/publish.go:257-261`) but its clone prints nothing either.
  - `mintCloneSecret` (`lego/backend/internal/apps/clonesecret.go:126-140`) returns "" when `CloneToken` reports the repository is not granted, the callers keep the old `Spec.CloneSecret`, and `apps.github_repo_id` (`lego/backend/internal/store/github_repo_identity.go`) records that the service was connected through the installation.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). The deploy log is where a person or an agent diagnoses a deploy, on REST, GraphQL, MCP, the dashboard and the CLI; [ADR018 § Logs](../../../../docs/ADR018/logs.md) marks Build logs ✅ without these lines.
- **Expected outcome:** a log copied from bex reads like one from Render from its first line, so Render's troubleshooting docs and skills apply as written, and a lost repository grant shows up in the log instead of as a silent anonymous clone.
- **Why now:** these are the most frequent lines in Render's build logs, on every Git deploy, and the reason bex gave for not writing them is false in the code. w6's open items are all parked on the user, Stripe or Hetzner, so the queue has room.
- **Anti-goal check:** the lost-access notice reads the workspace installation's grant only; it adds no per-member credential, so `DO_NOT_DO.md` #GIT-WORKSPACE-OWNED is untouched.
- **Recommendations, not user decisions** (ADR008 Render parity first): drop `Building from` for new deploys rather than keep it beside Render's lines; write the lost-access notice only when the service has a recorded `github_repo_id`, since a public repository never connected through the installation has no grant to lose and Render's notice speaks of access it had.
- **Render parity task:** included (t008). The lines are tenant-facing on REST, GraphQL, MCP, the dashboard and the CLI.

## Decisions

- **2026-12-05, `/loopx w6` (verified evidence, no user decision):** the gate, pin must carry `b00f1134d4`, holds. The newest pin on `origin/main` is `d5946b6034` `chore(deploy): pin platform images to 34931b9411e2`, `git merge-base --is-ancestor b00f1134d4 34931b9411e2` exits 0, and that commit's `deploy.yml` run (47475877868) succeeded. Production also carries w6/m772 (`5cf069193f`) and w6/m782 (`e1cd0f7e2f`), which change neighbouring log lines; w6/219 (`6eada5d8c0`) is not on it yet. Affects t007, t008 and t011. Next: t007 deploys a disposable native service, Docker service and static site in `bex-canary` from public first-party sources, reads the clone lines first on REST, GraphQL, MCP, the dashboard and `bex logs`, and deletes each by id; t008 compares the surfaces with Render's logs and files the known drift; t011 closes the milestone if every point of the definition of done holds. No gate remains.
- **2026-12-05, `/loopx w6`, closed:** t007's production check held on pin `34931b9411e2` (§ Production check): a native service, a Docker service and a direct-publish static site each read `Cloning from` then `Checking out commit … in branch main` in the pinned form on all five surfaces, with no `Building from`, and a deploy from before kept its own. The lost-access notice rests on its unit tests, since `bex-canary` has no GitHub installation to lose a grant from, as t007 step 3 allows. t008 filed w6/222–w6/226, and t011 moved the milestone to `done/`.
