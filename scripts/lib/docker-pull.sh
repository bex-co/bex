#!/usr/bin/env bash
# ensure_image: the image on this machine, through a passing registry fault.
#
# `docker run` pulls a missing image once, so one 502 from the registry failed
# a whole gate run (w1/321). An image the machine holds asks the registry
# nothing. The caller isolates docker first (scripts/lib/helm-isolated.sh).
#
#   . scripts/lib/docker-pull.sh && ensure_image IMAGE
#   bash scripts/lib/docker-pull.sh IMAGE    # as a command, for a time limit

# pull_fault_passes MESSAGE — whether another pull may succeed: the registry
# answered 5xx, or the connection timed out, was reset or was cut off. Anything
# else (an unknown manifest, a refused login) is final, and so is a daemon that
# does not answer, however the client words it.
pull_fault_passes() {
  ! grep -qiE 'docker daemon|docker api|docker\.sock|error during connect' <<<"$1" &&
    grep -qE '(:|status|code) 5[0-9][0-9]([^0-9]|$)|[Tt]ime-?out|timed out|deadline exceeded|connection reset|EOF' <<<"$1"
}

ensure_image() { # image
  local attempt message
  docker image inspect "$1" >/dev/null 2>&1 && return 0
  echo "docker-pull: pulling $1" >&2
  for attempt in 1 2 3; do
    message=$(docker pull -q "$1" 2>&1 >/dev/null) && return 0
    printf '%s\n' "$message" >&2
    pull_fault_passes "$message" || break
    [ "$attempt" -lt 3 ] || break
    echo "docker-pull: the registry failed; pulling again in $((attempt * 5))s" >&2
    sleep $((attempt * 5))
  done
  echo "docker-pull: could not pull $1 (attempt $attempt of 3)" >&2
  return 1
}

if [ "${BASH_SOURCE[0]}" = "$0" ]; then
  ensure_image "${1:?usage: docker-pull.sh IMAGE}"
fi
