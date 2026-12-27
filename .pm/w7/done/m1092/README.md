# w7 · m1092 — GraphQL mutations answer a blank argument as their MCP twin does, and a census holds every new one to it

**Worker:** worker7 **Goal:** a client or agent that sends `""` to a GraphQL mutation gets the answer the same argument gets on MCP: refused where it names something, picks a moment or guards the write, and never run as the default. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A GraphQL census beside `blankArguments`: every optional Mutation String argument, classified — **DONE** | 1h30 | — |
| [t002](done/t002.md) | The MCP census reads the schema the SDK checks, so the 10 forwarded-enum arguments are classified — **DONE** | 30m | — |
| [t003](done/t003.md) | Each `refused` row answers a 400 naming the argument, or is listed as unreachable — **DONE** | 1h | t001, t002 |
| [t004](done/t004.md) | Fix what t001 finds: `createKeyValue`, `createDatabase` and `createBlueprint` first — **DONE** | 1h30 | t001 |
| [t005](done/t005.md) | The authorize-first sweep sends `""` for each optional string — **DONE** | 45m | t004 |
| [t006](done/t006.md) | ADR006's blank-argument rule names the GraphQL census — **DONE** | 15m | t004 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t003, t004, t005, t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 15m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 30m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~6h55m**.

## Definition of done

1. A GraphQL census beside `blankArguments` lists every optional String argument and input field of every Mutation in the served schema by what a blank does. An unlisted argument, a stale row, or a row whose answer differs from its MCP twin's without a written reason fails it.
2. The MCP census reads the input schema the SDK checks against, so the 10 `mcpForwardedEnums` arguments are classified too.
3. Every `refused` row on both censuses answers a 400 naming the argument on a reachable fixture resource, or is listed as unreachable with its reason.
4. `createKeyValue` (`plan`, `region`, `maxmemoryPolicy`, `persistenceMode`), `createDatabase` (`plan`, `region`) and `createBlueprint` (`branch`, `name`, `path`) answer a blank as their MCP twins do, after authorization, and the dashboard's create forms still save.
5. The authorize-first sweep's every-argument variant sends `""` for each optional string and stays green.
6. No new REST refusal on a field Render's schema defines.
7. `docs/ADR006-bex-api.md`'s blank-argument rule names the GraphQL census.

## t004's worklist (t001's first run)

With the twins `graphQLBlankTwins` names, t001's first run found these GraphQL arguments answering a blank otherwise than their MCP twin. t004 settled each:

| GraphQL argument | MCP twin | t004 |
| --- | --- | --- |
| `createKeyValue` `plan`, `region`, `maxmemoryPolicy`, `persistenceMode` | `create_key_value` refuses | refused once authorized |
| `createDatabase` `plan`, `region` | `create_postgres` refuses | refused once authorized |
| `createBlueprint` `name`, `branch`, `path`, `existingResources` | `create_blueprint` refuses | refused once authorized, in upstream's words |
| `createPlannedBlueprint` `branch`, `path` | `create_blueprint` refuses | refused once authorized |
| `createService` `type`, `plan`, `region`, `runtime`, `rootDir`, `startCommand`, `healthCheckPath` | `create_web_service`, `create_cron_job`, `create_static_site` refuse | refused once authorized |
| `createRegistryCredential` `registry` | `create_registry_credential`'s enum refuses | refused once authorized, not read from `host` |
| `createOrganizationWorkspace` `privacy` | `create_organization_workspace`'s enum refuses | refused (`INVALID_PRIVACY`) once authorized |
| `attachAgentSession` `action` | `attach_agent_session`'s enum refuses | refused once authorized |
| `createSandbox` `networkPolicy.rules[].protocol` | `spawn_sandbox` listed it refused | MCP's row was wrong: both read a blank as `https`, the only protocol |
| `updateBuildSource` `image.imageUrl` | `update_build_source` listed it refused | MCP's row was wrong: both keep an image source's image, and refuse a git source's switch without one |
| `createService` `branch`, `publishPath`, `repo` | each answers otherwise | kept, with the reason in `graphQLBlankDiffers` |

