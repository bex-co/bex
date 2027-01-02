#!/usr/bin/env bash
# Runs the bootstrap server's real runcmd items from infra/terraform/
# cloud-init.yaml.tftpl under /bin/sh, the way cloud-init does, with the values
# main.tf passes the template. The k3s installer runs only when it and the k3s
# binary both match their pinned digests, and it downloads nothing of its own.
# curl is a stub, and the server's paths lie in a temp directory.
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
fails=0
fail() {
  echo "FAIL: $*" >&2
  fails=$((fails + 1))
}

# The release's two files. Both say that they ran, and the installer starts the
# binary, as the service it sets up does.
mkdir "$tmp/release" "$tmp/stub"
cat >"$tmp/release/install.sh" <<'SH'
echo "INSTALLER_RAN skip_download=${INSTALL_K3S_SKIP_DOWNLOAD:-} args=$*"
"$NODE/usr/local/bin/k3s"
SH
printf '#!/bin/sh\necho K3S_RAN\n' >"$tmp/release/k3s"

# The template as Terraform renders it, with this release's version and digests
# in place of the pinned ones. terraform validate does not evaluate the
# template, so a name main.tf does not pass fails here.
version=v0.0.0+k3s0
python3 - "$repo_root/infra/terraform" "$tmp/release" "$version" >"$tmp/runcmd.sh" <<'PY'
import hashlib, pathlib, re, sys, yaml
module, release = map(pathlib.Path, sys.argv[1:3])
defaults = {}
for name, body in re.findall(r'^variable "(\w+)" \{\n(.*?)^\}', (module / "variables.tf").read_text(), re.M | re.S):
    default = re.search(r'^  default\s*=\s*"(.*)"$', body, re.M)
    if default:
        defaults[name] = default[1]
for name, file in ("k3s_install_sha256", "install.sh"), ("k3s_sha256", "k3s"):
    if not re.fullmatch(r"[0-9a-f]{64}", defaults.get(name, "")):
        sys.exit(f"FAIL: variables.tf pins no SHA-256 in {name}")
    defaults[name] = hashlib.sha256((release / file).read_bytes()).hexdigest()
defaults["k3s_version"] = sys.argv[3]
passed = re.search(r'templatefile\("\$\{path\.module\}/cloud-init\.yaml\.tftpl", \{(.*?)\}\)', (module / "main.tf").read_text(), re.S)
values = {key: defaults[var] for key, var in re.findall(r"(\w+)\s*=\s*var\.(\w+)", passed[1])}
text = (module / "cloud-init.yaml.tftpl").read_text()
missing = set(re.findall(r"\$\{(\w+)\}", text)) - values.keys()
if missing:
    sys.exit(f"FAIL: main.tf passes the template no {', '.join(sorted(missing))}")
text = re.sub(r"\$\{(\w+)\}", lambda m: values[m[1]], text)
if "${" in text or "%{" in text:
    sys.exit("FAIL: the template uses an expression this test does not render")
print("\n".join(yaml.safe_load(text)["runcmd"]))
PY

# Serves the release's files. FAULT names the file that is not what was pinned,
# or that does not arrive.
cat >"$tmp/stub/curl" <<'SH'
#!/bin/sh
out= url=
while [ $# -gt 0 ]; do
  case "$1" in
    -o) out="$2"; shift ;;
    http*) url="$1" ;;
  esac
  shift
done
echo "$url" >>"$NODE/urls"
case "$url" in
  http://169.254.169.254/*) [ "$FAULT" != no-address ] || exit 28; echo 203.0.113.7; exit ;;
esac
file="${url##*/}"
[ "$FAULT" != "missing-$file" ] || exit 22
cp "$RELEASE/$file" "$out"
[ "$FAULT" != "changed-$file" ] || echo 'echo CHANGED_RAN' >>"$out"
SH
# macOS's own sha256sum takes no --check.
[ "$(uname -s)" = Linux ] || printf '#!/bin/sh\nexec shasum -a 256 "$@"\n' >"$tmp/stub/sha256sum"
chmod +x "$tmp"/stub/*

# run_case FAULT -> sets $status, $node (its files) and $out (its output)
run_case() {
  node="$tmp/$1"
  out="$node/out"
  mkdir -p "$node/run" "$node/usr/local/bin"
  sed -E "s#(^|[ =])/(run|usr/local/bin)/#\1$node/\2/#g" "$tmp/runcmd.sh" >"$node/runcmd.sh"
  status=0
  FAULT="$1" NODE="$node" RELEASE="$tmp/release" PATH="$tmp/stub:$PATH" /bin/sh "$node/runcmd.sh" >"$out" 2>&1 || status=$?
}

run_case none
[ "$status" -eq 0 ] && grep -qx K3S_RAN "$out" || fail "the pinned files must install and start k3s (status $status): $(tail -3 "$out")"
grep -qx 'INSTALLER_RAN skip_download=true args=--disable traefik --write-kubeconfig-mode 600 --tls-san 203.0.113.7' "$out" \
  || fail "the installer must download nothing and keep its arguments: $(grep INSTALLER_RAN "$out")"
[ "$(grep -cF "/$version/" "$node/urls")" -eq 2 ] || fail "both files must come from the pinned release: $(cat "$node/urls")"

# The address only adds a name to the API's certificate.
run_case no-address
[ "$status" -eq 0 ] && grep -qx K3S_RAN "$out" || fail "a server that cannot read its address must still install k3s (status $status)"

for fault in changed-install.sh missing-install.sh changed-k3s missing-k3s; do
  run_case "$fault"
  [ "$status" -ne 0 ] || fail "$fault: the script must end non-zero, so cloud-init reports the failure"
  ! grep -q '_RAN' "$out" || fail "$fault: neither file may run: $(grep '_RAN' "$out")"
  [ ! -e "$node/usr/local/bin/k3s" ] || fail "$fault: k3s must not be installed"
  case "$fault" in *-k3s) what=binary ;; *) what=installer ;; esac
  grep -q "^k3s $what digest mismatch" "$out" || fail "$fault: the check must say why it stopped: $(tail -3 "$out")"
done

if [ "$fails" -ne 0 ]; then
  echo "terraform-cloud-init: $fails failure(s)" >&2
  exit 1
fi
echo "PASS terraform-cloud-init"
