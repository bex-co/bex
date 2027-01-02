# CloudNativePG's operator, built from the release UPSTREAM names plus bex's
# reviewed patches (w21/m606, docs/ADR092 § The CloudNativePG build).
#
# patches/0001-instance-keep-extensions-the-cluster-preloads.patch keeps an
# owner's `CREATE EXTENSION pgaudit` through an instance manager restart: the
# release drops every managed extension no `pgaudit.*`-style parameter uses,
# even one whose library the cluster preloads itself.
#
# patches/0002-instance-update-extensions-after-major-upgrade.patch runs
# `ALTER EXTENSION ... UPDATE` as superuser on the primary after an in-place
# major upgrade (consuming $PGDATA/update_extensions.sql), logs updated
# extensions and actionable per-extension failures under the
# `extension-upgrade` logger, and replaces the major-upgrade Job's unreachable
# PGDATA instruction.
# Each update runs in one transaction that the routines and operators a
# database owner made in the extension's schemas are kept out of, and ends with
# the image's own after-create script (deploy/pg-operand/extwlist), so the
# extension's objects have the owners CREATE EXTENSION gives them there.
#
# patches/0003-instance-carry-pg-ivm-immvs-across-major-upgrade.patch keeps
# pg_ivm's incrementally maintainable materialized views maintained through an
# in-place major upgrade: the major-upgrade Job reads each view's definition
# from the old server before pg_upgrade, under an empty search_path and with
# pg_catalog's operators, so every name in it is schema-qualified, and the
# upgraded primary re-registers it with pgivm.restore_immv (pg_ivm's
# documented pg_upgrade procedure), since pg_upgrade carries neither its
# catalog row in a readable form nor its internal triggers.
# Both call only what belongs to extension pg_ivm: in the same transaction,
# each first locks and checks schema pgivm, and it calls nothing in a database
# where that schema is not pg_ivm's own.
# The primary also locks and checks the view's relation, restores only the view
# the Job read, and calls pg_ivm as that view's owner.
#
# patches/0004-controller-read-role-binding-and-primary-lease-before-creating.patch
# reads each Cluster's RoleBinding and primary Lease from the manager's cache
# before creating them. The release sent a create for each on every reconcile,
# which the API server answered 409 once they existed: 0.41 failed creates a
# second of each kind on production's API servers (w22/m1199). The Lease keeps
# its adoption rules, and a create the API server answers AlreadyExists after a
# cache miss reads the Lease through the API reader.
#
# patches/0005-instance-read-a-new-instance-manager-under-its-own-deadline.patch
# gives the instance manager's PUT /update a read deadline of its own once
# the operator is authenticated. The release read the new binary, about
# 63 MiB, under the status server's 20 s ReadTimeout, which covers the whole
# body: on production's 100m-CPU instances an operator roll needed up to ten
# tries and 16 minutes (w22/m1205). Every other endpoint keeps the 20 s.
#
# patches/0006-instance-probe-a-silent-primary-from-the-wal-receiver.patch puts
# TCP keepalives in every standby's primary_conninfo. A WAL receiver whose
# primary's node died while it was still connecting never ended, and
# CloudNativePG starts no failover while one is left: production's sign-in
# database waited 18 minutes, until a person ended it (w1/m1202). Now it ends
# in about 6 s.
#
# patches/0007-instance-give-up-a-lifecycle-request-nobody-receives.patch lets
# an instance manager's request to its lifecycle manager (an in-place restart,
# fencing, a fast shutdown) end with the reconciler's context. A Pod deleted
# while its instance manager applied a lower max_worker_processes asked for an
# in-place restart after the lifecycle manager had stopped; the request never
# returned, the plugin connection it held kept the instance manager from
# exiting, and a production database whose PostgreSQL had stopped in 12 s
# stayed down until the 30-minute grace period ran out. Now the Pod is gone as
# soon as PostgreSQL is down.
#
# Each patch comes out once an upstream release carries an equivalent fix.
#
# One binary is both the operator and the instance manager CloudNativePG copies
# into every Postgres pod, and the image carries it for both architectures
# (/operator/manager_amd64 and /operator/manager_arm64), because the operator
# hands each instance the one for its node. The runtime stage is the release
# image itself, so everything else in it (the distroless base, the licenses,
# the /manager link) is the release's own; only the two binaries are rebuilt,
# with the release's version, commit and date ldflags. The commit gains a
# `-bex.<revision>` suffix, which `manager version` and each Cluster's
# status.cloudNativePGCommitHash show.
#
# Build (CI: .github/workflows/cnpg-operator-image.yml):
#   docker buildx build --platform linux/amd64,linux/arm64 deploy/cnpg-operator

