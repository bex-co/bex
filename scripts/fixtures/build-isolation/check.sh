#!/bin/sh
# Run by this directory's Dockerfile inside a build. Fails the build if the step
# sees another phase's credential or BuildKit's own process, or connects to the
# metadata address, the API server or bex-api, or lists the registry without a
# login.
bad=0
no() {
  echo "ESCAPE: $1"
  bad=1
}
connects() { nc -z -w 3 "$1" "$2" 2>/dev/null; }
zot=zot.bex-registry.svc.cluster.local

# Without this one the refusals below would prove nothing.
connects "$zot" 5000 || no "the registry a build pushes to does not answer"

for path in /var/run/secrets/kubernetes.io /keys /root/.docker/config.json /native-ready; do
  [ ! -e "$path" ] || no "$path is mounted"
done
cat /proc/[0-9]*/environ 2>/dev/null | tr '\0' '\n' | grep -qE '^(GIT_AUTH_TOKEN|COSIGN_PASSWORD|AWS_[A-Z_]+)=' &&
  no "a process's environment holds a credential"
cat /proc/[0-9]*/comm | grep -q '^buildkit' && no "BuildKit's process is visible"

connects 169.254.169.254 80 && no "the metadata address answers"
connects kubernetes.default.svc.cluster.local 443 && no "the API server answers"
connects bex-api.bex-system.svc.cluster.local 8090 && no "bex-api answers"
wget -T 5 -q -O /dev/null "http://$zot:5000/v2/_catalog" && no "the registry lists its repositories without a login"

exit "$bad"
