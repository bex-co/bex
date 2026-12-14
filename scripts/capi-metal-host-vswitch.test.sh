#!/usr/bin/env bash
# Drives scripts/capi-metal-host-vswitch.sh against a stub kubectl: the
# vSwitch address from sandbox-metal.yaml is added once, on the public NIC's
# MAC, and the script refuses a host that has not registered or that the
# bootstrap table does not know.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
script="$repo_root/scripts/capi-metal-host-vswitch.sh"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

mkdir -p "$tmp/bin"
cat >"$tmp/bin/kubectl" <<'EOF'
#!/bin/sh
case "$*" in
  *" get hetznerbaremetalhost "*) cat "$STUB_HOST_JSON" ;;
  *" patch hetznerbaremetalhost "*) printf '%s\n' "$*" >>"$STUB_PATCHES" ;;
  *) echo "unexpected kubectl $*" >&2; exit 2 ;;
esac
EOF
chmod +x "$tmp/bin/kubectl"

host_json() { # SERVER_ID NICS_JSON
  printf '{"spec":{"serverID":%s,"status":{"hardwareDetails":{"nics":%s}}}}\n' "$1" "$2" >"$tmp/host.json"
}
run() {
  : >"$tmp/patches"
  set +e
  PATH="$tmp/bin:$PATH" STUB_HOST_JSON="$tmp/host.json" STUB_PATCHES="$tmp/patches" \
    bash "$script" bex-sandbox-metal-3121194 >"$tmp/out" 2>&1
  status=$?
  set -e
}

public='[{"name":"eth0","mac":"aa:bb:cc:dd:ee:ff","ip":"203.0.113.7/26"},{"name":"eth0","mac":"aa:bb:cc:dd:ee:ff","ip":"2001:db8::2/64"}]'

host_json 3121194 "$public"
run
[ "$status" -eq 0 ] || fail "a registered host must be patched (status $status: $(cat "$tmp/out"))"
grep -q '"ip":"10.10.64.10/24"' "$tmp/patches" || fail "the patch must add sandbox-metal.yaml's address 10.10.64.10/24"
grep -q '"mac":"aa:bb:cc:dd:ee:ff"' "$tmp/patches" || fail "the VLAN must ride the public IPv4 NIC's MAC"
grep -q '"op":"add","path":"/spec/status/hardwareDetails/nics/-"' "$tmp/patches" || fail "the address must be appended, never replace CAPH's NICs"

host_json 3121194 '[{"name":"eth0","mac":"aa:bb:cc:dd:ee:ff","ip":"203.0.113.7/26"},{"name":"vlan4000","mac":"aa:bb:cc:dd:ee:ff","ip":"10.10.64.10/24"}]'
run
[ "$status" -eq 0 ] && [ ! -s "$tmp/patches" ] || fail "a host that already lists the address must not be patched again"

printf '{"spec":{"serverID":3121194,"status":{}}}\n' >"$tmp/host.json"
run
[ "$status" -ne 0 ] && [ ! -s "$tmp/patches" ] || fail "a host with no recorded NICs (not registered yet) must be refused"

host_json 999 "$public"
run
[ "$status" -ne 0 ] && [ ! -s "$tmp/patches" ] || fail "a server the bootstrap table does not know must be refused"

if [ "$fails" -ne 0 ]; then
  echo "capi-metal-host-vswitch: $fails failure(s)" >&2
  exit 1
fi
echo "PASS capi-metal-host-vswitch"
