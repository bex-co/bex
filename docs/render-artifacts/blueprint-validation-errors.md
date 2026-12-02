# Blueprint validation error attribution

Captured 2026-09-14 against bex's pinned Render schema (`lego/backend/internal/apps/schema/render.yaml.json`, SHA `RenderBlueprintSchemaSHA256`) and `CompileBlueprintSource` / `ValidateBlueprint`.

## What bex reports after w4/m102

| Manifest | Result |
| --- | --- |
| `examples/static-site/render.yaml` (no `plan`) | `valid: true`, non-null plan |
| Same shape plus `plan: free` | `additional properties 'plan' not allowed` at `/services/0/plan` |
| Static site with no publish dir | `staticPublishPath is required for a static_site` |
| `type: nonsense` | `value must be one of 'web', 'worker', 'pserv', 'cron', 'keyvalue', 'redis'` |
| Env-var form fault on an otherwise valid web service | names the env-var field, not `redisServer` / `ipAllowList` |

REST `POST /v1/services` for a static site still says `publishPath is required for a static_site`. GraphQL, MCP, and REST blueprint validate share one problem list.

## Render.com live validator

Not captured this run (no Render account session). Render's schema is the pin above: `staticService` lists `staticPublishPath` and has no `plan`. bex does not change that document. If a later live capture of Render's validate endpoint disagrees on message wording, treat wording as independent of acceptance.

## Referencing a service outside the file (read 2026-12-02, w4/m742)

Render's [Blueprint spec](https://render.com/docs/blueprint-spec.md), § Referencing service properties: "You _can_ reference a service that is not defined in your Blueprint file, but that service _must_ exist in your workspace. Otherwise, your Blueprint fails to sync." The same section says these values "update to match the current value of the referenced property on each Blueprint sync" and "do _not_ update immediately whenever that property changes". It lists `host` ("The service's hostname on the private network"), `port` ("The port of the service's HTTP server") and `hostport`, and shows `envVarKey` used in place of `property` to reference another service's environment variable. It does not say whether `envVarKey` reaches a value the service gets from an environment group, or one that is itself generated or a reference.

The pinned schema's `envVarFromService.fromService` (`lego/backend/internal/apps/schema/render.yaml.json`) takes `name` and `type` (both required), `property` (`serviceEnvVarProperty`: `host`, `port`, `hostport`, `slug`, `connectionString`) and `envVarKey` ("The environment variable key to reference from the service"). `slug` belongs to workflow services, a recorded non-goal ([ADR049](../ADR049-render-yaml-parity.md)).

bex before w4/m742 let only `property: host` reach an undeclared service and answered `fromService references unknown service … (declare it under services: in the same file)` for `port`, `hostport` and every `envVarKey`. What bex does now is in [ADR049 § Referencing a service outside the file](../ADR049-render-yaml-parity.md#referencing-a-service-outside-the-file-w4m742-2026-12-02).
