# w6 · m1173 — The last unread list filters and windows answer as Render's do, and a test holds every REST read's parameters to a recorded answer

**Worker:** worker6 **Goal:** a script written for Render gets Render's status from every bex list when a variable is empty, a type is unknown or a window is reversed, and a parameter Render adds later fails a test until its answer is recorded. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Read the remaining cells on Render — **DONE** | 45m | — |
| [t002](done/t002.md) | The list filters bex refuses and Render takes — **DONE** | 1h | t001 |
| [t003](done/t003.md) | Inverted and equal windows, list by list — **DONE** | 1h | t001 |
| [t004](done/t004.md) | The sandbox lists answer a workspace the caller cannot see with 404 — **DONE** | 30m | t001 |
| [t005](done/t005.md) | The log reads' times that do not parse answer Render's sentence — **DONE** | 45m | t001 |
| [t006](done/t006.md) | A test that no served REST read falls back to the document's words — **DONE** | 45m | t002, t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t001, t002, t003, t004, t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 20m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~6h** of a worker's time, tests included, waits for a deploy left out.

## Definition of done

1. No served Render GET refuses a query value in the pinned document's own words, outside a list of exceptions that each carry a reason and fail when stale.
2. Every list that declares a window has a recorded and tested answer to an inverted and to an equal one, or the reason it cannot be read.
3. The sandbox lists answer a workspace the caller cannot see as Render does.
4. ADR018 holds the reads, and what w6/427, w6/433, w6/434 and w6/435 ask for is met.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvement` 2026-12-26, item 4, checked and reshaped by an independent agent at `1e0283472c`, and filed at the user's request (`/pm to w6`). It absorbs [w6/427](../427.md), [w6/433](../433.md), [w6/434](../434.md) and [w6/435](../435.md).
- **What was dropped:** a matrix of every parameter and bad value. ADR018 § API contract already holds nine dated reads by kind of parameter, and most cells are pinned. A probe of the request gate, five bad values to each of 467 served pairs, left 19 that nothing records.
- **Kept apart:** [w6/429](../../429.md) and [w6/431](../../431.md) (the metrics service), and [w6/430](../../430.md) (the query string itself). Take w6/430 early: a pair bex drops can answer rows the caller asked to leave out.
- **Size of the gain:** real but small. An unknown registry type, a reversed window, a lone disks `serviceId`, a sandbox list's 403 and probably the blank values change a status; w6/427 is mostly wording. No client is known to send them.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)), and one core whose REST, GraphQL and MCP answers agree ([ADR006](../../../../docs/ADR006-bex-api.md)).
- **Expected outcome:** an empty variable, an unknown type or a reversed window reads on bex what it reads on Render, and the next re-pin cannot add an unread parameter unseen.
- **Why now:** this class is down to its last cells, one session with Render covers them, and one test ends the notes that each fix has been filing.
- **Render parity:** included, because the answers of REST, GraphQL and MCP change.

## What Render answers (t001, 2026-12-27)

Live, with the reference account's Render CLI login, 2026-12-27 from 10:00 to 10:12 UTC, GETs only. The account holds a web service with 28 custom domains (apex and subdomain, verified and not), a static site with one `rewrite` route, two workspaces and one sandbox group, and still no header, disk, Key Value, webhook, registry credential, blueprint, environment group, build source, workflow, override or log stream: there "lists nothing" is all a read can show, and a refusal is the only certain answer.

**The 19 parameters.** Each was sent an unknown, blank, one-space and padded value, two values joined by a comma in both orders, a trailing comma, two values repeated in both orders, a blank beside a value, and beside an undeclared parameter, `limit=0`, `limit=x` and `cursor=bad`.

| list | parameter | answer |
| --- | --- | --- |
| custom domains | `name` | An exact, case-sensitive match on any of the comma pieces and repeats. An unknown, blank or padded value lists nothing (200 `[]`). |
| custom domains | `domainType` | One value. Unknown, blank, padded or `APEX`: 400 `invalid domainType: <v>. Valid domain types are [apex, subdomain]` (`<v>` as sent, a blank one leaving `: .`). A comma or a repeat, the same value twice and a trailing comma included: 400 `domainType filter only accepts one value`. |
| custom domains | `verificationStatus` | The same: `invalid verificationStatus: <v>. Valid verification statuses are [verified, unverified]` and `verificationStatus filter only accepts one value`. |
| routes | `type` | `redirect` alone lists no row of the `rewrite` route and `rewrite` or `redirect,rewrite` lists it. One value outside the two, a blank or padded one included, anywhere in the filter (`redirect,nope`, `type=redirect&type=`, `redirect,`) drops the whole filter, and every route is listed. |
| routes | `source`, `destination` | Any of the pieces. Unknown, blank or padded lists nothing. |
| headers | `name`, `path`, `value` | 200 `[]` for every value (no header to read). |
| owners | `name`, `email` | An exact, case-sensitive match on any piece, the two filters together. Unknown, blank or padded lists nothing. |
| overrides | `serviceId` | 200 `[]` for every value (no override to read). |
| log streams | `logStreamId`, `resourceId` | 200 `[]` for every value (no stream to read). |
| build sources | `includePreviews` | `true` and `TRUE` read. Anything `strconv.ParseBool` does not take, a blank one included: 400 `includePreviews must be a boolean: strconv.ParseBool: parsing "<v>": invalid syntax`. A comma or a repeat: 400 `includePreviews accepts a single boolean`. |
| workflows | `name`, `workflowID`, `environmentId` | 200 `[]` for every value (no workflow to read). |
| workflows | `ownerId` | 404 `not found: owners <v>` for the first piece it cannot find, a padded one included. A blank piece is passed over: `ownerId=` and `<own>,` read. |

- **Order.** An undeclared parameter answers first (`invalid filter parameter: foo is not a valid field` on custom domains, routes, headers, owners and build sources; `could not parse filter parameters: schema: invalid path "foo"` on overrides, log streams and workflows), then a time that does not parse. `domainType`, `verificationStatus` (in that order, whichever is sent first) and `includePreviews` answer before `limit` and `cursor`; `domainType` and `verificationStatus` before the service too, whose own refusal is 400 `service not found: <id>`. The workflows' owner answers after `limit` and `cursor`.
- **Custom domains' `createdBefore` and `createdAfter`** answer 400 `invalid query string` to every time that parses, one alone included, after an undeclared parameter and before `domainType`, `limit`, `cursor` and the service. No window can be read there.

**Windows.** Inverted, and equal bounds, for each pair a list declares:

| list | inverted | equal |
| --- | --- | --- |
| services, environment groups, registry credentials, build sources, deploys, jobs, events | 200 `[]` | 200 `[]` |
| projects, environments, disks, Postgres, Key Value, `/redis` | 400 `createdBefore must be after createdAfter`, `updatedBefore must be after updatedAfter` | 200 `[]` |
| the owner's and the organization's audit logs | 400 `end time (<end>) cannot be before start time (<start>)` | 200 `[]` |
| custom domains | 400 `invalid query string` | the same |
| webhook events | not read: 404 `not found: webhook: <id>` answers first, and the account holds no webhook | not read |

- So Render's sentence says "after" and refuses only "before": equal bounds pass on every list that refuses.
- On the six lists the created pair answers before the updated one. The refusal comes after an undeclared parameter, a value that does not decode (a time, `includeReplicas`), Postgres' `suspended`, `limit` and `cursor`, and before the owner, the project, the environment, `region`, `diskId` and `serviceId`; `limit=0` does not hide it.
- The audit logs print both times in RFC 3339 to the second, in the offset sent (`2026-01-01T00:00:00-05:00`, `.25` dropped). A bound left out is filled first, so a `startTime` in the future is refused against now and an `endTime` over a day back against now less 24 hours. It answers after an undeclared parameter, a time that does not parse, `limit` and `cursor`, and before `direction` and the owner. A range over 90 days answers 400 `time range cannot exceed 90 days`, both bounds in the future 400 `start time cannot be in the future`, and a Hobby workspace 400 `audit logs not available for this plan` after both (read until 10:16 UTC). bex answers none of the three yet: [w6/451](../../451.md).

**Registry credentials' `type`** takes every value (unknown, blank, padded, lower case, joined, repeated) as 200 `[]`, beside an owner it cannot find too. An undeclared parameter, a time that does not parse, `limit` and `cursor` answer first. **Disks' `serviceId`** lists nothing for a service it cannot find, alone, beside others, blank, padded or beside a `diskId`; the decode, `limit`, `cursor` and the owner's 404 answer first.

**The sandbox lists.** `/sandboxes`, `/sandbox-groups` and `/sandbox-groups/{id}/snapshots` answer 404 `not found` for an `ownerId` the caller cannot see, an id that is no workspace's, and a group the workspace does not hold (a real one read with the account's other workspace included). One left out or blank answers 400 `ownerId is required`, two answer 400 `ownerId accepts at most one value`, and a padded one is trimmed. `limit`, `cursor` and an unknown `status` answer before the 404; an undeclared parameter is ignored.

**The log reads' times.** `/logs`, `/logs/values` and `/logs/subscribe` answer `could not parse filter parameters: schema: error converting value for "startTime". Details: parsing time …` before everything read beside it: `ownerId` left out, blank or not found, `resource` left out, `label` left out, blank or unknown, `limit=x` and `limit=0`, `direction=x` and the window's order. The last comma piece or repeat is the value (`yesterday,<time>` parses). A second error, an undeclared parameter included, adds ` (and 1 other error)`, and Render names one of them at random. `/logs/subscribe` does not declare `label` and counts it as undeclared. A read with nothing to refuse and no upgrade answers 426 there.

**`host` and `path` on `http-requests` and `http-latency`** (step 5) match any piece or repeat, exactly: unknown and padded values read nothing, and a blank `host` reads nothing. A blank `path` alone reads one series with no `statusCode` label, and beside a path it adds nothing.
