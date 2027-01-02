# w37 · m1142 — Dependabot's critical and high alerts close, and the three red group updates land

**Worker:** worker37 **Goal:** no shipped critical or high advisory stays open, Dependabot's three group updates are on `main`, and every tree with an alert gets its next security PR. **Status:** done (2027-01-02)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Triage the 117 open alerts by what bex ships — **DONE** | 1h | — |
| [t002](done/t002.md) | Land the dashboard group (#575): a storage mock jsdom 30 accepts, and its lint — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Land the Go group (#588): find the update that breaks unit, integration, lint, govulncheck and the broker matrix — **DONE** | 1h30m | t001 |
| [t004](done/t004.md) | Land the Actions group (#572): review the five upstream diffs and update `expected_actions` — **DONE** | 30m | — |
| [t005](done/t005.md) | Bump the trees Dependabot does not watch, and add them to `.github/dependabot.yml` — **DONE** | 1h30m | t001 |
| [t006](done/t006.md) | Name a live owner in `.github/dependabot.yml` — **DONE** | 15m | t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 30m | t006 |
| [t010](done/t010.md) | `tools/eas` resolves tar 8, so the four tar highs close by a fix — **DONE** | 30m | t008 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008, t010 |

Total: **10 tasks, about 7h10m**.

## Definition of done

1. No critical or high Dependabot alert is open, except each dismissed with the user's OK and a not-applicable reason recorded in `## Triage`.
2. #575, #588 and #572 are merged or superseded on `main`, with `main` green.
3. Every manifest that had an alert is listed in `.github/dependabot.yml`.
4. The native-base image is rebuilt with the updated tools and passes its qualification.
5. `.github/dependabot.yml` names a live owner for the PRs it produces.

## Triage

Read 2026-12-23 with `gh api repos/bex-co/bex/dependabot/alerts?state=open`: 117 open (6 critical, 58 high, 42 moderate, 11 low). **Class:** _shipped_ runs in a runtime image, a plugin on users' machines, the mobile app's bundle or the dashboard's production bundle; _dev_ runs only in development, CI or the release job; _n/a_ cannot apply as published. **After** is what the lockfiles of this milestone's commits resolve, checked against each alert's vulnerable range.

| Tree | Package | Alerts (c/h/m/l) | Class and reason | Clears it | After |
| --- | --- | --- | --- | --- | --- |
| `dashboard` | vite | #670 c | dev: the Vite dev server; production serves the built bundle | t002 | vite 8.x ≥ 8.1.7, closed |
| `dashboard` | parse5 | #679 h | shipped: `hast-util-raw` in the transcript Markdown renderer | t002 | 8.1.1, closed |
| `dashboard` | semver 6, minimatch | #672 m, #587 m | dev: Babel and lint tooling | t002 | closed |
| `deploy/native-base` | cross-spawn | #581 c, #649 h, #654 h | n/a: Windows-only, and the image is Linux; webpack-cli's | t005 | 7.1.2, closed |
| `deploy/native-base` | terser | #604 m | shipped: Webpack's minimizer in every native build | t005 | 5.51.4, closed |
| `plugins/pi/bex` | cross-spawn | #631 c, #652 h, #657 h | shipped: pi-mcp-adapter's MCP client runs on users' machines, Windows included (`pi install` resolves `^7.0.6` afresh, so users already get 7.1.x) | t005 | 7.1.2, closed |
| `plugins/pi/bex` | minimatch, vitest, @vitest/mocker | #632 h, #634 m, #629 m, #628 m, #630 m | dev: the Pi host the tests load, and the test runner | t005 | 11.0.22, 4.1.12, closed |
| `plugins/opencode/bex` | cross-spawn, toml, effect, vitest, @vitest/mocker | #648 c, #651 h, #656 h, #643 h, #644 h, #647 h, #646 m, #640 m, #639 m, #641 m | dev: every dependency is a devDependency; OpenCode supplies `@opencode-ai/plugin` at run time | t005 | 7.1.2, 5.0.1, 4.0.0-beta.103, 4.1.12, closed |
| `mobile` | cross-spawn, ws, terser, semver, node-forge | #582 c, #650 h, #655 h, #606 h, #607 h, #608 m, #673 m, #677 m, #609 l | dev: Expo CLI, Metro and React Native's dev middleware; the app's WebSocket is native and Metro's minifier runs at bundle time | t005 | 7.1.2, 7.5.16 and 8.23.4, 5.51.4, 6.3.2 and 7.8.6, 1.4.5, closed |
| `mobile` | domutils, css-what | #686 h, #687 h, #682–#685 m, #667–#669 m | n/a: in the bundle through react-native-svg's css-select, but the app draws only `Svg`, `Path`, `Circle`, `G`, `Line`, `Rect` and `Text` and never calls `SvgXml`, `SvgCss` or `SvgUri`, the only callers of the XML and CSS parsers. The fix is domutils 4 and css-what 8 (ESM-only, domhandler 6), which css-select 5 does not accept | — | dismissed 2026-12-25 as not used |
| `mobile` | plist | #680 h | dev: Expo prebuild's Xcode project tooling (`xcode` → `simple-plist`), reading the repository's own plists. The fix is plist 5, ESM-only, which `simple-plist` (`^3.0.5`) does not accept | — | withdrawn by GitHub on 2026-12-23 |
| `mobile` | minimatch 10 | #605 m | dev: Expo and Metro tooling; the fix is minimatch 11, a major its parents do not accept | — | open (moderate) |
| `tools/eas` | cross-spawn, joi, minimatch 5, nanoid, node-forge, ws, semver, ajv, yaml | #583 c, #653 h, #658 h, #551 h, #566 h, #543 m, #553 m, #549 l, #550 l, #538–#540 h, #546–#548 h, 22 node-forge (#554–#576, #610, #613), #612 h, #674 m, #675 m, #537 m, #541 m | dev: the release job's eas-cli, on a Linux runner, archiving this repository and talking to Expo's servers. eas-cli pins its dependencies exactly, so `package.json` `overrides` lift each to its security release in the same major; eas-cli 24.11.0 → 24.14.0 (#221) | t005 | closed |
| `tools/eas` | tar | #545 h, #620 h | dev, as above | t005 | 7.5.24, closed |
| `tools/eas` | tar | #614–#619 h, #621–#623 h, #625–#627 h, #637 h, #638 h, #662 h, #665 h, #666 h, #624 m | dev: the fixes are only in tar 8, which no eas-cli asks for: 28.5.0 still pins tar 7.5.22. (Corrected 2027-01-02: tar 8 keeps `create`, `list`, `extract` and `onWriteEntry`, so an override can lift it.) The release job (`eas build --platform all`, store profiles only, none for a simulator) only creates the project archive (`tar.create`). eas-cli extracts with tar only to run a simulator build, from Expo's own artifact, and then only after the system `tar` fails (`utils/download.js`) | t010 | highs dismissed 2026-12-25 as not used; 8.2.5 is past every range, #624's too |
| `tools/eas` | tar | #689–#692 h, opened 2026-12-24 | dev, as above: each is on the extraction side (`UnpackSync`, async extraction, symlink targets, a zstd header), and its range starts at 7.5.22, so the lift from 7.5.19 to 7.5.24 brought it in. No tar 7 after 7.5.24 exists, and each fix is in tar 8 | t010 | 8.2.5, out of range |
| `tools/eas` | plist | #681 h | dev: as for `mobile`, on the repository's own plists | — | withdrawn by GitHub on 2026-12-23 |
| `tools/eas` | glob, minimatch 9/10, uuid 7/8, ts-deepmerge, diff | #578 m, #580 m, #567 m, #611 m, #542 m, #544 m, #536 l | dev: each fix is a major its eas-cli parent does not accept | — | open (moderate and low) |
| `scripts/seccomp-render-v1` | containerd | #535 h | n/a: the generator calls only `contrib/seccomp.DefaultProfile`; the advisory is the containerd daemon's image handling, which it never runs. v2.3.7 also rewrites the generated profile's `socket(2)` rules, so containerd moves only with a reviewed regeneration (go.mod comment, and a Dependabot `ignore`) | — | dismissed 2026-12-25 as not used |

After this milestone's commits: 79 of the 117 close and 38 stay open, none critical: 22 high (tar 17, plist 2, domutils 2, containerd 1), 15 moderate and 1 low. By the end of the day GitHub had withdrawn the plist advisory (#680, #681) and #550, and opened #688 (joi, low, which the joi override clears): 20 open highs are left, each a dismissal for the user to approve ([`.github/dependabot.yml`](../../../../.github/dependabot.yml): dismissing is the maintainer's call).

## Action review (t004)

Each of #572's five bumps, diffed upstream between the pinned SHAs (`gh api repos/<action>/compare/<old>...<new>`): no new permission, and no network host beyond the one the action already used.

- `actions/setup-go` v7.0.0 → v7.1.0: new outputs (`GOPATH`, `GOROOT`, `GOCACHE` and the rest of `go env`) and `go-download-base-url`; still `node24`. Every use pins `go-version` or `go-version-file`.
- `azure/setup-helm` v5.0.1 → v5.1.0: `version-file`, checksum verification against `get.helm.sh`'s `.sha256` (default `auto`), retries and a fallback base URL (default empty); the built-in fallback moves to Helm 4.3.1, which is used only for `version: latest`. All seven uses pin `v3.19.0`.
- `sigstore/cosign-installer` v4.1.2 → v4.1.3: bootstrap cosign v3.1.4 with its new checksums, curl retries; the bootstrap binary verifies the requested release by its signature as before. Five of its 14 uses already pin `cosign-release: v3.1.4`; the nine that take the default move from cosign 3.0.6 to 3.1.4. packgen's CI example (`lego/cli/internal/skills/packgen/packgen.go`), pinned as `cli-release.yml` pins it, moves with it.
- `docker/login-action` v4.6.0 → v4.8.0: registry-host parsing for the Buildx config directory, Docker Hub OIDC logging and token lifetime; every bex use logs in to `ghcr.io` with `GITHUB_TOKEN`.
- `oras-project/setup-oras` v2.0.2 → v2.0.4: a `token` input, defaulting to the job's `GITHUB_TOKEN`, sent only when the download host is `github.com` and masked; the default ORAS moves to 1.4.0. All five uses pin `version: 1.3.1`.

## Outcome (2026-12-23)

- **Shipped:** the five action bumps (#572), the dashboard group (#575) and the Go group (#592, which superseded #588), each superseding its PR, with the holds below; eas-cli 24.14.0 (#221); in-major security releases in `mobile`, `tools/eas`, both plugins and `deploy/native-base`; six new Dependabot entries and a live owner in `.github/dependabot.yml`. 79 of the 117 alerts close once GitHub rescans `main`; no critical stays open.
- **Held, each with its reason where it is pinned and a Dependabot `ignore`:** go-sdk v1.8.0 (w37/047), `@ory/elements-react` 1.2.1 (w37/048), `cronstrue` 2.50.0, `fuzzysort` 3.1.0, `react-intl` 7.1.13, and the seccomp generator's containerd v2.3.6.
- **Waiting for the user** (`/unblock w37`):
  1. OK to dismiss the 20 open highs `## Triage` marks dismissable: tar ×17 in `tools/eas`, domutils ×2 in `mobile`, containerd in `scripts/seccomp-render-v1` (definition of done 1).
  2. Whether a scheduled Dependabot triage routine row is wanted (t006).
- **Then:** t005 reads `native-common-image.yml`'s run on the push that carries `deploy/native-base/package-lock.json` (definition of done 4), and t009 closes the milestone. The open moderate and low alerts (15 and 1) need majors upstream has not shipped; definition of done 1 does not cover them.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality and performance improvement for w37`, 2026-12-23, item 2, filed with `/pm them to w37`.
- **Evidence** (2026-12-23, `gh api repos/bex-co/bex/dependabot/alerts`, `gh pr checks`):
  - 117 open alerts: 6 critical, 58 high, 42 medium, 11 low. The oldest critical (`cross-spawn`) opened 2026-12-01, Vite's dev-server one (#670) 2026-12-17.
  - All three group PRs opened 2026-12-22 are red: #575 (dashboard, 58 updates, jsdom 30 breaks `dashboard/src/test/setup.ts:374`), #588 (Go, 17 updates, 7 checks fail), #572 (Actions, 5 updates, `scripts/github-actions-validate.sh`).
  - Five trees with alerts are not in `.github/dependabot.yml`, and its triage owner, [w1/006](../../../w1/done/006.md), is closed.
- **Goal linkage:** the supply chain of code bex ships: the native-base image every native build runs, the plugins users install, the mobile app and the dashboard bundle ([w7/m65](../../../w7/done/m65/README.md) set up the lanes; [w1/m39](../../../w1/done/m39/README.md) last cleared a spike).
- **Expected outcome:** the alert list holds only what has just been published, and each tree gets a PR when an advisory lands.
- **Why now:** Dependabot's quarterly batch opens on 2027-01-01 on top of three red PRs, and nobody owns them.
- **Render parity omitted:** dependency versions and tests only, with no REST, GraphQL, MCP or dashboard behavior change.
- **Decision state:** dismissing an alert and adding a triage routine wait for the user (t005, t006). If the user wants to review the action bumps themselves, t004 waits for them.

## 解阻记录 2026-12-25（用户决定，`/unblock w37` D2、D7）

- **涉及：** w37/m1142/t005、w37/m1142/t006、w37/m1142/t009。**来源：** 用户决定。**核查版本：** `origin/main` `563c16e43b`。
- **D2 采用：** 同意在 GitHub dismiss § Triage 标为可 dismiss 的 20 条 high：tar ×17（`tools/eas`，修复只在 tar 8，而任何 eas-cli 版本都不用 tar 8）、domutils ×2（`mobile`，经 react-native-svg 引入，应用从不调用相关的 XML/CSS 解析器）、containerd ×1（`scripts/seccomp-render-v1`，生成器从不运行公告所涉代码）。每条按情况选 GitHub 的「vulnerable code is not actually used」或「no bandwidth to fix / no fix available」类理由，并在备注里写上面这句依据。上游出现这些工具能用的修复时，Dependabot 会重新打开它们。这些都不是 bex 客户或其托管服务能触及的代码。
- **D7 采用：** 不加定时 Dependabot 分诊 routine。用户接受的取舍：没有东西定期去查，告警可能再次积攒，直到有人顺手处理；`.github/dependabot.yml` 的 Owner 注释照现状写明责任人即可（w37/m1142/t006 无需再问用户）。
- **剩余条件：** 无。
- **worker 下一步与验收：** dismiss 这 20 条后，`gh api` 读到的 open critical/high 中不再有它们；w37/m1142/t005 读 `native-common-image.yml` 在带 `deploy/native-base/package-lock.json` 的那次 push 上的运行结果；w37/m1142/t006 确认 Owner 注释；然后 w37/m1142/t009 收尾。

## Outcome (2026-12-25)

- **Dismissed with the user's OK (D2):** the 20 highs `## Triage` marks dismissable, re-read with `gh api` first and each still open with no fix its parent accepts: no tar 7 after 7.5.24 (eas-cli 28.5.0 still pins 7.5.22), react-native-svg 15.16.2 still takes css-select `^5.1.0` (domutils `^3`), and containerd's fix is still v2.3.7's profile rewrite. Each is dismissed as `not_used`, with its triage reason and the user's OK as the comment: tar #614–#619, #621–#623, #625–#627, #637, #638, #662, #665, #666; domutils #686, #687; containerd #535.
- **Definition of done 2–5 hold:** the three group PRs are closed as superseded and `main` is green; every manifest with an alert has a Dependabot entry; `native-common-image.yml` run 51481224088 qualified the image built from the new native-base lock; the Owner comment names the maintainer, and no triage routine is added (D7).
- **Definition of done 1 does not:** GitHub opened four more tar highs in `tools/eas` on 2026-12-24 (#689–#692, `## Triage`'s last tar row), after the triage the user approved. They share the 17's reason, but the user's OK covered only the 20, so they wait for theirs (`/unblock w37`). Open after this: those 4 highs, 15 moderate and 1 low, none critical.
- **Next:** with the user's OK, dismiss #689–#692 as the 17 were, re-read the open critical and high alerts, then w37/m1142/t009 closes the milestone.

## 解阻记录 2027-01-02（复核证据，`/unblock w37` D3）

- **涉及：** w37/m1142/t009，新增 w37/m1142/t010。**来源：** 用户被问到是否忽略 #689–#692 时，反问「为啥不fix 这些高危呢」；复核证据表明可以修，所以改为修复，不再请用户同意忽略。用户没有同意忽略这 4 条。**核查版本：** `origin/main` `c20b55818c`。
- **§ Triage 里 tar 两行的理由已过时。** 它说 tar 8 是「a rewritten API (promises and web streams, no `onWriteEntry`)」。tar 8.2.5 有 `onWriteEntry`，也保留了 CommonJS 入口和 `create`、`list`、`extract`。
- **证据（2027-01-02，临时目录，未改仓库）：** 用 `tools/eas` 的 `package.json` 和锁文件装了两份 eas-cli 24.14.0，一份原样（tar 7.5.24），一份只把 override 换成 `^8.2.5`，都用 `--ignore-scripts`。
  - `npm ls tar` 显示唯一的 tar 是 `8.2.5 overridden`；`eas --version` 能启动。
  - 两份都跑了 eas-cli 自己的 `makeProjectTarballAsync` 和生成元数据的函数（`build/build/utils/repository.js`）：归档大小、11 个条目、权限、解包后的内容哈希和元数据文件数全部一致。
  - 另用同样的参数单独调用 tar 8.2.5：`onWriteEntry` 被调用，并给只读目录加上了写位；`extract` 也通过。
- **仍未验证：** 一次真正的 `eas build` 上传（要 `EXPO_TOKEN`，只在 `production-release` 环境里有）；`eas upload` 和模拟器构建的路径，发布流程不用它们。
- **现状：** 2026-12-28 到 12-31 间新开的其他 critical 和 high 已由别的会话修复；此刻打开的 high 只有这 4 条，没有 critical。
- **剩余条件：** 无。**worker 下一步：** w37/m1142/t010，然后 w37/m1142/t009。

## Outcome (2027-01-02, t010)

- **Shipped** in `9a6e8b14a6`: the `tar` override in `tools/eas` goes from `~7.5.24` to `^8.2.5`. The lock moves tar to 8.2.5 and drops the three packages only tar 7 used (`@isaacs/fs-minipass`, `chownr`, its `yallist` 5); `npm ls tar` shows one tar.
- **The release's packing gives the same bytes.** `makeProjectTarballAsync` and `makeProjectMetadataFileAsync` of eas-cli 24.14.0 ran from two `npm ci --ignore-scripts` installs, tar 7.5.24 and tar 8.2.5, on Node 22:
  - a fixture tree with symlinks (one dangling, one with a 150-character target), an executable, paths up to 329 characters, a non-ASCII name, an empty file, a 5 MB file and a directory without the write bit: the uncompressed archives are identical, and the directory is written as 755;
  - one frozen clone of this whole repository (40,502 files): the uncompressed archives and the metadata files are identical;
  - through eas-cli's own Git client, as `eas build` takes it: all 46,537 entries have the same type, mode, size, link target and contents (times and `.git` left out, since each run makes its own clone);
  - an unreadable file rejects with `EACCES` in both, so no short archive is uploaded.
- **Not the same, and not used by bex** ([`mobile/README.md`](../../../../mobile/README.md), Release): `eas project:new` cannot unpack its template (`extract needs input or file`), and `eas upload` of a tar archive cannot read the build's details (`entry is not async iterable`). `eas build:run` and `eas build:download` extract with the system `tar`, and their fallback works with tar 8.
- **First real upload with tar 8: the next mobile release.** No `eas build` ran here, since it needs the release environment's `EXPO_TOKEN`. If that release fails while it packs or uploads the project, set the override's line back to `"tar": "~7.5.24"` and regenerate the lock.
- **The definition of done holds** (read 2027-01-02, after the push):
  1. GitHub marked #689–#692 `fixed` within a minute of the push, and no critical or high alert is open. 19 open alerts are left, 16 moderate and 3 low, in `tools/eas` and `mobile`; the other tar ones closed with the four.
  2. #575, #588 and #572 are closed as superseded, and the newest finished run of every workflow on `main` passed.
  3. Each tree of `## Triage` has its entry in `.github/dependabot.yml`.
  4. `native-common-image.yml` run 53233643886 (`ef4a8707ce`, 2027-01-02) built from the lock of `0830002f49`, unchanged since, and passed `qualify (amd64)`. GitHub no longer has run 51481224088, which the outcome of 2026-12-25 cites.
  5. The Owner comment still names the maintainer.
