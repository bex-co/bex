---
name: qa-find-bugs-mobile
metadata:
  internal: true
description: "Hunt bugs in the running bex mobile app on an iOS or Android simulator and file researched fixes through /pm. Use for native mobile QA, not the dashboard. Ships only when authorized."
---

# Native mobile QA → diagnosis → researched PM filing

Use the bex app (`mobile/`, `co.bex.mobile`) in the iOS simulator, or on an Android emulator (§ 6), the way an on-call customer does, against production. A mobile viewport in Playwright is not a substitute. Find and research bugs, then schedule the fixes; implementing them is separate work. The shared rules live in `../qa-find-bugs-cli/SKILL.md`; this skill restates what differs for the app.

## Contract and scope

Render has no official mobile app, so parity decides what the data says, not what the screens look like. A status, event, metric or refusal must match what bex's REST, GraphQL and dashboard show for the same resource. Read before probing:

- `docs/ADR048-mobile.md`: the app supervises and delegates; configuration stays on desktop (D4). A missing create, delete or settings screen is not a bug.
- `docs/ADR087-mobile-role-views.md`: what each workspace role sees.
- `mobile/src/__tests__/mobile-scope-policy.test.ts`: every route, action and operation the app may use. `mobile/README.md` § "Keeping up with the backend".
- `mobile/e2e/*.md`: the expected result of each flow, and which ones only a physical device can prove.
- `.pm/DO_NOT_DO.md`.

Arguments: `wN` (target workstream, default `w6`), journey names from § 3, a device name (default iPhone 17e), and `DRY_RUN=1` (hunt and report, no board writes or ship). Honor read-only or audit-only requests: skip § 3's Actions journey and report the gap. Repeated sweeps follow the CLI skill's § "Autonomous execution and repeated sweeps".

## 0 — Device, build and driver

Sync and record as the CLI skill's § 0 does, plus the deployed pin as `../qa-find-bugs-mcp/SKILL.md` § 0 does.

1. **Screen lock and password dialogs.** Run `python3 scripts/qa-mobile.py unlocked` before building anything. Exit 1 means that the Mac is locked, or that a password dialog is open on it: a keychain request (`SecurityAgent`), or another program's own, which the message names. `type` and `key` cannot work then, while `tap`, `drag`, `turn`, `screenshot` and `xcrun simctl` still do. Never unlock the Mac or keep it awake, and never answer, close or type into the dialog; ask the user if they are there. This stops iOS only: run the journeys that need a sign-in or typing on an Android emulator (§ 6). On iOS cover until then what needs no typing:

   - signed out: the sign-in screen, canceling its alert, the sheet opening, invites and links, large text, dark mode and landscape;
   - signed in: only when the app already holds a session, the parts of each journey that taps, scrolling and links reach.

   Report every journey that neither platform reached as skipped, and say which of the two it was. Both can come or go during a run, so run `unlocked` again before you give up on the rest.

2. **Device.** `xcrun simctl list devices available`: record the device's UDID, runtime and appearance, and what is already booted. The driver acts on the only booted iOS simulator and refuses when there are several. If another session booted one, report the conflict instead of tapping or shutting down its device.
3. **Build.** Test this checkout's code. A release build needs no Metro and has no development overlay:

   ```sh
   cd mobile && yarn install --frozen-lockfile &&
     EXPO_PUBLIC_EAS_PROJECT_ID=$(jq -er .build.production.env.EXPO_PUBLIC_EAS_PROJECT_ID eas.json) \
     npx expo run:ios --configuration Release --no-bundler --device <udid>
   ```

   The variable is what `eas.json` gives a release. Without it **Alerts** says "Push is not configured for this build.", which is then the build's fault and not a bug.

   When a check needs a debug build, start its Metro with `EXPO_PUBLIC_BEX_NO_DEVTOOLS=1 yarn start`. Without the variable, the app's notice of a console warning covers the bottom of the page, and a tap on it opens a window on the user's Mac.

   Reuse an installed build only when no commit has touched `mobile/` since it was built. Expo Go is not valid: it does not own the OAuth redirect. A stale binary's missing module or old behavior is not a bug. Customers run the last released version, so record it too (`git tag -l 'bex-mobile/v*'`): a bug fixed on `main` since is release lag.

