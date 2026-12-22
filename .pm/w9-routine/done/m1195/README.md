# w9-routine · m1195 — A model-provider failure ends an agent session with a readable reason and a typed code, as Devin's do

**Worker:** worker9 **Goal:** when the model provider fails (a 5xx, an HTML error page, a 429) and the agent's adapter gives up, the session's `failure_reason` is one readable sentence. It names the provider's status and what to do next. `failure_reason_code` and `failure_cause` say what kind of failure it was. The automation email, the dashboard's failure callout and the transcript show that sentence, never the provider's HTML. **Status:** done (2026-12-22)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [The driver classifies a provider failure from the adapter's `data.failure`](done/t001.md) — **DONE** | 1h | — |
| t002 | [bex-api records the provider failure code without trusting the driver alone](done/t002.md) — **DONE** | 1h | t001 |
| t003 | [The automation email, the failure callout and the transcript show the readable reason](done/t003.md) — **DONE** | 45m | t002 |
| t004 | [dev-9: a 503 HTML page and a 429 from the model route end a session readably](done/t004.md) — **DONE** | 45m | t003 |
| t005 | [Production: the shipped driver and bex-api classify a provider failure](done/t005.md) — **DONE** | 30m | t004 |
| t006 | [Render parity (Devin reference)](done/t006.md) — **DONE** | 20m | t005 |
| t007 | [Simplify](done/t007.md) — **DONE** | 15m | t006 |
| t008 | [Test coverage](done/t008.md) — **DONE** | 45m | t006 |
| t009 | [Closeout](done/t009.md) — **DONE** | 10m | t008 |

Total: **9 tasks, about 5h30m**.

## Definition of done

- On dev-9, a model route whose upstream answers 503 with an HTML page, and one that answers 429, each end a session with a one-sentence `failure_reason` that contains no HTML, a typed `failure_reason_code`, and a `failure_cause` naming the status. REST, GraphQL, MCP and the dashboard show the same.
- The automation-failure email for such a run (Mailpit on dev-9) carries the sentence and no HTML.
- bex-api accepts the new codes only when the trusted side corroborates them; a driver report alone cannot set them.
- Production runs the shipped driver and bex-api (t005).

## Results on dev-9 (2026-12-21)

The dev model stub (`scripts/dev-env/agent/model-stub.py`) answers a prompt `stub-fail:503` with 503 and an HTML page, and `stub-fail:429` with 429. A manual session and an automation run used each prompt, all four with the `claude` agent, which gave up after about three minutes.

| Upstream | `failureReason` | `failureReasonCode` | `failureCause` |
| --- | --- | --- | --- |
| 503, HTML | The model provider was unavailable (503); retry the session, or wait for the next run if an automation started it. | `AGENT_SESSION_MODEL_PROVIDER_UNAVAILABLE` | `http_503` |
| 429 | The model provider's rate limit was reached (429); retry the session in a few minutes, or wait for the next run if an automation started it. | `AGENT_SESSION_MODEL_RATE_LIMITED` | `rate_limited` |

- **REST and MCP** (`get_agent_session`) gave these values for all four sessions. **GraphQL** gave them for the two it was asked about: the manual 503 and the automation's 429. The automation's run list carries the code and cause.
- **The stored transcript** of the manual 503 session, read over REST, holds the sentence as its error part and no HTML.
- **Dashboard:** the callout shows the sentence, and on the automation's session it adds that the next scheduled run will happen as usual. The automation's 503 and the manual 429 were opened; neither page has HTML.
- **Email:** Mailpit has one failure mail per automation, each with the sentence and no HTML. Both come from an earlier pair of runs whose bex-api binary predated the new endpoint. The later pair sent none, because failures are mailed on the 1st, 3rd and 9th in a row.
- **Corroboration:** in that earlier pair bex-api refused the proxy's reports, and the sessions stored the sentence with no code. The driver's word alone sets nothing.
- **Not run on dev-9:** Muse and Codex. Their error shapes are covered by the driver's unit tests, and the "after 10 attempts" wording is Muse's.
- **Seen, not changed:** the page also says "Conversation only partially loaded" on a failed session. The gateway relays the current turn's error part as a stream error, which the dashboard reads as a broken stream. This milestone did not touch that code.

