# w9-routine · m1196 — Docker's images, containers and volumes are kept when a sandbox is suspended, and in its snapshots

**Worker:** worker9 **Goal:** a customer who builds an image or fills a Compose database in a sandbox finds both again after a suspension, after a restore from a filesystem snapshot, and in the next agent session of a repository whose setup commands pulled the image. The save adds Docker's data to the saved image as one more layer, and bex puts it back inside the sandbox before `dockerd` starts. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | The design record: ADR104 D4 and D6 and ADR042 D5 say how Docker's data is saved, restored, bounded and billed | 45m | — |
| [t002](t002.md) | The committer writes Docker's data into one archive, follows no link and stays within its bounds | 1h30m | t001 |
| [t003](t003.md) | The committer adds the archive to the saved image as one layer, and replaces the earlier one | 1h30m | t002 |
| [t004](t004.md) | The controller gives the save Job Docker's volume, read-only, and only for a sandbox that can restore it | 1h | t001 |
| [t005](t005.md) | A helper restores Docker's data inside the sandbox, and says when it cannot | 1h30m | t001 |
| [t006](t006.md) | `dockerd` waits for the restore in the default image, the agent image and an image without bex's wrapper | 1h | t005 |
| [t007](t007.md) | The whole path passes locally on x86_64: hostile content, replaced directories, a failed save, and a volume near 40 GB inside the time limits | 2h | t003, t004, t006 |
| [t008](t008.md) | Ship it in two steps, the restore first | 45m | t007 |
| [t009](t009.md) | Production walk: suspend and resume, a filesystem snapshot, and an environment's setup commands | 1h | t008 |
| [t010](t010.md) | Render parity | 45m | t009 |
| [t011](t011.md) | Simplify | 20m | t010 |
| [t012](t012.md) | Test coverage | 45m | t010 |
| [t013](t013.md) | Closeout | 15m | t011, t012 |

Total: **13 tasks, about 13h**.

## Definition of done

1. On production, in `bex-canary`, a sandbox with no options that built an image and wrote a row to a Compose Postgres volume is suspended and resumed. `docker images` lists the image and the row reads back once `dockerd` starts. The same holds after a second suspension, and in a sandbox restored from a filesystem snapshot of it.
2. On production, an image pulled by an environment's setup commands is in `docker images` in the next session of that repository, with no pull.
3. Nothing in Docker's volume reaches the node or another sandbox: no privileged component unpacks it or follows a link in it. t007's hostile volume proves it, and a test pins each rule.
4. Data is never replaced by an empty volume. A sandbox that never started Docker after a resume, or whose restore failed, keeps the earlier copy at its next save. A save that fails follows [ADR042 § When a save fails](../../../docs/ADR042-sandbox-cluster-substrate.md#d5--snapshot-semantics-v1-is-rootfs-only-memory-hibernation-is-a-watch-item).
5. Docker's data counts in the sandbox's 40 GB disk limit while it runs, and its layer in the bytes a suspended sandbox and a snapshot bill and in the 40 GB snapshot cap, with no new meter.
6. No sandbox that does not use Docker is slower to suspend or resume.
7. ADR018's Docker row no longer lists this divergence, and no customer text still says that Docker's data is lost.

## Source + Goal linkage

- **Source:** promoted from [w9-routine/168](../done/168.md) on 2026-12-25 by `/loopx w9-routine`. [w9-routine/m1116](../done/m1116/README.md) found it when it turned Docker on.
- **Goal linkage:** Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)). After a suspension on Render "its files, memory, and running processes are intact", and bex has found no page that excepts Docker's data. Devin parity for agent sessions: an environment snapshot keeps a pulled image ([Template library](https://docs.devin.ai/onboard-devin/environment/templates), read 2026-12-25).
- **Expected outcome:** Docker's data behaves as the rest of the sandbox's disk does. A customer starts `dockerd` after a resume and carries on.
- **Why now:** every sandbox can run Docker since 2026-12-25, and by default is suspended after 15 idle minutes. A Compose database is then lost with no message.
- **Render parity is included** because customers see the change in every sandbox and snapshot, on the REST, GraphQL, MCP, CLI and dashboard paths that suspend, resume and restore.
- **An unsigned divergence until it ships:** [ADR018 § Render operation omissions](../../../docs/ADR018/render-operation-omissions.md), the Docker row. Only the user can sign it off, and this milestone does not ask for that.

## The design

