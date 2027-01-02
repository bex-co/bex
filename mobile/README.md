# bex mobile

The supervision-first native companion described by
[`docs/ADR048-mobile.md`](../docs/ADR048-mobile.md). This package is an Expo
Router application for iOS and Android: workspace status and deploys, activity,
logs and metrics, cloud agent sessions, push notifications, and invites.

## Keeping up with the backend

- `yarn codegen` regenerates the GraphQL types from the backend's checked-in
  schema (`lego/backend/internal/api/testdata/schema.graphql`). Run it after
  changing a `.graphql` file here or that schema; the ship gate and CI fail on
  a stale result.
- `scripts/check-released-schema.js` holds that schema to the documents of the
  newest `bex-mobile/vX.Y.Z` tag, which installed apps keep sending until their
  users update. `yarn test:unit` runs it, so the ship gate and CI fail on a
  schema change that breaks one, unless `scripts/released-schema-breaks.json`
  names the break and the board item whose mobile release fixes it. An entry
  the newest tag no longer fails is an error too: delete it once that release
  is tagged. The tagged commit itself, which the release workflow tests, still
  answers for the tag before it, so it keeps the entries it shipped with.
- `src/__tests__/backend-vocabulary.test.ts` reads the server's event types,
  statuses, service types, preconditions, session phases, push events, and usage
  meters from the Go source. It fails when the app does not know one; add the
  value and its copy in every language.
- `src/__tests__/mobile-scope-policy.test.ts` lists every operation and field the
  app may use. Widen it only within ADR048.

`/qa-find-bugs-mobile` hunts bugs in the running app: it drives the iOS
simulator through `scripts/qa-mobile.py`, signed in as the QA user.

## What was retained

- Expo Router layout and safe-area patterns.
- Light/dark theme tokens, providers, skeletons, cards, buttons, lists, tabs,
  pickers, progress indicators, and time-range controls.
- Domain-neutral D3/SVG bar, line, and interactive charts.
- JetBrains Mono for logs, identifiers, SHAs, and metrics.
- Formatting, TypeScript, and ESLint.

The provenance and license inventory is in
[`THIRD_PARTY_NOTICES.md`](THIRD_PARTY_NOTICES.md). No source authentication,
credential persistence, analytics identity, app-store metadata, or source-domain
feature is retained.

## Commands

```bash
yarn install --frozen-lockfile
yarn start
yarn ios
yarn android
yarn test
yarn bundle:ios
yarn bundle:android
```

**Metro for a test run.** Start it with `EXPO_PUBLIC_BEX_NO_DEVTOOLS=1 yarn start`
when a script or an agent drives the app. A debug build otherwise puts a notice
over the bottom of the page after a console warning, and a tap on it opens React
Native DevTools, a window on the computer that runs Metro. With the variable
there are no such notices, and nothing in the app opens DevTools, the developer
menu included. Warnings and errors are still in Metro's log.

