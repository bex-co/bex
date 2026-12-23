# w22 · m1214 — An error names the field and what it accepts, and does not repeat what the caller sent

**Worker:** worker22 **Goal:** a secret pasted into the wrong field does not come back in a response, a client log or an agent transcript. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Write the rule, and add an error helper for one entry of a list — **DONE** | 30m | — |
| [t002](done/t002.md) | Keep repository URLs, push settings and workspace ids out of errors — **DONE** | 40m | t001 |
| [t003](done/t003.md) | Value-free errors in core and workspaces — **DONE** | 30m | t001 |
| [t004](done/t004.md) | Value-free errors in logs and saved searches — **DONE** | 45m | t001 |
| [t005](done/t005.md) | Value-free errors in metrics — **DONE** | 35m | t001 |
| [t006](done/t006.md) | Value-free errors in services and custom domains — **DONE** | 45m | t001 |
| [t007](done/t007.md) | Value-free errors in deploys, Postgres and Key Value — **DONE** | 40m | t001 |
| [t008](done/t008.md) | Value-free errors in sandboxes — **DONE** | 55m | t001 |
| [t009](done/t009.md) | Value-free errors in agent sessions — **DONE** | 45m | t001 |
| [t010](done/t010.md) | Value-free errors in registry credentials, webhooks, env groups and object storage — **DONE** | 45m | t001 |
| [t011](done/t011.md) | Look for a marker in every error the censuses reach, and close the notes — **DONE** | 55m | t002, t003, t004, t005, t006, t007, t008, t009, t010 |
| [t012](done/t012.md) | Render parity — **DONE** | 25m | t011 |
| [t013](done/t013.md) | Simplify — **DONE** | 15m | t012 |
| [t014](done/t014.md) | Test coverage — **DONE** | 30m | t012 |
| [t015](done/t015.md) | Closeout — **DONE** | 10m | t013, t014 |

Total: **15 tasks, ~9h05m**.

## Definition of done

1. The write, list and dead-id censuses send a marker one argument at a time and find it in no error message, `params` or `extensions`, outside a list of exceptions that each carry a reason.
2. A stale exception fails, and so does an argument the census never reached and does not list.
3. A repository URL with credentials in it never appears in an error.
4. Render's pinned MCP sentences are unchanged, and a list error says which entry failed.

## Result (2026-12-22)

1. **The three censuses find the marker in no refusal outside their listings.** `internal/api/error_marker_census_test.go` sends `sk-live-M1214MARKER` as one argument at a time on REST, GraphQL and MCP: every write field, every list filter, and every id a GraphQL query, MCP `get_*` tool or Render REST path takes. It looks in the message, `params` and `extensions`. The write census found one refusal no note named, `core.ValidateCIDRs`, now `ipAllowList[i] is not a valid CIDR block, such as 203.0.113.0/24`.
2. **A stale listing fails, and so does an unreached argument nobody listed.** Checked by mutation: a `%q` put back in `core.ValidateCIDRs` fails 16 refusals, a dropped listing fails with `no surface judged the marker`, and a bogus one fails with `no longer holds: remove it`.
3. **A repository URL never appears in an error.** `github.ErrNotOwnerRepoURL` replaces both parsers' `%q`, and `github/blueprint_repo_url_echo_test.go` and `apps/blueprint_repo_url_echo_test.go` send `https://user:token@…` through every path. A malformed URL now classifies as `repo_not_found_or_no_access`, not `invalid_path` (w34-routine/484).
4. **Render's MCP sentences are unchanged, and a list refusal names its entry.** The tests pinning them pass unchanged, and the census lists each one. `core.BadEntry` answers `field[i] rule`, and `core.CheckEnvKeyAt` and `CheckSecretFileNameAt` name `envVars[i].key` and `secretFiles[i].name`.

[ADR006](../../../../docs/ADR006-bex-api.md) states the rule and its exceptions; [ADR018](../../../../docs/ADR018/api-contract.md) has the parity row. Closed 32 w34-routine notes (t011). What is left is [w22/115](../115.md), promoted to [w22/m1215](../../m1215/README.md).

## What verification found (2026-12-21)

- Of 204 same-line `%q` sites in 400 and 404 errors, roughly a third of a 120-line sample repeat raw input; most of the `apps` ones are Blueprint resource names, which stay. Values also leak through `params` maps and wrapped parser errors, which that search misses.
- **Stay as they are:** Render's own MCP sentences that repeat input, pinned by tests (`metrics/mcp.go:263`, `apps/mcp.go:500`, `519`, `mcputil.go:131`, `api/mcp_argument_refusal.go:74-138`, `core/pagination.go:241`), truncated unknown query names, and identifier-shaped unknown fields.
- Render's REST 400 text is not captured (ADR006 says so), so no evidence was found that value-free text diverges.
- A scrubber at the response boundary was considered and dropped: it would also remove enum lists, stored names and Render's sentences.
- Open at `3e176b613e`: w34-routine/427, 430, 432, 433, 436, 437, 438, 441, 442, 446, 450, 452, 459, 464 to 471, 538, and parts of 424, 429, 443 and 514; also 483, 484, and the echoes left in 224, 226 and 278. w34-routine/435 is fixed (`logs/service.go:1784`).
- Most notes were filed minor. 484 is the most realistic leak, so it goes early.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement and simplification for ./lego` 2026-12-21, item 3, checked at `3e176b613e` by an independent agent told to refute it, reshaped by what it found, and filed at the user's request.
- **Goal linkage:** secret handling, and one error shape on every surface ([ADR006](../../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** about 30 notes close with one rule and one census.
- **Why now:** each QA round files another "missed sibling" of the same problem. It is last because most of these are minor, and it edits files w22/m1212 also edits.
- **Render parity:** included: error text changes on REST, GraphQL and MCP, and Render's pinned sentences must not.
