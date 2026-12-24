# w8-routine · m988 — A static site whose output holds a file the store cannot name goes live without it, and its deploy log names the file

**Worker:** worker8 **Goal:** a static site whose output holds a file whose name is not UTF-8, holds a line feed, or makes an object key past the store's 1,024 bytes goes live with every other file. Its deploy log names each file left out, one line each, instead of failing every deploy with "this is a platform fault, not a problem with your site". **Status:** blocked (t001, t002, t003, t006 and t007 done; t005 partly)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | The upload and the manifest leave out a file the store cannot name, by one rule, and the publish succeeds — **DONE** | 1h30m | — |
| [t002](done/t002.md) | The upload reports what it left out, and the operator records it on the release — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | bex-api writes one `==> Skipping …` line per file in the deploy's log, on every surface — **DONE** | 2h | t002 |
| [t004](t004.md) | Production walk: the note's repro goes live and names its file, and a control site logs no such line | 45m | t003 |
| [t005](t005.md) | Render parity | 30m | t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 15m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 40m | t005 |
| [t008](t008.md) | Closeout | 10m | t006, t007 |

Total: **8 tasks, about 7h20m**.

## Definition of done

1. A publish whose staged tree holds `caf\xe9-l1.txt`, `docs/\xff/x.html`, `a\nb.txt` and a file whose key passes 1,024 bytes, beside UTF-8 files, exits 0. The four are absent from the store and from the revision's manifest. The manifest is still written and lists every other file. A symlink is still skipped silently. A UTF-8 `café.txt` is still stored and listed. A FIFO still exits 2 as today (see Not tasked here). The test fails with t001 reverted.
2. The deploy of such a site reads `live`, and its log holds one `==> Skipping …` line for each file left out, naming the path with each byte that is not UTF-8 and each line feed written as `\xNN`. REST, GraphQL, MCP, `bex logs` and the dashboard show the same lines. A site with no such file shows none.
3. On production, in `bex-canary` with the bex CLI and the QA user: the note's repro on a disposable Free static site goes live, and its log names `caf\xe9-l1.txt`. `/caf%c3%a9.txt` serves the file, and a control site's deploy logs no skip line. The fixtures are deleted and answer `404`.
4. ADR029 § Paths the store cannot name says what the publish leaves out, by which rule, and where the deploy log says so.

## Progress (2026-12-23, `b0bd7df399`)

**Shipped in `b0bd7df399`: t001 to t003, t006 and t007.** t005's ADR work too. Definition of done points 1, 2 and 4 hold in code and tests. Point 3 waits for production's pin.

- **One rule.** `identity.StaticKeyFault` (`lego/operator/internal/identity/statickey.go`) decides it for the static server's `unstorableKey`, the upload and the variants step. `identity.StaticPathFault` leaves a directory out whole, as one entry ending in `/`, when the shortest key under it fails.
- **The publish goes live.** The upload sends nothing for such a file and exits 0. The variants step (`-prefix`, now required) leaves the same files out of the manifest it still writes, and writes no variant whose own key fails. A FIFO, socket, device or unreadable entry still exits 2, filed as [w8-routine/489](../../489.md).
- **The report.** On exit 0 the upload lists each file on `/dev/termination-log`: at most 64 files and 4,096 bytes, then `more N`. Each path has every byte that is not UTF-8 and every control character written `\xNN`, and a path past 256 bytes is cut in its middle. `publish.Ensure` reads it off the pod that stored the revision. The controller records `status.unpublishedFiles` for the release's generation, and a release that left nothing out clears it.
- **The log.** bex-api stamps the open row (`deploys.unpublished_files`, migration 0448) before it closes it. The log then writes one line per file right before `==> Your site is live 🎉`, the same on REST, GraphQL, MCP and the tail: `==> Skipping caf\xe9-l1.txt: its name is not UTF-8, so it cannot be published`, `… its name holds a line feed …`, `… its path is too long …`, `==> Skipping docs/\xff/ and everything in it: …`, `==> Skipping N more files that cannot be published`.
- **Rebased over w37/045 (`10f79e2b47`).** The variants step now runs beside the upload as the pod's first container. The pod still has three containers, so the upload's 4,096-byte share of the kubelet's 12 KiB stands (`TestTheUploadsReportFitsItsTerminationMessage`).
- **Not run here.** The Postgres store test ran in the ship gate's real-DB suite only.

**Next, once production's pin carries `b0bd7df399`:**

1. t004: the production walk in `bex-canary`.
2. t005 step 1: the five surfaces read on t004's deploy.
3. t008: closeout.

## Findings from triage (2026-12-23, `78ea7afe57`)

**The premise still holds on `origin/main` and on production's current pin, `c021b2d71208`, which rolled at 21:44Z.** Production now stores a site with bex's own uploader (w37/m1138, `f330631eb8`), not the `aws s3 sync` the note's root cause quotes. The failure takes a new shape:

