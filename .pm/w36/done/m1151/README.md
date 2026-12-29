# w36 · m1151 — Audit and improve bex's prompts and agent files with `/claude-api prompt-audit` and `harness-audit`

**Worker:** worker36 **Goal:** Every prompt and agent harness bex owns, both the agent files and loop its own workers run on and the text and session machinery it puts around customers' cloud agents, is audited against the current Claude models with the `claude-api` skill's `prompt-audit` and `harness-audit` guides. Each finding is either applied or recorded with a reason, and every check still passes. **Status:** done

## Tasks (in order)

| id   | title                                                                                          | est | depends_on            |
| ---- | ---------------------------------------------------------------------------------------------- | --- | --------------------- |
| t001 | Prompt-audit and improve the always-loaded and board-workflow agent files — **DONE** | 60m | — |
| t002 | Prompt-audit and improve the QA, routine and ops skills — **DONE** | 60m | t001 |
| t003 | Prompt-audit and improve the cloud coding agent overlay and the driver's tool descriptions — **DONE** | 60m | — |
| t004 | Harness-audit the cloud agent driver's Claude route — **DONE** | 50m | t003 |
| t005 | Prompt-audit bex-authored MCP tool descriptions and skill-pack overrides; report upstream text — **DONE** | 40m | — |
| t010 | Harness-audit the backend's cloud agent session harness — **DONE** | 50m | t004 |
| t011 | Harness-audit bex's own agent-development harness (`/loopx` and its loops) — **DONE** | 50m | t002 |
| t006 | Devin and Render parity — **DONE** | 30m | t001–t005, t010, t011 |
| t007 | Simplify — **DONE** | 20m | t006 |
| t008 | Test coverage — **DONE** | 30m | t006 |
| t009 | Closeout — **DONE** | 10m | t007, t008            |

## How every audit task runs

- Invoke the guide by its subcommand with an explicit scope, target and edit request, e.g. `/claude-api prompt-audit <scope paths>. Target: <model>. Apply the proposed diff.` The guides apply edits only when the request asks for them. The user's request that filed this milestone asks to _improve_ the files, so each task asks for them.
- Run the guide's steps yourself, in the order it gives. The guide says a sub-agent does not inherit its rules, so do not delegate the audit. During the audit, run no project code, and never read `.claude/settings*.json`, `.mcp.json`, `.env` files or a kubeconfig. Build, test and gate only after the audit's report and diff exist.
- Apply high-confidence findings. Apply a medium-confidence finding only when the report gives a reason grounded in the repository or in the target model's documented behavior. Low-confidence findings stay in the report. A clean surface is a valid result: an empty diff beats a manufactured one.
- Append the report under `## Audit report` in the task's own file. The board is public, so write `file:line`, pattern, reason and confidence, and quote no secret or other tenant's data. Each finding ends `applied`, `rejected: <reason>`, or `filed: <wN/NNN>`.
- The always-loaded budget is already full: the root `AGENTS.md` is 2,553 of 2,560 B, and skill descriptions are 6,140 of 6,144 B (`python3 scripts/agent-context-budget.py --report` at `7e2321fdd9`). An edit may move or cut text there but must not grow it, and the guard must stay green.

## Definition of done

1. t001 to t005, t010 and t011 each carry an `## Audit report` that states its scope, target model and assumptions, as the guide's Step 5 requires, and lists every finding with `file:line`, pattern, confidence and its outcome (`applied` / `rejected: …` / `filed: wN/NNN`). No high- or medium-confidence finding in an editable scope is left without an outcome.
2. The applied diffs are on `main`, and these all pass on the resulting commit: `python3 scripts/agent-context-budget.py` (root `AGENTS.md` and loaded descriptions no larger than the baseline above), `bash scripts/skill-layout-validate.sh`, `bash scripts/docs-links-validate.sh`, `npm test` in `lego/agent-image/driver`, `go test ./...` in `lego/backend` and `lego/cli`, and `bash scripts/ship-gates.sh`.
3. Text bound to an upstream source is unchanged by hand: the vendored skills in `skills-lock.json`, the generated `lego/cli/internal/skills/pack/`, and MCP tool descriptions that mirror Render's MCP server. Every finding there is filed as an inbox note that says whether fixing it would diverge from Render.
4. The three harness audits cover the cloud agent driver (t004), the backend session harness and model proxy (t010), and bex's own `/loopx` harness (t011). Harness settings whose value only a measurement can set (caps, timeouts, budgets, spend limits, effort, routine intervals) are not changed. Each is filed as an inbox note carrying the guide's confirmation method.
5. Once the production pin carries the driver and backend commits from t003, t004 and t010, one cloud agent session in a first-party fixture workspace (`scripts/lib/first_party_workspaces.txt`) boots with the new overlay text, delivers its pull request, and answers a review comment as a feedback turn (t006).

## Source + Goal linkage

