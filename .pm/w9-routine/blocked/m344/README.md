# w9-routine · m344 — PR feedback loop: comments, reviews and CI failures on the agent's draft PR steer its session

**Worker:** worker9 **Goal:** feedback on an agent's draft PR reaches the agent, as with Devin. A review or comment from someone with write access whose GitHub account is linked to a workspace member starts a new turn on the same branch; a failed CI run on the head starts one automatic fix attempt; the agent replies on the PR; bots, unauthorized commenters and loops are ignored. **Status:** blocked (t007's live check passed on production on 2026-12-24 UTC for every rule except one: no GitHub account that is not linked to a bex member exists to comment with. t001–t006 and t008–t010 done; t011 closes after t007)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Amend ADR047/ADR090: who may steer a session from its PR, which events count, and the loop guards — **DONE** | 60m | — |
| [t002](done/t002.md) | GitHub App: receive comment and review events, and probe that an installation accepted them — **DONE** | 30m | t001 |
| [t003](done/t003.md) | Route a PR comment or review to its session's Steer, as quoted untrusted input — **DONE** | 90m | t002 |
| [t004](done/t004.md) | A failed CI run on the session's head steers one automatic fix attempt — **DONE** | 60m | t003 |
| [t005](done/t005.md) | The agent can reply on its PR through the gateway — **DONE** | 60m | t003 |
| [t006](done/t006.md) | Dashboard: a turn says what steered it — a PR comment from @user or a CI failure — **DONE** | 45m | t003 |
| [t007](t007.md) | Live end-to-end on production: a PR comment steers the session, which pushes a fix and replies | 45m | t004, t005, t006 |
| [t008](done/t008.md) | Render parity (Devin): the PR feedback loop matches Devin across webhook behavior, REST/GraphQL/MCP session views and the dashboard — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Simplify — **DONE** | 15m | t008 |
| [t010](done/t010.md) | Test coverage — **DONE** | 45m | t008, t009 |
| [t011](t011.md) | Closeout | 10m | t010 |

## Definition of done

On production, with the GitHub App's new events enabled:

- A review comment from a write-access, linked workspace member on an agent's draft PR starts exactly one new turn on the same `bex-agent/*` branch; the agent pushes and replies on the PR.
- A failed check suite on the session's head starts exactly one automatic steer naming the failed checks.
- Comments from bots, unlinked or read-only accounts, closed PRs and canceled sessions do nothing; a webhook redelivery does not steer twice.
- The session page marks each PR- or CI-steered turn with its origin.

## Source + Goal linkage

