# w22 · m1234 — The mobile app's tests run on Node's own runner, split by feature, and a test that never ends fails

**Worker:** worker22 **Goal:** the home-made test runner is gone, a failing mobile test names its feature, and no test can hang the suite. **Status:** done 2026-12-28

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | `node --test` runs the 86 unit test files, and the home-made runner is deleted — **DONE** | 30m | — |
| [t002](done/t002.md) | One harness for rendered tests: each test starts clean, ends clean and has a time limit — **DONE** | 50m | t001 |
| [t003](done/t003.md) | `access-recovery-tests.js` is split by feature — **DONE** | 1h | t002 |
| [t004](done/t004.md) | `startup-requests-tests.js` is split by feature — **DONE** | 40m | t002 |
| [t005](done/t005.md) | One `test:unit` command runs every file, in CI too — **DONE** | 20m | t003, t004 |
| [t006](done/t006.md) | Simplify — **DONE** | 10m | t005 |
| [t007](done/t007.md) | Test coverage — **DONE** | 15m | t005 |
| [t008](done/t008.md) | Closeout — **DONE** | 10m | t006, t007 |

Total: **8 tasks, ~3h55m** of agent time.

## Definition of done

1. The list of test names is the same before and after, but for removals written down here with a reason.
2. `mobile/scripts/jest-lite-runner.js`, `access-recovery-tests.js` and `startup-requests-tests.js` are gone.
3. Every test passes when run alone.
4. A test that never ends turns `yarn test:unit` red, both with nothing pending and with a live interval.
5. `scripts/ci_test_inputs.py` still reads every test and harness file, and `yarn test:unit` keeps its name, which `scripts/ship-gates.sh` calls.
6. The `mobile-test.yml` run on `main` that carries the change is green.

## Outcome

Shipped in `f4f59ba522` (t001) and `63b17287a1` (t002 to t007), 2026-12-28.

1. Names: 1,031 before, 1,035 after, every earlier name among them. The four new ones are the test w42-routine/067 added while this ran and three that test the harness and the setup ([t008](done/t008.md)). Nothing was removed.
2. `jest-lite-runner.js` was deleted in `f4f59ba522`, and `access-recovery-tests.js`, `startup-requests-tests.js` and `mock-timers.js` in `63b17287a1`. Their tests are 15 files under `mobile/scripts/screens/` and 9 under `mobile/scripts/launch/`, on `mobile/scripts/harness.js`.
3. Each of the 264 moved tests passes run alone by its exact name, and each new file passes in ten random orders, where the old file failed in two of the seeds tried ([t003](done/t003.md), [t004](done/t004.md)).
4. A test that waits for nothing and one that holds an interval fail by name at the limit, in a unit file and in a rendered file, by hand ([t005](done/t005.md)) and in `scripts/harness-tests.js`, and the run ends. The limit is a minute ([t002](done/t002.md) says why).
5. `scripts/ci_test_inputs.py` reads every test file and every `harness.js` of the mobile suite, and `yarn test:unit` keeps its name.
6. `test (mobile)` run 52299678004 on `main` at `24a22faa17`, which carries `63b17287a1`, is green; its test step took 3m09s, against 3m03s before.

## Source + Goal linkage

- **Source:** `/pm-brainstorm code simplification and quality improvement` 2026-12-28, item 2, reshaped by an independent verifier and filed by `/pm` at the user's request.
- **Why `node:test` and not jest:** the proposal named `jest-expo`, which [Expo documents](https://docs.expo.dev/develop/unit-testing/), with `node:test` as the fallback. The verifier ran both on an export of the app. This choice is the assistant's, from those measurements; the user has not ruled on it.

  | Suite | Today | `jest-expo` | `node --test` |
  | --- | --- | --- | --- |
  | 86 unit files, 730 tests | pass, 3.2 s | pass once the 8 files that fail at first are fixed, 6.8 s | pass unchanged, 7.4 s |
  | `access-recovery-tests.js`, 160 tests | pass, 38.8 s | 159 pass after conversion | already on it |
  | `startup-requests-tests.js`, 101 tests | pass, 61.9 s | 101 pass after conversion | already on it |
  | `error-screen-tests.js`, 8 tests | pass | does not load | already on it |

  The rendered tests are on `node:test` already and replace React Native whole, so jest-expo's own mocks would go mostly unused. It also adds about 1,800 lockfile lines and one high `yarn audit` advisory. What it would really add, `renderRouter`, needs `@testing-library/react-native` 13 on SDK 57 and 14 on SDK 58, so it is better looked at with the SDK 58 upgrade.

- **Evidence:** the runner is 770 lines. Until `dfc3589526` (2026-12-25) it passed a test that never ended, and a pending test that holds an interval still hangs it. `access-recovery-tests.js` grew from 1,525 lines on 2026-12-21 to 9,406 lines and 162 tests on 2026-12-28, over logs, cron jobs, menus, the composer and sign-in. Its tests share module-level state: in random order, one test failed in two of three seeds, a different one each time.
- **Goal linkage:** the mobile app's checks can be trusted and read ([ADR008](../../../../docs/ADR008-vision.md)).
- **Expected outcome:** a red run names the feature, one file runs in seconds, and the repository keeps no test framework of its own.
- **Why now:** the file gained about 7,900 lines in a week, and every mobile fix adds to it.
- **Collisions:** open notes [w42-routine/067](../../../w42-routine/done/067.md) and [w42-routine/069](../../../w42-routine/done/069.md) each add a test to the two big files. Land t003 and t004 in one push each, and rebase onto whatever landed first. [w7/m1101](../../../w7/m1101/README.md), the nightly Android walk, does not overlap.
- **Render parity task omitted:** only tests, test tooling and comments change.
