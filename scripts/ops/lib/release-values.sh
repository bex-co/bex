#!/usr/bin/env bash
# Sourced: . scripts/ops/lib/release-values.sh
#
# read_values <file> <KEY>... sets each KEY to its value in <file>, a list of
# KEY=value lines such as deploy/hydra/UPSTREAM, without running any of it. It
# fails when a KEY has no line or more than one, or when a value is empty or
# holds anything but letters, digits and _ . , : -
read_values() {
  local file="$1" key line
  shift
  for key; do
    line="$(grep "^$key=" "$file")" || {
      echo "read_values: $file has no $key=" >&2
      return 1
    }
    [[ "${line#*=}" =~ ^[A-Za-z0-9_.,:-]+$ ]] || {
      echo "read_values: $key in $file is not one plain value" >&2
      return 1
    }
    printf -v "$key" '%s' "${line#*=}"
  done
}
