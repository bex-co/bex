# bex node image (w1/m36 t001) — a Hetzner Cloud snapshot that carries
# runc, containerd, and kubelet/kubeadm/kubectl preinstalled at the versions
# kubeadm expects, so an autoscaled worker joins WITHOUT downloading ~150MB from
# github.com + pkgs.k8s.io in the scale-up hot path (docs/ADR002-architecture.md,
# FUTURE-MAYBE "Node bring-up efficiency").
#
# The versions and download/verify steps below are byte-identical to what the
# node bootstrap used to run at boot (see the git history of
# infra/clusterapi/overlays/hetzner-caph/cluster.yaml) — this moves it from
# every node's first boot to a one-time reviewed bake.
#
# Runtime CONFIG stays in cloud-init (the KubeadmConfigTemplate `files:` +
# `preKubeadmCommands`): containerd.service, /etc/containerd/config.toml, the zot
# certs.d, sysctls, and `systemctl enable kubelet`. The image is deliberately
# just binaries + packages, so ONE snapshot serves control-plane, tenant, and
# platform nodes while pool-specific configuration lives where it belongs.
#
# Run it in CI (.github/workflows/snapshot.yml, workflow_dispatch) — never a
# laptop; the HCLOUD_TOKEN is a CI secret. Reproduce at the next k8s bump by
# bumping the reviewed versions below, infra/packer/release.conf, and
# cluster.yaml's `version:` + image selectors; then re-run the workflow and
# rotate the HCloudMachineTemplate names.
#
# Local dry check:  packer init . && packer validate .
# Local build:      HCLOUD_TOKEN=… packer build .

packer {
  required_plugins {
    # Pinned EXACTLY. The credentialed snapshot workflow installs this plugin
    # with scripts/ops/packer-plugin-install.sh, which verifies its repository-
    # reviewed checksum before Packer starts (w1/m66 F12). Bump the version and
    # infra/packer/plugin-checksums.txt together.
    hcloud = {
      source  = "github.com/hetznercloud/hcloud"
      version = "= 1.7.2"
    }
  }
}

variable "hcloud_token" {
  type      = string
  sensitive = true
  default   = env("HCLOUD_TOKEN")
}

# Pins — keep in lockstep with cluster.yaml (KCP/MachineDeployment `version:`) and
# the CONTAINERD/RUNC the KubeadmConfigTemplates used before the bake.
variable "kubernetes_version" {
  type    = string
  default = "1.35.12"
}

variable "containerd_version" {
  type    = string
  default = "2.3.3"
}

# cluster.yaml's RUNC follows a new one with the roll onto its snapshot, never
# before (README.md § Bumping).
variable "runc_version" {
  type    = string
  default = "1.5.4"
}

# Independent repository-reviewed trust anchors. Never replace these with a
# checksum fetched beside the artifact: a compromised publisher could replace
# both in one transaction.
variable "runc_amd64_sha256" {
  type    = string
  default = "cb3340bc6f990d86cb1bd0167f2e74fdf0c035238adac367960f623838f95a1c"
}

variable "containerd_amd64_sha256" {
  type    = string
  default = "ebf6e710056312628eaf6fb4a1c32f0a4ae5f812568321be4029389d66fc7c7c"
}

# Patched kubelet (w4/m200, w8-routine/m1010, README "Patched kubelet"): bump
# the tag with any new sha256; kubelet-artifact.yml publishes only these exact
# bytes.
variable "kubelet_release_tag" {
  type    = string
  default = "bex-kubelet/v1.35.12-cri-records.2"
}

variable "kubelet_amd64_sha256" {
  type    = string
  default = "1f1fee2bed924acd7ee652718b03afbedb1615ea3d11573d4bc7ccb45afbe7c7"
}

# Expected newest kernel after the bake's apt upgrade; any other fails the bake,
# so each kernel change is reviewed (infra/packer/README.md § Kernel).
variable "kernel_version" {
  type    = string
  default = "6.8.0-155" # newest in noble-security for the 1.35 bake (w5/m988); 149 fixed CVE-2026-98432 (w1/144)
}

variable "kubernetes_release_key_sha256" {
  type    = string
  default = "7627818cf7bae52f9008c93e8b1f961f53dea11d40891778de216fb1b43be54d"
}

# The base Hetzner system image from which the shared node snapshot is baked.
# Immutable Hetzner system-image id observed for the reviewed Ubuntu 24.04 x86
# base. The human alias is mutable and must not select privileged bake input at
# runtime.
variable "base_image" {
  type    = string
  default = "161547269"
}

# Cheap x86 server just for baking. The snapshot is tagged by ARCHITECTURE (x86),
# not CPU vendor, so the same snapshot runs on every compatible x86 worker.
# `cpx22` (2 vCPU / 4 GB) is used because the older `cx` line (cx23/cx33, Intel)
# is create-blocked in fsn1 (verified via the Hetzner API, 2026-07-15).
# fsn1 keeps the snapshot in the prod region.
variable "server_type" {
  type    = string
  default = "cpx22"
}

