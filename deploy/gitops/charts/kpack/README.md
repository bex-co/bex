# kpack

Vendored upstream kpack controller plus bex's Paketo `ClusterStore`, Jammy `ClusterStack`, and `ClusterBuilder`.

- Version: `v0.18.0`
- Upstream asset: `https://github.com/buildpacks-community/kpack/releases/download/v0.18.0/release-0.18.0.yaml`
- SHA-256: `cde8b7df8d31d6a5758ec4880eec45009f17811baf3df5a29b76a144fe200e69`

v0.18.0 adds arm64/multi-architecture component images and resolves registry images for the controller's current architecture. It has no CRD migration from v0.17.2. Production Kubernetes is v1.34.9, so the old `KUBERNETES_MIN_VERSION=1.31.0` startup override is intentionally absent.

`kustomization.yaml` patches the controller's `INSECURE_SSH_TRUST_UNKNOWN_HOSTS` to `"false"`; upstream ships `"true"`, which is also kpack's default when the variable is unset. kpack fetches no Git since w41/m14: a buildpack build's source is the build clone's checkout, pushed as an image the kpack Image names by digest (`source.registry`, ADR026 §6). So the setting only matters if an `ssh-auth` Secret is ever attached, which would then need its own `known_hosts`. `scripts/gitops-validate.sh` checks the rendered value.

`controller-cluster-role.yaml` replaces the rules of the upstream `kpack-controller-admin` ClusterRole, and `controller-roles.yaml` adds what the controller needs in `bex-build-kpack` and `bex-system` alone. `scripts/gitops-checks/kpack-controller-holds-only-build-rights.sh` pins the result.

- **If builds or the ClusterBuilder run elsewhere:** the Roles, and the `bex-kpack-build-pods` admission policy, name `bex-build-kpack` and `bex-system`. An install that sets the operator's `BEX_KPACK_BUILD_NAMESPACE`, or `BEX_KPACK_NAMESPACE` for `scripts/registry-secrets.sh`, to another namespace moves them too, or its buildpack builds fail.
- **An install whose operator built in `bex-build`** rolls an operator that sets `BEX_KPACK_BUILD_NAMESPACE` before it applies this chart, and waits until `kubectl -n bex-build get images.kpack.io` lists none whose `READY` is not `True` or `False`. kpack cannot finish a build there any more. A finished Image goes with its App's next stored build, or with the App.
- **On a kpack upgrade,** compare the new upstream ClusterRole and the controller's API calls with these files, and the Pod it builds with the policy, then run a first build, a cached one, a failing one, a cancelled one and a rebase on a kind cluster.
- **Look for a missing right on a kind cluster whose API server has an audit policy** (`responseStatus.code` 403 for `system:serviceaccount:kpack:controller`). Production's API servers write no audit log; there, ask about one right at a time with `kubectl auth can-i <verb> <resource> -n <namespace> --as=system:serviceaccount:kpack:controller` and the admin kubeconfig. A refused Secret read fails the build for good with the reason in the Build's status, and the controller's log does not mention it.

`platform.yaml` imports the complete image named by `BEX_CNB_BUILDER` into a `ClusterStore`. Because current kpack builds a `ClusterBuilder` from a store and stack rather than referencing a prebuilt builder directly, its order mirrors the top-level order embedded in the default Paketo builder.

The `zot.local:5000` tag is a DNS alias of `zot.bex-registry.svc:5000`. go-containerregistry recognizes `*.local` as an HTTP development registry, so kpack can use the same internal Zot endpoint without a global insecure-registry switch. Production TLS registries can set `BEX_KPACK_REGISTRY` equal to `BEX_REGISTRY` and patch the two config values here.

`scripts/registry-secrets.sh` writes `bex-registry-push-kpack` to `bex-system`, where this chart's `bex-kpack-builder` ServiceAccount lives. It holds the Zot user of the same name, which pushes `bex-cnb-builder` and reaches no other repository. A kpack build pushes with its App's own credential, which the operator copies beside the build's Image in `bex-build-kpack`.

The `ClusterStack` run image is `ghcr.io/bex-co/bex-cnb-run`, not stock `paketobuildpacks/run-jammy-base` (w1/m169). Render resolves an open `engines.node` range such as `>=20` to the latest Node, and every Node major from 25 on links `libatomic.so.1`, which neither `run-jammy-base` nor `run-jammy-full` shipped then; `run-jammy-base` ships it since its 2026-12-25 release. The bex image is `run-jammy-base` plus the single `libatomic1` package, keeps the stack id and `1002:1000` user that kpack matches against the build image, and is published (amd64 + arm64, Node 26 start-checked) by `.github/workflows/cnb-run-image.yml` from `deploy/cnb-run/Dockerfile`. The package is public because kpack pulls the run image with only the Zot credential. The digest is tracked as inventory id `cnb-run-image` in `lego/operator/internal/build/toolchain-freshness.json`.