- **A name that is not UTF-8.** `staticpublish.walk` leaves it out with `static-publish: skipped "…": the name is not UTF-8` on stderr (`lego/operator/internal/staticpublish/upload.go:127`). `upload` then exits 2, "the sync's own status for them" (`upload.go:57`, pinned by `TestUploadSkipsWhatTheSyncSkippedAndSaysSo`). The upload container writes no termination message. So `failedContainerDetail` closes the deploy with `upload: the site was built but could not be uploaded to the static-site store; this is a platform fault, not a problem with your site (exit 2)` (`lego/operator/internal/publish/publish.go:639`, `:665`). The variants step also drops the whole manifest for such a site (`Manifest.add`, `lego/operator/internal/staticserver/manifest.go:111`; `TestTheStepWritesNoManifestItCannotBeSureOf`). So every other file of the revision is served as one published before manifests.
- **A name holding a line feed.** The walk keeps it, and the uploader sends a `PutObject` for a key holding `\n`. Whether the store refuses it is unverified: the note saw the AWS CLI fail, not the Go SDK. If the store refuses, the upload exits 1 with the same platform-fault sentence. If it stores it, the object can never be served, because the static server never looks up a key holding a line feed (w8-routine/483, `unstorableKey`, `staticserver.go:1024`).
- **A key past 1,024 bytes.** The walk keeps it, the store refuses the key, and the upload exits 1 with the same sentence.

**Why the note's placement of the line does not work as written.** The note asks for the skip lines before `==> Uploading build...`, from the step that stages the site: `extract` for a native build, `clone` for a direct publish. Three facts stand against that:

- **No publish pod's output reaches a log.** The log shipper keeps only pods whose component is `build` or `predeploy` (`deploy/gitops/base/log-shipper.yaml:1111`). bex-api's build tail follows build and pre-deploy pods only. A direct publish has no build log at all: bex-api writes its `==> Cloning from` and `==> Checking out commit` lines from App status (`CloneLinesStatus`, w6/225).
- **Only the upload knows the exact key.** The key is `<workspace>/<app>/rev-N/<path>` (`Options.Prefix`). The build is tagged `gen-N` (`build.Options.Revision`, `lego/operator/internal/build/build.go:898`), so a check in the build step cannot judge the 1,024-byte rule exactly.
- **The staging steps cannot judge UTF-8.** `extract` runs the tenant's built image with its own `sh` and `cp`, and `clone` runs busybox in `alpine/git`. The variants and upload steps run bex's Go in bex's image, and both walk the same tree.

So the milestone keeps the note's intent with one rule and one channel:

- The upload and the variants step apply one predicate. The manifest therefore lists exactly what was stored (t001).
- The upload names what it left out in its termination message, and the operator records it on the release (t002).
- bex-api writes the lines at the publish's end, before `==> Your site is live 🎉`, for native builds and direct publishes alike (t003). This is the same path that w6/223's lost-access notice took for direct publishes (`f84feafadd`: a CRD field, a deploy-row column, the narration).

**Choice the worker makes, and reports under `decisions:`:** the lines' place (at the publish's end rather than before `==> Uploading build...`) and their wording. Render's own answer to such a publish is not measured: no Render account is available (w32/039, w10/002). The parity-sufficient part does not depend on it. Everything a Render visitor could reach is still published, because Render answers a path that is not UTF-8 with an empty `200` before any rule (w8-routine/483). If a later capture shows Render failing such a deploy instead, the variant is to fail it as the tenant's source (`userSourceExit`, `publish.go:579`) with the same per-file sentence, never the platform-fault wording.

**Not tasked here.**

- A FIFO, socket or device in the output also makes the upload exit 2 and fails the deploy with the platform-fault sentence (`walk`'s "not a regular file"). That is the same misattribution with another cause. t005 files it as its own item if it still holds.
- The `aws s3 sync` uploader that `PublishJob` keeps for an empty `HelperImage` (`publish.go:840`). Production always resolves the manager's own image (`backupHelperImage`, `lego/operator/cmd/manager/main.go:758`). Without it, Key Value backup encryption fails closed too.
- A rollback restores a retained publication from the store (`restorePod`), which never held such a file, so it is unaffected.

## Source + Goal linkage

- **Source:** promoted from [w8-routine/484](../done/484.md) on 2026-12-23 by `/loopx w8-routine`. Routine `cli-qa` sweep aa03 found it on 2026-12-22 (pin `882ad4b76eee`, `bex-canary`, the QA user).
- **Goal linkage:** pillar 1 and Render parity first ([ADR008](../../../docs/ADR008-vision.md#render-parity-first)), and [ADR029](../../../docs/ADR029-static-sites.md). A static site's deploy must not fail every time over one file name that no visitor could reach anyway. It must not blame the platform for a cause in the site's own output either.
- **Expected outcome:** such a site goes live on its next deploy, and its log tells the user which file was left out and why, so they rename one file instead of retrying or opening a ticket. Its revision keeps a manifest, so its misses stop costing store requests.
- **Why now:** major severity. Every static site in every workspace is exposed, native builds and direct publishes alike. Its server-side sibling, w8-routine/483, shipped in `2421511196` and waits for the pin. The fix spans the operator's two helper steps, a CRD field, a bex-api migration and the log narration on every surface, which is more than one sitting.
- **Render parity included:** t003 adds lines to the deploy log that REST, GraphQL, MCP, `bex logs` and the dashboard all read. t005 checks the surfaces against each other and records what Render publishes.