4. **Driver.** `npm ci --prefix tools/expo-mcp --ignore-scripts` once, then, from the repo root:

   ```sh
   python3 scripts/qa-mobile.py screenshot /abs/shot.png
   python3 scripts/qa-mobile.py tap 201 505
   python3 scripts/qa-mobile.py tap --id resource-search
   python3 scripts/qa-mobile.py drag 201 700 201 300
   python3 scripts/qa-mobile.py turn landscape-left   # or landscape-right; portrait turns it back
   python3 scripts/qa-mobile.py type --clear 'text'
   python3 scripts/qa-mobile.py key return
   python3 scripts/qa-mobile.py call automation_find_view '{"testID":"app-drawer-button"}'
   ```

   A screenshot has one pixel per point, so a position read off it is the position to tap. Look at a fresh screenshot before every tap on a point: a wrong guess can land on a destructive control. A touch goes to whatever is in front, the browser sheet and system alerts included, and lands on the point in the screenshot when the device is turned too: the picture stays portrait, and a turned page lies on its side in it. `tap --id` needs the view on screen: `drag` to it first. A `tap`, `drag` or `turn` takes about 7 s; the first one after an Xcode or driver update also builds their UI test. One that takes over a minute could not start that test: it restarts the simulator's test daemon and tries once more by itself, or exits 1 when another test is using the daemon. `call` can wait 60 s at a time for a screen whose animations never end. `type` and `key` bring Simulator.app to the front and stop when another app takes it: run it again, do not fight the user for the screen. They need the terminal's Accessibility permission, and Simulator.app with a window of the device: Xcode 27's DeviceHub is not supported. When they say that there is no window, this opens it: `osascript -e 'tell application "System Events" to click menu item "iPhone 17e" of menu 1 of menu item "Open Simulator" of menu 1 of menu bar item "File" of menu bar 1 of process "Simulator"'`. When they say that the hardware keyboard is off, this turns it on, and the same command turns it off again at the end: `osascript -e 'tell application "Simulator" to activate' -e 'delay 1' -e 'tell application "System Events" to click menu item "Connect Hardware Keyboard" of menu 1 of menu item "Keyboard" of menu 1 of menu bar item "I/O" of menu bar 1 of process "Simulator"'`. The device whose window is in front is the one it changes.

   App logs: `xcrun simctl spawn <udid> log show --last 2m --predicate 'process == "bex"'`. `call collect_app_logs` reads the JavaScript console and needs a debug build with Metro (step 3).

Keep screenshots, named `qa-<yyyymmdd>-<nonce>-<journey>-<n>.png`, under the gitignored `.playwright-mcp/`.

## 1 — Sign in through the app

The app's own OAuth flow is the first journey. Never copy a keychain, inject a session or stub the API to get past it: a fake session is not evidence.

1. Tap **Continue securely**, then **Continue** on the system alert. The dashboard login opens in the browser sheet with Email focused. To cancel the alert instead, tap **Cancel**: the app returns to its sign-in screen. The server ends a sign-in half an hour after this step, so do any longer waiting before it.
2. `bash scripts/qa-login.sh --type-field email`, tap the Password field, and check in a screenshot that Password has the focus and Email holds the email.
3. Note the time (`date -u +%Y-%m-%dT%H:%M:%SZ`) for § 5. Then `bash scripts/qa-login.sh --type-field password` and `python3 scripts/qa-mobile.py key return`, with no screenshot between them. Each command replaces the focused field's content, so a password typed into Email would be on screen: if step 2's focus was wrong, run `--type-field email` there again before any screenshot.
4. Take a screenshot. If iOS asks **Save Password?**, tap **Not Now**, never **Save**: a saved password stays in the simulator and fills itself in next time. On **Choose an account**, if it shows, tap **Continue as** the QA user. On **Authorize access**, drag up until **Approve** is clear of the browser's toolbar and tap it. Control then returns to the app on its own. Relaunch it (`xcrun simctl terminate` and `launch`) and check that it is still signed in.

The script reads `QA_EMAIL`/`QA_PASSWORD` itself (environment, `.env`, then `muse.env`); never read those files or pass the password to `type`. Exit 2 with `QA_EMAIL/QA_PASSWORD are unset or empty` (a wrong flag exits 2 too): ask the user to fill `.env`, never for the password in chat.

Against a local dev stack (`scripts/dev-env.sh`), sign in on an Android emulator (§ 6). The iPhone's browser drops the login's cookie over plain `http`, so every sign-in there comes back to an empty form.

If the alert's **Continue** signs in with no login form, the simulator's browser still holds an earlier session. Report it, and cover the form on another device.

## 2 — Switch to the QA workspace before anything else

The app opens in the account's first workspace, which **holds real production services**. Open the drawer (`tap --id app-drawer-button`), select `bex-canary` (or the workspace the CLI skill's § 1 step 4 chooses), and check the selection in the drawer again after every relaunch and sign-in. Other workspaces are for reading only, and only to check that a switch clears the previous one's data.

The app cannot create fixtures. Create them in that workspace with the CLI (`bex`) or the MCP helper, under the CLI skill's § 2 fixture rules: `qa-<yyyymmdd>-<nonce>-…` names, free plans, Postgres and Key Value with external access off, recorded ids, pre-existing resources immutable. Never write a workspace, organization, member or billing setting there, in the app or through the helper, a probe you expect to be refused included (same § 2). In the app, check the name on the screen and in the confirmation before confirming any action.