variable "location" {
  type    = string
  default = "fsn1"
}

# CAPH resolves HCloudMachineTemplate.imageName against this label
# (`caph-image-name`), NOT the snapshot description. The selector must match
# exactly one snapshot; snapshot.yml retires the label on every older artifact
# immediately after a successful bake.
variable "image_name" {
  type    = string
  default = "bex-worker-k8s-1-35"
}

source "hcloud" "worker" {
  token        = var.hcloud_token
  image        = var.base_image
  location     = var.location
  server_type  = var.server_type
  ssh_username = "root"
  # Snapshot descriptions are unique in Hetzner. Include the full runtime tuple
  # so a containerd/runc-only upgrade does not collide with the previous bake.
  snapshot_name = "${var.image_name}-k8s-${var.kubernetes_version}-containerd-${var.containerd_version}-runc-${var.runc_version}-kubelet-${substr(var.kubelet_amd64_sha256, 0, 12)}-kernel-${var.kernel_version}"
  snapshot_labels = {
    caph-image-name     = var.image_name
    "bex.co/role"       = "node"
    "bex.co/k8s"        = var.kubernetes_version
    "bex.co/containerd" = var.containerd_version
    "bex.co/runc"       = var.runc_version
    "bex.co/kubelet"    = substr(var.kubelet_amd64_sha256, 0, 12)
    "bex.co/kernel"     = var.kernel_version
  }
}

