#!/usr/bin/env bash
# Runs the sandbox pool's real gVisor bootstrap items (install, containerd
# runtime config, gate) from infra/clusterapi/overlays/hetzner-caph/
# sandbox-pool.yaml under /bin/sh, the way cloud-init's runcmd script does,
# followed by a stand-in for the `kubeadm join` item CAPI appends. A node must
# never reach the join without gVisor installed and verified (w9/074). The
# bare-metal pool's gate (sandbox-metal.yaml, w6/m331) runs the same way below:
# a wrong kernel, kubelet digest, Kata release or missing vSwitch address
# never reaches the join.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
manifest="$repo_root/infra/clusterapi/overlays/hetzner-caph/sandbox-pool.yaml"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

# bootstrap_items MANIFEST FIRST_MARKER LAST_MARKER: the KubeadmConfigTemplate's
# preKubeadmCommands from the item containing FIRST_MARKER through the one
# containing LAST_MARKER.
bootstrap_items() {
  python3 - "$@" <<'PY'
import sys, yaml
manifest, first, last = sys.argv[1:4]
docs = [d for d in yaml.safe_load_all(open(manifest)) if d]
spec = next(d for d in docs if d["kind"] == "KubeadmConfigTemplate")["spec"]["template"]["spec"]
cmds = spec["preKubeadmCommands"]
start = next(i for i, c in enumerate(cmds) if first in c)
end = next(i for i, c in enumerate(cmds) if last in c)
print("\n".join(cmds[start : end + 1]))
PY
}

# The gVisor items: from the install through the gate.
bootstrap_items "$manifest" 'GVURL=' 'gVisor bootstrap gate failed' >"$tmp/items.sh"
grep -q 'GVURL=' "$tmp/items.sh" || fail "could not extract the gVisor install item"
grep -q 'gVisor bootstrap gate failed' "$tmp/items.sh" || fail "the gVisor gate item is missing"

sha512_of() {
  if command -v sha512sum >/dev/null; then sha512sum "$1" | awk '{print $1}'; else shasum -a 512 "$1" | awk '{print $1}'; fi
}

