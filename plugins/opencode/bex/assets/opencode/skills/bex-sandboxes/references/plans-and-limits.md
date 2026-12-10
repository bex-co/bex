# Compute plans, limits, pricing, and capability gaps

Baseline: Python SDK 1.13.0, TypeScript SDK 1.14.0, and the bex CLI, SDKs checked 2026-12-08, CLI checked 2026-12-09. Verify changing capabilities in both the installed client and the target workspace.

## Plans, limits, and pricing

Before choosing compute or quoting limits, follow the root documentation-retrieval workflow to read:

- [Compute plans](https://bex.co/pricing) ([HTML](https://bex.co/pricing))
- [Sandboxes limits](https://render.com/docs/sandboxes-limits.md) ([HTML](https://render.com/docs/sandboxes-limits))
- [Sandboxes overview](https://render.com/docs/sandboxes.md) ([HTML](https://render.com/docs/sandboxes))

Use the Sandbox-specific sections and verify that the installed client's create input accepts the selected plan. Do not infer a workspace-specific plan allow-list.

Check the limits relevant to the task:
- **Workspace-tier concurrency:** Default group concurrency is **1,000** for Pro+ workspaces and **100** for Hobby workspaces.
- **Image imports:** 2 concurrent imports per group, 30-minute import timeout, 40 GB temporary import storage.
- **Shared filesystems (public alpha):** Up to 100 GB per SFS and 200 GB combined per workspace, max 1 SFS per sandbox, currently unbilled; see [shared filesystems](shared-filesystems.md).
- **Timeouts & lifecycle:** Continuous runtime (24h default, 30-day max across all workspaces including Hobby, or `0` to disable) and idle suspension (15m default, `0` to disable) live in [troubleshooting](troubleshooting.md#lifetime-is-not-idle-timeout); snapshot expiry/TTL lives in [snapshots](snapshots.md). Keep these distinct from ordinary bex service limits.
- **Pricing:** Read [bex pricing](https://bex.co/pricing) for current Sandbox rates and billing units before estimating cost. Do not substitute web-service pricing or assume suspension is free across all dimensions without checking current billing rules. If a requested plan, rate, or limit cannot be verified, state the gap and preserve an existing valid configuration where possible.

## Resolve a capability gap

If the installed client does not expose what the user wants, check the current docs and that client version's source once, then respond with:

- What the installed client supports and which part of the request it cannot do.
- The upgrade, client, or rollout required to proceed.
- Any supported partial solution, explicitly labeled as partial.

Generated REST types alone do not prove a feature is deployed. Do not keep searching other SDKs or changelogs to prove a negative, and do not write speculative integration code.
