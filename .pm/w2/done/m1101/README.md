# w2 · m1101 — Every syslog provider Render documents reads the log stream token where its own docs put it

**Worker:** worker2 **Goal:** a log stream to New Relic, Sumo Logic, SolarWinds, Coralogix or LaunchDarkly, set up as Render's page for that provider says, delivers lines the provider accepts: the forwarder places the token (or ID) where that provider's published syslog format reads it, chosen by the endpoint's host, and no token is cut or rewritten. Papertrail and every other host get the bytes they get today. **Status:** done (2026-12-26: t005 walked the forwarder binary on dev-2, ADR129 D8e)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Record each provider's published token format, its source and the host that identifies it, in ADR129 — **DONE** | 40m | — |
| [t002](done/t002.md) | `logforward.Format` places the token for New Relic, SolarWinds, Coralogix and LaunchDarkly by endpoint host — **DONE** | 1h30m | t001 |
| [t003](done/t003.md) | A token that an SD-NAME cannot hold whole travels in the message body, Sumo Logic's first — **DONE** | 40m | t001 |
| [t004](done/t004.md) | A recording-receiver test per provider compares the bytes with the provider's published example — **DONE** | 45m | t002, t003 |
| [t005](done/t005.md) | Walk the forwarder on dev-2 against a local TLS receiver under each provider's host — **DONE** | 45m | t004 |
| [t006](done/t006.md) | ADR018 § Logs and w6/266 name what is now checked against published formats — **DONE** | 20m | t005 |
| [t007](done/t007.md) | Render parity — **DONE** | 30m | t006 |
| [t008](done/t008.md) | Simplify — **DONE** | 20m | t007 |
| [t009](done/t009.md) | Test coverage — **DONE** | 40m | t007 |
| [t010](done/t010.md) | Closeout — **DONE** | 10m | t008, t009 |

Total: **10 tasks, ~6h20m**.

## Definition of done

1. For New Relic, Sumo Logic, SolarWinds, Coralogix and LaunchDarkly, a test sends a line through the sender to that provider's documented host and a recording TLS receiver finds the token (or ID) where the provider's published format reads it, whole. A 64-character Sumo Logic token arrives whole.
2. For Papertrail, an unrecognized host, and a token of 32 or fewer SD-safe bytes, the forwarder writes the bytes it wrote before this milestone (a golden test written first). A longer or unsafe token to an unrecognized host arrives whole instead of cut.
3. On dev-2, the forwarder binary sent one line per provider host to a local TLS receiver, and the captured lines (tokens redacted) are in ADR129 D8e with the revision.
4. ADR129 D8e lists each provider's format with its source URL and read date; § Not verified against Render no longer lists token placement for those providers; [w6/266](../../../w6/blocked/266.md) keeps only what still needs a real provider account. `go test ./...` in `lego/backend` passes.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w2` (2026-12-13), item 1, filed by `/pm to w2`. Reshapes the token-placement part of [w6/266](../../../w6/blocked/266.md) for the providers that publish a syslog format; w6/266 keeps Better Stack and Mezmo (no published format), framing, PROCID, type words, the owner `GET` with no stream and `logStreamId`, and its user gate. A 2026-12-13 scope note in w6/266 records the split.
- **Verified in code (`92d4cfffb2`):** `sdName` (`lego/backend/internal/logforward/syslog.go:93`) removes `=`, `]` and `"` and stops at 32 bytes; `Format` (`:115`) sends `[<token>]` as STRUCTURED-DATA for every host, APP-NAME `<type>-<instance>`, MSGID the resource id (ADR129 D8b).
- **Render:** its log-streams page sends the user to each provider's page, and each tells the user to paste the provider's key into the Token field; Render names no field the token travels in (ADR129 § Not verified against Render).
- **Providers' published formats** (read 2026-12-13, quoted in t001): New Relic reads the license key in front of the message or as `nrLicenseKey=`; Sumo Logic reads its 64-character token with `@41123`, in the body for a client that enforces the 32-character SD-ID limit; SolarWinds reads `[<token>@41058]`; Coralogix reads `[coralogix@1 private_key=… application_name=… subsystem_name=…]`; LaunchDarkly reads its client-side ID as APP-NAME and MSGID. bex's line matches none of the five, and the providers drop what they cannot authenticate without telling the sender (D5 is at-most-once).
- **Goal linkage:** [ADR008 Render parity first](../../../../docs/ADR008-vision.md#render-parity-first): a team that moves from Render with a stream set up by Render's docs gets its logs; [ADR129](../../../../docs/ADR129-telemetry-streams.md) D8b.
- **Expected outcome:** log streams to these five providers deliver; no stream silently fails because bex cut or misplaced its token.
- **Why now:** w6/m1002 is waiting for its production walk, and tenants will set streams up from Render's provider pages; the failure is silent, so it is cheapest to fix before any tenant has a stream that never arrived.
- **Decision state:** each provider's format is its own published one, so this needs no sign-off. Coralogix's `application_name` and `subsystem_name` values follow Render's coralogix page if it names any, else t001 records bex's choice.
- **Render parity task:** included (t007). The bytes a tenant's provider receives change; REST, GraphQL, MCP and the dashboard do not.

## Gate correction (2026-12-26)

- **Source:** existing rule, not a user decision. AGENTS.md pre-approves local dev environments, `scripts/dev-env.sh <N>` and `scripts/mock-cluster.sh`, destructive recovery included, so this gate was never the user's: a worker runs `bash scripts/dev-env.sh 2 up` until `bash scripts/dev-env.sh 2 status` shows no FAIL, then walks.
- **State on 2026-12-26:** the shared kind cluster `bex` was up with a default StorageClass (`local-path`, `[ok]` in the status), and `dev-env.sh 2 up` refreshed dev-2's kubeconfig, whose stale API port had caused the earlier `cluster API not answering` FAIL. Its remaining FAILs were the cluster's API server timing out while the host's load average was about 150; rerun `up` when the host is quieter.

## Unblock record (2026-12-26)

- **Source:** verified finding, not a user decision. `bash scripts/dev-env.sh 2 up` exited 0, and `bash scripts/dev-env.sh 2 status` shows no FAIL: the cluster answers with every node Ready, the default StorageClass is present, and CNPG, Loki, Prometheus and bex-api are ready.
- **Decision:** none needed, and no scope change.
- **Next:** t005's walk, then t010, on dev-2. If dev-2 fails again before the walk, run `bash scripts/dev-env.sh 2 up` (pre-approved) before parking.