# run_case NAME ARCH WGET_MODE TAMPER -> sets $status, $out_dir
run_case() {
  local name="$1" arch="$2" wget_mode="$3" tamper="$4"
  local root="$tmp/$name"
  mkdir -p "$root/bin" "$root/etc" "$root/tmp" "$root/stub" "$root/release" "$root/tree/gvisor-bin"
  # A stand-in archive with the release's layout: runsc, the shim, runsc's
  # helpers in gvisor-bin/ and the manifest the gate reads.
  local f gvisor_sha
  for f in runsc containerd-shim-runsc-v1 gvisor-bin/gvisor_sentry; do
    printf 'fake %s\n' "$f" >"$root/tree/$f"
    chmod +x "$root/tree/$f"
  done
  (cd "$root/tree" && for f in runsc containerd-shim-runsc-v1 gvisor-bin/gvisor_sentry; do
    echo "$(sha512_of "$f")  $f"
  done >gvisor-bin/SHA512SUMS && tar -czf "$root/release/gvisor-x86_64.tar.gz" runsc containerd-shim-runsc-v1 gvisor-bin)
  : >"$root/etc/config.toml"
  gvisor_sha="$(sha512_of "$root/release/gvisor-x86_64.tar.gz")"
  [ "$tamper" = archive ] && printf 'tampered\n' >>"$root/release/gvisor-x86_64.tar.gz"

  cat >"$root/stub/wget" <<EOF
#!/bin/sh
echo attempt >>"$root/wget.calls"
[ "$wget_mode" = fail ] && exit 4
for url in "\$@"; do case "\$url" in http*) cp "$root/release/\${url##*/}" . ;; esac; done
EOF
  printf '#!/bin/sh\necho %s\n' "$arch" >"$root/stub/uname"
  printf '#!/bin/sh\nexit 0\n' >"$root/stub/sleep"
  if ! command -v sha512sum >/dev/null; then
    printf '#!/bin/sh\nexec shasum -a 512 "$@"\n' >"$root/stub/sha512sum"
  fi
  chmod +x "$root"/stub/*

  {
    sed -e "s#GVISOR_SHA512=[0-9a-f]*#GVISOR_SHA512=$gvisor_sha#" \
      -e "s#cd /tmp#cd $root/tmp#g" -e "s#/tmp/gvisor-x86_64#$root/tmp/gvisor-x86_64#g" \
      -e "s#/usr/local/bin#$root/bin#g" -e "s#/etc/containerd#$root/etc#g" "$tmp/items.sh" >"$root/items.sh"
    # A helper that changes between the install and the gate.
    [ "$tamper" = helper ] && sed -i.bak "s#^\(echo \"\$GVISOR_SHA512  $root/tmp\)#echo changed >>$root/bin/gvisor-bin/gvisor_sentry; \1#" "$root/items.sh"
    cat "$root/items.sh"
    echo "echo JOINED"
  } >"$root/runcmd.sh"

  set +e
  PATH="$root/stub:$PATH" /bin/sh "$root/runcmd.sh" >"$root/out" 2>&1
  status=$?
  set -e
  out_dir="$root"
}

run_case good x86_64 ok no
[ "$status" -eq 0 ] && grep -q JOINED "$out_dir/out" || fail "a verified install must reach the join (status $status)"
[ -x "$out_dir/bin/runsc" ] && [ -x "$out_dir/bin/containerd-shim-runsc-v1" ] && [ -x "$out_dir/bin/gvisor-bin/gvisor_sentry" ] \
  || fail "runsc, the shim and runsc's helpers were not installed"
grep -q 'net-raw = "true"' "$out_dir/etc/runsc-docker.toml" && ! grep -q net-raw "$out_dir/etc/runsc.toml" \
  || fail "only the runsc-docker handler may set net-raw"

run_case download_fails x86_64 fail no
[ "$status" -ne 0 ] && ! grep -q JOINED "$out_dir/out" || fail "a failed download must stop before the join"
[ "$(wc -l <"$out_dir/wget.calls" | tr -d ' ')" -eq 5 ] || fail "the download must be retried 5 times"
grep -q "gVisor bootstrap gate failed" "$out_dir/out" || fail "the gate must explain why it stopped"

run_case digest_mismatch x86_64 ok archive
[ "$status" -ne 0 ] && ! grep -q JOINED "$out_dir/out" || fail "a digest mismatch must stop before the join"
[ ! -e "$out_dir/bin/runsc" ] || fail "a tampered archive must not be unpacked"

run_case helper_changed x86_64 ok helper
grep -q 'echo changed' "$out_dir/runcmd.sh" || fail "the changed-helper case did not change the helper"
[ "$status" -ne 0 ] && ! grep -q JOINED "$out_dir/out" || fail "a helper that is not the archive's must stop before the join"

run_case wrong_arch aarch64 ok no
[ "$status" -ne 0 ] && ! grep -q JOINED "$out_dir/out" || fail "a non-x86_64 node must stop before the join"

# --- w6/m331: the bare-metal pool's gate (sandbox-metal.yaml) -------------
# Its runcmd installs runsc and Kata, then refuses to reach the join unless
# the node runs the packer pins (kernel, containerd, runc, the patched
# kubelet's digest), both runtimes verified, containerd configured for every
# handler, and the vSwitch address up.
metal_manifest="$repo_root/infra/clusterapi/overlays/hetzner-caph/sandbox-metal.yaml"
bootstrap_items "$metal_manifest" 'GVURL=' 'bex metal bootstrap gate failed' >"$tmp/metal-items.sh"
grep -q 'KATA_SHA256=' "$tmp/metal-items.sh" || fail "could not extract the metal Kata install item"
grep -q 'bex metal bootstrap gate failed' "$tmp/metal-items.sh" || fail "the metal gate item is missing"

sha256_of() {
  if command -v sha256sum >/dev/null; then sha256sum "$1" | awk '{print $1}'; else shasum -a 256 "$1" | awk '{print $1}'; fi
}

# metal_case NAME TAMPER -> sets $status, $out_dir. TAMPER is none, kubelet,
# kata, kernel or vlan.
metal_case() {
  local name="$1" tamper="$2"
  local root="$tmp/metal-$name"
  mkdir -p "$root/bin" "$root/sbin" "$root/usrbin" "$root/etc" "$root/tmp" "$root/stub" "$root/release" "$root/dev" "$root/kata"
  : >"$root/dev/kvm"
  printf 'fake runsc\n' >"$root/release/runsc"
  printf 'fake shim\n' >"$root/release/containerd-shim-runsc-v1"
  : >"$root/etc/config.toml"
  printf 'KUBELET_EXTRA_ARGS="--node-ip=10.10.64.10"\n' >"$root/etc/default-kubelet"
  # A stand-in Kata static release carrying the paths the gate checks.
  local k="$root/kata" f vmm
  mkdir -p "$k/opt/kata/runtime-rs/bin" "$k/opt/kata/bin" "$k/opt/kata/libexec" "$k/opt/kata/share/defaults/kata-containers/runtime-rs"
  for f in runtime-rs/bin/containerd-shim-kata-v2 bin/cloud-hypervisor bin/qemu-system-x86_64 libexec/virtiofsd; do
    printf '#!/bin/sh\n' >"$k/opt/kata/$f"
    chmod +x "$k/opt/kata/$f"
  done
  for vmm in clh qemu; do
    printf 'default_memory = 2048\nsandbox_cgroup_only = false\n' >"$k/opt/kata/share/defaults/kata-containers/runtime-rs/configuration-$vmm-runtime-rs.toml"
  done
  (cd "$k" && tar -cf "$root/release/kata-static-4.4.0-amd64.tar.zst" ./opt)
  printf '#!/bin/sh\necho "Kubernetes v1.35.12"\n' >"$root/usrbin/kubelet"
  printf '#!/bin/sh\necho "containerd github.com/containerd/containerd/v2 v2.3.3 deadbeef"\n' >"$root/bin/containerd"
  printf '#!/bin/sh\necho "runc version 1.5.1"\n' >"$root/sbin/runc"
  chmod +x "$root/usrbin/kubelet" "$root/bin/containerd" "$root/sbin/runc"
  local runsc_sha shim_sha kata_sha kubelet_sha
  runsc_sha="$(sha512_of "$root/release/runsc")"
  shim_sha="$(sha512_of "$root/release/containerd-shim-runsc-v1")"
  kata_sha="$(sha256_of "$root/release/kata-static-4.4.0-amd64.tar.zst")"
  kubelet_sha="$(sha256_of "$root/usrbin/kubelet")"
  [ "$tamper" = kubelet ] && printf '# tampered\n' >>"$root/usrbin/kubelet"
  [ "$tamper" = kata ] && printf 'tampered\n' >>"$root/release/kata-static-4.4.0-amd64.tar.zst"

  # wget: copy each URL's file from the release dir, honouring -O.
  {
    printf '#!/bin/sh\nout=\nwhile [ $# -gt 0 ]; do\n'
    printf '  case "$1" in\n    -O) out="$2"; shift ;;\n'
    printf '    http*) src="%s/release/${1##*/}"; if [ -n "$out" ]; then cp "$src" "$out"; else cp "$src" .; fi ;;\n' "$root"
    printf '  esac\n  shift\ndone\n'
  } >"$root/stub/wget"
  local kernel=6.8.0-155-generic vlan="inet 10.10.64.10/24 brd 10.10.64.255 scope global vlan4000"
  [ "$tamper" = kernel ] && kernel=6.8.0-160-generic
  [ "$tamper" = vlan ] && vlan=""
  printf '#!/bin/sh\ncase "$1" in -m) echo x86_64 ;; -r) echo %s ;; *) echo Linux ;; esac\n' "$kernel" >"$root/stub/uname"
  printf '#!/bin/sh\necho "%s"\n' "$vlan" >"$root/stub/ip"
  printf '#!/bin/sh\nexit 0\n' >"$root/stub/nft"
  printf '#!/bin/sh\nexit 0\n' >"$root/stub/sleep"
  printf '#!/bin/sh\n[ "$1" = -dc ] && exec cat "$2"\nexit 2\n' >"$root/stub/zstd"
  if ! command -v sha512sum >/dev/null; then
    printf '#!/bin/sh\nexec shasum -a 512 "$@"\n' >"$root/stub/sha512sum"
  fi
  if ! command -v sha256sum >/dev/null; then
    printf '#!/bin/sh\nexec shasum -a 256 "$@"\n' >"$root/stub/sha256sum"
  fi
  chmod +x "$root"/stub/*

  {
    echo "VSWITCH_ADDR=10.10.64.10/24; VSWITCH_IP=10.10.64.10"
    sed -e "s#RUNSC_SHA512=[0-9a-f]*#RUNSC_SHA512=$runsc_sha#" \
      -e "s#SHIM_SHA512=[0-9a-f]*#SHIM_SHA512=$shim_sha#" \
      -e "s#KATA_SHA256=[0-9a-f]*#KATA_SHA256=$kata_sha#" \
      -e "s#KUBELET_AMD64_SHA256=[0-9a-f]*#KUBELET_AMD64_SHA256=$kubelet_sha#" \
      -e "s#/usr/local/bin#$root/bin#g" -e "s#/usr/local/sbin#$root/sbin#g" \
      -e "s#/usr/bin/kubelet#$root/usrbin/kubelet#g" \
      -e "s#/etc/containerd#$root/etc#g" -e "s#/etc/kata-containers#$root/etc/kata#g" \
      -e "s#/etc/default/kubelet#$root/etc/default-kubelet#g" \
      -e "s#/opt/kata#$root/opt/kata#g" -e "s#tar -x -C /#tar -x -C $root/#g" \
      -e "s#test -c /dev/kvm#test -e $root/dev/kvm#g" \
      -e "s#cd /tmp#cd $root/tmp#g" -e "s#cd /var/tmp#cd $root/tmp#g" "$tmp/metal-items.sh"
    echo "echo JOINED"
  } >"$root/runcmd.sh"

  set +e
  PATH="$root/stub:$PATH" /bin/sh "$root/runcmd.sh" >"$root/out" 2>&1
  status=$?
  set -e
  out_dir="$root"
}

metal_case good none
[ "$status" -eq 0 ] && grep -q JOINED "$out_dir/out" || fail "a verified metal node must reach the join (status $status): $(tail -5 "$out_dir/out")"
grep -q '^default_memory = 256$' "$out_dir/etc/kata/runtime-rs/configuration-clh.toml" || fail "Kata's guest default_memory must come down from 2048 MiB"
grep -q 'runtimes.kata-clh' "$out_dir/etc/config.toml" && grep -q 'runtimes.kata-qemu' "$out_dir/etc/config.toml" \
  || fail "containerd must get a kata-clh and a kata-qemu handler"

for tamper in kubelet kata kernel vlan; do
  metal_case "$tamper" "$tamper"
  [ "$status" -ne 0 ] && ! grep -q JOINED "$out_dir/out" || fail "a metal node with a bad $tamper must stop before the join"
  grep -q "bex metal bootstrap gate failed" "$out_dir/out" || fail "the metal gate must explain why it stopped ($tamper)"
done
[ ! -e "$tmp/metal-kata/opt/kata/runtime-rs/bin/containerd-shim-kata-v2" ] || fail "a Kata release that fails its digest must not be unpacked"

if [ "$fails" -ne 0 ]; then
  echo "capi-sandbox-bootstrap: $fails failure(s)" >&2
  exit 1
fi
echo "PASS capi-sandbox-bootstrap"
