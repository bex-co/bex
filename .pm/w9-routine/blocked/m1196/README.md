# w9-routine · m1196 — Docker's images, containers and volumes are kept when a sandbox is suspended, and in its snapshots

**Worker:** worker9 **Goal:** a customer who builds an image or fills a Compose database in a sandbox finds both again after a suspension, after a restore from a filesystem snapshot, and in the next agent session of a repository whose setup commands pulled the image. The save adds Docker's data to the saved image as one more layer, and bex puts it back inside the sandbox before `dockerd` starts. **Status:** blocked until production runs t008's second push (`f6aa81d3f5`, with `80f46e4a2b`). Then t008's [After the roll](t008.md#the-second-push-2026-12-26) and the walk of [t009](t009.md). t001 to t006 are done, and t007 but for the measurement near 40 GB

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The design record: ADR104 D4 and D6 and ADR042 D5 say how Docker's data is saved, restored, bounded and billed — **DONE** | 45m | — |
| [t002](done/t002.md) | The committer writes Docker's data into one archive, follows no link and stays within its bounds — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The committer adds the archive to the saved image as one layer, and replaces the earlier one — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | The controller gives the save Job Docker's volume, read-only, and only for a sandbox that can restore it — **DONE** | 1h | t001 |
| [t005](done/t005.md) | A helper restores Docker's data inside the sandbox, and says when it cannot — **DONE** | 1h30m | t001 |
| [t006](done/t006.md) | `dockerd` waits for the restore in the default image, the agent image and an image without bex's wrapper — **DONE** | 1h | t005 |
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
4. Data is never replaced by an empty volume. A sandbox that never started Docker after a resume, or whose restore failed, keeps the earlier copy at its next save. A save that fails follows [ADR042 § When a save fails](../../../../docs/ADR042-sandbox-cluster-substrate.md#d5--snapshot-semantics-v1-is-rootfs-only-memory-hibernation-is-a-watch-item).
5. Docker's data counts in the sandbox's 40 GB disk limit while it runs, and its layer in the bytes a suspended sandbox and a snapshot bill and in the 40 GB snapshot cap, with no new meter.
6. No sandbox that does not use Docker is slower to suspend or resume.
7. ADR018's Docker row no longer lists this divergence, and no customer text still says that Docker's data is lost.

## Source + Goal linkage

- **Source:** promoted from [w9-routine/168](../../done/168.md) on 2026-12-25 by `/loopx w9-routine`. [w9-routine/m1116](../../done/m1116/README.md) found it when it turned Docker on.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)). After a suspension on Render "its files, memory, and running processes are intact", and bex has found no page that excepts Docker's data. Devin parity for agent sessions: an environment snapshot keeps a pulled image ([Template library](https://docs.devin.ai/onboard-devin/environment/templates), read 2026-12-25).
- **Expected outcome:** Docker's data behaves as the rest of the sandbox's disk does. A customer starts `dockerd` after a resume and carries on.
- **Why now:** every sandbox can run Docker since 2026-12-25, and by default is suspended after 15 idle minutes. A Compose database is then lost with no message.
- **Render parity is included** because customers see the change in every sandbox and snapshot, on the REST, GraphQL, MCP, CLI and dashboard paths that suspend, resume and restore.
- **An unsigned divergence until it ships:** [ADR018 § Render operation omissions](../../../../docs/ADR018/render-operation-omissions.md), the Docker row. Only the user can sign it off, and this milestone does not ask for that.

## The design

**No node roll, no gVisor change, and no change to admission, Pod Security or a runtime class.** What changes is images: the OpenSandbox controller, the committer, execd, the default sandbox image and the agent image. If a task finds that a node roll or a push to the `bex-co/gvisor` fork is needed after all, it stops there: each needs the user's go-ahead.

