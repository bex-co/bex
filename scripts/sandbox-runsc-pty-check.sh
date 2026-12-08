#!/usr/bin/env bash
# Runs scripts/pty-signal-echo-probe.py under the runsc the sandbox pool
# installs, so a gVisor change that stops a sandbox terminal echoing ^C, ^\ and
# ^Z like Linux (w4/m545), flushing the line on ^C and erasing it on ^U
# (w4/m574), or handling canonical typeahead, tab erase, ECHOPRT and tcflow()
# (w4/m598), fails here before it reaches the pool.
#
# The pool's own install item is extracted from
# infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml and run with its
# destination redirected (scripts/lib/sandbox-pool-runsc.sh), so the download
# URL and the pinned SHA-512 digests are exactly the pool's. The probe runs
# natively first: a native mismatch is the probe's fault, not gVisor's.
#
# Needs Linux x86_64, wget, python3 with PyYAML, and sudo for `runsc do` (CI:
# .github/workflows/sandbox-runsc-pty.yml on ubuntu-latest).
#
#   bash scripts/sandbox-runsc-pty-check.sh [sandbox-pool.yaml]
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
manifest="${1:-$repo_root/infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml}"
probe="$repo_root/scripts/pty-signal-echo-probe.py"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
# shellcheck source=scripts/lib/sandbox-pool-runsc.sh
. "$repo_root/scripts/lib/sandbox-pool-runsc.sh"
install_pool_runsc "$manifest" "$tmp"
"$tmp/bin/runsc" --version

echo "==> native $(uname -sr)"
python3 -I "$probe"

echo "==> the pool's runsc"
sudo "$tmp/bin/runsc" --network=none "do" python3 -I "$probe"
