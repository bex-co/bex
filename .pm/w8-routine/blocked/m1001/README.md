# w8-routine · m1001 — A build unpacks an archive whose files belong to a user id above 65,535, as on Render, so `flutter build web` works

**Worker:** worker8 **Goal:** root in a build or a service can give a file any owner id an archive in common use names, so the Flutter sites and Dockerfiles that build on Render build on bex. **Status:** blocked (t001, t002, t003, t005, t006 and t007 done; t004's native builds passed on production, and the rest waits for the user: cluster access and leave to replace nodes)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Every node template gives a pod 1,048,576 ids instead of 65,536 — **DONE** | 45m | — |
| [t002](done/t002.md) | Until the nodes are replaced, a native build's `tar` leaves the archive's owner out — **DONE** | 30m | — |
| [t003](done/t003.md) | The ledger and the ADRs say which owner ids a pod can hold — **DONE** | 30m | t001, t002 |
| [t004](t004.md) | The nodes are replaced, and production is walked | 1h | t001, t002, t003 |
| [t005](done/t005.md) | Render parity — **DONE** | 20m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 20m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

## Definition of done

- On production, the static site under [Repro](#repro) goes live with the bex CLI, with no `TAR_OPTIONS` of its own, and serves Flutter's page. **Met** on pin `1c55e0776e65`, 2026-12-31 ([t004](t004.md)).
- A Dockerfile whose `RUN` step runs `flutter precache --web` as root builds. (Render refuses this one; see [Settled](#settled-2026-12-31).)
- `tar -xzf` of an archive with owner `397546:5000` exits 0 as root in a native build, a Dockerfile's `RUN` step and a running service. **Met in a native build** on the same pin; the other two need the new nodes.
- Two pods on one node still hold ranges of host ids that do not overlap.

## Repro

Released `bex` v0.12.0 (Render CLI v2.46.1), production pin `8f3f6ddb2044`, workspace `bex-canary`, human device login, 2026-12-31 14:49–15:19 UTC.

```bash
bex services create --type static_site --name qa-flutter --repo https://github.com/octocat/Spoon-Knife \
  --publish-directory hello/build/web --confirm -o json --build-command \
  'git clone -q --depth 1 -b 3.44.0 https://github.com/flutter/flutter.git _flutter && _flutter/bin/flutter create --platforms web hello && cd hello && ../_flutter/bin/flutter build web'
```

It ends `build_failed` in about a minute. Its log:

```text
/usr/bin/tar: gradlew: Cannot change ownership to uid 397546, gid 5000: Invalid argument
/usr/bin/tar: Exiting with failure status due to previous errors
Flutter could not download and/or extract https://storage.googleapis.com/flutter_infra_release/gradle-wrapper/…/gradle-wrapper.tgz.
```

| Build | bex |
| --- | --- |
| the command above | `build_failed` |
| the same with `--env-var TAR_OPTIONS=--no-same-owner` | live in 2 minutes |
| a public repository's Flutter 3.44.0 site, which Render serves | `build_failed`; live with the same variable, and its 5,736,705-byte `main.dart.js` is then Render's byte for byte |
| a public repository's Flutter 3.47.2 site, which Render serves | `build_failed` |
| a public Dockerfile: `FROM debian:12-slim`, Flutter 3.44.4 cloned, `flutter precache --web` as root | `build_failed`, the same lines |
| a public Dockerfile that runs Flutter as a user of its own | builds: `tar` restores no owner unless it is root |
| a public Dockerfile `FROM ghcr.io/cirruslabs/flutter:stable` | live |

**Which ids fail.** A probe in a native build packed one file under each owner and unpacked it: `1000`, `65534` and `65535` exit 0; `65536`, `397546` and `1000660000` exit 2 with the message above. `/proc/self/uid_map` read `0 3506438144 65536`. A running Free service gave the same two answers (`0 1672085504 65536`, exit 2).

## Cause

- Builds, services, cron runs and pre-deploy commands run in a pod user namespace (`hostUsers: false`; [ADR022](../../../../docs/ADR022-tenant-isolation.md), [ADR089](../../../../docs/ADR089-render-container-compatibility.md)). The kubelet maps 65,536 ids into each, its default (`userNamespaces.idsPerPod` in `KubeletConfiguration`, a setting since the gate bex already turns on). The kernel refuses `chown` to an id with no mapping with `EINVAL`.
- GNU `tar` restores the owner when it runs as root, and exits 2 when it cannot. Flutter runs `tar -xzf` on an archive Google packed as `397546:5000` (`gradle-wrapper.tgz`), on the first `flutter build web` or `flutter precache` after a clone, in the three versions built here.
- **Render runs its services in no user namespace** ([container-privileges.md](../../../../docs/render-artifacts/container-privileges.md), the `uid_map` row), so root there can give a file any owner. Four public repositories whose `render.yaml` builds Flutter for a static site were live on Render on 2026-12-31, the newest published 2026-12-12.

## Fix

- **For good (t001, t004):** `idsPerPod: 1048576`, sixteen times the default. It covers every tool, builds and services alike, and needs new nodes. Kubernetes v1.35's kubelet refuses to start unless the length is a multiple of 65,536 and the node's range holds `max-pods` of them. 220 pods take 230,686,720 of the 2^32 ids.
- **Until then (t002):** `TAR_OPTIONS=--no-same-owner` in the native build step. It reaches no Dockerfile and no running service.
- **Not fixed by either:** an id above 1,048,575, such as OpenShift's `1000660000`, in a Dockerfile. t003 records it.

## Settled (2026-12-31)

- **Render builds Dockerfiles in a user namespace, or something that refuses the same ids.** Seven public repositories changed a Dockerfile because Render's builder would not `chown` to 147,382, 197,609 or 397,546, four of them quoting `Invalid argument`. So the Dockerfile builds above fail on Render as well, and parity asks t001 for services, not for Dockerfiles. New build nodes take those owners all the same, because the kubelet has one length for a node; ADR018 records it for the user.
- **Why its native builds unpack the archive is open:** no namespace, or a build user that is not root (w32/039).
- **The node setting works** on production's kubelet, kubeadm, containerd and runc versions, on a local cluster, and the node image's own kubelet accepts it (t001's outcome). No Hetzner node has run it.
- **An image whose `USER` is above 65,535** does not start on an older node (`container ID 100000 cannot be mapped to a host ID`) and runs on a new one, up to 1,048,575.
- **Not checked:** the `builder: buildpack` extension.

## Source + Goal linkage

- **Source:** routine `cli-qa`, sweep `7f3c`, 2026-12-31. It built 24 public repositories Render had deployed, with their own `render.yaml` settings, by the bex CLI. The two that run Flutter as root are the only ones whose build failed.
- **Severity:** major. A first Flutter web build cannot succeed on bex without a workaround no page names. GitHub's code search lists about 130 public `render.yaml` files that build Flutter for a static site, and 1,126 Dockerfiles that clone Flutter and build for the web.
- **Goal linkage:** ADR008 § Render parity first: a repository that deploys on Render deploys on bex.
- **Expected outcome:** the recipe the Flutter community uses on Render works unchanged.
- **Why now:** the customer sees a network error from Flutter ("Ensure you have network connectivity"), which points nowhere near the cause.
- **Dedupe:** `scripts/pm-search.py --all` finds no item for the `tar` message, `idsPerPod` or Flutter web builds. w9-routine/m493 passes `--no-same-owner` for bex's own cache archive only.
- **Render parity is included:** builds and services are tenant-facing.