- **Source:** `/pm-brainstorm more for w9-routine` (2026-11-11), item 2, filed by `/pmx` 2026-11-12.
  - ADR047:114 and ADR090 D7:115 name the PR-comment loop as a follow-on; it was never filed.
  - `lego/backend/internal/apps/webhook.go:346-358` ignores every GitHub event except `push`, `delete` and `check_suite` (checked at `3dd698375`); `checks_pass.go:250` parses `check_suite` only for deploy gating.
  - Devin replies to comments on PRs its sessions work on, needs write access plus a linked account, ignores bots by default and always processes CI failures ([GitHub integration](https://docs.devin.ai/integrations/gh), [PR bot comment settings](https://docs.devin.ai/product-guides/bot-comment-settings)).
- **Goal linkage:** pillar 5 (cloud coding agents), Devin parity for PR delivery (ADR047, ADR090).
- **Expected outcome:** a reviewer corrects an agent PR with a comment instead of opening a new session; automation PRs (eight daily `rt-*` runs since 2026-11-11) can iterate to merge-ready.
- **Why now:** automations and child sessions now open PRs nobody is watching live, and this is the largest Devin behavior bex still lacks.
- **User gate:** t002/t007 need the user to enable `issue_comment`, `pull_request_review`, `pull_request_review_comment` and the matching write permissions on the production GitHub App. Implementation proceeds without it; the live check parks in `blocked/` until it is done.
- **Recommendations recorded (not user decisions):** the authorization rule (write access + linked member with `can_create`, run as the session creator) and the bot/loop rules follow Devin and are labeled as such in t001's ADR text.
- **Follow-up (not in this milestone):** the `/bex` PR command that starts a new session from any PR, and GitHub-event automation triggers (ADR101:199, :230), which reuse this plumbing.
- **Parity:** included (t008), against Devin, because the change touches the session views on REST/GraphQL/MCP and the dashboard.

## Unblocked 2026-12-23 (`/unblock w9-routine`)

- **Affected:** t007 and t011.
- **The gate cleared.** On 2026-12-23 the user signed in to GitHub and had the three events ticked on the `bex-co` App: Issue comment, Pull request review and Pull request review comment. Permissions were not changed.
- **Checked the same day** through GitHub's API: the App and its `bex-co` installation both list `check_suite`, `issue_comment`, `pull_request_review`, `pull_request_review_comment` and `push`, with `issues` and `pull_requests` at write.
- **Reference:** Devin acts on PR comments and reviews from write-access, linked members ([GitHub integration](https://docs.devin.ai/integrations/gh)).
- **Next:** t007 on production with the QA user and a QA repository, then t011. If a delivery does not arrive, read the App's recent deliveries before the code.

## Live check (t007, production, 2026-12-24 UTC)

06:35–06:45Z in the QA user's `tian-personal`, on pin `21240698efad`. The QA user's GitHub link is the `puncsky` account, which administers the fixture repository, so it is the linked commenter with write access. The `puncsky` installation of the App subscribes to the same five events as the `bex-co` one. Every delivery named below was answered 200 or 202.

- **Fixture.** `puncsky/qa-20261223-pr-feedback`, a public repository made for this check. CI runs `check.sh` after a 60-second sleep, and fails when a line of `notes.txt` is longer than 40 characters.
- **Session.** `ags-dcmbqcchscdc73blgmog` (`claude` on `deepseek/deepseek-v4.1-flash-1017`), asked for a one-line change, opened draft PR #1. Its five turns cost $0.05.
- **A review steers one turn.** A review with two inline comments (06:36:17Z), one of them asking for a 53-character line, started turn 2 at 06:36:29Z. The agent made both changes in one commit on the same `bex-agent/*` branch (`2eff19a86801`) and replied on the PR as `bex-co[bot]` at 06:36:51Z.
- **A failed CI run steers one turn.** `check.sh` failed on that head at 06:38:03Z. Turn 3 started at 06:38:09Z, and its prompt named the failed check `notes` with its link. The agent shortened the line, pushed `26431d8deb6c`, whose CI passed, and replied.
- **A comment steers one turn, and one sent meanwhile waits.** A comment at 06:41:01Z started turn 4. A second one at 06:41:14Z, while turn 4 ran, was delivered as turn 5. Each turn pushed one commit and replied.
- **Nothing happened, for at least 60 s each, after:**
  - a redelivery of the review and of the failed check suite. The head had moved by the time the suite was redelivered, so the review is the one that shows a redelivery does not steer twice;
  - a comment by `github-actions[bot]`;
  - a comment on the closed PR;
  - a comment on the open PR of a canceled session (`ags-dcmbtu4ru6gs73e6gr9g`, deleted since);
  - a comment on PR #1 while its session was archived.
- **The queue.** `agent_session_feedback` holds exactly four rows for the two sessions: the review, the check suite and the two comments, each delivered by one turn.
- **Visible origin.** REST and GraphQL `turnOrigins` list the four turns with kind, author and link. The session page shows "Steered by a review from @puncsky", "Steered by a failed CI run" and "Steered by a PR comment from @puncsky".
- **Not checked: an account that is not linked, or that can only read.** Both need a second GitHub account, and none is available: the only one at hand is the linked one. Production's platform logs of the last six days hold no such comment either. `TestPRFeedbackAcceptsOnlyLinkedWriters` (`lego/backend/internal/agentsessions/pr_feedback_test.go`) covers both rules, but it is a test, not a live result.
- **Left in place for the rest of t007 and for w9-routine/m348/t005:** the repository, with PR #1 open, and its archived session. PR #2, its branch and its session are gone.
