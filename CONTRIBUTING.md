# Contributing to bex

Thanks for helping build the open-source Render alternative. Issues and PRs welcome.

## Prerequisites

- Go 1.26.12 or newer (the `go` line of `lego/operator/go.mod`, the Go the platform image builds with)
- Docker (OrbStack works), `kubectl`, `kind`, `clusterctl`, `yq`

## Dev loop (all from `operator/`)

```bash
make test        # unit + envtest; first run downloads envtest binaries to bin/
make lint        # golangci-lint (make lint-fix to auto-fix)
make run         # run the operator from your host against the current kubeconfig:
                 #   make install && BEX_RUNTIME=kubernetes make run
```

- After touching `api/v1alpha1/*_types.go`, run `make manifests generate` and commit the regenerated files (`zz_generated.deepcopy.go`, `config/crd/bases/`).
- `make test-e2e` creates and deletes a kind cluster (`control-plane-test-e2e`) — it's slow and meant for CI; don't run it casually.

## Local cluster

The full local mock (kind infra cluster + Cluster API + Docker-container "machines") is one command: `bash scripts/mock-cluster.sh`. The README quickstart walks through deploying the operator and a sample App onto it.

## Conventions

- **Commits:** Conventional Commits (`feat(operator): …`, `fix(ci): …`).
- **License:** Apache-2.0. New Go files carry the header from `operator/hack/boilerplate.go.txt`.
- **Markdown:** CI checks formatting — fix with `bash scripts/prettier-md.sh`.
- **Docs:** product/design docs live in `docs/`; `.pm/` is internal maintainer notes, not documentation.

This repo is agent-friendly — see [AGENTS.md](AGENTS.md). PRs authored with coding agents are welcome as long as tests pass and you've reviewed the diff yourself.

## Contributor License Agreement

Before we can merge your first pull request, you sign the [Contributor License Agreement](CLA.md) once; the same signature covers [Beancount.io](https://github.com/bex-co/beancount-io) and [Bex Security](https://github.com/bex-co/bex-security). The CLA Assistant bot comments on the pull request with a link; sign in with GitHub there, and the `license/cla` check turns green. You keep the copyright to your work. You license it to Stargately, Inc., the company behind bex, which may also distribute it under terms other than Apache-2.0.

- **Every commit author signs.** If the bot cannot match a commit to a GitHub account, [add the commit's email to your account](https://docs.github.com/en/account-and-profile/setting-up-and-managing-your-personal-account-on-github/managing-email-preferences/adding-an-email-address-to-your-github-account), then ask the bot to check again.
- **Contributing for an employer?** If your employer owns what you write and wants an agreement of its own, write to dev@stargately.com.
