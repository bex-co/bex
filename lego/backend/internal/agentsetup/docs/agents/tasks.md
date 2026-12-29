# bex tasks for coding agents

Use this document after setup, when the bex MCP server is connected and the bex skills are installed. For setup, read https://api.bex.co/agents.md first.

Match the user request to one cluster below. Invoke the named skill, call the listed MCP tools, and read only the linked docs pages.

Confirm the connection with `list_workspaces`. Pass the workspace's ID as `workspaceId` on every tool that takes one: a call without it runs only for an account with a single workspace, and otherwise answers `no workspace selected` without acting. Every service tool takes a service ID: resolve a service the user names informally with `list_services`, and read its configuration with `get_service`.

## Deploy a new app

Triggers: "deploy this", "ship this to production", "host my app on bex".
Skill: `bex-deploy`. Add `bex-blueprints` when the repo needs a `render.yaml`, or `bex-static-sites` for a static build.
MCP: `create_web_service`, `create_static_site`, or `create_cron_job`, then `trigger_deploy` and `get_deploy` to follow the result.
Docs: https://bex.co/docs/platform/hosted-setup.md, https://bex.co/docs/platform/web-services.md, https://bex.co/docs/platform/app-resource.md

## Debug a failed deploy or a failing service

Triggers: "my build is failing", "the deploy failed", "it returns 502", "the service will not start".
Skill: `bex-debug`.
MCP: `list_deploys`, then `get_deploy` on the failed deploy. Read `list_logs` for errors, narrowing the filters with `list_log_label_values`, and `get_metrics` for CPU and memory.
Docs: https://bex.co/docs/platform/how-deploys-work.md, https://bex.co/docs/platform/health-checks.md, https://bex.co/docs/platform/logging.md

## Add or manage a Postgres database

Triggers: "add a database", "connect Postgres", "query production data".
Skill: `bex-postgres`.
MCP: `create_postgres`, `list_postgres_instances`, `get_postgres`, and `query_render_postgres` for read-only SQL.
Docs: https://bex.co/docs/platform/postgres.md

## Add or manage a Key Value store

Triggers: "add Redis", "I need a cache", "session store", "queue backend".
Skill: `bex-keyvalue`.
MCP: `create_key_value`, `list_key_value`, `get_key_value`.
Docs: https://bex.co/docs/platform/key-value.md

## Environment variables and secrets

Triggers: "set an env var", "DATABASE_URL is missing", "add my API key".
Skill: `bex-env-vars`.
MCP: `update_environment_variables`. It merges with the existing variables on the service by default, so send only the ones that changed; set its `replace` parameter to true only when you need to drop variables.
Docs: https://bex.co/docs/platform/secrets.md

## Custom domains and TLS

Triggers: "point my domain at this", "add HTTPS", "the certificate is not issuing".
Skill: `bex-domains`.
MCP: `get_service` to read the current hostnames, `add_custom_domain` to add one, and `verify_custom_domain` once its DNS records are in place.
Docs: https://bex.co/docs/platform/custom-domains.md, https://bex.co/docs/platform/tls.md

## Scaling and compute plans

Triggers: "handle more traffic", "the service is slow under load", "reduce my bill".
Skill: `bex-scaling`.
MCP: `get_metrics` for CPU, memory, and instance counts to size the change, then `scale_service` to set the instance count.
Docs: https://bex.co/docs/platform/scaling.md

## Run untrusted code in a sandbox

Triggers: "run this code in isolation", "execute user-submitted code", "give my agent a place to run code".
Skill: `bex-sandboxes`.
MCP: `spawn_sandbox`, then `sandbox_exec` to run each command, `list_sandboxes` to find running ones, and `stop_sandbox` when done. Or create sandboxes and run commands with Render's SDK pointed at bex, or the bex CLI, as the skill describes.
Docs: bex follows Render's sandbox behavior: https://render.com/docs/sandboxes.md, https://render.com/docs/sandboxes-creating.md, https://render.com/docs/sandboxes-executing.md, https://render.com/docs/sandboxes-files.md

## Logs, metrics, and alerts

Triggers: "show me the logs", "why is CPU high", "tell me when it goes down".
Skill: `bex-monitor`.
MCP: `list_logs`, `list_log_label_values` to discover the filters worth using, and `get_metrics` for services and datastores.
Docs: https://bex.co/docs/platform/logging.md, https://bex.co/docs/platform/metrics.md, https://bex.co/docs/platform/notifications.md

## Anything else

Setup, authentication, and skill installation: https://api.bex.co/agents.md
Search the docs: https://bex.co/llms.txt
Read any docs page as markdown: https://bex.co/docs/platform/{slug}.md