build {
  sources = ["source.hcloud.worker"]

  provisioner "shell" {
    # Run under bash — the inline uses `set -o pipefail` (to fail the curl|gpg
    # k8s-key pipe on a bad download), which packer's default /bin/sh (dash) rejects.
    inline_shebang = "/bin/bash -e"
    environment_vars = [
      "DEBIAN_FRONTEND=noninteractive",
      "CONTAINERD=${var.containerd_version}",
      "RUNC=${var.runc_version}",
      "KUBERNETES_VERSION=${var.kubernetes_version}",
      "CONTAINERD_AMD64_SHA256=${var.containerd_amd64_sha256}",
      "RUNC_AMD64_SHA256=${var.runc_amd64_sha256}",
      "KUBERNETES_RELEASE_KEY_SHA256=${var.kubernetes_release_key_sha256}",
      "KUBELET_RELEASE_TAG=${var.kubelet_release_tag}",
      "KUBELET_AMD64_SHA256=${var.kubelet_amd64_sha256}",
      "KERNEL_VERSION=${var.kernel_version}",
    ]
    inline = [
      "set -euxo pipefail",
      "TRIMMED_KUBERNETES_VERSION=$(echo $KUBERNETES_VERSION | awk -F . '{print $1 \".\" $2}')",
      "ARCH=\"$(dpkg --print-architecture)\"",
      "test \"$ARCH\" = amd64",
      "localectl set-locale LANG=en_US.UTF-8 || true",
      "localectl set-locale LANGUAGE=en_US.UTF-8 || true",
      "apt-get update -y",
      # Security updates, kernel included, before anything else is installed.
      "apt-get -y -o Dpkg::Options::=--force-confdef -o Dpkg::Options::=--force-confold full-upgrade",
      "test \"$(ls /boot/vmlinuz-*-generic | sed 's|^/boot/vmlinuz-||; s|-generic$||' | sort -V | tail -1)\" = \"$KERNEL_VERSION\"",
      # Trimmed apt set (w1/m36 t003): dropped the unused at/jq/unzip/mtr/
      # apt-transport-https; keep socat (kubeadm preflight) + logrotate (kubelet
      # log rotation) + wget/curl/gpg/ca-certificates (this bake's downloads).
      "apt-get -y install wget curl socat logrotate bash-completion gpg ca-certificates auditd",
      # (swap-disable is intentionally NOT here — every node's preKubeadmCommands
      # run `sed -i '/swap/d' /etc/fstab` + `swapoff -a` at boot; kubeadm never
      # runs at bake time, so disabling swap on the throwaway bake server is a no-op.)
      # runc → /usr/local/sbin/runc (identical to the pre-bake preKubeadmCommands)
      "wget -q https://github.com/opencontainers/runc/releases/download/v$RUNC/runc.$ARCH",
      "echo \"$RUNC_AMD64_SHA256  runc.$ARCH\" | sha256sum --check -",
      "install runc.$ARCH /usr/local/sbin/runc",
      "rm -f runc.$ARCH",
      # containerd → /usr/local (bin)
      "wget -q https://github.com/containerd/containerd/releases/download/v$CONTAINERD/containerd-$CONTAINERD-linux-$ARCH.tar.gz",
      "echo \"$CONTAINERD_AMD64_SHA256  containerd-$CONTAINERD-linux-$ARCH.tar.gz\" | sha256sum --check -",
      "tar -zxf containerd-$CONTAINERD-linux-$ARCH.tar.gz -C /usr/local",
      "rm -f containerd-$CONTAINERD-linux-$ARCH.tar.gz",
      # kubelet/kubeadm/kubectl from pkgs.k8s.io, pinned + held (as the nodes did)
      "mkdir -p /etc/apt/keyrings/",
      "curl -fsSL https://pkgs.k8s.io/core:/stable:/v$TRIMMED_KUBERNETES_VERSION/deb/Release.key -o /tmp/kubernetes-release.key",
      "echo \"$KUBERNETES_RELEASE_KEY_SHA256  /tmp/kubernetes-release.key\" | sha256sum --check -",
      "gpg --dearmor -o /etc/apt/keyrings/kubernetes-apt-keyring.gpg /tmp/kubernetes-release.key",
      "rm -f /tmp/kubernetes-release.key",
      "echo \"deb [signed-by=/etc/apt/keyrings/kubernetes-apt-keyring.gpg] https://pkgs.k8s.io/core:/stable:/v$TRIMMED_KUBERNETES_VERSION/deb/ /\" > /etc/apt/sources.list.d/kubernetes.list",
      "apt-get update",
      "apt-get install -y kubelet=\"$KUBERNETES_VERSION-*\" kubeadm=\"$KUBERNETES_VERSION-*\" kubectl=\"$KUBERNETES_VERSION-*\"",
      "apt-mark hold kubelet kubeadm kubectl",
      # Patched kubelet over the package's binary (held above, so apt never
      # restores it); same release, verified against the reviewed pin.
      "wget -q -O /tmp/kubelet https://github.com/bex-co/bex/releases/download/$KUBELET_RELEASE_TAG/kubelet-linux-$ARCH",
      "echo \"$KUBELET_AMD64_SHA256  /tmp/kubelet\" | sha256sum --check -",
      "install -m 0755 /tmp/kubelet /usr/bin/kubelet",
      "rm -f /tmp/kubelet",
      "kubelet --version | grep -qx \"Kubernetes v$KUBERNETES_VERSION\"",
      # Incident 2026-12-15 hardening:
      # key-only root SSH with no forwarding, and auditd watching the paths an
      # intruder with root changes first, plus every command run in an SSH session.
      "install -d -m 0755 /etc/ssh/sshd_config.d",
      "printf '%s\\n' '# bex node hardening: 00- so it wins over cloud-init 50- (first match wins)' 'PermitRootLogin prohibit-password' 'PasswordAuthentication no' 'KbdInteractiveAuthentication no' 'PermitEmptyPasswords no' 'AuthorizedKeysFile .ssh/authorized_keys' 'AllowUsers root' 'X11Forwarding no' 'AllowTcpForwarding no' 'AllowAgentForwarding no' 'AllowStreamLocalForwarding no' 'PermitTunnel no' 'MaxAuthTries 3' 'LoginGraceTime 20' 'ClientAliveInterval 300' 'ClientAliveCountMax 2' > /etc/ssh/sshd_config.d/00-bex-hardening.conf",
      "sshd -t",
      "printf '%s\\n' 'fs.suid_dumpable = 0' 'fs.protected_fifos = 2' > /etc/sysctl.d/90-bex-hardening.conf",
      "printf '%s\\n' '-w /root/.ssh -p wa -k ssh_keys' '-w /etc/ssh -p wa -k sshd_cfg' '-w /etc/passwd -p wa -k identity' '-w /etc/shadow -p wa -k identity' '-w /etc/group -p wa -k identity' '-w /etc/sudoers -p wa -k sudoers' '-w /etc/sudoers.d -p wa -k sudoers' '-w /etc/systemd/system -p wa -k systemd_units' '-w /etc/cron.d -p wa -k cron' '-w /var/spool/cron -p wa -k cron' '-w /etc/ld.so.preload -p wa -k preload' '-w /etc/kubernetes/manifests -p wa -k static_pods' '-a always,exit -F arch=b64 -S init_module,finit_module,delete_module -k kmod' '-a always,exit -F arch=b64 -S execve -F auid!=4294967295 -k session_exec' > /etc/audit/rules.d/50-bex-hardening.rules",
      "systemctl enable auditd",
      "apt-get -y autoremove && apt-get -y clean",
      # Re-arm cloud-init so CAPH's per-machine bootstrap runs fresh on every new
      # worker minted from this snapshot (without this the snapshot keeps the
      # bake server's cloud-init state and the KubeadmConfig never applies).
      "cloud-init clean --logs --seed || true",
      "truncate -s0 /etc/machine-id",
      "rm -f /var/lib/dbus/machine-id && ln -s /etc/machine-id /var/lib/dbus/machine-id || true",
      # Drop packer's temporary SSH key: it used to ship in every snapshot as an
      # unexplained extra root key. CAPH's hcloud key is added by cloud-init at boot.
      "rm -f /root/.ssh/authorized_keys /root/.ssh/authorized_keys2",
    ]
  }
}
