# w9-routine · m348 — A `/bex` comment on a pull request starts a session that takes it over, as Devin's `/devin` does

**Worker:** worker9 **Goal:** a write-access collaborator who comments `/bex <task>` on an open pull request no session owns gets a new agent session working on that PR's branch, and a reply on the PR with the session link. A `/bex` comment on a PR a session already owns is feedback for that session. **Status:** blocked (t001–t004 and t006–t008 done; the live check passed on production on 2026-12-24 and 2026-12-25 UTC for every rule that one GitHub account can show. Left: t005, a comment from an account that is not linked to a bex member; then t009)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A session can take over an existing same-repository pull request: it starts from the PR head and lands its work on the PR's branch by fast-forward — **DONE** | 90m | — |
| [t002](done/t002.md) | Intake: a `/bex` comment on an open PR no session owns starts a session as the commenter's member, and the App replies with its link — **DONE** | 90m | t001 |
| [t003](done/t003.md) | Inline review comments (`pull_request_review_comment`) take `/bex` and feed the owning session, and the session page shows the comment that started it — **DONE** | 45m | t002 |
| [t004](done/t004.md) | Docs: ADR047 D11, ADR026 webhook events and ADR094 D3's branch rule record the takeover — **DONE** | 20m | t003 |
| [t005](t005.md) | Live check on production: `/bex` on a QA pull request starts a session that pushes to its branch, and a second `/bex` steers it | 45m | t004 |
| [t006](done/t006.md) | Render parity (Devin): `/bex` matches Devin's `/devin` and the session reads the same on REST, GraphQL, MCP and the dashboard — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t006, t007 |
| [t009](t009.md) | Closeout | 10m | t008 |

## Definition of done

On production:

- A `/bex fix the failing test` comment (any case, first word) on an open same-repository PR that no session owns, from a write-access collaborator linked to a member with `can_create`, starts one session. It works from the PR's head, its work lands on that PR's branch by fast-forward, and the App replies on the PR with the session link.
- The same comment redelivered starts nothing more. A `/bex` comment on a PR a session owns steers that session. A bot, a commenter without write access or without a linked member, a closed or merged PR, and a plain issue start nothing.
- A fork PR gets a reply that bex cannot push to a fork, and no session.
- The session page shows the comment that started it.

## Source + Goal linkage

- **Source:** w9-routine/085, promoted 2026-11-12 by `/loopx w9-routine`. The note grew past an hour once triage found that sessions can only push `bex-agent/*` branches (`lego/backend/internal/agentsessions/service.go:491-495`, `agentsession.BranchPrefix`) and always start from the default branch, so a session cannot work on someone else's PR today.
- **Devin reference** (docs.devin.ai/integrations/gh, read 2026-11-12):
  - `/devin` must begin the comment and is case-insensitive.
  - It works in PR conversation comments and in inline review comments.
  - The commenter needs `write` or `admin` on the repository and a linked account.
  - Devin "starts a new session with that repository, uses the PR as context (taking over the PR if appropriate)" and "replies on the PR with a link to the session".
  - If a session already works on the PR, the comment goes to that session instead.
  - Comments on issues, and on closed or merged PRs, are ignored.
- **Design, after the security review (2026-11-12):** the session never pushes the person's branch, because the gateway cannot stop a force-push.
  - Its branch is the normal `bex-agent/<id>`, started from the PR head. The `bex-agent/` prefix rule is unchanged everywhere, so ADR094 D3 needs no amendment.
  - `open_or_update_draft_pr` moves the PR's head branch only by fast-forward, through GitHub's ref API with `force: false`, after re-reading the PR and comparing heads. That lands the agent's commits on the PR as Devin's takeover does, and GitHub refuses any non-fast-forward.
  - A stacked-PR variant is no longer needed.
- **Goal linkage:** pillar 5 (cloud coding agents), Devin parity for PR collaboration (ADR047 D11, after w9-routine/m344).
- **Expected outcome:** reviewers hand work to an agent from the PR itself, without opening the dashboard, and the agent's commits land on the PR under review.
- **Why now:** w9-routine/m344 already receives, authorizes and routes PR comments; this adds the one Devin entry point that session-less PRs lack.
- **Gate:** the live check needs the same GitHub App event subscriptions w9-routine/m344 is blocked on (Issue comment, Pull request review, and Pull request review comment for t003).
- **Parity:** included (t006), against Devin, because the change adds a GitHub-facing entry point and a session field read on REST, GraphQL, MCP and the dashboard.

## Unblocked 2026-12-23 (`/unblock w9-routine`)