Releases are cut with `yarn bump` and a `bex-mobile/vX.Y.Z` tag; see
[Release](#release) below.

`yarn test` runs formatting, TypeScript, ESLint, unit tests, Expo dependency
validation, and public-config validation. Never add credentials to `.env` or
AsyncStorage. Native authentication must follow the reviewed ADR012/ADR048
contract.

`yarn test:unit` runs every test file on Node's own runner (`node --test`),
several at a time: the `*.test.ts(x)` files beside the code, and the rendered
tests under `scripts/`. `scripts/screens/` mounts the app's screens and
`scripts/launch/` launches the whole app over a fake network, a file for each
feature, both on `scripts/harness.js`, which starts and ends each test clean. A
test fails after a minute. Run one file with
`node --test --require ./scripts/node-test-setup.js <file>`.

**The app on a real Android, every night.** `.github/workflows/mobile-android.yml`
builds the debug app, signs in through its own flow and opens the main screens
against the fixture API in `e2e/fixtures/server.js`, which also breaks off some
answers in the middle or before they begin. It holds no release back. A
failed run keeps a screenshot, the screen's text and the logs as an artifact. To
run it against an emulator of your own, with a debug build of the app:

```bash
node e2e/android/run.js <app-debug.apk>
```

## Native code

`android/` and `ios/` are generated and not in Git. The app's own native code is
an Expo module in `modules/`, which `expo prebuild` and EAS find by themselves,
so a change there reaches customers only with a new build.

- `modules/bex-http`: the HTTP client on Android
  ([ADR048](../docs/ADR048-mobile.md)). Its Kotlin tests run in the nightly
  workflow above. Here, after `yarn expo prebuild --platform android`:

```bash
(cd android && ./gradlew :bex-http:testDebugUnitTest)
```

- `modules/bex-covered`: the view around a page on Android that keeps the focus
  of a hardware keyboard out while "Access not confirmed" or a closed session
  covers the page, or the menu is open beside it (`src/components/covered`). It
  also lets go of the keyboard app when a text field is gone with its page: that
  app would take Tab and the next Back. And it tells a text field whether a key
  or a finger was used last, because Enter on a hardware keyboard has to leave
  the focus in the field (`src/components/text-input`). The nightly workflow
  presses Tab and Enter there.
- `modules/bex-launcher`: what the app's icon opens on Android, so that the
  browser's sign-in page is still there after a look at another app, and a
  tapped alert opens once, as does a link that started the app
  ([ADR048](../docs/ADR048-mobile.md)). It also keeps the open page, and what is
  being typed there, when the phone gets another font size, display size or bold
  text, and tells the JavaScript a new font size at once. It also tells how much
  bolder the letters are with bold text on, which React Native leaves out when it
  measures a text (`src/components/text`), and draws the fields of a page under
  another one in bold, which Android leaves out. Its config plugin, named in
  `app.json`, changes the project that `expo prebuild` generates.
  `scripts/launcher-tests.js` runs it on Expo's template, and the nightly
  workflow walks the result.

## Release

The app version lives in `app.json` and `package.json`; `yarn bump
[patch|minor|major|X.Y.Z]` moves both, and `store.config.js` reads the App Store
listing version from `app.json`. Build numbers are **not** in Git: `eas.json`
uses the remote version source, so EAS owns `ios.buildNumber` and
`android.versionCode` and increments them on every production build. The values
left in `app.json` are ignored.

**Production must accept what the app asks for.** bex-api rejects a whole query
over one unknown field. This checks a commit's `.graphql` documents against the
schema production runs, and that the deploy which put it there has finished
(it needs a signed-in `gh`); run it before tagging:

```bash
node scripts/check-production-schema.js <commit>
```

The release workflow runs it too and builds nothing while it fails. Once the
deploy lands, re-run the failed job on the same tag. It does not cover the app's
REST calls, variable values or what the resolvers do.

**See which device checks are new.** This lists every check in `e2e/*.md` that
was added or reworded since the release before, by file and platform. It reads
the commit you release, or the tag of a version that is already out:

```bash
node scripts/new-device-checks.js <commit>
```

Add `--since <tag>` when the checks of the release before were never run: name
the last version they passed on.

A build goes to the tester tracks without any of them. Before it leaves those
tracks, the qualification named at the end of this section must pass on iOS and
Android: `e2e/m2-real-device.md`, which holds the sign-in check, and the push
runbook. The list shows which of its rows are new.

A check that waits for an alert on the phone needs a server that sends them.
While the app's Alerts tab says "Push delivery is disabled on this bex server.",
that server sends none; for production, the Expo access token row in the
[push runbook](../docs/runbooks/mobile-push.md#credential-inventory-audited-2026-09-11)
says why. Run those checks on an environment that sends alerts, or report them
as not run.

A release is the tag `bex-mobile/vX.Y.Z` on a main commit whose `app.json`
already carries that version ([ADR058](../docs/ADR058-release-engineering.md)
mechanics; mobile versions independently of the platform).
`.github/workflows/mobile-release.yml` then runs that check and `yarn test`,
builds both platforms on EAS with `--auto-submit` (iOS to TestFlight, Android to the Play
`internal` track), waits for every build and submission, and only then
publishes the GitHub release. It needs `EXPO_TOKEN` plus the App Store Connect
API key (`EXPO_ASC_API_KEY_P8`) on the `production-release` environment, and that
key's `EXPO_ASC_KEY_ID` and `EXPO_ASC_ISSUER_ID` in `infra/ops.conf`. Without the
ASC key a non-interactive build cannot regenerate an expired or outgrown
provisioning profile.

Every iOS build names its image, and with it its Xcode, in `eas.json`
(`build.base.ios.image`, from
[Expo's list](https://docs.expo.dev/build-reference/infrastructure/#ios-server-images)),
so a new Xcode comes with a commit. Keep it on Xcode 26 until the app starts
with scenes: built with Xcode 27 as it is, it does not launch on iOS 27. The
board item w42-routine/046 says what that change waits for.

The same build runs from a logged-in checkout. eas-cli is not a `mobile/`
dependency: it lives in `tools/eas/`, whose `package-lock.json` locks it at
exactly `24.14.0` with its whole dependency graph. eas-cli pins its own
dependencies exactly, so `package.json`'s `overrides` lift them to their
security releases within the majors eas-cli uses. Only `tar` goes past its
major, to 8, because tar 7 has no fixed release. Install it with `npm ci`,
never `npx eas-cli@…`, which resolves a fresh graph each time. From `mobile/`:

```bash
npm ci --prefix ../tools/eas --ignore-scripts
../tools/eas/node_modules/.bin/eas build --platform all --profile production --auto-submit --non-interactive
```

Bump eas-cli by editing `tools/eas/package.json` and regenerating the lock
(`npm install --package-lock-only` there), or through its Dependabot PR. Keep it
within `eas.json`'s `cli.version` (`>= 22.2.0`).

tar 8 needs Node 22. It writes the same project archive as tar 7, but two
commands bex does not use fail with it: `eas project:new` cannot unpack its
template, and `eas upload` of a tar archive cannot read the build's details. If a
release fails while it packs or uploads the project, set the `tar` override back
to `~7.5.24` and regenerate the lock.

EAS archives a fresh clone of the whole repository and honors only committed
ignore rules, so anything large and untracked must be in `.gitignore`, not just
`.git/info/exclude`.

TestFlight and the Play internal track are tester channels. Promoting a build
to App Store review or a public Play track is a separate, deliberate step: it
needs screenshots, the `ASC_*` reviewer contact and demo account from
`.env.template` (`eas metadata:push`), and the physical-device qualification in
`e2e/m2-real-device.md` and
[the push runbook](../docs/runbooks/mobile-push.md#5-release-qualification).
Before a public track, the App Store's privacy answers and Play's Data safety
form must also both declare crash data: every release after
`bex-mobile/v0.3.1` sends bex a report of an error in the app
(`src/common/client-errors.ts`), for app functionality and linked to no account
or device.
Apple release notes describe only the iPhone and iPad experience; never mention
Android or Google Play in them (App Review 2.3.10).
