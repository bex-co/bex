# w6 · m771 — A build log opens with Render's clone lines, and a lost GitHub grant reads Render's notice

**Worker:** worker6 **Goal:** every Git deploy's build log on bex opens as Render's does, with `==> Cloning from https://github.com/<owner>/<repo>` and `==> Checking out commit <sha> in branch <branch>` written by the clone step at the moment it happens, instead of bex's own `==> Building from <repo>@<sha7>`; a service whose repository the workspace's GitHub installation no longer grants first reads Render's `==> It looks like we don't have access to your repo, but we'll try to clone it anyway.` **Status:** blocked (t001–t006, t009, t010 done and shipped in `b00f1134d4`; t007, t008 and t011 wait for production to run it: pin must carry `b00f1134d4`)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Pin Render's clone lines from public build logs — **DONE** | 30m | — |
| [t002](done/t002.md) | The build plane's clone step writes Render's two clone lines — **DONE** | 1h | t001 |
| [t003](done/t003.md) | The static publish plane's clone writes the same two lines — **DONE** | 45m | t002 |
| [t004](done/t004.md) | The progress narrator stops inventing `Building from` for a deploy whose clone narrates — **DONE** | 1h | t002 |
| [t005](done/t005.md) | A repository the installation no longer grants reads Render's lost-access notice — **DONE** | 1h | t002 |
| [t006](done/t006.md) | ADR018 and the capture artifact record the clone lines — **DONE** | 20m | t003, t004, t005 |
| [t007](t007.md) | Ship it and read the lines on production on every surface | 40m | t006 |
| [t008](t008.md) | Render parity | 20m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 30m | t008 |
| [t011](t011.md) | Closeout | 10m | t009, t010 |

Total: **11 tasks, about 6h30m**.

## Definition of done

1. On production, a new Git deploy of a native service, a Docker service and a static site each has a build log whose first narration lines are `==> Cloning from https://github.com/<owner>/<repo>` and then `==> Checking out commit <40-hex sha> in branch <branch>`, in the order and ANSI form t001 pinned (the blue `renderlog.BuildShell` form of w32/m576 unless t001 finds otherwise), at the moments the clone starts and the checkout ends.
2. No deploy created after the change carries `==> Building from`; deploys from before keep the lines they had.
3. A service whose recorded `github_repo_id` the workspace's installation no longer grants logs Render's lost-access notice before `Cloning from`. A public repository then clones anonymously and goes live; a private one fails with the clone's existing error.
4. REST `GET /v1/logs`, GraphQL `logs`, MCP `list_logs`, the dashboard's deploy log and `bex logs` read the same lines.
5. The Build logs row of `docs/ADR018/logs.md` and `docs/render-artifacts/live-deploy-following.md` record the lines with their public-log evidence, and no longer say clone and checkout arrive as BuildKit output.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity for w6` 2026-12-04 (build and deploy log narration lines), item 1, proposed at `c1abc041de`, re-verified at `a37e8aebd5` and filed by `/pmx`.
- **Render evidence:** a census of 300 public GitHub issues that paste Render build logs (`gh api search/issues`, the technique w8/395 and w32/m576 used) found 1,917 `==>` lines. `==> Cloning from` appears 174 times and `==> Checking out commit … in branch …` 164 times, for example [dukens11-create/Gud-express-#25](https://github.com/dukens11-create/Gud-express-/issues/25) and [Kontyra/learnloop-backend#3](https://github.com/Kontyra/learnloop-backend/issues/3) (with timestamps). The lost-access notice appears 19 times, for example [Jlore-Studios/JackiOh#236](https://github.com/Jlore-Studios/JackiOh/issues/236): "Every Render deploy today started like this … Your service is live".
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
