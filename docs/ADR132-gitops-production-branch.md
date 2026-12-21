# ADR132 — Argo CD syncs production from a branch that only validated manifests reach

**Status:** Accepted, 2026-12-20. Stage 1 (D1–D3) is in force: the `production` branch exists and moves, but Argo CD still follows `main`. Stage 2 (D4) is not yet done.

**Related decisions:** [ADR021](ADR021-keyvalue-management.md) § 10 and `scripts/ops/deploy-superseded.sh` own the image pins that deploy.yml writes back to `main`.

## Context

Every production Argo CD application reads this repository at `targetRevision: main` (`deploy/gitops/bootstrap/prod.yaml` and its children), with automated sync, prune and self-heal. A push to `main` therefore reaches the cluster at Argo CD's next poll, minutes later. gitops.yml's `render` job, which renders every production tree and runs the manifest guards, takes about 20 minutes. A broken manifest can be in production before anything has checked it.

`/land` pushes straight to `main` and its local gate does not render the GitOps tree, so nothing ahead of Argo CD stops such a push. Images already avoid this: deploy.yml builds and tests them before it pins their digests.

## Decisions

### D1 — `production` is a branch only the promotion script moves

`scripts/ops/gitops_promote.py` moves `refs/heads/production` by fast-forward only, never by force, to a commit on `main`. It promotes `main`'s tip when the tip's production manifests equal a validated commit's, apart from the image digests deploy.yml writes back. Otherwise it promotes the validated commit itself.

The production manifests (`WATCHED`) are `deploy/`, `lego/operator/config/`, `dashboard/deploy/` and `infra/clusterapi/autoscaler-values.yaml`. These are every path an application reads from this repository. Before each push the script checks this again at the target commit, and it fails if an application reads anything else.

### D2 — Two callers

- **gitops.yml's `promote` job** runs after `render` passes on a push to `main`. It passes `--validated $GITHUB_SHA`.
- **deploy.yml** runs the script after its pin write-back. With no validated commit, production itself is the reference, so the branch moves with a digest-only write-back and holds back any manifest change `render` has not yet passed.

gitops.yml also triggers on `dashboard/deploy/**`, and gitops-validate.sh renders it.

### D3 — Stage 1 changes nothing Argo CD reads

Argo CD keeps `targetRevision: main` while the branch is observed. deploy.yml's step runs with `continue-on-error`, so a promotion failure never holds a rollout.

### D4 — Stage 2: Argo CD follows `production`

Stage 2 lands in one commit, pushed when `production` equals `main`. It switches every production application in `deploy/gitops/bootstrap/prod.yaml` and its children to `targetRevision: production`, and it switches the `$values` sources too.

Before that commit:

- An admin adds a ruleset on `production` that refuses deletion and non-fast-forward pushes.
- The branch has been observed to follow `main` for at least a day.

With it:

- An alert fires when `production` lags `main`'s validated manifests for longer than one render run.
- deploy.yml's promote step stops being `continue-on-error`.

Rollback: `kubectl -n argocd patch application bex-platform-prod` back to `main`.

## Consequences

- A manifest change reaches production about 20 minutes later than it does today, once `render` has passed it. Image rollouts are not delayed: a digest-only write-back moves the branch in the same deploy run.
- A pin written while an unvalidated manifest change sits on `main` waits for that change's `render` run. Stage 1 accepts this delay.
- The table of pinned fields is duplicated between `gitops_promote.py` and `deploy-superseded.sh`. `scripts/ops/test_gitops_promote.py` fails when the two copies drift.