## 3 — Exercise whole journeys

Do the thing, wait for it to settle, compare with the API (`qa-mcp.py rest` or `graphql`, same user), then relaunch and check again.

| Journey | What to prove |
| --- | --- |
| Sign-in | § 1; canceling the alert or the sheet returns to a usable sign-in screen; a wrong password stays in the sheet; logout asks first, then shows no protected screen. |
| Workspaces | The drawer lists every workspace with its plan and role. A switch clears the previous workspace's resources, activity, sessions and alerts, even while a request is in flight, and survives a relaunch. |
| Status | Health counts, names, types and statuses match the API for every resource type, suspended and failed included. Search and type filters compose and clear. Usage matches the dashboard and marks partial data. |
| Service detail | Deploys, events, metrics and instance state match REST. Time ranges change the charts. Unknown, empty, denied and failed are told apart. |
| Actions | On an owned fixture: deploy, cancel, rollback, restart, suspend and resume, and a cron job's run and cancel. The confirmation names the target, a double tap sends one request, a refusal shows the server's reason, and the final state agrees with REST. |
| Logs | Live tail and history show a unique marker the fixture writes; filters narrow; pause, resume, and sending the app to the background lose nothing silently. |
| Data stores | Postgres and Key Value detail, status, insights, restart where offered, suspend and resume on owned free fixtures. |
| Activity and alerts | The timeline is ordered and opens the right resource. The inbox, read state and permission prompt are honest. The simulator does not prove push delivery. |
| Sessions | List and detail render states, output and PR links. Creating, steering or canceling a session spends credit: only when the user asks. |
| Invites and links | `xcrun simctl openurl <udid> 'bex:///…'` with real and malformed ids, cold and warm: the right screen or the invalid-link screen, never a crash. A new simulator asks "Open in “bex”?" until you first tap **Open**. Each link sent before that queues an alert of its own, which covers later screens, after a relaunch too: answer it before going on. Accepting a real invite writes a membership (§ 2): only into a workspace this run created, between accounts it owns. A deep link proves the destination, not the way there. |
| Settings | Color scheme and all eight languages apply everywhere and survive a relaunch, with no missing or clipped text. Restore the first values. Signed out, this starts the app in German once and leaves the simulator's language alone: `xcrun simctl launch --terminate-running-process <udid> co.bex.mobile -AppleLanguages "(de)" -AppleLocale de_DE`. A language chosen in Settings wins over it. |
| Resilience | Force-quit in the middle of a request, a slow start, an expired session. Never cut the Mac's network; offline stays uncovered. |
| Accessibility | Largest text size (`xcrun simctl ui <udid> content_size accessibility-extra-extra-extra-large`), light and dark, rotation (`turn`, both ways), keyboard over fields, labels on icon buttons. Restore each setting. |

## 4 — Reproduce, trace, record, file

Reproduce each candidate after a relaunch, with a working control. Then decide which side is wrong: ask the API the same question as the same user. Right data shown wrong is the app's bug; wrong data is the backend's, and the dashboard has it too.

Trace **screen → hook or controller → operation → resolver or route → service**: `mobile/app/` (thin routes), `mobile/src/features/<area>/`, `mobile/src/common/`, `*.graphql` beside each feature, then `lego/backend/internal/<area>/`. `mobile/src/generated-graphql/` is generated: evidence, not where a fix goes. For native behavior read the installed module's source in `mobile/node_modules`. Name the test that should have caught it.

Research, record, dedupe and file as the CLI skill's §§ 4 and 5 do, with these fields in the record: commit and build of the app, last released version, deployed pin, device and OS version, workspace, role, appearance and language; repro as taps a person can follow; and whether the other platform has the same code path (it stays unverified unless exercised). The board is public ([rule](../../../AGENTS.md)): describe a screenshot in words, and leave out the account's email and any resource that is not a `qa-` fixture.

A fix reaches customers only through a mobile release, which the user cuts with `/release mobile`: say so in the filing. **Commit or push only with an explicit `/land`/`$land`**, or when a `/loopx` routine runs this skill; ship only this hunt's filing.

## 5 — Cleanup and report

1. Delete owned fixtures as the CLI skill's § 6 does.
2. Log out in the app (drawer → account → **Log out**). That ends the app's OAuth grant but not the browser sheet's session, so also run `bash scripts/qa-login.sh --logout-iphone <the time noted in § 1>`, once for each sign-in through the login form. It revokes only the session that began in the two minutes after that time, and refuses unless exactly one did.
3. Restore the device's settings, shut it down if this run booted it, and stop only processes this run started.

Report the journeys exercised, those only deep-linked, and those skipped with reasons (push delivery, physical devices and a platform that was not run stay unverified); findings by severity with root cause or stated uncertainty; filing locations, duplicates, deploy lag and release lag; and cleanup status, with any surviving fixture or session first.

