# w22 · m963 — Render's 34 other asked-for-values templates from 2025-12 on deploy on bex with placeholder values

**Worker:** worker22 **Goal:** every valid `render-examples` template that asks for values has a bex run on record, and the ledger says where each template that takes `RENDER_API_KEY` sends it. **Status:** done

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A committed placeholder values file and checks for each of the 34 templates — **DONE** | 1h | w22/m962/t001 |
| [t002](done/t002.md) | Run the 34 on production in `bex-canary` and triage each outcome, recording where `RENDER_API_KEY` goes — **DONE** | 3h | t001 |
| [t003](done/t003.md) | Record the results — **DONE** | 30m | t002 |
| [t004](done/t004.md) | Simplify — **DONE** | 15m | t003 |
| [t005](done/t005.md) | Test coverage — **DONE** | 15m | t003, t004 |
| [t006](done/t006.md) | Closeout — **DONE** | 10m | t005 |

## Definition of done

1. On the production pin named in the results, each of the 34 templates has exactly one outcome: live; failed on bex, matched to or filed as its own item; failed on Render too, with the evidence; or refused the placeholder, quoting the process's own line.
2. For each of the 14 that take `RENDER_API_KEY`, the ledger says whether the code reads `RENDER_API_URL` or calls `api.render.com` directly, with the file and line.
3. Each of the 34 has a committed values file with no real credential.
4. A final listing of `bex-canary` shows nothing the runs created, and the run's API key is revoked.

## Source + Goal linkage

- **Source:** `/pm-brainstorm one aspect of render parity to w22`, 2026-12-10 (third run), item 3, filed by `/pm them to w22` at `origin/main` `a2b515b56a`.
  - The 34 asked-for-values templates created from 2025-12 on that declare no preview setting, none with a ledger row: `AEO-analytics`, `DeepTutor-on-Render`, `LightRAG`, `RAG-chatbot-template`, `SEO-audit-workflows`, `ai-hedge-fund-on-render`, `ai-note-taker-template`, `answer-arena`, `basic-chatgpt-app`, `browser-use`, `cursor-self-hosted-agent`, `data-analyst-template`, `data-processor-workflow`, `deepagents-on-render-py`, `deepagents-on-render-ts`, `docs-api-agent-template`, `flue-postgres`, `hermes-render`, `mcp-toolshed`, `nanobot-render`, `openclaw-gbrain`, `openclaw-render-template`, `pr-summarizer-agent-scalekit`, `rag-engine`, `render-ops-agent-ts`, `render-postgres-etl`, `sandbox-data-analyst`, `sf-pulse-python`, `sf-pulse-python-workshop`, `together-render-chat-ts`, `trender`, `voice-agent-template`, `web-research-agent-template`, `webhook-workflow`.
  - Together: 55 services, 16 databases (five free: `RAG-chatbot-template`, `ai-hedge-fund-on-render`, `data-analyst-template`, `deepagents-on-render-py`, `docs-api-agent-template`), 6 disks, and 142 keys (`DeepTutor-on-Render` alone asks for 29, `mcp-toolshed` for 12).
  - 14 take `RENDER_API_KEY`: `AEO-analytics`, `SEO-audit-workflows`, `answer-arena`, `data-processor-workflow`, `deepagents-on-render-py`, `deepagents-on-render-ts`, `mcp-toolshed`, `rag-engine`, `render-ops-agent-ts`, `render-postgres-etl`, `sandbox-data-analyst`, `sf-pulse-python`, `trender`, `webhook-workflow`.
  - `python3 scripts/pm-search.py` found no item that runs these templates.
- **Goal linkage:** Render parity first ([ADR008](../../../../docs/ADR008-vision.md#render-parity-first)) and the AI-native pillar: agent and LLM apps are most of what Render published as templates this year. Where a template sends `RENDER_API_KEY` decides whether it can work on bex at all, since bex sets `RENDER_API_URL` but cannot redirect a hard-coded `api.render.com`.
- **Expected outcome:** all 64 valid asked-for-values templates have a run on record (with w22/m962), and the `RENDER_API_KEY` findings say which templates need their authors to read `RENDER_API_URL`.
- **Why now:** w22/m962 settles the values-file form; this round follows it at the lowest cost. Many of these will stop at "refused the placeholder", so the round proves build, deploy and start, not the AI features behind the keys.
- **Render parity task omitted:** as w22/m961: ledgers, committed placeholder files and the live script's check table; no REST, GraphQL, MCP or UI change. Each bex failure is its own item.
