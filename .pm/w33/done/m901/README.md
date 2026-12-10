# w33 · m901 — Accept service secrets when creating a Blueprint copy

**Worker:** worker33 **Goal:** The dashboard creates an independent set of resources with the supplied per-service secrets even when the API assigns the suffix. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | Preserve service identity through suffixing — **DONE** | 45m | — |
| [t002](done/t002.md) | Resolve and validate per-service prompt answers — **DONE** | 45m | t001 |
| [t003](done/t003.md) | Render parity — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 20m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 30m | t003 |
| [t006](done/t006.md) | Closeout — **DONE** | 20m | t004, t005 |

## Definition of done

The dashboard creates an independent set of resources with the supplied per-service secrets even when the API assigns the suffix.

## Source + Goal linkage

- **Source:** [QA finding w34-routine/318](source.md), [Render Blueprint replication](https://render.com/docs/infrastructure-as-code#replicating-a-blueprint) and [secret prompts](https://render.com/docs/blueprint-spec#prompting-for-secret-values), and [ADR018](../../../../docs/ADR018/deployment-sources-iac.md).
- **Goal linkage:** [Render parity first](../../../../docs/ADR008-vision.md#render-parity-first). Render parity is included because this affects customer-facing behavior.
- **Expected outcome:** The dashboard creates an independent set of resources with the supplied per-service secrets even when the API assigns the suffix.
- **Why now:** Render documents independent Blueprint copies and prompts for sync:false values at creation. The dashboard passes prompt service names to createBlueprint and can omit the suffix when the suffixed review is unavailable. The compiler currently rejects those declared names. This blocks a supported Render provisioning workflow. The one-step API naming rules are bex implementation details.

## Acceptance evidence

- The dashboard forwards the preview's per-service prompt names even when its suffixed review is unavailable. The GraphQL create test exercises that fallback with a server-assigned suffix and checks two distinct values for the same key, including a shortened service name.
- The REST create test uses a reviewed suffix, agrees on the answer supplied under both names, and seeds a long YAML name passed as a resource-qualified key.
- Conflicting or ambiguous one-step aliases fail before any Blueprint, service, or secret writes. Planned approval still uses the managed names from its plan, even when one matches a different service's declared name. An injected App write failure leaves a retryable Blueprint. The retry uses the same suffix and seeds the value for the original service name.
- The focused Blueprint suite passed. Disabling the declared-name mapping reproduced the rejection on both create surfaces. [Render parity evidence](../../../../docs/ADR018/deployment-sources-iac.md#blueprint-copy-secret-prompts).
