#!/usr/bin/env bash

# Shared helper for provisioning Kubernetes Secrets without placing secret bytes
# in a child process's argv. Callers pass values to this shell function; the
# only external process that handles the encoded data receives it on stdin.

secret_b64() {
  printf '%s' "$1" | base64 | tr -d '\n'
}

# secret_manifest NAMESPACE NAME TYPE KEY VALUE [KEY VALUE ...] — Secret YAML on stdout.
secret_manifest() {
  local namespace="$1" name="$2" type="$3"
  shift 3
  if (( $# == 0 || $# % 2 != 0 )); then
    printf 'secret-install: key/value pairs required for %s/%s\n' "$namespace" "$name" >&2
    return 2
  fi

  printf '%s\n' 'apiVersion: v1' 'kind: Secret' 'metadata:'
  printf '  name: %s\n  namespace: %s\n' "$name" "$namespace"
  printf 'type: %s\n' "$type"
  printf '%s\n' 'data:'
  while (( $# > 0 )); do
    local key="$1" value="$2"
    shift 2
    printf '  %s: %s\n' "$key" "$(secret_b64 "$value")"
  done
}

# read_secret_key NAMESPACE NAME KEY — KEY's value on stdout: nothing when the
# Secret, its namespace or the key does not exist. A read that fails shows
# kubectl's error and returns its status, so a caller that would mint a missing
# value stops instead of replacing the one in use.
read_secret_key() {
  local encoded
  # jsonpath takes an unescaped dot in a key for a path, and prints nothing.
  encoded="$(kubectl -n "$1" get secret "$2" --ignore-not-found -o "jsonpath={.data['${3//./\\.}']}")" || return
  base64 --decode <<<"$encoded"
}

# apply_secret NAMESPACE NAME TYPE KEY VALUE [KEY VALUE ...]
apply_secret() {
  local manifest
  manifest="$(secret_manifest "$@")" || return
  printf '%s\n' "$manifest" | kubectl apply -f - >/dev/null
}

# apply_secret_unchanged NAMESPACE NAME TYPE KEY VALUE [KEY VALUE ...] — like
# apply_secret, but refuses to change a value an existing Secret already holds
# unless BEX_SECRET_CHANGE=1. A credential rotated out of band (incident
# 2026-12-15) leaves CI's copy stale; a deploy must fail rather than write the
# stale value back. Keys the Secret does not hold yet are added. Prints key
# names only, never values.
apply_secret_unchanged() {
  secret_values_unchanged "$1" "$2" "${@:4}" || return
  apply_secret "$@"
}

# secret_values_unchanged NAMESPACE NAME KEY VALUE [KEY VALUE ...] —
# apply_secret_unchanged's check on its own, for a caller that applies other
# keys of the same Secret beside these: fails (3) when the existing Secret
# holds a different value under one of these keys, unless BEX_SECRET_CHANGE=1.
secret_values_unchanged() {
  [ "${BEX_SECRET_CHANGE:-0}" != "1" ] || return 0
  local namespace="$1" name="$2" existing i j key current changed=()
  existing="$(kubectl -n "$namespace" get secret "$name" --ignore-not-found -o json)" || return
  [ -n "$existing" ] || return 0
  for ((i = 3; i < $#; i += 2)); do
    j=$((i + 1)) key="${!i}"
    current="$(jq -r --arg k "$key" '.data[$k] // empty' <<<"$existing")" || return
    [ -z "$current" ] || [ "$current" = "$(secret_b64 "${!j}")" ] || changed+=("$key")
  done
  if (( ${#changed[@]} > 0 )); then
    printf 'secret-install: %s/%s already holds a different %s; refusing to replace it (BEX_SECRET_CHANGE=1 rotates on purpose)\n' \
      "$namespace" "$name" "${changed[*]}" >&2
    return 3
  fi
}