- **Affected:** t005, t006 and t009.
- **The gate cleared.** On 2026-12-23 the user signed in to GitHub and had the three events ticked on the `bex-co` App: Issue comment, Pull request review and Pull request review comment. Permissions were not changed.
- **Checked the same day** through GitHub's API: the App and its `bex-co` installation both list `check_suite`, `issue_comment`, `pull_request_review`, `pull_request_review_comment` and `push`, with `issues` and `pull_requests` at write.
- **Reference:** Devin acts on PR comments and reviews from write-access, linked members ([GitHub integration](https://docs.devin.ai/integrations/gh)).
- **Next:** t005 on production, best together with w9-routine/m344 t007 since both need the same QA repository, then t006 and t009.

## Live check (t005 and t006, production, 2026-12-24 UTC)

06:52–06:57Z in the QA user's `tian-personal`, on pin `21240698efad`, with the fixture of w9-routine/m344, the public repository `puncsky/qa-20261223-pr-feedback`. The QA user's GitHub link is the `puncsky` account, which administers it, so it is the linked commenter with write access. Both sessions ran `claude` on `deepseek/deepseek-v4.1-flash-1017` and cost $0.03 together.

- **`/bex` starts one session that takes the pull request over.** PR #3 came from the branch `qa-m348-takeover`, with a line that fails its CI check, and no session worked on it.
  - `/BeX fix the failing check: …` (06:53:28Z) got 👀, and at 06:53:34Z the App replied with the link to `ags-dcmc2rkru6gs73e6gs80`, created as the QA member.
  - The session's commit `79e782ad6364` landed on `qa-m348-takeover`: one commit ahead of the old head, none behind. It replied on the pull request at 06:54:05Z. Title, body and ready state stayed the author's.
- **A second `/bex` steers it.** `/bex also fix the typo in README.md` (06:54:41Z) ran as turn 2 of the same session. Its commit `d4469f2c119d` was a second fast-forward, and CI passed on it.
- **An inline `/bex` does the same.** On PR #4, a review with `/bex capitalize this line` on `notes.txt` and an ordinary comment on another file started `ags-dcmc3e4ru6gs73e6gse0`. Its one turn changed the line, left the other file as that comment asked, and fast-forwarded the branch.
- **A redelivery starts nothing more.** The first comment, the second and the inline one were each redelivered through the App (202). At 06:57:00Z, 30 s or more after the last of them, the sessions still had two turns and one turn, and there was no third session. A comment that steers starts its turn within about 12 s.
- **Nothing started, with no reaction and no reply:** `/bex` from `github-actions[bot]` on the open PR #4, on the merged PR #5, on PR #4 after it was closed, and on the plain issue #6; and `/bexify this` and `please /bex …` on PR #4.
- **A fork's pull request gets the fork reply and no session.** PR #7 came from a temporary fork in the `bex-co` organization, which has held disposable QA repositories before (w4/m431/t004, w5/m84). The reply names the fork, says bex can update only the base repository's branches, and says what to do instead.
- **The session page shows the comment that started it:** "Started from @puncsky's comment", linking the comment (for PR #4, the inline one), and "Steered by a PR comment from @puncsky" on turn 2. No console errors.
- **The surfaces agree.** Branch, title, phase, state, pull request number, link and state, head, creator, turns and `turnOrigins` were equal on REST, GraphQL and MCP for both sessions.
- **Not checked: a commenter without write access or without a linked member.** Both need a second GitHub account, and the only one at hand is the linked one. `TestBexCommentStartsNothingForWhoMayNot` (`lego/backend/internal/agentsessions/pr_takeover_test.go`) covers both, but it is a test, not a live result.
- **Cleaned up:** both sessions, the fork, the issue and every branch of this check are deleted, and pull requests #3, #4 and #7 are closed. The repository, PR #1 and its archived session stay for w9-routine/m344.

### Compared with Devin's documentation (t006)

[GitHub integration](https://docs.devin.ai/integrations/gh) and [Devin Review](https://docs.devin.ai/work-with-devin/devin-review), read 2026-12-24.

| Devin | bex | Result |
| --- | --- | --- |
| `/devin` begins the comment, in any case, in conversation and inline comments | the same | matches, live |
| `/devin <prompt>` starts a session with the pull request as context, takes it over, and replies with a link | the same | matches, live |
| `/devin` comments go to the session already working on the pull request | the same | matches, live |
| Comments on issues and on closed or merged pull requests are ignored | the same | matches, live |
| The commenter needs write or admin, a linked account, and permission to use sessions | the same | tested; the live half is t005's open part |
| `/devin` alone is answered with usage instructions | the same, since `5d13ca01c5`; before it, bex started a session told to finish the pull request | matches, [live](#a-bare-bex-rechecked-t006-production-2026-12-25-utc) |
| `/devin review` starts a Devin Review | a session with the task "review" | gap, filed as [w9-routine/167](../../done/167.md) |
| Fork pull requests | documented by neither page; bex replies why it cannot push | recorded in [ADR047 D11](../../../../docs/ADR047-cloud-coding-agent-sessions.md) |

### A bare `/bex`, rechecked (t006, production, 2026-12-25 UTC)

- **The gate cleared by itself.** Production's pin `4bfa55e7c815` (`4ba1b7dc61`) carries `5d13ca01c5`, and both ready `bex-api` pods ran the image digest that pin wrote, `sha256:b1f9907e3429…`.
- **The check.** PR #8 on the fixture came from the branch `qa-m348-bare`, and no session worked on it. The linked account commented `/bex` and nothing else at 04:30:36Z.
  - 👀 from the App at 04:30:39Z, and one reply at 04:30:40Z: "Say what bex should do after the command", with the `/bex fix the failing lint check` example.
  - No session: at 04:32:12Z, and again after the pull request was closed, the session list of every workspace the QA user belongs to (the newest 100 of each, live and archived) was the same as before the comment. The pull request kept its one commit.
- **Cleaned up:** PR #8 is closed, its branch is deleted, and the QA sign-in is revoked. PR #1, its branch and its archived session are as they were.

## What is left

1. **From the user (t005): a GitHub account that no bex member has linked.** It is the account w9-routine/m344/t007 needs, so one account settles both. This milestone's open line of the definition of done is "a commenter without write access or without a linked member … start nothing". Steps in [t005](t005.md).
2. **t009**, when that holds.
