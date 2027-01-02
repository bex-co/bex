# The bex BOOTSTRAP cluster base on Hetzner: SSH key + private network +
# firewall + ONE small node running single-node k3s. CAPH gets installed on top of
# this k3s afterwards (clusterctl init — a k8s-level step, see README phase 2), and
# CAPH then provisions the app cluster. This file is just the day-0 substrate.

# SSH key — single source of truth. The CAPH overlay references it by NAME
# (sshKeys.hcloud.name = var.ssh_key_name), so app-cluster nodes reuse the same key.
resource "hcloud_ssh_key" "bex" {
  name       = var.ssh_key_name
  public_key = var.ssh_public_key
}

# Private network for the bootstrap cluster (bring-up / DR only). The APP cluster gets its
# OWN CAPH-managed private network (w1/m7 t005): CAPH's HetznerCluster.hcloudNetwork
# has no field to reference an existing network — it always CREATES one named after
# the cluster (`bex`). So this bootstrap network is named `bex-bootstrap` to avoid colliding
# with the `bex` network CAPH provisions for the app cluster. The two clusters need
# no L3 connectivity (the bootstrap node reaches the app cluster over its public kube-API
# LB), so separate private networks are correct, not a compromise.
resource "hcloud_network" "bex" {
  name     = "bex-bootstrap"
  ip_range = var.network_cidr
}

resource "hcloud_network_subnet" "bex" {
  network_id   = hcloud_network.bex.id
  type         = "cloud"
  network_zone = var.network_zone
  ip_range     = var.subnet_cidr
}

# Firewall for the bootstrap node: SSH from allowed CIDRs, the k3s API only
# from the explicitly widened allowed_api_cidrs (closed by default — F8), ICMP
# for diag.
resource "hcloud_firewall" "bootstrap" {
  name = "bex-bootstrap"

  rule {
    direction  = "in"
    protocol   = "tcp"
    port       = "22"
    source_ips = var.allowed_ssh_cidrs
  }

  # k3s / kube API — no rule at all while allowed_api_cidrs is empty (the
  # default): Hetzner firewalls deny inbound unless a rule allows it, so an
  # unset variable means the API is unreachable, not reachable from anywhere.
  dynamic "rule" {
    for_each = length(var.allowed_api_cidrs) > 0 ? [1] : []
    content {
      direction  = "in"
      protocol   = "tcp"
      port       = "6443"
      source_ips = var.allowed_api_cidrs
    }
  }

  rule {
    direction  = "in"
    protocol   = "icmp"
    source_ips = ["0.0.0.0/0", "::/0"]
  }
}

# The bootstrap cluster: a single small k3s node. DISPOSABLE — it exists only
# during initial bring-up or disaster recovery; after `clusterctl move` the app
# cluster manages itself and this server is destroyed (definition retained).
# cloud-init installs k3s; CAPH is layered on later via clusterctl (README phase 2).
resource "hcloud_server" "bootstrap" {
  count = var.bootstrap_enabled ? 1 : 0 # post-pivot desired state is NO bootstrap node

  name        = "bex-bootstrap"
  server_type = var.bootstrap_server_type
  image       = var.image
  location    = var.location
  ssh_keys    = [hcloud_ssh_key.bex.id]

  user_data = templatefile("${path.module}/cloud-init.yaml.tftpl", {
    k3s_channel        = var.k3s_channel
    k3s_version        = var.k3s_version
    k3s_install_sha256 = var.k3s_install_sha256
    k3s_sha256         = var.k3s_sha256
  })

  network {
    network_id = hcloud_network.bex.id
  }

  labels = {
    role = "bootstrap-cluster"
    bex  = "true"
  }

  depends_on = [hcloud_network_subnet.bex]
}

resource "hcloud_firewall_attachment" "bootstrap" {
  count = var.bootstrap_enabled ? 1 : 0

  firewall_id = hcloud_firewall.bootstrap.id
  server_ids  = hcloud_server.bootstrap[*].id
}

