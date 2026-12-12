# w10 · m1021 — The dashboard shows bex's one data center, Falkenstein, Germany, where it showed a region, and Blueprints say their regions map to it

**Worker:** worker10 **Goal:** a customer reading the dashboard, the CLI's help or an MCP tool learns the truth: bex runs every resource in one data center, in Falkenstein, Germany, and a Render region is accepted only for compatibility. **Status:** todo

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](t001.md) | Dashboard queries read each resource's data center | 45m | w10/m1020 t002 |
| [t002](t002.md) | Where the dashboard showed a region, it shows "Data center: Falkenstein, Germany" | 1h30m | t001 |
| [t003](t003.md) | Create pages choose no region and state the data center | 1h | t001, w10/m1020 t006 |
| [t004](t004.md) | Logs and metrics have no Region picker | 45m | w10/m1020 t005 |
| [t005](t005.md) | Blueprint import and sync plans say the file's regions run in Falkenstein, Germany | 45m | w10/m1020 t002 |
| [t006](t006.md) | The CLI's `--region` help and MCP's create tools say regions map to Falkenstein, Germany; draft the public docs page | 1h | w10/m1020 t001 |
| [t007](t007.md) | Eight locales, then a walk on production | 1h | t002, t003, t004, t005, t006 |
| [t008](t008.md) | Render parity | 30m | t007 |
| [t009](t009.md) | Simplify | 20m | t008 |
| [t010](t010.md) | Test coverage | 45m | t008, t009 |
| [t011](t011.md) | Closeout | 15m | t010 |

## Definition of done

1. On production, no dashboard page shows a Render region as a place: a service's settings, Postgres and Key Value info cards, the project resource table, Build Source and sandbox group pages show "Data center: Falkenstein, Germany" from the API, in all eight locales.
2. No create page (service, Postgres, Key Value, Build Source) offers a region; each states the data center. Project and environment log and metric views have no Region picker.
3. A Blueprint plan for a file that names regions says once that they run in Falkenstein, Germany; the file is accepted as before.
4. `bex services create --help`, `postgres create --help` and `keyvalue create --help` and the MCP create tools' `region` descriptions say regions are accepted for compatibility and map to Falkenstein, Germany; the public docs page is drafted in ADR128 and its push to `eden-cms-v2` is filed as a blocked note.
5. `yarn lint && yarn test`, and `go test ./...` in `lego/cli` and `lego/backend`, pass.

## Source + Goal linkage

- **Source:** the same discussion as [w10/m1020](../blocked/m1020/README.md) (2026-12-10/11, after `/pm-brainstorm one aspect of render parity for w10`), which replaced that proposal's item 1 (a dashboard Region picker) with these two milestones. Filed by `/pmx to w10` 2026-12-11.
- **Decision:** The user's decision, 2026-12-10/11 in the `/pm-brainstorm one aspect of render parity for w10` discussion: bex shows plainly that it has one data center, in Germany; a region set by a Blueprint, the API, the CLI or Terraform stays accepted for Render compatibility and maps to that data center; room is kept for more data centers. The user's words: "我们应该 UI 上显示告诉清楚是德国的机房，但是兼容 blueprint 之类的设置 map 到德国", then "好的，朝这个方向简化和变得明晰、减少 confusion". The mechanics below (one private network per environment, no `multiple_regions` or `build_source_region_mismatch` refusal, an omitted region reading back `frankfurt` for new resources) are the agent's proposal in that discussion, which the user approved with that second message.
- **Goal linkage:** ADR008 Render parity first, kept for compatibility (every Render region stays accepted on every API); the dashboard's departures from Render's Region display and pickers are recorded in ADR018 with the user's decision.
- **Expected outcome:** the dashboard stops saying "Oregon, USA" for resources in Germany; customers and agents see one data center and are told how Render regions map to it.
- **Why now:** the dashboard currently names a US place for most resources (the default region is `oregon`), which misstates where customer data lives. It follows w10/m1020, which supplies the data center and removes the region splits the pickers existed for.
- **Render parity:** included (t008): the dashboard, CLI help and MCP descriptions change.
