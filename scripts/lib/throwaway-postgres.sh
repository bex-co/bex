#!/usr/bin/env bash
# A throwaway control-plane database for a script that starts bex-api on the
# host: bex-api refuses to start without BEX_CP_DB_URI (w22/m1227), and runs its
# migrations on the empty database itself. The image is the Postgres the
# backend suite pins in .github/workflows/backend-test.yml.

# bex_throwaway_postgres <container-name> — start the container on a free
# loopback port, wait until it accepts connections, and print its connection
# string. The caller removes it in its cleanup with
# `docker rm -f -v <container-name>`.
bex_throwaway_postgres() {
  local name=$1 root image port
  root=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
  image=$(grep -oE 'postgres:17@sha256:[0-9a-f]{64}' "$root/.github/workflows/backend-test.yml" | head -1)
  [ -n "$image" ] || {
    echo "throwaway-postgres: no postgres:17 pin in .github/workflows/backend-test.yml" >&2
    return 1
  }
  # Pulls ask no credential store: on a Mac that opens a password dialog.
  # shellcheck source=scripts/lib/helm-isolated.sh
  . "$root/scripts/lib/helm-isolated.sh"
  isolate_docker
  # shellcheck source=scripts/lib/docker-pull.sh
  . "$root/scripts/lib/docker-pull.sh"
  ensure_image "$image" || return 1
  docker rm -f -v "$name" >/dev/null 2>&1 || true
  docker run -d --name "$name" -e POSTGRES_PASSWORD=pw -p 127.0.0.1::5432 "$image" >/dev/null || return 1
  # Over TCP: the image's first-boot server listens on its socket only, and
  # restarts before it serves.
  for _ in $(seq 1 60); do
    docker exec "$name" pg_isready -q -h 127.0.0.1 -U postgres && break
    [ "$(docker inspect -f '{{.State.Running}}' "$name" 2>/dev/null)" = true ] || break
    sleep 1
  done
  docker exec "$name" pg_isready -q -h 127.0.0.1 -U postgres || {
    echo "throwaway-postgres: $name did not accept connections (it exited, or 60s passed)" >&2
    return 1
  }
  port=$(docker port "$name" 5432/tcp | head -1 | sed 's/.*://')
  printf 'postgres://postgres:pw@127.0.0.1:%s/postgres?sslmode=disable' "$port"
}