Arguments with no MCP twin that named something and were read as left out: `updateLogStream` and `deleteLogStreamSetting` `resourceId` (a blank changed or deleted the workspace's default stream) are refused once authorized. `ownerId` on 81 mutations, `prepareWorkspaceCreation` `attemptId` and `createShellSession` `instanceId` are [w7/114](../../114.md).

## Render parity (t007)

Each argument t004 changed was sent blank on REST, GraphQL and MCP to dev-7, built from this change, on 2026-12-27:

| Argument | REST | GraphQL | MCP |
| --- | --- | --- | --- |
| Key Value `plan`, `region`, `maxmemoryPolicy`, `persistenceMode`; Postgres `plan`, `region` | 400, Render's words | 400 | 400, Render's words |
| Service `type`, `region` | 400 | 400 | 400 |
| Service `plan`, `runtime`, `rootDir`, `startCommand`, `healthCheckPath` | 201, read as left out (a native runtime's `startCommand` is refused) | 400 | 400 |
| Registry credential `registry` | 400 (the schema's enum) | 400 (in process; dev-7 has no credential store) | 400 (the enum) |
| Blueprint `name` | 400 | 400 | 400, upstream's words |
| Blueprint `branch`, `path` | 201, read as left out | 400 | 400, upstream's words |
| Blueprint `existingResources` | 400 | 400 | 400 |
| Log stream `resourceId` | in the path, never blank | 400 | no tool |

GraphQL keeps its own sentence for a value outside an enum, the one it gives any other wrong value; MCP relays Render's where the tool shares Render's name (ADR006). REST's blanks read as left out are Render's schema's question, not this milestone's (no new REST refusal): they are recorded on [w34-routine/583](../../../w34-routine/blocked/583.md), which waits for a read of Render's REST or the user's sign-off.

## Tests that hold the definition of done

1. `TestEveryGraphQLOptionalStringSaysWhatABlankOneDoes` (`lego/backend/internal/api/graphql_blank_argument_census_test.go`).
2. `TestEveryOptionalTextArgumentSaysWhatABlankOneDoes` (`mcp_blank_argument_census_test.go`, `sdkCheckedSchema`).
3. `TestEveryRefusedBlankAnswersA400NamingIt` (`blank_argument_refusal_test.go`), with `TestAttachTicketUnknownActionIsABadRequest` (`agentsessions`) and `TestSetWorkspacePrivacyValidValuesAndCreateDefault` (`workspaces`) for two rows the census world cannot reach.
4. `TestEveryRefusedBlankAnswersA400NamingIt` for the refusals, `TestEveryWriteRefusesACallerWithNoAccessFirst` for their order, and `use-create-blueprint.test.ts` "leaves a blank branch, path and name out" for the dashboard.
5. `TestEveryWriteRefusesACallerWithNoAccessFirst` and `TestEveryReadRefusesACallerWithNoAccessFirst` (`authorize_first_sweep_test.go`, `schemaBlankValue`, `gqlBlankLiteral`).
6. No REST handler changed; `TestCreateWireFieldsReachTheRequest` (`apps`) still holds REST's create.
7. `docs/ADR006-bex-api.md`'s blank-argument paragraph.

Each new or changed test was run against code broken on purpose and failed: a refusal taken out (`createService` `healthCheckPath`, `createKeyValue` `plan`, `deleteLogStreamSetting` `resourceId`, `createRegistryCredential` `registry`, `createPlannedBlueprint` `branch`), a census row removed or flipped, the MCP census reading the listed schema again, the attach and privacy refusals reverted, and the dashboard hook sending `""`.

## Source + Goal linkage

- **Source:** `/pm-brainstorm quality improvment and simplification` 2026-12-27, item 1, reshaped by an independent verifier at `a71a8edc5f` and filed by `/pmx` to w7 at the user's request. The proposal asked for a census of MCP and GraphQL comparing a blank call with a left-out call. The verifier found the MCP half already exists (`blankArguments`), and that the comparison gives identical answers for unrelated reasons on most writes, so this milestone classifies GraphQL the way the MCP census does.
- **Evidence:** 13 "sent blank … refused, not read as left out" fixes in 45 days (w34-routine/572, 581, 605, 618, 619, 622, w6/426 and others; `6ea326732a`, for w34-routine/619, touched 46 files). About 52 GraphQL arguments are read with `gqlutil.Str`, which turns `""` into left out, and three create mutations disagree with their MCP and REST twins today.
- **Goal linkage:** bex-api answers alike on every surface ([ADR006](../../../../docs/ADR006-bex-api.md)); Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)).
- **Expected outcome:** the blank-argument class stops arriving one argument family at a time, and a new mutation is classified before it ships.
- **Why now:** the MCP QA routine filed four of these in the last four days, and GraphQL has no census at all.
- **Rule this rests on:** `docs/ADR006-bex-api.md:187` records it: GraphQL and MCP refuse a blank that names something, REST follows Render's schema, MCP's `branch` keeps Render's "If left empty" meaning. A GraphQL argument gives its MCP or REST twin's answer; an argument Render's tools share relays Render's sentence. REST blank deploy fields stay an unsigned divergence in [ADR018 deploys](../../../../docs/ADR018/deploys.md), waiting on [w34-routine/583](../../../w34-routine/blocked/583.md); this milestone adds no REST refusal.
- **Boundary:** classification and the fixes it finds. It does not drive [w2/126](../../../w2/blocked/126.md)'s parked `writeTwinPending` tail, which waits for the user. Adjacent open notes [w6/437](../../../w6/done/437.md), [w6/438](../../../w6/done/438.md) and [w6/439](../../../w6/done/439.md) stay with w6.
- **Render parity:** included: GraphQL answers change and must agree with MCP and REST.
