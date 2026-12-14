# w22 · m1088 — A sandbox create takes every env name Render takes: bex-api drops its `BEX_`, `EXECD_` and `OPENSANDBOX_` refusal, and OpenSandbox's server and bootstrap stop consuming the caller's names

**Worker:** worker22 **Goal:** a sandbox created with any environment variable Render takes starts as one without it, and every command in it sees exactly the caller's value, on REST, GraphQL and MCP, as on Render. **Status:** todo (t001–t004 done; t005 walks it once production's pin carries t004)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | bex-api takes `BEX_*` and every `EXECD_*` and `OPENSANDBOX_*` name nothing in the Pod reads, and refuses until t004 only the names whose value OpenSandbox would drop, hide or run — **DONE** | 45m | — |
| [t002](done/t002.md) | A carried OpenSandbox server patch keeps every caller name in a sandbox's env: no egress split without a network policy, and no `EXECD` of its own after the caller's — **DONE** | 1h | — |
| [t003](done/t003.md) | A sandbox's start reads none of the caller's names: `BOOTSTRAP_CMD`, `BOOTSTRAP_SHELL`, `EXECD`, `EXECD_ENVS` and `OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT` change nothing at start — **DONE** | 1h | t002 |
| [t004](done/t004.md) | bex-api takes every name once production runs t002 and t003; ADR042, ADR018 and the CLI checklist follow — **DONE** | 45m | t001, t003 |
| [t005](t005.md) | Walk it with the unmodified Render CLI v2.43.0 on dev-N and on production | 45m | t004 |
| [t006](t006.md) | Render parity | 20m | t005 |
| [t007](t007.md) | Simplify | 20m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t008 |

Total: **9 tasks, ~5h35m**.

## Definition of done

