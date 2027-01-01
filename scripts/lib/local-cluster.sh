# shellcheck shell=bash
# bex_cluster_is_local: whether the current kubeconfig cluster is this machine's
# own, the local kind or CAPD cluster, whose apiserver is on loopback. No
# current context, or a kubeconfig kubectl cannot read, is not local. It only
# reads the kubeconfig and sends the cluster nothing.
#
# This file is sourced.

bex_cluster_is_local() {
  local server
  server="$(kubectl config view --minify -o jsonpath='{.clusters[0].cluster.server}' 2>/dev/null)" || return 1
  [[ "$server" =~ ^https?://(127\.[0-9]+\.[0-9]+\.[0-9]+|localhost|0\.0\.0\.0|\[::1\])(:[0-9]+)?(/.*)?$ ]]
}
