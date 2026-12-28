# infra/terraform — the infra-cluster base (idempotent IaC, run by CI)

Day-0 substrate on Hetzner for the disposable **bootstrap cluster** and the durable production edge. Creates: SSH key + bootstrap private network + firewalls + an optional small node running single-node k3s, plus the delete-protected `bex-traefik` Load Balancer whose public IP must outlive every app-cluster rebuild. After CAPH creates the app network, the same module owns the LB's private attachment, its target (the `bex-platform` servers, labelled `bex.co/edge=true` by the node fence), and five public listeners.

**Not a one-shot.** State lives in Hetzner Object Storage (remote S3), so `apply` is idempotent: PRs get a `plan`, merges `apply`, a daily schedule re-`plan`s for **drift detection**. Same mental model as Argo for the cluster, one layer lower. It runs in **CI (ephemeral runner), never on a laptop** — see [`.github/workflows/infra.yml`](../../.github/workflows/infra.yml). Locally you need none of this: the dev mock uses a `kind` infra cluster (`infra/local/`).

## Where it sits in the bootstrap chain

![Bootstrap chain: an ephemeral CI runner runs terraform apply (day-0) to create the infra cluster (k3s), network and firewall — this module; clusterctl init installs CAPH there (phase 2); CAPH provisions the app cluster machines, which run the bex operator that deploys your Apps](../../docs/assets/infra-terraform-bootstrap-chain.svg)

The only irreducible "bottom turtle" is the **remote-state bucket** + the CI runner itself. Everything above the first k3s is reconciled (CAPH, Argo, bex).

## Variables (all via `TF_VAR_*` / CI secrets)

| var | default | note |
| --- | --- | --- |
| `hcloud_token` | — (secret) | Hetzner Cloud API token |
| `ssh_public_key` | — (secret) | uploaded as `ssh_key_name`; **reused by CAPH** for app nodes |
| `ssh_key_name` | `bex` | MUST match `sshKeys.hcloud.name` in the CAPH overlay |
| `location` | `fsn1` | match the CAPH overlay's region |
| `bootstrap_server_type` | `cx33` | Intel cx line (3.5x cheaper than cpx for same specs); only CAPI controllers run here |
| `allowed_ssh_cidrs` | `0.0.0.0/0` | **tighten in prod** (CI egress + admin IPs) |
| `app_network_id` | `0` | CI discovers CAPH's network named `bex`; zero defers the edge projection during day 0 |
| `traefik_private_ip` | `10.10.0.7` | stable edge address on the CAPH app network |

## First-run setup (one-time, out-of-band — the bottom turtle)

1. Create a Hetzner **Object Storage** bucket for state (e.g. `bex-tfstate`).
2. Add the repo secrets listed at the top of `infra.yml`.
3. Open a PR touching `infra/terraform/**` → review the `plan` → merge → CI applies.

If a `bex-traefik` Load Balancer already exists, the first main-branch run imports it by exact name before apply. Once CAPH's `bex` network exists, the workflow also imports the attachment, target selector, and five listeners. The former per-server target migration is complete; every subsequent apply verifies that the edge has one target, the private edge selector, and a healthy backend for every listener. A new selector adds its target before it removes the old one (`create_before_destroy`, with a wait for the new target's health between the two). Terraform enables API deletion protection in place; it does not replace the object or change its public IP. The adoption and rebuild proof procedure is in [`docs/ADR002-architecture.md`](../../docs/ADR002-architecture.md#stable-production-edge-load-balancer).

## Phase 2 — install CAPH and build the app cluster (next, also CI)

After this module makes the k3s infra cluster, [`.github/workflows/app-cluster.yml`](../../.github/workflows/app-cluster.yml) runs against it:

```
clusterctl init --infrastructure hetzner            # installs CAPH into the infra cluster
kubectl apply -f <sealed hetzner Secret>            # SOPS/sealed-secrets, never plaintext
kubectl apply -f infra/clusterapi/overlays/hetzner-caph/cluster.yaml
# then CNI (Cilium) + Hetzner CCM + hcloud-CSI on the new app cluster
```

`terraform-hcloud-kube-hetzner` is an alternative if you'd rather have a single module build a full HA cluster — but for a single management node, this minimal, transparent module is intentionally simpler.