After this walk, `/simplify` changed how the driver unwraps `data.failure` and named the proxy's texts as constants; tests cover both, and dev-9 was not run again. The migration was renumbered to 0433.

## Production check (t005, 2026-12-22)

**Unblocked** on verified evidence: the pin `882ad4b76eee` (2026-12-22 04:52Z) contains `6125b12900`. No gate remained; t005 and t009 followed.

- **Versions.** bex-api and the SSH gateway, which holds the model proxy, run `bex-operator@sha256:edeee51416f0…`, and new sessions use `bex-agent-sandbox@sha256:9b2a3ccc988d…`: the digests that pin commit set. The dashboard runs its digest too.
- **Driver.** The compiled `errors.js` was taken out of that sandbox image and run locally. Muse's error shape with a 503 HTML page and with a 429, and Claude Code's 503, each gave the readable sentence with the code and cause of the dev-9 table, and no HTML. A 400 was left as it is.
- **bex-api.** Migration 0433 is applied. An unsigned report to `/v1/agent-session-model-credentials/upstream-failure` is refused by the route's own signature check (`401 invalid signature`).
- **No session was failed on production, because no supported route can cause it.** A session's model endpoint must be its agent's registered provider (`RegisteredModelEndpoint`), so it cannot be pointed at an upstream that refuses, and a bad workspace key gives a 401, which is a different failure. The full path, from the provider's answer to the stored code, is proven on dev-9 only.
- **No real one yet.** About an hour after the rollout, no turn had a recorded provider status and no session had either code. The next real failure shows in `agent_session_turns.model_failure_statuses` and `agent_sessions.failure_reason_code`; the closeout does not wait for it.

## Parity with Devin (t006)

