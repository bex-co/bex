# w7 · m1100 — The service create answers a bad repo, env var key and disk in Render's words and order

**Worker:** worker7 **Goal:** a create that Render refuses is refused by bex for the same reason, in the same sentence and place. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A repo sent empty, or one that is no URL — **DONE** | 1h | — |
| [t002](done/t002.md) | An env var key Render refuses, or one left out — **DONE** | 1h | — |
| [t003](done/t003.md) | A bad disk, and a disk beside many instances — **DONE** | 1h | — |
| [t004](done/t004.md) | Each row of the refusal tests says where it was read — **DONE** | 20m | t001, t002, t003 |
| [t005](done/t005.md) | ADR018 and ADR006 record the reads — **DONE** | 15m | t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t001, t002, t003, t004, t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 15m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 15m | t006 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t007, t008 |

Total: **9 tasks, ~4h45m**, estimated.

## Definition of done

1. bex answers each recorded refusal of w6/462, w6/463 and w6/464 in Render's sentence and place on REST, and on MCP where Render's tools take the argument.
2. Every row of the refusal tests names its source and date.
3. Nothing unread was implemented: it is in w7/116.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-27, item 4 of the revised proposal, checked and reshaped by an independent agent at `fda4fb7bb6`, filed by `/pmx` to w7 2026-12-27.
- **Absorbs** [w6/462](../../../w6/done/462.md), [w6/463](../../../w6/done/463.md) and [w6/464](../../../w6/done/464.md), whose reads and steps still hold.
- **Evidence:** the mismatches in the tasks were measured with a scratch test through the composed server on 2026-12-27.
- **Goal linkage:** Render parity first (ADR008), on the API contract.
- **Expected outcome:** a client written for Render reads the same reason for the same mistake.
- **Why now:** the three notes touch the same few functions, and [w6/436](../../../w6/done/436.md) and [w6/437](../../../w6/done/437.md) just set the order they fit into.
- **Decision state:** using Render's sentence for a bad repo URL is the proposal's recommendation under Render parity first, not a user decision. New live reads wait for the user's leave in [w7/116](../../blocked/116.md) and hold nothing here.
- **Not covered:** GraphQL, `POST /disks`, [w1/317](../../../w1/blocked/317.md)'s writes and names of spaces (w6/465).
- **Render parity:** included: REST and MCP answers change.

## Results (2026-12-28)

No call was sent to Render: the answers are the ones [w6/462](../../../w6/done/462.md), [w6/463](../../../w6/done/463.md) and [w6/464](../../../w6/done/464.md) recorded, and Render's MCP server's public source at bex's pin (`7466dedd7a`).

- **Repo:** one sent empty, or with no scheme, answers Render's sentence right after the runtime, naming the formats bex takes. MCP relays it with bex's repository hint. A repo bex refuses for another reason keeps `store.RepoRule`.
- **Env var key:** a key that breaks Render's rule, `1A` included, and one left out answer before the environment. Only the create refuses a leading digit.
- **MCP, a key left out:** not relayed, unlike t002's text. Render's own handler refuses the entry first, `parameter envVars is not of expected type` (`pkg/validate/params.go` `EnvVars`), which is what bex already answered.
- **Disk:** beside `numInstances: 101` it answers before the name; a relative mount path and a size below 1 GB answer in Render's words before the secret file, the size sentence with bex's 1000 GB. A disk bad in both ways answers its path, because Render's text for the two together is unread.
- **Surfaces:** GraphQL, and so the dashboard, keeps bex's sentences; it takes a disk on the create too, which t003 did not say. The differences are in ADR018 § API contract, and what is unread is [w7/116](../../blocked/116.md)'s.

What holds each point of the definition of done, all in `lego/backend/internal/api` through the composed server:

1. `TestRenderServiceCreateAnswersItsRefusalsInRendersWordsAndOrder` (REST), `TestRenderMCPServiceCreateToolsRelayAMissingSource` (the three MCP tools), `TestRenderCreatesAnswerAnEnvironmentThatNamesNothingInRendersWords` (beside the environment) and `TestAKeyWithALeadingDigitIsRefusedOnACreateAlone`. Each part of the fix, taken out alone, fails the first two or `TestRenderCreatesJudgeANameOnlyBexRefusesLast`.
2. `checkRefusalSource`: a row with no source and date fails. A row says whether its answer was read, inferred from a read, or is bex's own rule.
3. The rows marked `bexRuleW7M1100` pin the unread cases to bex's words.
