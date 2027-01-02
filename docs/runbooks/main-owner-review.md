# Runbook: require an owner's review on `main`

`main` can require that an owner approves every change to `scripts/ops/`, `.github/`, `infra/terraform/`, `infra/packer/` and `scripts/install-bex.sh`. These hold the code that runs beside the keys only GitHub jobs have: SSH, the Terraform state, the deploy keys of other repositories and the backup decryption key. **It is off** until an administrator switches it on with the steps below; until then GitHub only asks the owners in [`.github/CODEOWNERS`](../../.github/CODEOWNERS) to review a pull request that touches one of these files. [`.github/main-review.json`](../../.github/main-review.json) holds the rule and records whether it should be on.

**What it does not stop.** A change under `deploy/gitops/` or `lego/` still goes live without review, so the rule keeps those keys and not the production cluster. An administrator's token can remove the rule.

`scripts/ops_boundary_guard.py` keeps the list honest: a job that holds a credential runs scripts from these paths only, sources no other file and builds no Go package. The one exception is `cli-release.yml`, which builds the CLI from `lego/cli` to sign it, and never runs it.

## What changes while it is on

| Change | How it lands |
| --- | --- |
| Touches none of the paths | At once, as before. `scripts/ops/push-main.sh` opens a pull request and pushes the same commits, which keep their ids. About 7 seconds more |
| Touches one of the paths | Its pull request waits until an owner other than its author approves it, then `gh pr merge <number> --squash` |
| Image pins and toolchain bumps from workflows | At once, the same way, with the job's own token |
| A plain `git push origin main` | Refused by GitHub; use `bash scripts/ops/push-main.sh` |

- GitHub accepts the push because the pushed commit heads an open pull request. No one bypasses the rule: not an administrator, a deploy key or an app.
- Each landing is a pull request, so it also starts the workflows that run on pull requests and notifies whoever watches the repository.
- An owner's approval counts on any pull request that the owner did not open, one opened by a bot included.
- An administrator can switch the rule off. The daily check reports that.

## Switch it on

An administrator's `gh` login is required. `.github/CODEOWNERS` names the owners, at least two people or a team on each line (`python3 scripts/ops_boundary_guard.py` checks it), and GitHub must accept it:

```bash
gh api repos/bex-co/bex/codeowners/errors -q '.errors' # expect []
```

1. **On.** The first command lets a workflow open a pull request, which the jobs that commit to `main` need:

   ```bash
   gh api -X PUT repos/bex-co/bex/actions/permissions/workflow -f default_workflow_permissions=read -F can_approve_pull_request_reviews=true &&
     jq '.enforcement = "active"' .github/main-review.json | gh api -X POST repos/bex-co/bex/rulesets --input - -q .id
   ```

2. **Record it.** Set `"enforcement": "active"` in `.github/main-review.json` and land that. The file is under `.github/`, so this landing must stop with `WAITS FOR REVIEW`. Have the other owner approve it, then merge it. From then on, a missing or weaker rule is drift.
3. **See that a landing works.** The next `/land` of any other change ends with `landed through https://github.com/bex-co/bex/pull/<number>`.
4. **See that a deploy works.** Run `gh workflow run deploy.yml`, then look for a new `chore(deploy): pin platform images to …` commit on `main`. If the step `pin image digests in GitOps (write-back)` fails, switch the rule off and read its log.
5. `bash scripts/github-repo-security-drift.sh` prints `OK:` and names `pull_request` among the rules.

## Switch it off

```bash
gh api -X DELETE "repos/bex-co/bex/rulesets/$(gh api repos/bex-co/bex/rulesets -q '.[] | select(.name == "main review").id')" &&
  gh api -X PUT repos/bex-co/bex/actions/permissions/workflow -f default_workflow_permissions=read -F can_approve_pull_request_reviews=false
```

Landings and jobs push directly again at once, with nothing else to change. Then set `"enforcement": "disabled"` in `.github/main-review.json`, or the daily check keeps reporting the missing rule. Pull requests that were waiting stay open: merge or close them.

## If something is refused

| Message | Meaning |
| --- | --- |
| `WAITS FOR REVIEW: <pull request> needs an approval from <owners>` | Expected for the listed paths |
| `GitHub Actions is not permitted to create or approve pull requests` | The first command of step 1 did not run, or was undone |
| `When rebase merges are not allowed, merges must occur on the web` | The rule lost `rebase` from `allowed_merge_methods`; a push of several commits needs it |
| `New changes require approval from someone other than the last pusher` | `require_last_push_approval` was switched on; it holds every change, listed or not |