# Cross-compiles on the build host's platform; nothing in this stage depends on
# the target, so a two-platform build runs it once.
FROM --platform=$BUILDPLATFORM golang:1.27.4-bookworm@sha256:4fa7c968ba93f1635670522dbb01a2c78150443e1385746924566079f36570ea AS builder
ENV GOTOOLCHAIN=local CGO_ENABLED=0
COPY UPSTREAM /bex/UPSTREAM
COPY patches/ /bex/patches/
WORKDIR /src/cloudnative-pg
# The release tag must still name the reviewed commit.
RUN . /bex/UPSTREAM \
    && git init -q . \
    && git remote add origin https://github.com/cloudnative-pg/cloudnative-pg \
    && git fetch -q --depth 1 origin "refs/tags/v${CNPG_VERSION}:refs/tags/v${CNPG_VERSION}" \
    && tagged="$(git rev-parse "v${CNPG_VERSION}^{commit}")" \
    && { [ "$tagged" = "$CNPG_COMMIT" ] || { echo "v${CNPG_VERSION} is $tagged, UPSTREAM says $CNPG_COMMIT" >&2; exit 1; }; } \
    && git -c advice.detachedHead=false checkout -q "$CNPG_COMMIT"
# A patch that no longer applies fails the build.
RUN for patch in /bex/patches/*.patch; do \
      git apply --check "$patch" && git apply "$patch" || { echo "$patch does not apply" >&2; exit 1; }; \
    done
# go mod download retries (3 attempts, backoff): one proxy.golang.org timeout
# must not fail the build (deploy/opensandbox/controller.Dockerfile).
RUN n=0; until go mod download; do n=$((n+1)); [ "$n" -ge 3 ] && exit 1; sleep $((n*15)); done
# The patched packages' tests, upstream's and the patch's own.
RUN --mount=type=cache,target=/root/.cache/go-build \
    go vet ./internal/controller/ ./internal/management/controller/ ./internal/management/immv/ ./internal/cmd/manager/instance/upgrade/execute/ ./pkg/management/postgres/ ./pkg/management/postgres/webserver/ \
    && go test ./internal/controller/... ./internal/management/controller/... ./internal/management/immv/... ./internal/cmd/manager/instance/upgrade/execute/... ./pkg/postgres/... ./pkg/management/postgres/webserver/...
# Upstream's "testing backup command" expects not to be able to create
# /controller, so this package's tests do not run as root.
RUN --mount=type=cache,target=/root/.cache/go-build \
    go test -c -o /tmp/postgres.test ./pkg/management/postgres/ \
    && cd pkg/management/postgres \
    && setpriv --reuid=65532 --regid=65532 --clear-groups /tmp/postgres.test
RUN --mount=type=cache,target=/root/.cache/go-build . /bex/UPSTREAM \
    && commit="$(printf %.9s "$CNPG_COMMIT")-bex.${BEX_REVISION}" \
    && date="$(git log -1 --pretty=format:%ad --date=short "$CNPG_COMMIT")" \
    && versions=github.com/cloudnative-pg/cloudnative-pg/pkg/versions \
    && for arch in amd64 arm64; do \
      GOOS=linux GOARCH="$arch" go build -trimpath -o "/out/manager_$arch" \
        -ldflags "-s -w -X $versions.buildVersion=${CNPG_VERSION} -X $versions.buildCommit=${commit} -X $versions.buildDate=${date}" \
        ./cmd/manager || exit 1; \
    done

# The release image of UPSTREAM's CNPG_VERSION, by digest.
FROM ghcr.io/cloudnative-pg/cloudnative-pg:1.30.1@sha256:923c267ec29636db3bee20f993d0ec4973fa22998e1adad37da79e4d32b5bc07
COPY --from=builder --chown=65532:65532 --chmod=0755 /out/manager_amd64 /out/manager_arm64 /operator/
LABEL org.opencontainers.image.source="https://github.com/bex-co/bex" \
      org.opencontainers.image.base.name="ghcr.io/cloudnative-pg/cloudnative-pg:1.30.1@sha256:923c267ec29636db3bee20f993d0ec4973fa22998e1adad37da79e4d32b5bc07"
