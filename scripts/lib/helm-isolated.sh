#!/usr/bin/env bash
# helm and docker with private, store-less registry credentials (w2/m289 t004,
# w2/m295 t002).
#
# Every chart the local scripts install is public, yet helm v4 still asks a
# credential helper before an OCI pull: its registry client (pkg/registry,
# oras-go credentials) reads $HELM_REGISTRY_CONFIG, falls back to the Docker
# config ($DOCKER_CONFIG/config.json, else ~/.docker/config.json), and — the
# part that defeated pointing either one at an empty file — when a config
# has NO auths, credsStore or credHelpers it "detects the default native
# store" and calls docker-credential-osxkeychain anyway. A locked keychain
# makes that call block forever, so the whole bring-up hung.
#
# The isolation therefore needs BOTH paths pointed at one private file that
# counts as "configured" (a placeholder auths entry) while naming no store:
# lookups then resolve from the file, find nothing, and pull anonymously.
# HOME, the repository cache and the kubeconfig are left alone, so
# `helm repo add` state and KUBECONFIG keep working.
#
# The docker CLI has the same rule (cli/config: a config that ContainsAuth()
# nothing gets the platform's default store), and it asks before every pull, a
# public image too: `docker build` for each base image, `docker run` for an
# image the machine lacks. On a locked keychain `mock-cluster.sh operator` hung
# (w2/m295 t002); on an unlocked one macOS can open a password dialog, which
# stops all typing into the simulator the mobile QA routine drives
# (w42-routine/026). A script that pulls calls isolate_docker once, before its
# first docker command: from there its docker, and every child's (kind, a Go
# test, a `timeout docker run`), reads the caller's own Docker config without
# the credentials. The proxies, plugins and context are the caller's.
#
#   . scripts/lib/helm-isolated.sh
#   helm upgrade --install ...                    # the function below
#   helm_isolated bash scripts/some-helm-user.sh  # a child script's helm too
#   isolate_docker                                # this script's docker, from here on
#
# Every image such a script pulls must be public. One that is not has to be
# pulled by hand first: `docker run` uses the copy the machine holds.
# scripts/helm-isolated.test.sh lists the scripts that must call it.

# The placeholder auths entry. .invalid is reserved (RFC 2606), so the entry
# can never match a real registry; its presence is what stops native-store
# detection.
HELM_ISOLATED_CONFIG='{"auths":{"bex-anonymous.invalid":{}}}'

# own_dir DIR — DIR is a real directory of the caller's, not a link to one. One
# look decides both ([ -O ] follows a link).
own_dir() {
  [ -n "$(find "$1" -prune -type d -user "$(id -u)" 2>/dev/null)" ]
}

# isolated_config_dir DIR CONFIG — create DIR owner-only, refuse a symlink or
# one another user owns (its config.json would decide which credentials are
# sent), write CONFIG to DIR/config.json when it differs, and print DIR. One
# fixed per-user path rather than a mktemp per call: the scripts call helm many
# times, and nothing would clean a dir per call up.
isolated_config_dir() {
  local dir="${1%/}" config=$2
  mkdir -p "$dir" || return 1
  own_dir "$dir" || { echo "error: $dir is a symlink or is not owned by $(id -un); refusing it as a registry config" >&2; return 1; }
  chmod 700 "$dir" || return 1
  if [ "$(cat "$dir/config.json" 2>/dev/null)" != "$config" ]; then
    printf '%s\n' "$config" >"$dir/config.json.$$" && mv "$dir/config.json.$$" "$dir/config.json" || return 1
  fi
  printf '%s\n' "$dir"
}

# helm_isolated_dir — print helm's private config directory.
helm_isolated_dir() {
  isolated_config_dir "${BEX_HELM_ISOLATED_DIR:-${TMPDIR:-/tmp}/bex-helm-registry-$(id -u)}" "$HELM_ISOLATED_CONFIG"
}

# helm_isolated CMD... — run CMD with helm's registry and Docker config both
# pointed at the private file. Only CMD sees them; the caller's environment
# (and its docker CLI) is unchanged.
helm_isolated() {
  local dir
  dir=$(helm_isolated_dir) || return 1
  HELM_REGISTRY_CONFIG="$dir/config.json" DOCKER_CONFIG="$dir" "$@"
}

helm() { helm_isolated command helm "$@"; }

# docker_isolated_dir — print the docker CLI's private config directory: the
# caller's config.json with its three credential keys replaced by the
# placeholder auths entry, and everything else in the caller's directory
# (contexts, cli-plugins, buildx's builders) linked in, so nothing secret is
# copied and what is added later is seen. One directory per caller's config: a
# script with another DOCKER_CONFIG never rewrites this one under a running
# script. A config that is already isolated is printed as it is.
docker_isolated_dir() {
  local real="${DOCKER_CONFIG:-$HOME/.docker}" dir config entry link
  real=$(cd "$real" 2>/dev/null && pwd) || real="${real%/}"
  if grep -qs 'bex-anonymous\.invalid' "$real/config.json"; then
    printf '%s\n' "$real"
    return 0
  fi
  config=$(python3 -I -c 'import json, os, sys
config = {}
if os.path.exists(sys.argv[1]):
    with open(sys.argv[1]) as f:
        config = json.load(f)
for key in ("auths", "credsStore", "credHelpers"):
    config.pop(key, None)
print(json.dumps({"auths": {"bex-anonymous.invalid": {}}, **config}))' "$real/config.json") || {
    echo "error: cannot read the Docker config $real/config.json" >&2
    return 1
  }
  dir=$(isolated_config_dir "${TMPDIR:-/tmp}/bex-docker-config-$(id -u)-$(printf '%s' "$real" | cksum | cut -d' ' -f1)" "$config") || return 1
  for entry in "$real"/*; do
    link="$dir/${entry##*/}"
    [ -e "$entry" ] && [ "${entry##*/}" != config.json ] && ! [ "$link" -ef "$entry" ] || continue
    # A directory here is one a tool made before the caller had its own.
    [ -d "$link" ] && [ ! -L "$link" ] && continue
    # Another script may be linking the same entry: with -f, each would remove
    # the other's link and one could find none.
    ln -sn "$entry" "$link" 2>/dev/null || [ "$link" -ef "$entry" ] || {
      echo "error: cannot link $entry to $link" >&2
      return 1
    }
  done
  printf '%s\n' "$dir"
}

# isolate_docker — point this shell's docker, and its children's, at the
# private directory.
isolate_docker() {
  local dir
  dir=$(docker_isolated_dir) || return 1
  export DOCKER_CONFIG="$dir"
}