# App-cluster node firewall (w1/m19 t005, docs/rearchitecture.md decision 4).
# NOT the static source-IP allowlist rejected 2026-07-09 (.pm/DO_NOT_DO.md) —
# that restricted WHO may reach :22/:6443 and broke on dynamic operator/CI IPs.
# This one restricts WHICH PORTS exist on the nodes' PUBLIC interface, from
# anywhere: with the CAPH-owned private network (rearchitecture decision 1),
# every cluster-internal port (VXLAN :8472/udp — unauthenticated!, kubelet
# :10250, etcd :2379, NodePorts) moves to the private net, and the LBs reach
# nodes privately too — so public ingress needs exactly SSH (key-only,
# authentication-only baseline) and ICMP. 80/443/6443 terminate on the LBs'
# public fronts, not on nodes. Applied by LABEL SELECTOR so machines the
# autoscaler creates inherit it automatically; Hetzner firewalls don't touch
# private-net traffic at all, so east-west is unaffected by design.
resource "hcloud_firewall" "app_nodes" {
  name = "bex-app-nodes"

  apply_to {
    label_selector = "caph-cluster-bex"
  }

  # IPv4 only: over IPv6, an open TCP port lets a remote attacker panic a node
  # (CVE-2026-157840) until its kernel is fixed, and SSH here never needs IPv6.
  rule {
    direction  = "in"
    protocol   = "tcp"
    port       = "22"
    source_ips = ["0.0.0.0/0"]
  }

  rule {
    direction  = "in"
    protocol   = "icmp"
    source_ips = ["0.0.0.0/0", "::/0"]
  }
}

# Stable production edge (w1/m41). Terraform is the sole owner of the durable
# Load Balancer and, once CAPH has created the app network, its attachment,
# worker target selector, and every public listener. Kubernetes exposes fixed
# NodePorts only; no LoadBalancer Service may adopt this object. A previous
# split-owner design let each hcloud CCM Service replace the shared LB's entire
# listener set, intermittently taking HTTP, PostgreSQL, or Valkey offline.
#
# The lifecycle rule prevents an accidental Terraform destroy. CI discovers
# the CAPH-managed `bex` network and imports an existing edge projection before
# apply, so adopting this ownership model keeps the public and private IPs.
# See the live adoption/rebuild runbook in docs/ADR002-architecture.md.
resource "hcloud_load_balancer" "traefik" {
  name               = "bex-traefik"
  load_balancer_type = "lb11"
  location           = var.location
  delete_protection  = true

  lifecycle {
    prevent_destroy = true
    # Preserve any historical hcloud-ccm/service-uid label while the edge is
    # adopted; Kubernetes no longer uses it after the Services become NodePort.
    ignore_changes = [labels]
  }
}

resource "hcloud_load_balancer_network" "traefik" {
  count = var.app_network_id == 0 ? 0 : 1

  load_balancer_id = hcloud_load_balancer.traefik.id
  network_id       = var.app_network_id
  ip               = var.traefik_private_ip
}

# The edge targets the servers that run the edge pods, the bex-platform pool's,
# which the node fence labels bex.co/edge=true (w37/m1150; CAPH gives every
# worker the same labels, so none of its own tells the pools apart). Each change
# to the servers a target selects reloads the load balancer, and 300 s later it
# closes every connection older than the change. Under the broad
# caph-cluster-bex=owned,machine_type=worker selector every tenant, build or
# sandbox server's creation or deletion did that, about seven times a day.
# Per-listener TCP health checks plus externalTrafficPolicy=Local on the fixed
# NodePort Services still send traffic only to a server with a local endpoint.
#
# A new label_selector replaces the target. create_before_destroy adds the new
# one first, and terraform_data.traefik_workers_ready waits until it carries
# every listener before Terraform removes the old one, so the edge is never
# without a healthy target. If Hetzner refuses the add, or the wait runs out,
# the apply stops and the old target stays.
resource "hcloud_load_balancer_target" "traefik_workers" {
  count = var.app_network_id == 0 ? 0 : 1

  type             = "label_selector"
  load_balancer_id = hcloud_load_balancer.traefik.id
  label_selector   = "caph-cluster-bex=owned,machine_type=worker,bex.co/edge=true"
  use_private_ip   = true

  depends_on = [hcloud_load_balancer_network.traefik]

  lifecycle {
    create_before_destroy = true
  }
}

