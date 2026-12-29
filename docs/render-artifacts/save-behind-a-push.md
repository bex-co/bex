# What a save ships behind a newer deploy, read live on Render (w7/117, 2026-12-29)

**Captured** on 2026-12-29 from 08:15 to 08:31 UTC through Render's public API, on the reference Render account. One disposable Free web service (Node, Oregon, built from the public `render-examples/express-hello-world` repository) and one environment group were created for the read, then deleted. Both read back as 404, no other service was created, changed or deleted by the read, and it cost $0.

## Method

- **The deploys are manual, not pushes.** Each "push" is `POST /v1/services/<service>/deploys` with a `commitId`, because the repository is not ours to push to.
- **The save is the API's.** `PUT …/env-vars/MARK`, then `POST …/deploys` with `{"deployMode": "deploy_only"}`. The dashboard's **Save and deploy** also sends `DEPLOY_ONLY` ([service-environment-page.md](service-environment-page.md#save-choices-read-2026-12-03-w1m700)), but it was not used: no signed-in dashboard session was available.
- **What went live** is read twice: the deploy's `commit`, and the service's own page, which prints `RENDER_GIT_COMMIT` and `MARK`. They agreed every time.
- **The workspace's policy is Override.** Each new deploy canceled the one in progress, with `reason.newDeploy` naming the newer one. **Wait was not read:** the public API can neither change the policy nor create a workspace, and the account's own workspaces were not to be changed.
- Commits: **A** `a7e6f8d` (older), **B** `aa44953`, **C** `039c347` (the branch's head). A build command of `sleep 60 && yarn` kept a build in progress.

## Results, with A live and under Override unless said

| Sent (UTC) | Ahead of the save | The save's deploy | Live afterwards |
| --- | --- | --- | --- |
| 08:16:47 B, 08:16:59 C, 08:17:10 save | B canceled by C, C building | C, `build_in_progress`; C's deploy canceled | C, with the new variable |
| 08:19:17 save | nothing | A, `update_in_progress`, live in 12 s with no build | A, with the new variable |
| 08:19:33 B, 08:19:46 save | B building; B is not the branch's head | B, `build_in_progress`; B's deploy canceled | B, with the new variable |
| 08:21:54 B, 08:22:02 cancel, 08:22:07 save | B canceled by the user while it built | B, `build_in_progress` | B, with the new variable |
| 08:23:36 B, 08:23:45 save | B failed its build; an earlier deploy had built B | B, `update_in_progress` | B, with the new variable |
| 08:29:55 rollback to A, 08:30:04 save | B live, the rollback to A rolling out | A, `build_in_progress`; the rollback canceled | A, with the new variable |

- **A save never dropped the newer deploy.** It shipped the commit of the service's newest deploy, and built it when that deploy had not.
- **That holds after a cancel, a failure and behind a rollback too.** `deploy_only` is documented as "Deploy the last successful build without rebuilding", but it did not go back to the live build in any of these rows.
- **Through the API, an environment group's link and variable deploy nothing.** With B building, `POST /v1/env-groups/<group>/services/<service>` (08:24:37) and `PUT /v1/env-groups/<group>/env-vars/GRP` (08:26:29) opened no deploy, though the service's auto-deploy was on. B went live. It lacked the group's variable after the link, and had the variable's new value after the `PUT`.

## bex

- **A save behind a newer deploy, under Override:** the same. It ships that deploy's code ([ADR004](../ADR004-app-deployment.md#saved-settings-and-selected-runtime-configuration-w5m107)).
- **Under Wait,** the default of a new workspace on both: not read on Render ([w7/117](../../.pm/w7/blocked/117.md)).
- **`deploy_only`** ships the newest deploy's commit in all six rows since 2026-12-29 (`newestDeployCode`, `lego/backend/internal/deploys/deploy_only.go`; [w7/124](../../.pm/w7/done/124.md)). Behind a rollback it runs the stored build of A, where Render built A again.
- **A save behind a rollback under Override:** the same since 2026-12-29 ([w7/127](../../.pm/w7/done/127.md)). It ships the rollback's target with the saved change, from the stored build where Render built A again. A `deploy_only` that canceled the rollback first changes nothing ([w7/130](../../.pm/w7/done/130.md)); that chain was not read on Render.
- **A save after a canceled deploy** runs the live build on bex (w6/m1170), by reasoning, since Render does not document it. The row above points the other way, for the API's save only. The user chose to have the button read first ([w7/128](../../.pm/w7/blocked/128.md)).
