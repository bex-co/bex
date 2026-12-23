# w37 · m1142 — Dependabot's critical and high alerts close, and the three red group updates land

**Worker:** worker37 **Goal:** no shipped critical or high advisory stays open, Dependabot's three group updates are on `main`, and every tree with an alert gets its next security PR. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Triage the 117 open alerts by what bex ships | 1h | — |
| [t002](t002.md) | Land the dashboard group (#575): a storage mock jsdom 30 accepts, and its lint | 1h | t001 |
| [t003](t003.md) | Land the Go group (#588): find the update that breaks unit, integration, lint, govulncheck and the broker matrix | 1h30m | t001 |
| [t004](t004.md) | Land the Actions group (#572): review the five upstream diffs and update `expected_actions` | 30m | — |
| [t005](t005.md) | Bump the trees Dependabot does not watch, and add them to `.github/dependabot.yml` | 1h30m | t001 |
| [t006](t006.md) | Name a live owner in `.github/dependabot.yml` | 15m | t002, t003, t004, t005 |
| [t007](t007.md) | Simplify | 15m | t006 |
| [t008](t008.md) | Test coverage | 30m | t006 |
| [t009](t009.md) | Closeout | 10m | t007, t008 |

Total: **9 tasks, about 6h40m**.

## Definition of done

1. No critical or high Dependabot alert is open, except each dismissed with the user's OK and a not-applicable reason recorded in `## Triage`.
2. #575, #588 and #572 are merged or superseded on `main`, with `main` green.
3. Every manifest that had an alert is listed in `.github/dependabot.yml`.
4. The native-base image is rebuilt with the updated tools and passes its qualification.
5. `.github/dependabot.yml` names a live owner for the PRs it produces.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality and performance improvement for w37`, 2026-12-23, item 2, filed with `/pm them to w37`.
- **Evidence** (2026-12-23, `gh api repos/bex-co/bex/dependabot/alerts`, `gh pr checks`):
  - 117 open alerts: 6 critical, 58 high, 42 medium, 11 low. The oldest critical (`cross-spawn`) opened 2026-12-01, Vite's dev-server one (#670) 2026-12-17.
  - All three group PRs opened 2026-12-22 are red: #575 (dashboard, 58 updates, jsdom 30 breaks `dashboard/src/test/setup.ts:374`), #588 (Go, 17 updates, 7 checks fail), #572 (Actions, 5 updates, `scripts/github-actions-validate.sh`).
  - Five trees with alerts are not in `.github/dependabot.yml`, and its triage owner, [w1/006](../../w1/done/006.md), is closed.
- **Goal linkage:** the supply chain of code bex ships: the native-base image every native build runs, the plugins users install, the mobile app and the dashboard bundle ([w7/m65](../../w7/done/m65/README.md) set up the lanes; [w1/m39](../../w1/done/m39/README.md) last cleared a spike).
- **Expected outcome:** the alert list holds only what has just been published, and each tree gets a PR when an advisory lands.
- **Why now:** Dependabot's quarterly batch opens on 2027-01-01 on top of three red PRs, and nobody owns them.
- **Render parity omitted:** dependency versions and tests only, with no REST, GraphQL, MCP or dashboard behavior change.
- **Decision state:** dismissing an alert and adding a triage routine wait for the user (t005, t006). If the user wants to review the action bumps themselves, t004 waits for them.