## 6 — On an Android emulator

Everything here goes over adb, so a locked Mac or an open password dialog does not stop it. It replaces the device, build and driver of § 0, the taps of § 1 and the logout of § 5; the rest holds as it is.

1. **Device.** An emulator of this run's own. Never use one that is already running, or a phone. Take a port that is even, from 5556 to 5584, and that neither `adb devices` nor `lsof -nP -iTCP:<port>` shows. Set the variables again in every new shell, `ANDROID_AVD_HOME` to the same directory:

   ```sh
   export ANDROID_HOME="$HOME/Library/Android/sdk" ANDROID_AVD_HOME="$(mktemp -d)" QA_ANDROID_SERIAL=emulator-5588
   export JAVA_HOME=/opt/homebrew/opt/openjdk@17/libexec/openjdk.jdk/Contents/Home PATH="$ANDROID_HOME/platform-tools:$PATH"
   echo no | "$ANDROID_HOME/cmdline-tools/latest/bin/avdmanager" create avd --name qa-5588 --device pixel_8 \
     --package 'system-images;android-36;google_apis_playstore;arm64-v8a'
   nohup "$ANDROID_HOME/emulator/emulator" -avd qa-5588 -port 5588 -no-window -no-audio -no-boot-anim -no-snapshot \
     >"$ANDROID_AVD_HOME/emulator.log" 2>&1 &
   ```

   It is ready, after about a minute, when `adb -s "$QA_ANDROID_SERIAL" shell getprop sys.boot_completed` says `1`.

2. **Build.** A release build, with a `TMPDIR` of its own: from the shared bundler cache a build once took another build's sign-in address. For a debug build, start Metro as § 0 step 3 says.

   ```sh
   cd mobile && yarn install --frozen-lockfile &&
     CI=1 npx expo prebuild --platform android --clean --no-install && cd android &&
     TMPDIR="$(mktemp -d)" EXPO_PUBLIC_EAS_PROJECT_ID=$(jq -er .build.production.env.EXPO_PUBLIC_EAS_PROJECT_ID ../eas.json) \
     ./gradlew --no-daemon -PreactNativeArchitectures=arm64-v8a :app:assembleRelease &&
     adb -s "$QA_ANDROID_SERIAL" install -r app/build/outputs/apk/release/app-release.apk &&
     adb -s "$QA_ANDROID_SERIAL" shell am start -n co.bex.mobile/.MainActivity
   ```

3. **Driver.** `read` prints each text on the screen after the point to tap, which is also its pixel in a screenshot. From the repo root:

   ```sh
   python3 scripts/qa-mobile.py read
   python3 scripts/qa-mobile.py type --clear 'text'
   adb -s "$QA_ANDROID_SERIAL" shell input tap 540 1377
   adb -s "$QA_ANDROID_SERIAL" shell input swipe 540 1900 540 700 400
   adb -s "$QA_ANDROID_SERIAL" shell input keyevent 66   # Enter; 4 is Back
   adb -s "$QA_ANDROID_SERIAL" exec-out screencap -p >/abs/shot.png
   adb -s "$QA_ANDROID_SERIAL" shell "am start -a android.intent.action.VIEW -d 'bex:///…' co.bex.mobile"
   ```

   `type` says `typed` only when the focused field holds the whole text, which takes up to a minute on a busy Mac. It exits 1 when a part is missing, when it could not look, or when no text field has the focus: tap the field and type again before you call it the app's fault.

   In a Chrome tab opened beside another, `read` can lose the page's fields, and then `type` refuses: run `adb … shell am force-stop com.android.chrome` and open the page again. The kind of tab that the app's sign-in opens did not do this. `read` fails while the screen keeps changing, as a busy live log does: take a screenshot then. **Never run `uiautomator dump` yourself.** It prints the password that Chrome's form holds in plain text, although the screen shows dots; `read` hides it.

   `qa-mobile.py`'s other commands drive the iOS simulator, whatever `QA_ANDROID_SERIAL` says. The largest text is `adb … shell settings put system font_scale 2.0`; TalkBack without a finger is in `mobile/e2e/m9-side-drawer.md`.

4. **Sign in.** Tap **Continue securely**, and **Use without an account** on Chrome's first page. Then follow § 1 from step 2 on, with the same two `--type-field` commands: `read` must show `[focused]` on the Password line before you type the password, and `input keyevent 66` stands for `key return`. Never tap **Show password**, nor **Save** on "Save password?".
5. **End.** **Log out** in the app, then `bash scripts/qa-login.sh --logout-android <the time noted in § 1>`, once for each sign-in. It ends the browser's session under the rules of `--logout-iphone`. Then `adb -s "$QA_ANDROID_SERIAL" emu kill`, and delete the emulator's directory.
