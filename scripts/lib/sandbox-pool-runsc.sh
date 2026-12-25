#!/usr/bin/env bash
# The sandbox pool's gVisor, for the runsc checks (sandbox-runsc-pty-check.sh,
# sandbox-runsc-tmp-check.sh), which must test what the pool runs. MANIFEST is
# infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml. Needs python3 with
# PyYAML, and wget for the install.
#
# install_pool_runsc MANIFEST DIR — runs the pool's own gVisor install item
# with its destination redirected into DIR, so the download URL and the pinned
# SHA-512 digest are exactly the pool's; leaves DIR/bin/runsc with its helpers
# in DIR/bin/gvisor-bin.
#
# pool_runsc_overlay2 MANIFEST — prints the overlay2 value the pool writes to
# its default handler's runsc_config.
#
# pool_runsc_flags MANIFEST HANDLER — prints that handler's whole runsc_config
# as runsc flags, one per line (HANDLER is runsc or runsc-docker).
install_pool_runsc() {
  local manifest="$1" dir="$2"
  mkdir -p "$dir/bin" "$dir/download"
  _pool_runsc "$manifest" install >"$dir/install.sh" || return 1
  sed -i.bak -e "s#cd /tmp#cd $dir/download#" -e "s#/usr/local/bin/#$dir/bin/#g" "$dir/install.sh"
  if ! grep -q "$dir/bin/" "$dir/install.sh"; then
    echo "FAIL: the pool's gVisor install item no longer copies into /usr/local/bin/" >&2
    return 1
  fi
  echo "==> the sandbox pool's gVisor install item"
  if ! sh "$dir/install.sh"; then
    echo "FAIL: the pool's install item did not download and verify runsc" >&2
    return 1
  fi
}

pool_runsc_flags() { _pool_runsc "$1" "$2"; }

pool_runsc_overlay2() { pool_runsc_flags "$1" runsc | sed -n 's/^--overlay2=//p' | grep .; }

_pool_runsc() {
  python3 - "$1" "$2" <<'PY'
import re, sys, yaml
manifest, mode = sys.argv[1:]
docs = [d for d in yaml.safe_load_all(open(manifest)) if d]
cmds = next(d for d in docs if d["kind"] == "KubeadmConfigTemplate")["spec"]["template"]["spec"]["preKubeadmCommands"]
if mode == "install":
    found = [c for c in cmds if "GVURL=" in c]
else:
    found = [
        "\n".join(f"--{k}={v}" for k, v in re.findall(r'([a-z0-9-]+) = "([^"]*)"', c))
        for c in cmds
        if "[runsc_config]" in c and c.rstrip().endswith(f"> /etc/containerd/{mode}.toml")
    ]
if len(found) != 1:
    sys.exit(f"FAIL: the pool's preKubeadmCommands have {len(found)} {mode} entries, not one")
print(found[0])
PY
}