# Created after a new target and before its predecessor goes: Terraform removes
# a create_before_destroy object once the resources that depend on it are in
# place. scripts/ops/edge-target-wait.sh reads the load balancer until the new
# target serves each listener with every server another target has healthy, and
# fails after 300 s. It reads TF_VAR_hcloud_token from the job's environment.
resource "terraform_data" "traefik_workers_ready" {
  count = var.app_network_id == 0 ? 0 : 1

  triggers_replace = [hcloud_load_balancer_target.traefik_workers[0].id]

  provisioner "local-exec" {
    command = "bash ${path.module}/../../scripts/ops/edge-target-wait.sh ${hcloud_load_balancer.traefik.id} '${hcloud_load_balancer_target.traefik_workers[0].label_selector}'"
  }
}

# The :22 listener sends PROXY protocol so Traefik's ssh entrypoint, which
# trusts it only from 10.10.0.7/32, forwards the SSH client's address to the
# ssh-gateway instead of the load balancer's (w9/m451 t010, ADR035). Traefik's
# trust must be live before this flips: a header it does not expect lands in
# the SSH version exchange.
resource "hcloud_load_balancer_service" "ssh" {
  count = var.app_network_id == 0 ? 0 : 1

  load_balancer_id = hcloud_load_balancer.traefik.id
  protocol         = "tcp"
  listen_port      = 22
  destination_port = 32207
  proxyprotocol    = true

  health_check {
    protocol = "tcp"
    port     = 32207
    interval = 15
    timeout  = 10
    retries  = 3
  }
}

resource "hcloud_load_balancer_service" "http" {
  count = var.app_network_id == 0 ? 0 : 1

  load_balancer_id = hcloud_load_balancer.traefik.id
  protocol         = "tcp"
  listen_port      = 80
  destination_port = 31218
  proxyprotocol    = true

  health_check {
    protocol = "tcp"
    port     = 31218
    interval = 15
    timeout  = 10
    retries  = 3
  }
}

resource "hcloud_load_balancer_service" "https" {
  count = var.app_network_id == 0 ? 0 : 1

  load_balancer_id = hcloud_load_balancer.traefik.id
  protocol         = "tcp"
  listen_port      = 443
  destination_port = 31976
  proxyprotocol    = true

  health_check {
    protocol = "tcp"
    port     = 31976
    interval = 15
    timeout  = 10
    retries  = 3
  }
}

resource "hcloud_load_balancer_service" "postgres" {
  count = var.app_network_id == 0 ? 0 : 1

  load_balancer_id = hcloud_load_balancer.traefik.id
  protocol         = "tcp"
  listen_port      = 5432
  destination_port = 31056
  proxyprotocol    = true

  health_check {
    protocol = "tcp"
    port     = 31056
    interval = 15
    timeout  = 10
    retries  = 3
  }
}

resource "hcloud_load_balancer_service" "valkey" {
  count = var.app_network_id == 0 ? 0 : 1

  load_balancer_id = hcloud_load_balancer.traefik.id
  protocol         = "tcp"
  listen_port      = 6379
  destination_port = 31892
  proxyprotocol    = true

  health_check {
    protocol = "tcp"
    port     = 31892
    interval = 15
    timeout  = 10
    retries  = 3
  }
}

# w1 rename (2026-07-11): bex-infra -> bex-bootstrap ("infra" suggested permanence;
# the node is disposable scaffolding — CAPI's own term is "bootstrap cluster").
moved {
  from = hcloud_firewall.infra
  to   = hcloud_firewall.bootstrap
}

moved {
  from = hcloud_server.infra
  to   = hcloud_server.bootstrap[0]
}

moved {
  from = hcloud_firewall_attachment.infra
  to   = hcloud_firewall_attachment.bootstrap[0]
}
