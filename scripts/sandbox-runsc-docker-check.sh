#!/usr/bin/env bash
# Runs scripts/sandbox-docker-spike.sh's functional matrix (dockerd, docker
# build, Compose, published ports, DNS, egress) under the gVisor the sandbox
# pool installs and the flags its runsc-docker handler sets, so a gVisor or
# runsc_config change that breaks Docker in a sandbox (ADR104 D6,
# w9-routine/m1116) fails here before it reaches the pool. The same matrix then
# runs in customers' own images, where plain `dockerd` must do
# (sandbox-own-image-docker-check.sh, w9-routine/169). The pool's own
# install item supplies the URL and the pinned digest
# (scripts/lib/sandbox-pool-runsc.sh).
#
# It registers a runtime in this host's Docker daemon and restarts it, so it
# runs only in CI (.github/workflows/sandbox-runsc-docker.yml) or with
# --throwaway-host. Needs Linux x86_64, Docker, jq, wget, sudo and python3 with
# PyYAML.
#
#   bash scripts/sandbox-runsc-docker-check.sh [--throwaway-host] ["29 28 27"]
set -euo pipefail

if [ "${1:-}" = --throwaway-host ]; then shift; elif [ "${CI:-}" != true ]; then
  echo "this registers a runtime in the host's Docker daemon and restarts it; pass --throwaway-host" >&2
  exit 2
fi
versions="${1:-29 28 27}"
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
pool="$repo_root/infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml"
dir="$(mktemp -d)"
chmod 755 "$dir"

# shellcheck source=scripts/lib/sandbox-pool-runsc.sh
. "$repo_root/scripts/lib/sandbox-pool-runsc.sh"
install_pool_runsc "$pool" "$dir"
"$dir/bin/runsc" --version
flags="$(pool_runsc_flags "$pool" runsc-docker)"
echo "==> the runsc-docker handler's flags: $(tr '\n' ' ' <<<"$flags")"

config=/etc/docker/daemon.json
{ sudo cat "$config" 2>/dev/null || echo '{}'; } \
  | jq --arg path "$dir/bin/runsc" --arg flags "$flags" \
    '.runtimes["runsc-docker"] = {path: $path, runtimeArgs: ($flags | split("\n"))}' >"$dir/daemon.json"
sudo cp "$dir/daemon.json" "$config"
sudo systemctl restart docker

bash "$repo_root/scripts/sandbox-docker-spike.sh" --no-kubectl --docker-versions "$versions"
bash "$repo_root/scripts/sandbox-own-image-docker-check.sh" "$versions"