**No node roll, no gVisor change, and no change to admission, Pod Security or a runtime class.** What changes is images: the OpenSandbox controller, the committer, execd, the default sandbox image and the agent image. If a task finds that a node roll or a push to the `bex-co/gvisor` fork is needed after all, it stops there: each needs the user's go-ahead.

**Why the data is lost.** `/var/lib/docker` is an `emptyDir` (`bex-docker-data`), and a save commits the root filesystem only. It cannot move back to the root filesystem: overlay2 marks a deletion with a character device 0:0, which gVisor cannot create there, and the first one ends the sandbox ([ADR104 D6](../../../docs/ADR104-sandbox-render-parity.md#d6-the-route-gvisors-docker-class-on-the-sandbox-pool-w9-routinem1116-2026-12-24)). On the volume, plain node disk, it works.

1. **The save reads the volume on the node.** The controller mounts exactly `/var/lib/kubelet/pods/<source Pod's uid>/volumes/kubernetes.io~empty-dir/bex-docker-data`, read-only, into the save Job, with the uid read from the Pod object. The committer archives it after the freeze, so `suspend --wait` returns as early as today.
2. **One layer with one file.** The archive becomes `/.bex/docker.tar.gz` in a layer of its own, whose only other entry is the directory `/.bex`.
3. **Replaced, never stacked.** Each save drops the earlier Docker layer and adds the new one. If the volume has no "restored" marker while the image has such a layer, the earlier layer stays as it is.
4. **The restore runs inside the sandbox.** A bex helper unpacks the archive into the fresh volume before `dockerd` starts, writes the marker last, and does nothing when there is no archive. Commands that do not use Docker never wait for it.
5. **The bill and the limit need no new code.** The volume already counts in the Pod's 40Gi of ephemeral storage. `manifestBytes` (`lego/backend/internal/sandbox/snapshot_size.go`) already sums the layers of the saved image, for the bill and for the 40 GB snapshot cap.

### Why hostile content cannot reach the node

The volume is the tenant's: any name, link, mode, size or attribute may be in it, and the save Job is root on the node in effect, since it holds containerd's socket.

| Threat | What stops it |
| --- | --- |
| A symlink, or a directory swapped for one, leads the archiver out of the volume | It walks relative to open directory handles, never follows a link, and opens files with `O_NOFOLLOW` and a second `fstat`. A symlink is recorded as text. The container is frozen meanwhile |
| A hard link names a file outside | Only links among files in the archive are recorded, by inode; any other is stored as a file of its own |
| A device node | gVisor lets a tenant create only the 0:0 marker on this volume (measured). The archiver records that marker as an entry and skips every other device, FIFO and socket |
| A name with `..`, a newline or 255 bytes, a setuid file | They are bytes inside `docker.tar.gz`. containerd on the node unpacks a layer of one directory and one regular file, whose names, owner and modes the committer fixes |
| `/.bex` replaced by a symlink to `/etc` before the save | The layer's own directory entry replaces it (measured: nothing appeared in `/etc`) |
| A size that fills the node or never ends | The archiver skips holes and bounds bytes, entries and path lengths; past a bound the save fails and the sandbox keeps running |
| Content that attacks the restore | The restore runs in the tenant's own sandbox, under gVisor, with a container's default capabilities. It can harm only that sandbox, and what it writes counts in that sandbox's 40Gi |

The Job gains one capability, `DAC_READ_SEARCH`, because without it root cannot read files that Docker's containers own. That is less than the containerd socket it already holds.

### What it must fit

- **[w2/m322](../../w2/blocked/m322/README.md) (memory and processes), parked on the user's decision.** A runtime checkpoint does not hold the contents of this volume, and restored processes run at once. So that milestone must fill the volume before the sandbox starts, or make it gVisor's own tmpfs. This layer stays for filesystem snapshots, environment snapshots and a files-only fallback.
- **[w38/m1064](../../w38/done/m1064/README.md) (failed saves).** An archive or a push that fails is a failed save: the container is thawed and the last good save is untouched. A pause's save has 20 minutes and a live snapshot's has 10. A 6.1 GB environment build already takes about 9 min 45 s, so Docker's data must not push it past 20.
- **A builder is deleted as soon as its image is in the registry** (`awaitSnapshotImage`, `lego/backend/internal/sandbox/agent_build.go`). So the tag a reader waits for must appear once, with Docker's layer already in it.
- **[w9-routine/169](../169.md)** (a customer's own image starts Docker with no option) changes the same start-up path as t006. Whichever lands second reuses the first's hook.

## Findings (2026-12-25)

**Setup.** A prototype archiver and restorer, on arm64 with upstream gVisor `release-20261102.0` (production's release, without bex's backports): first a throwaway kind cluster (Kubernetes 1.35.0, containerd 2.2.0), then a private VM with k3s 1.35.4, 6 CPUs and 10 GiB. Production is x86_64. The computer was heavily loaded, so read the times as an order of magnitude. Nothing was measured on production.

**Workload.** Docker 29.10.2 with overlay2: a 1.26 GB app image with deletions in its layers, `postgres:17` (498 MB), and a Compose Postgres volume with one row and a 2,000,000-row table (362 MB). On disk about 2.1 GB, 43,394 entries, 10 deletion markers.

**The chosen way works, twice in a row:**

| Step | First save and resume | Second, with hostile files in the volume |
| --- | --- | --- |
| Commit of the root filesystem | 1.6 s | not timed apart |
| Archive | 7.4 s (2.17 GB) | 3.5 s |
| Compress (zstd, fastest) | 5.3 s, to 763 MB | 2.8 s, to 765 MB |
| Push: root filesystem, then Docker's layer | 3.6 s, then 3.4 s | not timed apart |
| Pod ready | 11.3 s, 7.6 s of it the pull | not timed apart |
| Restore inside the sandbox | 16.0 s | 19.8 s |
| Result | both images listed; the row and all 2,000,000 rows read back after Postgres's own crash recovery; files written and deleted in the app's container as they were; the published port answers | both rows back; the first Docker layer dropped, not stacked |

- **Other restore times:** 25.1 s with a container's default capabilities and no `SYS_ADMIN`; 50.5 s with the computer at its busiest.
- **gzip in place of zstd** (so that the helper needs only Go's standard library): 813 MB, in 34.8 s on one thread, 18.3 s on two and 10.0 s on four; unpacking 9.6 s.
- **A cold page cache** made the archive much slower: 53.5 s for 2.2 GB on the kind cluster.
- **Capabilities:** as uid 0 with none, as the save Job runs today, the archiver is refused. With `DAC_READ_SEARCH` alone it passes. The restore needs root; as uid 10001 it is refused.
- **Hostile files:** symlinks to `/`, `/etc/shadow` and `../../etc`, setuid files, hard links, a name with a newline and one of 255 bytes came back as inert entries in the sandbox. gVisor refused devices 1:3 and 8:0 on the volume. FIFOs and sockets never reach the node, so they are not saved; Docker and Postgres make theirs again.
- **`truncate -s 100G`** takes no disk, but the prototype read its zeros up to its 40 GiB bound and gave up. The archiver must skip holes, or one such file stops every save.
- **A restore must finish before `dockerd` starts.** Started in the middle, it broke the restore, and Postgres did not start.
- **Stale runtime state:** `/run` is on the saved root filesystem, so containers failed to start after a resume (`mkdir /var/run/docker/containerd/daemon/io.containerd.runtime.v2.task/moby/<id>: file exists`) until `/run/docker` and `/run/containerd` were removed.

**Not measured, so t007 must:** a volume near 40 GB against the 20 and 10 minute limits and `LongResumeWait` (10 minutes); a directory replaced in an image layer, which gVisor marks with the attribute `user.overlay.opaque=y`, through a save and a restore; x86_64; the inner gzip archive end to end.

**The other ways, and why not:**

| Way | Result |
| --- | --- |
| `vfs` storage driver on the root filesystem | Works, but every layer is a full copy: `postgres:17` takes 3.4 GB and 83,237 files (56.9 s to pull), and 5.7 GB and 133,694 files after a three-step build |
| `fuse-overlayfs` 1.10 on the root filesystem | The daemon starts and pulls, but no container starts (`transport endpoint is not connected`) |
| gVisor's own `runsc fscheckpoint` | Needs the volume to be gVisor's internal tmpfs, a containerd change on every sandbox node, and a restore that containerd's CRI does not reach; it restores only under the same gVisor build. A node roll and a gVisor change |

**To reproduce:** in a sandbox pod with an `emptyDir` at `/var/lib/docker` under runsc with `--net-raw --overlay2=none`, build and fill the workload above, pause the container, archive the volume from the kubelet's directory, commit and push the root filesystem, add the archive as a layer through the registry's API, delete the pod, start one from the new image, and unpack inside it before `dockerd` starts.