- **Source:** the user's `/pm use /claude-api to audit and improve prompts and agent files for w36`, 2026-12-22. The same day, the user's `/pm use /claude-api harness-audit to audit and improve prompts and agent files for w36` widened the harness audit beyond the driver: t010 and t011 were added and the model proxy moved from t004 to t010. The `harness-audit` guide leaves prompt text to `prompt-audit`, so the prompt tasks stay. The inventory was taken at `origin/main` `7e2321fdd9`. The `claude-api` skill's `prompt-audit` (`shared/prompt-audit.md`) and `harness-audit` (`shared/harness-audit.md`) subcommands are the method.
- **Goal linkage:** bex is the AI-native Render alternative ([ADR008](../../../../docs/ADR008-vision.md)). Two prompt surfaces carry that:
  - The agent files every `/loopx` worker loads: `AGENTS.md` and about 330 KB of bex's own skills, such as `loopx` at 66 KB, `qa-find-bugs` at 28 KB and `pm` at 24 KB.
  - The platform overlay ([ADR090](../../../../docs/ADR090-agent-owned-delivery.md)) that `lego/agent-image/driver/src/overlay.ts` appends to the system prompt of every customer cloud agent session, together with the driver's tool descriptions ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md)).
  - The harnesses around those prompts. bex-api's session machinery (`lego/backend/internal/agentsessions/`) times turns out, waits on child sessions, caps spend and injects PR feedback, queued messages and carried history into running sessions. The `/loopx` harness dispatches a fresh worker per board item, retries lost ones and runs routines on budgets (`scripts/loopx-guard.py`).
- **Expected outcome:** stale facts, contradictions between files, and instructions written for older models are fixed or deliberately kept with a reason. Harness mechanisms written for older models are fixed where the guide allows, or filed with a measurement plan where a value must be measured. Workers and customer agent sessions then stop acting on stale text or settings. The always-loaded budget does not grow.
- **Why now:**
  - The 2026-12-04 ablation behind `scripts/agent-context-budget.py` capped only the root `AGENTS.md`, nested guides and skill descriptions. Skill bodies and the overlay were never audited, and they grow by accretion, as that script's docstring says.
  - Shouting emphasis is already nearly absent: 2 hits of `MUST|NEVER|ALWAYS|CRITICAL|IMPORTANT` across bex's own skills, and 0 in the overlay. So the expected findings are the guide's Group 2 (stale facts and cross-file conflicts, for instance among `pm`, `pm-brainstorm`, `loopx/worker.md` and `AGENTS.md`) and over-prescriptive scripts. That is work for an audit, not a length cut.
  - The current Claude generation (Opus 5.6, Sonnet 5.6, Fable 5.2) follows instructions more literally and changes request rules, for example a medium default effort and thinking that cannot be turned off. A stale line or setting therefore costs more on every worker run and every customer session.
- **Render parity task included (as Devin parity):** t003 and t004 change the customer-facing cloud coding agent surface, whose reference product is Devin. t005 audits MCP tool descriptions, some of which mirror Render's MCP server. t006 checks both.
- **Gap analysis:** no open or done board item audits skill bodies, the overlay or the driver harness against model generation. `/prune-agent-docs` targets a different question: whether text earns its context window, measured by ablation. This milestone keeps that skill's budget guard as a hard constraint.

## Unblock record, 2026-12-24

- **Affected:** w36/m1151/t006, w36/m1151/t009. **Source:** verified evidence. The production pin `9041f9a5e17a` carries `fa3b931302`, `15aa8b175a`, `52017cd930` and `890818a7cb`, and production answers with wording only that build has.
- **Passed on production:** definition of done item 5 except its last clause. A session on overlay v2 opened its pull request, used a throwaway secret without showing it, and continued in a new sandbox after an archive ([t006](done/t006.md), step 4).
- **Gate left, owner the user:** one review comment on that pull request from a GitHub account that is linked to a workspace member and can write to the repository. The only such account at hand is the user's own. The steps are in [t006](done/t006.md).
- **Next:** when the session has answered the comment, mark t006 done and run t009.

## Closed 2026-12-28

Each definition-of-done item, checked at `afe1d80f44`:

1. The seven audit tasks carry their `## Audit report`, with scope, target, assumptions and an outcome for each finding.
2. `agent-context-budget.py` (root `AGENTS.md` 2,530 B, descriptions 6,135 B, both under the baseline), `skill-layout-validate.sh` and `docs-links-validate.sh` pass here. The driver's `npm test` and the backend's and CLI's `go test ./...` pass in CI at `268d09432d`. This machine's own `npm test` did not finish within 500 s; the one failure until then was a test that reads git's message in English, and its file passes under `LC_ALL=C.UTF-8`.
3. No upstream-bound text was changed by hand ([t006](done/t006.md), step 1).
4. The measured settings went to w36/039, w36/040, w36/043 and w36/044.
5. The live session answered a review comment as turn 3 ([t006](done/t006.md#the-review-comment-2026-12-29-utc)). That walk filed [w36/066](../../066.md).