1. A create naming any of `BEX_X`, `EXECD`, `EXECD_ENVS`, `EXECD_TOKEN`, `OPENSANDBOX_X`, `OPENSANDBOX_EGRESS_MODE`, `OPENSANDBOX_EGRESS_FOO`, `OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT`, `BOOTSTRAP_CMD` and `BOOTSTRAP_SHELL` answers on REST, GraphQL and MCP as a create without them does. `SANDBOX_ENV_INVALID` is left only for Render's limits (100 variables, 256 KB) and the name and value rules a service's env has. `go test ./...` in `lego/backend` passes.
2. In such a sandbox, `env` run through an exec prints each caller value unchanged. The sandbox starts as fast as one without them, runs its entrypoint, starts its commands in `/root` (or an imported image's `WORKDIR`), and keeps the variables across a suspend and a resume.
3. The server patch and the start change check themselves when their images build, pass on dev-N, and are in the production pin. The unmodified Render CLI v2.43.0 walk (t005) passes on production in a disposable sandbox.
4. ADR042 § Sandbox environment variables names no reserved name. ADR018's `env` row in [render-operation-omissions.md](../../../docs/ADR018/render-operation-omissions.md) is ✅ with no divergence, and the CLI checklist's `--env-var` line agrees.

## Source + Goal linkage

- **Source:** promoted from inbox note [w22/090](../done/090.md), which w22/m957 t006 filed on 2026-12-13. render.com/docs/sandboxes-creating, /docs/sandboxes-limits, /docs/sandboxes-executing and /docs/sandboxes, read that day, name no reserved env-var name. bex refuses `BEX_`, `EXECD_` and `OPENSANDBOX_` (`reservedSandboxEnvPrefixes`, `lego/backend/internal/sandbox/service.go`) with no user sign-off, and [AGENTS.md](../../../AGENTS.md) lets a divergence stand only with one. None is needed to reach Render's behavior, so this milestone takes the parity option.
- **Findings at promotion (2026-12-13):**
  - **`BEX_` guards nothing in a public sandbox.** The public create refuses the agent-session templates whatever the env (`tmpl.SessionOnly`, `service.go` `Create`), and those are the only templates whose entrypoint reads `BEX_*` names. The base template sets no env. The credential broker injects only `HTTPS_PROXY`, `NO_PROXY` and the CA-bundle names, below the caller's (`BrokerConfig.Inject`, `broker_wiring.go`). `bex-exec` and the `sandboxdir` scripts read only `HOME`.
  - **OpenSandbox 0.2.2's server consumes two of the caller's names.** Its `split_egress_env` (`opensandbox_server/services/helpers.py`, called from `k8s/create_helpers.py`) moves every `OPENSANDBOX_EGRESS_*` name out of the sandbox's env. Names on its allow-list are dropped, because bex sends no `networkPolicy` (`createRequest`, `internal/sandbox/client.go`), and any other name fails the create with its 400 `INVALID_PARAMETER`. Its `_build_main_container` (`k8s/provider_common.py`) appends `EXECD=/opt/opensandbox/execd` after the caller's env. Kubernetes keeps the last of two entries with one name, so a caller's `EXECD` is silently hidden. `EXECD` itself is not refused today: the prefix is `EXECD_`.
  - **The pinned `bootstrap.sh` (`opensandbox/execd:v1.0.16`, the base of `deploy/opensandbox/execd.Dockerfile`) reads five of the caller's names before the entrypoint runs.** `BOOTSTRAP_CMD` is run in place of bex's entrypoint, so the start-directory record and the `sleep` never run. It is not refused today. `BOOTSTRAP_SHELL` matters only on that path. `EXECD` names what `$EXECD &` starts. `EXECD_ENVS` names a file it creates with `touch`. A truthy `OPENSANDBOX_EGRESS_MITMPROXY_TRANSPARENT` makes it wait 30 s for a CA file that never comes; the server copies that one name into the sandbox's env as well.
  - **Every other `EXECD_*` and `OPENSANDBOX_*` name reaches the sandbox unchanged**, and since w22/m957 no execd runs to read them.
  - **The images ship differently.** `deploy.yml` builds the server image, and `scripts/opensandbox-server-image.sh` keys it on `patches/server-*`, so a new patch ships with the next deploy. The execd image is published by `sandbox-execd-image.yml` on `main` and then pinned in `sandbox-cluster.toml`, `sandbox-k8s.toml` and `scripts/dev-env/agent/sandbox-local.toml` (m957 t002). A resume keeps the init container a sandbox was created with (m957's correction of 2026-12-13), so only new sandboxes get a new `bootstrap.sh`.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)); [ADR042 § Sandbox environment variables](../../../docs/ADR042-sandbox-cluster-substrate.md#sandbox-environment-variables-w32m297); ADR018's `env` row.
- **Expected outcome:** code written against Render's docs that sets any of these names on a sandbox runs on bex unchanged. A caller who sets `BOOTSTRAP_CMD` or `EXECD`, which bex takes today, gets a sandbox that starts normally and the value they set, instead of a sandbox that skips its own start or a value that is quietly replaced.
- **Why now:** w22/m957 removed execd, the reason the `EXECD_` prefix was reserved, and is now in production (pin `19c25c3dff0f`). ADR018's row calls the refusal "a small recorded divergence" with no sign-off, which the parity rule does not allow to stand.
- **Render parity task:** included (t006). The REST, GraphQL and MCP answers to a create change. The dashboard is `—` on both sides: neither Render's dashboard nor bex's creates a sandbox with env.

## Progress and gate (2026-12-13, worker22)

- **Shipped:**
  - t001 (`c3c4edf2a9`): bex-api takes `BEX_*`, `BOOTSTRAP_SHELL` and every `EXECD_*` and `OPENSANDBOX_*` name except four, compared exactly: `EXECD`, `EXECD_ENVS`, `BOOTSTRAP_CMD` and `OPENSANDBOX_EGRESS_*` still answer 400 `SANDBOX_ENV_INVALID` with the reason (`heldSandboxEnvReason`, `lego/backend/internal/sandbox/service.go`).
  - t003 (`93929ff783`): bex's execd image installs its own `bootstrap.sh`. `sandbox-execd-image.yml` run 49168880359 published it as `sandbox-execd-6a40f7aa4f80…@sha256:90120e4198e5…`, with `execd-check.sh` passing on amd64 and arm64.
  - t002 and the pin (`c670f0fe3b`): `deploy/opensandbox/patches/server-caller-env.py` in both server Dockerfiles, and the new execd image in `sandbox-cluster.toml`, `sandbox-k8s.toml`, the dev-N config and `scripts/gitops-validate.sh`.
- **Gate:** production's pin must carry `c670f0fe3b`. The server image (built by `deploy.yml`) and the execd pin (synced by Argo) reach production in the same deploy, but in no fixed order within it, so t004 waits for the pin rather than for the commit. Then t004 deletes `heldSandboxEnvReason`, moves the four names into the accepted half of `TestPlatformEnvNamesAgreeAcrossRESTGraphQLAndMCP` and `TestValidateSandboxEnv`, changes `scripts/verify-sandbox-isolation.sh`'s `EXECD_ENVS` probe to expect a create, and makes ADR042, ADR018's `env` row and the CLI checklist's `--env-var` line name no held name.
- **Not run:** a create through bex-api and OpenSandbox's controller on dev-10. Its agent leg builds about 20 GB of images in the shared colima VM (w22/m957), so the dev-10 Pods came from the patched server's own create code. t005 creates real sandboxes with the unmodified Render CLI on dev-N and on production.

## Unblocked 2026-12-13 (`/loopx w22`)

- **Affected:** t004 to t009. **Source:** verified evidence. The gate cleared by itself: production's pin `a80bd981b3` (`97f461a0ab26`) carries `c670f0fe3b` (`git merge-base --is-ancestor` holds). On production `opensandbox-server` runs the pinned `opensandbox-server@sha256:28cab97f…`, whose installed `create_helpers.py` runs `split_egress_env` only under `if request.network_policy:` and whose `provider_common.py` appends no `EXECD`; it mounts `opensandbox-config-k4kmg9ttcg`, whose `execd_image` is `sandbox-execd-6a40f7aa4f80…@sha256:90120e4198e5…`, the image with bex's own `bootstrap.sh`.
- **Next:** t004 lifts the last four held names in bex-api and updates ADR042, ADR018's `env` row and the CLI checklist; t005 walks it with the unmodified Render CLI v2.43.0 on dev-N and, once production's pin carries t004, on production; then t006 to t009.