**Why the data is lost.** `/var/lib/docker` is an `emptyDir` (`bex-docker-data`), and a save commits the root filesystem only. It cannot move back to the root filesystem: overlay2 marks a deletion with a character device 0:0, which gVisor cannot create there, and the first one ends the sandbox ([ADR104 D6](../../../../docs/ADR104-sandbox-render-parity.md#d6-the-route-gvisors-docker-class-on-the-sandbox-pool-w9-routinem1116-2026-12-24)). On the volume, plain node disk, it works.

1. **The save reads the volume on the node.** The controller mounts exactly `/var/lib/kubelet/pods/<source Pod's uid>/volumes/kubernetes.io~empty-dir/bex-docker-data`, read-only, into the save Job, with the uid read from the Pod object. The committer archives it after the freeze, so `suspend --wait` returns as early as today.
2. **One layer with one file.** The archive becomes `/.bex/docker.tar.gz` in a layer of its own, whose only other entry is the directory `/.bex`.
3. **Replaced, never stacked.** Each save drops the earlier Docker layer and adds the new one. If the volume has no "restored" marker while the image has such a layer, the earlier layer stays as it is.
4. **The restore runs inside the sandbox.** A bex helper unpacks the archive into the fresh volume before `dockerd` starts, writes the marker last, and does nothing when there is no archive. In bex's own images commands that do not use Docker never wait for it. In a customer's own image every command does, since nothing of bex's sees such an image start `dockerd`.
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

- **[w2/m322](../../../w2/blocked/m322/README.md) (memory and processes), parked on the user's decision.** A runtime checkpoint does not hold the contents of this volume, and restored processes run at once. So that milestone must fill the volume before the sandbox starts, or make it gVisor's own tmpfs. This layer stays for filesystem snapshots, environment snapshots and a files-only fallback.
- **[w38/m1064](../../../w38/done/m1064/README.md) (failed saves).** An archive or a push that fails is a failed save: the container is thawed and the last good save is untouched. A pause's save has 20 minutes and a live snapshot's has 10. A 6.1 GB environment build already takes about 9 min 45 s, so Docker's data must not push it past 20.
- **A builder is deleted as soon as its image is in the registry** (`awaitSnapshotImage`, `lego/backend/internal/sandbox/agent_build.go`). So the tag a reader waits for must appear once, with Docker's layer already in it.
- **[w9-routine/169](../169.md)** (a customer's own image starts Docker with no option) changes the same start-up path as t006. Whichever lands second reuses the first's hook.

The contract as it was built, with the marker's table, the archive's format and the bounds, is in [ADR104 D6](../../../../docs/ADR104-sandbox-render-parity.md#dockers-data-through-a-suspension-and-a-snapshot-w9-routinem1196) and [D4](../../../../docs/ADR104-sandbox-render-parity.md#d4--snapshots), and the save's order in [ADR042 D5](../../../../docs/ADR042-sandbox-cluster-substrate.md#d5--snapshot-semantics-v1-is-rootfs-only-memory-hibernation-is-a-watch-item).

### Decided while building it

- **A first save needs the marker too,** not only a later one. A sandbox whose image cannot restore (a customer's image that does not run as root, or an agent image from before t006) never gets a marker, so its data is not saved instead of being saved where nothing can read it.
- **The marker is `none`, `done` or `empty`,** so that a volume the customer emptied drops the old copy, while a sandbox that never had Docker's data takes the save's old path unchanged.
- **A customer's own image restores in execd's `bootstrap.sh`,** which every sandbox starts through, before the image's entrypoint. Commands and shells wait there (`sandboxdir.DockerWait`), and the first one hears of a failure, once.
- **The save's tag appears once:** the image goes up as `pending-<tag>` and gets its own tag with Docker's layer in it.
- **A save that cannot freeze the sandbox is refused** when it would archive Docker's data, because the files would change under the archiver.
- **The limits stay as they are:** 20 minutes for a suspension, 10 for a live snapshot. By the rates below, 40 GB of data that does not compress fits in the first. A live snapshot of more than about 25 GB may not fit in the second; it then reads `failed` with its reason, and the sandbox runs on.
- **A stale `docker.pid` stopped `dockerd` after a resume,** when the wrapper itself got the number in it, which the same commands give again. Every resumed sandbox could meet it, with or without this milestone. The wrapper and the restore both remove the file.

## Results on x86_64 (t007, 2026-12-25)

`scripts/sandbox-docker-save-check.sh` builds the controller, the committer, execd and the sandbox images from the checkout, and runs them in a throwaway kind cluster (Kubernetes 1.35.0) with the pool's own gVisor (`release-20261102.0-bex.1`), its `runsc-docker` flags and a Zot that asks for a password. It ran on GitHub's `ubuntu-latest` runners from a throwaway branch (`sandbox-runsc-docker.yml` run 51883503296), and before that on arm64. Everything passed with Docker 27, 28 and 29:

| Check | Where |
| --- | --- |
| An image that deletes and replaces files and a directory of its base, a container that did the same, and a Postgres volume of 100,000 rows are as they were after one suspension, and after three | the default image with Docker's own script; `docker:<version>-dind`, which has nothing of bex's; the agent image's Docker, as uid 10001 |
| A resumed sandbox that does not start Docker keeps the copy it has, and three saves leave one Docker layer | the same three (the custom image always restores) |
| A save whose archive passes a bound, one the registry does not take, and one stopped at its deadline: the sandbox runs on with its containers, and the saved images are as before | the default image |
| Symlinks to `/etc/shadow` and up past the root, a setuid file, foreign owners, mode 0, names with a newline and of 255 bytes, hard links and a 3 GB hole come back exactly, and the node and the layer hold only `/.bex/docker.tar.gz` | the default image |
| A sandbox made from a snapshot of a running one has the data of that moment; an emptied volume is saved empty | the default image |
| A sandbox without Docker's data, and one without the server's mark, are saved as before | the default image |

**Times for data that does not compress,** on a runner with 4 vCPUs and the registry on the same machine:

| Data | Archive | The whole suspension | Pull and start | Put back in the sandbox |
| --- | --- | --- | --- | --- |
| 1 GB | 3.3 s | 12 s | 10 s | 1 s |
| 4 GB | 14.0 s | 39 s | 36 s | 17 s |
| 6 GB (arm64, a busy computer) | 18.6 s | 51 s | 50 s | 38 s |

At those rates 40 GB takes about 6 minutes to save and 6 to pull. Production's registry is slower: 10 GiB took it 2 min 44 s ([ADR042 D5](../../../../docs/ADR042-sandbox-cluster-substrate.md#d5--snapshot-semantics-v1-is-rootfs-only-memory-hibernation-is-a-watch-item)), so about 10 minutes for 40 GB. Many small files cost more than their size: 46,134 entries (380 MB) took 1 to 5 s to archive and 18 s to put back.

**Not measured:** a volume near 40 GB. It needs about 200 GB of free disk, which neither this computer nor a GitHub runner has. `bash scripts/sandbox-docker-save-check.sh --measure 38` does it in under an hour on one Hetzner `cpx42` (8 vCPUs, 16 GB, 320 GB, x86_64), at about $0.12 an hour ([ADR105](../../../../docs/ADR105-agent-sandbox-hetzner-bare-metal.md)). It needs the user's go-ahead. Shipping does not wait for it: a save that fails leaves the sandbox running with its last good save.

**Known risk:** on one node a resumed sandbox's Docker data can stand four times (the pulled blob, the unpacked layer, the volume, and the next archive), so two sandboxes near 40 GB can fill a 320 GB node. A save stops at 18% free; a pull does not.

## The second push (2026-12-26)

- **The first push works on production** (pin `774949a27ce0`). In `bex-canary` a new sandbox has the restore program, its marker says `none`, and `/usr/bin/dockerd` links to the wrapper. A new agent session has the same program and link, and gets its marker when `dockerd` first starts. Both fixtures are deleted: `sbx-dcnuicg9uhjc73bt7cpg` and `ags-dcnuifg9uhjc73bt7cs0` (disposable), $0.01.
- **The order in which the parts roll does not matter.** The server that production runs today was given the new `sandbox-cluster.toml`: it loads the file and ignores `save_data`. Argo CD applies that file before the deploy brings the new images.
- **A fault in the rules of w38/m1064 came out of the check, and is fixed in a commit of its own.** A save's last step ends the container. When the Job's deadline struck during that step, the save counted as failed, and every file since the last good save was lost. The thaw Job then failed for five minutes, because `nerdctl inspect` says nothing of a container that has ended. Production had it too, with or without Docker's data, in the last tenths of a second before a save's 20 minutes are up. Now the committer leaves the container frozen when less than a minute is left, and the controller ends or thaws it once the Job's result is known ([ADR042 D5](../../../../docs/ADR042-sandbox-cluster-substrate.md#d5--snapshot-semantics-v1-is-rootfs-only-memory-hibernation-is-a-watch-item)). In 320 saves with a limit of 2 to 5 seconds, on x86_64 with and without Docker's data, 93 succeeded and 227 were cut off, and the file written just before each was there every time.
- **Changed by the review before the push:** a live snapshot's sandbox no longer stands still while the archive is hashed; a file whose time lies outside the years 1678 to 2262 keeps it; and the check has a workflow of its own, `sandbox-docker-save.yml`.

## Findings before building (2026-12-25)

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
