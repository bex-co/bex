# lego/ — the bex Go product

All of bex's Go lives here, self-contained. The name is Latin **_legō_** ("I gather, I assemble") — bex is the glue that assembles bought bricks (Kubernetes, Cluster API, Zot, Cloud Native Buildpacks, OpenSandbox, Ory, OpenFGA) into a Render-style PaaS; the modules below are the bricks. This directory is the whole product; everything outside it (`infra/`, `deploy/`, `docs/`, `dashboard/`) is provisioning, GitOps, prose, or the separate frontend.

## Three platform modules, one contract — plus the CLI

A Go workspace (`go.work`) of four modules. Three of them are the platform: the dependency arrows point **one way** — both sides depend on the shared CRD contract, and the operator never imports the backend:

```
        types/            the contract; imports nothing
       ▲      ▲
      /        \
 operator/    backend/    both import types/; neither imports the other
```

| module | path | role | imports |
| --- | --- | --- | --- |
| **types/** | `github.com/bex-co/bex/lego/types` | the **contract** — `App`/`Database` CRD Go types (`app.bex.co/v1alpha1`) | nothing (leaf) |
| **operator/** | `…/lego/operator` | **mechanism** — the manager reconciles `App` CRs → Deployment/Service/Ingress (+TLS). No DB, no business logic. | `types/` |
| **backend/** | `…/lego/backend` | **business logic** — **bex-api**: the Render REST/GraphQL/MCP surface (:8090) + OpenFGA authz + API-key auth + metrics + the control-plane store. | `types/` |
| **cli/** | `…/lego/cli` | the **`bex` CLI launcher** — imports the pinned upstream `render-oss/cli` (no fork) and maps Bex defaults. Not a platform entrypoint: released as user-installed binaries via the `bex-cli/v*` tag train, excluded from the image build context. | nothing of the three above |

`types/` is a struct definition, not an API surface — it's the shape both layers read and write, so it's the only thing they share. That boundary is compiler-enforced: `operator/go.mod` carries none of the backend's deps (graphql/mcp), so the operator physically cannot compile against backend code.

> The Postgres **source of truth** (the "control plane" — tenants/apps/domains projected into App CRs) is **built into `backend/`** as `internal/store/`. bex-api requires it: `BEX_CP_DB_URI` names the database, and the api binary refuses to start without it ([`../docs/ADR003-control-plane.md`](../docs/ADR003-control-plane.md), w22/m1227).

## One image, multiple entrypoints

The `Dockerfile` (build context is `lego/`) builds the platform entrypoints into one image, including:

- `/manager` — the operator (default entrypoint).
- `/api` — bex-api; the Deployment overrides `command: ["/api"]`. It serves MCP over HTTP at `/mcp`; a local agent connects to a dev stack's ([ADR025](../docs/ADR025-connect-an-agent.md#local-dev-mcp-on-a-dev-stack)).
- `/ssh-gateway` — the isolated public-key SSH server; its separate Deployment and ServiceAccount alone receive namespaced `pods/exec` permission ([ADR035](../docs/ADR035-ssh.md)).
- `/objectgw` — the read-only public gateway for public object-storage buckets (`pub-<obk-xid>` hosts); its own Deployment holds a read-only object-store credential and no Kubernetes API access ([ADR112](../docs/ADR112-object-storage.md) D4).

Deploy manifests live in [`operator/config/`](operator/config); Argo reconciles `lego/operator/config/default` ([`../deploy/gitops/base/bex.yaml`](../deploy/gitops/base/bex.yaml)).

## Build & test

The `make` targets live in **`operator/`** (codegen, manager build, image build, deploy). Run from there:

```bash
cd lego/operator
make test          # unit + envtest; auto-runs manifests/generate/fmt/vet first
make build         # build the manager binary
make docker-build IMG=…   # one image, both binaries (context is lego/)
make manifests generate   # codegen — reads CRD/deepcopy markers from ../types, RBAC from ./...
```

Build/test bex-api from its own module:

```bash
cd lego/backend && go build ./... && go test ./...
```

Build/test the CLI from its own module (its releases are the `bex-cli/v*` tag train, not the image):

```bash
cd lego/cli && go build ./... && go test ./...
```

> **Go version:** the platform modules are on the `go 1.26` line and `cli/` on `go 1.27` (`go.work` declares `go 1.27.5`). The shipped image compiles the platform modules per-module with `golang:1.26.11`, the exact release `operator/go.mod` and `backend/go.mod` declare (`TestTheModuleIsTestedOnTheGoTheImageBuildsItWith` fails when the two differ), so CI tests on the Go production runs (w6/217) — the Docker build copies no `go.work`, so it is unaffected by the workspace file.

> **Codegen footgun:** the CRD types live in `types/`, not `operator/`. `make manifests generate` runs controller-gen against `../types/...`; the deepcopy lands in `types/v1alpha1/zz_generated.deepcopy.go` and the CRD YAML in `operator/config/crd/bases/`. Both are generated — never hand-edit.

## Where to read next

- Per-module rules are enforced by each module's `.golangci.yml` and guard tests (`internal/api`'s authz, audit and public-route sweeps); a failure's message names the rule.
- The Render-compatible API design — one Core, three adapters: [`../docs/ADR006-bex-api.md`](../docs/ADR006-bex-api.md).
- The intent-vs-mechanism boundary (planned control plane): [`../docs/ADR003-control-plane.md`](../docs/ADR003-control-plane.md).
- The whole-system map: [`../docs/ADR002-architecture.md`](../docs/ADR002-architecture.md).