- **Match:** a legible upstream error with a retry hint, and a typed cause for clients ([CLI changelog](https://docs.devin.ai/cli/changelog/stable), v2026.4.17-0). Field names and values are the same on REST, GraphQL and MCP, and the dashboard shows the same sentence.
- **Different:** Devin v3000.10.21 shows "the Devin API's own explanation" of a server-side model error. bex shows its own sentence and never the provider's text, because that text can be a whole HTML page; it stays in the sandbox's log.

## Mutation checks (t008)

Seven reverted behaviors each failed a test: a 5xx or a 429 believed without the proxy's report, the proxy not reporting, the email keeping the HTML page, the proxy's refusal text reworded, the driver not recognizing that text, and the dashboard's text keeping the page.

## Source + Goal linkage

- **Source:** item 5 of `/pm-brainstorm for w9-routine from the email alerts` (2026-12-14), from "[bex] Automation rt-fix-logic-bugs's run failed" at 06:00 UTC. It was re-verified on 2026-12-15 by an independent read-only check against `origin/main@5e1fc44170` and production, and filed by the user's `/pm them to w9-routine`.
- **Re-verified 2026-12-20** by an independent read-only check against `origin/main@8a8d76c5cd`: nothing shipped or started elsewhere, and every step of the path holds. Lines moved: the trust check in `completion.go` is at `:777-779`, the 429/5xx relay at `modelproxy.go:269-280` and `reportAuthFailure` at `:372-386`, and `agentSessionFailureReason` is in `dashboard/src/features/agent-sessions/lib/mapper.ts`. Build on what landed since: `acp.ts:55-62,232-255` (`typedSessionFailure`, `24ee95f4b4`) already turns Codex's session failure into a typed error (t001); `failure-callout.tsx:74` maps `failureReasonCode` to an i18n key (t003); `57e235f68d` fails a test if the summary queries ask for `failureReason`, `failureReasonCode` or `failureCause`, so new fields go on the detail document only, which `66c8c65b8a` keeps one module per document under `dashboard/src/graphql/documents/`. Production was not readable (the Hetzner token answers 401 since the 2026-12-18 rebuild), so t005 waits for the post-rebuild token.
- **What happened:**
  - Four scheduled automation runs in `bex` (04:00, 04:30, 05:00 and 06:00Z on 2026-12-14) failed after turns of 22 min, 5 min 12 s, 5 min 57 s and 5 min 57 s. The 07:00 run completed.
  - The stored reason (924 characters) reads `Internal error: Muse SDK turn failed: API error 503: <!DOCTYPE html>…[truncated] (after 10 provider attempts)… (code -32603) {"failure":{"source":"provider","kind":"modelError","retryable":true,…,"execution":"possiblySubmitted"}}`. `failure_reason_code` and `failure_cause` are empty.
  - The 06:00 session was prompted again on 12-15, and a later turn's reason replaced its own.
- **Path:**
  - The Muse adapter (an external package) already retries: "after 10 provider attempts", which is the 5–6 minutes before each failure.
  - The model proxy passes a 5xx through unchanged for the agent's own retry (`lego/backend/internal/sshgateway/modelproxy/modelproxy.go`, about line 270), and it already reports vendor auth rejections to bex-api (`:368-382`).
  - The driver's `describeError` (`lego/agent-image/driver/src/errors.ts`) turns the JSON-RPC error into a string.
  - bex-api believes a driver-reported code only when it is `AGENT_SESSION_SETUP_FAILED` (`lego/backend/internal/agentsessions/completion.go:48`, `:772`; [ADR109](../../../../docs/ADR109-agent-repo-environment.md) D5).
  - The email puts the raw reason in its body (`lego/backend/internal/notifications/automation_email.go:214`). The dashboard's `failure-callout.tsx` shows `agentSessionFailureReason`, which filters only `[object Object]`. The transcript's error part is raw too.
- **Frequency:** these four are the only provider HTTP failures recorded: 883 Muse sessions in 30 days, and none from Claude Code or Codex. The outage lasted at least 1 h 50 min, so a longer retry would have saved none of them. The gap is legibility.
- **An earlier item left this open:** [w7/m391](../../../w7/done/m391/README.md) t004 promised "a readable failure for Meta 429s" and is marked done, but its note says an upstream 429 "is relayed unchanged to Muse". This milestone covers the 429 as well as the 5xx.
- **Devin** ([CLI changelog](https://docs.devin.ai/cli/changelog/stable)):
  - v2026.4.17-0: "Errors from upstream servers (quota exhaustion, 5xx responses, connection drops, etc.) now show up as legible warnings in the REPL with a retry hint … and reach ACP clients with a typed cause."
  - v3000.10.21: "Server-side model errors show the Devin API's own explanation."
- **Goal linkage:** cloud coding agents at Devin parity ([ADR047](../../../../docs/ADR047-cloud-coding-agent-sessions.md)). A scheduled automation's failure email is the one place most users meet a failed run.
- **Expected outcome:** the next provider outage produces failure emails and callouts that say "the model provider was unavailable (503) after 10 attempts; retry the session or wait for the next run", with a code that tooling can act on, instead of a Facebook error page.
- **Why now:** the four failures went out as raw HTML on 12-14, and w7/m391's 429 promise is still unmet. The same path serves every agent, not only Muse.
- **Render parity (Devin reference) is included:** the reason and code are read on REST, GraphQL, MCP and the dashboard.
- **Out of scope:** a longer bounded retry. The adapter's 10 attempts already cover a blip, Devin documents only a 40 s stalled-stream retry, and prompting again after `execution: possiblySubmitted` could repeat work. File it if a shorter outage ever fails a session.
