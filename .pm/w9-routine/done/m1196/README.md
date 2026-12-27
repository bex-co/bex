# w9-routine · m1196 — Docker's images, containers and volumes are kept when a sandbox is suspended, and in its snapshots

**Worker:** worker9 **Goal:** a customer who builds an image or fills a Compose database in a sandbox finds both again after a suspension, after a restore from a filesystem snapshot, and in the next agent session of a repository whose setup commands pulled the image. The save adds Docker's data to the saved image as one more layer, and bex puts it back inside the sandbox before `dockerd` starts. **Status:** done (2026-12-27). Production keeps Docker's data since 2026-12-26 22:38Z, and bills each suspension for its own image since 2026-12-27

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The design record: ADR104 D4 and D6 and ADR042 D5 say how Docker's data is saved, restored, bounded and billed — **DONE** | 45m | — |
| [t002](done/t002.md) | The committer writes Docker's data into one archive, follows no link and stays within its bounds — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | The committer adds the archive to the saved image as one layer, and replaces the earlier one — **DONE** | 1h30m | t002 |
| [t004](done/t004.md) | The controller gives the save Job Docker's volume, read-only, and only for a sandbox that can restore it — **DONE** | 1h | t001 |
| [t005](done/t005.md) | A helper restores Docker's data inside the sandbox, and says when it cannot — **DONE** | 1h30m | t001 |
| [t006](done/t006.md) | `dockerd` waits for the restore in the default image, the agent image and an image without bex's wrapper — **DONE** | 1h | t005 |
| [t007](done/t007.md) | The whole path passes locally on x86_64: hostile content, replaced directories, a failed save, and a volume near 40 GB inside the time limits — **DONE** | 2h | t003, t004, t006 |
| [t008](done/t008.md) | Ship it in two steps, the restore first — **DONE** | 45m | t007 |
| [t009](done/t009.md) | Production walk: suspend and resume, a filesystem snapshot, and an environment's setup commands — **DONE** | 1h | t008 |
| [t010](done/t010.md) | Render parity — **DONE** | 45m | t009 |
| [t011](done/t011.md) | Simplify — **DONE** | 20m | t010 |
| [t012](done/t012.md) | Test coverage — **DONE** | 45m | t010 |
| [t013](done/t013.md) | Closeout — **DONE** | 15m | t011, t012 |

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
- **[w9-routine/169](../../done/169.md)** (a customer's own image starts Docker with no option) changes the same start-up path as t006. Whichever lands second reuses the first's hook.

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

**Not measured:** a volume near 40 GB. It needs about 200 GB of free disk, which neither this computer nor a GitHub runner has. `bash scripts/sandbox-docker-save-check.sh --measure 38` does it in under an hour on one Hetzner `cpx42` (8 vCPUs, 16 GB, 320 GB, x86_64), at about $0.12 an hour ([ADR105](../../../../docs/ADR105-agent-sandbox-hetzner-bare-metal.md)). It needs the user's go-ahead, so [w9-routine/181](../../blocked/181.md) holds it, and neither shipping nor closing this milestone waited for it: a save that fails leaves the sandbox running with its last good save.

**Known risk:** on one node a resumed sandbox's Docker data can stand four times (the pulled blob, the unpacked layer, the volume, and the next archive), so two sandboxes near 40 GB can fill a 320 GB node. A save stops at 18% free; a pull does not.

## The second push (2026-12-26)

- **The first push works on production** (pin `774949a27ce0`). In `bex-canary` a new sandbox has the restore program, its marker says `none`, and `/usr/bin/dockerd` links to the wrapper. A new agent session has the same program and link, and gets its marker when `dockerd` first starts. Both fixtures are deleted: `sbx-dcnuicg9uhjc73bt7cpg` and `ags-dcnuifg9uhjc73bt7cs0` (disposable), $0.01.
- **The order in which the parts roll does not matter.** The server that production runs today was given the new `sandbox-cluster.toml`: it loads the file and ignores `save_data`. Argo CD applies that file before the deploy brings the new images.
- **A fault in the rules of w38/m1064 came out of the check, and is fixed in a commit of its own.** A save's last step ends the container. When the Job's deadline struck during that step, the save counted as failed, and every file since the last good save was lost. The thaw Job then failed for five minutes, because `nerdctl inspect` says nothing of a container that has ended. Production had it too, with or without Docker's data, in the last tenths of a second before a save's 20 minutes are up. Now the committer leaves the container frozen when less than a minute is left, and the controller ends or thaws it once the Job's result is known ([ADR042 D5](../../../../docs/ADR042-sandbox-cluster-substrate.md#d5--snapshot-semantics-v1-is-rootfs-only-memory-hibernation-is-a-watch-item)). In 320 saves with a limit of 2 to 5 seconds, on x86_64 with and without Docker's data, 93 succeeded and 227 were cut off, and the file written just before each was there every time.
- **Changed by the review before the push:** a live snapshot's sandbox no longer stands still while the archive is hashed; a file whose time lies outside the years 1678 to 2262 keeps it; and the check has a workflow of its own, `sandbox-docker-save.yml`.

## On production (2026-12-26)

**The gate cleared (record of `/pm unblock`, 2026-12-26).** Production's pin `2cf598e69a2b` carries `f6aa81d3f5` and `80f46e4a2b`. Its server, controllers and bex-api started between 22:35:56Z and 22:38:47Z. New sandboxes' Pods have the mark `bex.co/docker-data: save`. No node was rolled, and gVisor, admission and Pod Security are as they were.

**The walk** ([t009](done/t009.md)) ran in `bex-canary` on that pin, with Render's own CLI unmodified where it has the command:

| What | Result |
| --- | --- |
| A sandbox with no options: Docker 29.10.2 by its own script, a built image, `postgres:17` by Compose with a row (521 MB in 12,622 entries) | `suspend --wait` 3.5 s; the save 28.7 s, 3.1 s of it the archive, into a layer of 201 MB. A resume asked for at once took 33.8 s, because it waits for the save |
| After the resume | The archive is there and the marker is not; `dockerd` is up after 11 s with the marker `done`; the images are the same by id; the replaced directory holds the new file alone; the row reads back |
| A second row and a second suspension | Both rows. The save took 5.4 s and the resume 10.4 s |
| A resume without `dockerd`, and another suspension | Everything is there. That save kept the earlier copy, in 1.8 s |
| A filesystem snapshot while the app ran | 12.2 s with `--wait`. The source answered throughout, and the sandbox made from the snapshot has the images and both rows |
| An environment whose setup command is `docker pull hello-world`, in workspace `bex` | Both sessions listed the image before any pull and ran it with `--pull=never` |
| An agent session with three turns | The later turns had the images, the container and the volume of the turn before |
| The bill | The snapshot's 485,773,987 bytes and the first suspension's 486,186,931 are their manifests' sums, Docker's layer included. **From the second suspension on, the bill was the size of the one before:** see Drift |

**The hour after the roll** ([t008](done/t008.md#the-hour-after-the-roll-2026-12-26) has the table). The two saves of other sandboxes that ran to their end took 88 and 114 s, inside the day before's range (p50 46 and 67 s, p90 156 and 281 s). Two more ended because their sandbox was deleted meanwhile. **Two saves cannot show a small slowdown.** What the change adds can be measured directly, though: the look at an unused Docker volume takes under 1 ms, and a save starts 0.68 s after it is asked for, as before (p50 of 70 saves before and of 25 after). Neither alert fired.

**A sandbox without Docker** did nine suspensions and resumes: 2.2 to 3.9 s to suspend, and 3.1 to 4.8 s to resume once the save was done. Before the push it was 4 s and 4 s.

**The sandbox kept from before the push** has its file, after the resume and after two more suspensions, and Docker starts empty in it, as expected.

**Cost:** three agent sessions $0.022, and 32 minutes of `1c-2g` sandboxes and one environment build, under $0.10 at list price. **Every fixture is gone:** `sbx-dco4a7t9mhnc739uh0jg`, `sbx-dco4a859mhnc739uh0kg`, `sbx-dco4cjd9mhnc739uh2eg`, `sbx-dco4fnl8pe5c73bdm790` and the kept `sbx-dcnvmj1o9n1c73bp98vg` are terminated; `snp-dco4cbt8pe5c73bdm4k0`, `ags-dco4fdd8pe5c73bdm6v0`, `ags-dco4fdd9mhnc739uh4k0`, `ags-dco4khd9mhnc739uh5q0` and the repository `bex-co/qa-m1196-docker-env` answer `404`; the environment is deleted (all disposable).

### The bill of a later suspension (2026-12-27)

**The gate cleared (record of `/pm unblock`, 2026-12-27).** Production's pin `0b50592a0e70` carries `99040f7ba6` and `afec7a2101`, and both bex-api pods run that pin's image since 19:12Z. No gate was left, so [t013](done/t013.md) ran its check. One sandbox in `bex-canary` with no options was suspended three times, with new data that does not compress before each:

| Suspension | Data added | Its own image | Billed |
| --- | --- | --- | --- |
| first | 30 MB | `snap-gen3`, 146,276,819 bytes | 146,276,819 |
| second | 60 MB | `snap-gen8`, 206,555,137 bytes | 206,555,137 |
| third | 2 GB | `snap-gen13`, 2,207,425,494 bytes | 2,207,425,494 |

- **The third is the one that shows the fix.** The second's image was in the registry before the meter first looked, so the old code would have billed it right too. The third's took over a minute to arrive. Meanwhile `snap-gen8` was the newest image, and the open row stayed without a size through at least two of the meter's polls instead of taking that one's. It had its size within 20 s of `snap-gen13`'s arrival.
- **The time adds up.** The three periods of 16, 160 and 140 s make 344 GB-seconds, which is what `usage_hourly` holds.
- **Nothing is left.** `sbx-dcopptbmprnc73bbubog` (disposable) lived 6 minutes as a `1c-2g`, under $0.01 at list price. It is terminated, and its three images were deleted within 20 s.

### Drift

- **A sandbox suspended a second time was billed for its earlier image** (found by the walk, fixed in `99040f7ba6`). A suspended sandbox reads `suspended` as soon as it is frozen ([w3-routine/m807](../../../w3-routine/done/m807/README.md)), while its image is still uploading. The meter then read the newest image there was, the one before, and it reads a size once. It hit every sandbox, with or without Docker, by too much or too little. Now an image committed before the sandbox last ran is waited out ([ADR023](../../../../docs/ADR023-usage-metering.md#sandbox-snapshot-storage-w22m313-adr104-d8)). [Checked on production on 2026-12-27](#the-bill-of-a-later-suspension-2026-12-27).
- **None other.** Render's pages on creating, files, limits, snapshots, lifecycle and pricing, and render.com/sandboxes, read again on 2026-12-26, except Docker's data nowhere, and Devin's Template library keeps a pulled image as bex does. That the containers are stopped after a resume is the memory and processes difference ([w2/m322](../../../w2/blocked/m322/README.md)).
- **No new field.** REST, GraphQL, MCP, the CLI and the dashboard reach one `Suspend` and one `CreateSnapshot` (`lego/backend/internal/sandbox`), as the idle pause and agent sessions do. What a save does with Docker's volume is decided from the Pod alone.

## What `/simplify` changed (t011, 2026-12-26)

Three reviews (reuse, quality, efficiency) read the committer, the controller patch, the restore program, the wrappers, the check and the billing fix.

- **A real fault in the check:** where `scripts/sandbox-docker-save-check.sh` asserts that an image has no Docker layer, a registry that could not be read passed. Now it fails.
- **A real fault in the billing fix:** an image still uploading did not restart the count of failed reads in a row, so failures with uploads between them ended a round early. Billing was only later by it.
- bex-api's two readers of an image's manifest share one type, and one stale comment and one misplaced comment are corrected.
- **Left alone, because each changes an image that the walk has just proven, for no change a customer sees:** a shorter `replaceDockerLayer`, one place for the pending tag, a mutex that guards nothing, and fewer system calls for each restored file. The one with a gain is to upload Docker's layer beside the root filesystem's: a resume asked for right after a suspension would wait some seconds less. Take them with the next real change to the committer.

## Which test holds which behavior (t012, 2026-12-26)

Each change below was made to a copy of the code, on Linux as root, and the named test failed. 54 changes, none survived. The committer's and the controller's tests run in `opensandbox-controller-test.yml`, the others in `backend-test.yml` and with the sandbox image.

| Behavior | The change that breaks it | Test that fails |
| --- | --- | --- |
| No link leads out of the volume | open without `O_NOFOLLOW` | `TestDockerArchiveNeverLeavesTheVolume` |
| Nor does a directory swapped for one | do not compare the reopened entry | `TestDockerArchiveOpensOnlyWhatItLookedAt` |
| A hard link is recorded inside the archive only, and a file with another name outside is kept | store a second copy; leave the file out | `TestDockerArchiveKeepsWhatDockerWrites`, `TestDockerArchiveNeverLeavesTheVolume` |
| No device but the 0:0 marker | store any character device; store a block device | `TestDockerArchiveLeavesOutWhatIsNotAFile` |
| The layer holds two entries with fixed names, owners and modes | another mode | `TestDockerLayerIsOneFixedDirectoryAndFile` |
| Holes cost nothing, and bytes, entries, depth and paths are bounded | read the holes; drop each bound | `TestDockerArchiveSkipsHoles`, `TestDockerArchiveStopsAtEachBound` |
| The node keeps its free disk | drop the look at it | `TestDockerLayerLeavesTheNodeItsDisk` |
| Hostile content cannot leave the sandbox's volume in a restore | allow `..`, bex's own names, a link that climbs, a device, an archive cut short | `TestRestoreRefusesAnArchiveNoSaveWrites` |
| Restored data is saved, and drops the earlier layer | keep the earlier layer; stack them | `TestDockerSaveTable`, `TestDockerLayersReplaceEachOther` |
| A volume without the marker keeps the earlier layer | archive it all the same | `TestDockerSaveTable` |
| An emptied volume drops it, and one that never had data adds nothing | swap the two | `TestDockerSaveTable` |
| The tag appears once, with Docker's layer in it | push under the save's own tag | `TestDockerSaveTable`, `TestDockerLayersReplaceEachOther` |
| The save Job reads one volume, read-only, and only of a Pod with the mark | mount it writable; ignore the mark; mount any `emptyDir`; no `DAC_READ_SEARCH` | `TestCommitJobReadsOneDockerVolume`, `TestCommitJobLeavesEveryOtherVolumeAlone` |
| Two callers get one restore | no lock; no second look at the marker | `TestTwoRestoresAreOne` |
| A restore that was stopped can be repeated | keep half an archive; unpack a whole one again | `TestRestoreStartsAgainAfterAStop` |
| Other data is never overwritten, emptied data never comes back, and the marker comes last | drop each check; write the marker first | `TestRestoreLeavesOtherDataAlone`, `TestAnEmptiedVolumeStaysEmpty`, `TestRestoreStartsAgainAfterAStop` |
| `dockerd` waits for the restore, and does not start over a failed one | do not wait; ignore the failure; keep a stale pid file | `deploy/sandbox-base/check.sh` |
| In a customer's own image a command waits | do not call the restore | `TestDockerWait` |
| A failed archive, or a sandbox that did not freeze, is a failed save that leaves the sandbox running and its last save as it was | ignore the failure; archive without the freeze; run on before the volume is read | `TestDockerSaveThatFailsLeavesTheSandboxAndItsLastSave`, `TestDockerDataIsReadWhileTheSandboxIsFrozen` |
| A bill is never an earlier suspension's image | five changes to the rule and its query, and one to the count of failures | `TestRegistrySizerWaitsForThisSuspensionsImage`, `TestMeterWaitsForImagesStillUploading`, `TestClaimUnsizedSandboxStorageSaysWhenTheSandboxLastRanPG` |

**Added here:** the tests now spell out the names that separately built programs share (the variable, the marker, the pending tag and the Pod's mark), and the GitOps check `scripts/gitops-checks/docker-save-limits-follow-their-sources.sh` compares the committer's two copied limits with their sources.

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
