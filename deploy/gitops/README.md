# bex platform GitOps

The **platform substrate** as declarative, version-pinned state, reconciled by Argo CD.

> **GitOps the platform; never GitOps the per-deploy user workloads** (those are bex's product runtime — webhook → build → deploy). And cluster/node _creation_ lives in [`infra/`](../../infra/), not here (engine vs. desired-infra — see [docs/ADR002-architecture.md](../../docs/ADR002-architecture.md)).

## Layout (base + overlays)

```
deploy/gitops/
├── bootstrap/
│   ├── local.yaml          per-env app-of-apps entrypoint → overlays/local
│   ├── staging.yaml        (seam)
│   └── prod.yaml           (seam)
├── base/                   shared platform components (one Argo Application each)
│   ├── zot.yaml            OCI registry
│   ├── kpack.yaml          Cloud Native Buildpacks controller + ClusterBuilder
│   ├── opensandbox-controller.yaml   CRDs + controller (chart 0.2.0, image v0.2.0)
│   ├── bex.yaml            the bex control plane
│   ├── cluster-api.yaml    CAPI/provider controllers (engine; desired pools in infra/)
│   │                       (cluster-autoscaler is deliberately NOT here — it installs on
│   │                       the MGMT cluster via scripts/install-autoscaler.sh; rationale
│   │                       in infra/clusterapi/autoscaler-values.yaml, w1/m3)
│   ├── values/             default values
│   └── kustomization.yaml
├── overlays/               per-env differences only (reference ../base)
│   ├── local/              insecure registry, single replicas, CAPD
│   ├── staging/  (seam)
│   └── prod/     (seam)
└── charts/                 vendored platform assets (kpack, opensandbox-controller, …)
```

`base/` is the Kustomize **baseline** (the components common to every env); `overlays/<env>/` reference it and patch only what differs; `bootstrap/<env>.yaml` is the Argo entrypoint that points at one overlay.

## Status

- ✅ opensandbox-controller chart **vendored** (`charts/opensandbox-controller`, 0.2.0); renders with a digest-pinned Bex image carrying snapshot-namespace and terminal-Pod projection patches.
- ✅ kpack `v0.18.0` release manifest **vendored with its SHA-256 recorded**; `charts/kpack` adds the Paketo store/stack/cluster-builder and the local Zot registry alias.
- ✅ Argo CD installed in the cluster; Application manifests validate (`--dry-run=server`).
- ⬜ Push to a git remote, set `repoURL` in `bootstrap/local.yaml` (+ components), then `kubectl apply -f bootstrap/local.yaml`.
- ⬜ Containerize the Go control plane → fill in `base/bex.yaml`.

## Rolling the platform back

A production rollback is a commit on `main` that puts the earlier digests back: revert the newest `chore(deploy): pin platform images to <sha>` commits, and Argo CD rolls the pods. Do not use `kubectl set image` or `kubectl rollout undo`: `selfHeal` undoes them. The next deploy pins `main`'s images again, so revert the faulty change on `main` too.

- **bex-api and `bex-ssh-gateway` go back together.** They share the `controller` pin in [`base/bex.yaml`](base/bex.yaml), so a revert moves both. Never hold one of them at another version.
- **Past `1c41354e87` a rollback has a short gap.** bex-api accepts internal calls only from a gateway built with that commit or later; the first production pin that carries it is `593bfa5cea` (`93e023a28f2b`). An older gateway rolls first and bex-api after it (sync wave 1), and until bex-api is back too, agent Git, model and pull request calls and new SSH logins are refused. Nothing needs repair afterwards. If bex-api does not come up on the older image, the refusals last: pin a digest that carries the commit. Going back no further than that pin has no gap.
- **Past `d5afe6b2c1` a rollback needs a revert first, or every buildpack build fails.** An older operator asks for those builds in `bex-build`, where kpack's controller now holds no right and admission refuses its Images and its Pods. The first production pin that carries that commit is `766e5fa487` (`10db8e346101`). Before you pin an older one, revert the whole commit that added this bullet (`git log -S'revert the whole commit' --oneline -- deploy/gitops/README.md` finds it). kpack's Role alone is not enough, because the admission policies changed with it. Wait until Argo CD has synced `kpack` and `bex-platform-prod`, then revert the pins.

Secrets via **SOPS** / **sealed-secrets** (never plaintext).
