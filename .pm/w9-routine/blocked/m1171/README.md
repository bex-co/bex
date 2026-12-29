# w9-routine · m1171 — The sweep deletes what no one owns, the registry's size is forecast, and a firing warning reaches the board

**Worker:** worker9 **Goal:** carry out ADR130 past [m1170](../../done/m1170/README.md)'s report mode:

- the sweep deletes the images of gone sandboxes;
- Zot's size is forecast from each repository's plan count and bytes per build, with alerts on the forecast and on days to full;
- a warning that fires with no board item owning it becomes one;
- the evidence decides whether `snapshots/` needs a volume of its own.

The next leak, or the next plan upgrade that keeps 30 builds of a large image, is then caught weeks before any push can fail. **Status:** blocked (pin must carry `5e8394a4a4`; date gate: 2027-01-06, the end of t001's seven clean days of report mode, restarted by the false positive of 2026-12-28; t002 and t003 done)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| t001 | [Switch the per-sandbox sweep from report to delete after a clean week](t001.md) | 1h | w9-routine/m1170/t008 |
| t002 | [Forecast the registry's size and alert on the forecast and on days to full](done/t002.md) — **DONE** | 2h30m | w9-routine/m1170/t005 |
| t003 | [A firing warning that no board item owns is filed by a w9-routine routine](done/t003.md) — **DONE** | 2h | — |
| t004 | [Decide whether `snapshots/` needs its own volume](t004.md) | 45m | t001, t002 |
| t005 | [Production: a planted orphan is deleted, the forecast reads true, and the routine ran](t005.md) | 45m | t001, t002, t003 |
| t006 | [Simplify](t006.md) | 15m | t005 |
| t007 | [Test coverage](t007.md) | 45m | t005 |
| t008 | [Closeout](t008.md) | 10m | t007 |

## Definition of done

- On production, the sweep runs in `delete` mode. A disposable orphaned `<id>-sandbox` repository, planted for the check, is gone within one round after its grace. No owned repository was deleted during the run.
- `bex_registry_forecast_bytes` and the days-to-full figure are on production and within 10% of a hand calculation from the catalog. `ZotRegistryForecastOverCapacity` and `ZotRegistryFullSoon` are loaded, with promtool cases.
- `.pm/w9-routine/routine/README.md` lists the alert-to-board routine. One run on production filed a note for every firing warning that no `.pm` item named, or found none.
- ADR130 records t004's decision on a separate volume, with its measurements. If the decision is yes, a milestone is filed for it.

## Source + Goal linkage

- **Source:** the same investigation and request as [m1170](../../done/m1170/README.md) (2026-12-14). Its README holds the measurements.
- **Goal linkage:** ADR130 D2–D5. Build and deploy pushes in every workspace depend on this volume ([ADR060](../../../../docs/ADR060-build-worker-reliability-and-performance.md) D4). Render's kept-build counts per plan stay as they are.
- **Expected outcome:** a leak is deleted within a sweep round after its grace. The volume's need is known before it arrives, from the forecast rather than from 70% and 85% alerts. No warning fires for days unowned, as `ZotRegistryFillingUp` did from about 2026-12-07.
- **Why now:** m1170 restores headroom, but by hand. Without these three, the next leak or plan upgrade repeats the same week.
  - Deletion waits for a week of report mode so that a false positive is seen before it costs anyone an image.
  - [ADR010](../../../../docs/ADR010-observability.md) already asks that a silence name its `.pm` item, after four alerts fired for weeks. t003 makes that a routine instead of a habit.
- **Render parity is omitted:** nothing changes on REST, GraphQL, MCP or the dashboard.
- **Decision state:**
  - The user's `/pm them to w9-routine` (2026-12-14) asked for the alert-to-board routine (t003) along with the rest.
  - t004's outcome is the worker's to measure and record against ADR130. It is not a user decision: it is internal infrastructure with no parity bearing.

## Park record (2026-12-15)

- **t002 and t003 shipped in `c448206e49`:** the registry forecast with its alerts, `scripts/alerts-unowned.sh` and the `alert-triage` routine. `01794b731e` fixed the red that m1170's alert left in the dashboard coverage check.
- **t001 cannot start yet.**
  - It depends on [m1170](../../done/m1170/README.md) t008, which waits for production's pin to carry `a3c9a90efe`. Production's pin was `8332ebf9be91`, which does not carry it, so the sweep's report mode is not running yet.
  - A clean week of reports cannot end before 2026-12-22.
- **Next, once the gate clears:**
  - t001 reads the date m1170 t008 recorded. If seven days have not passed since then, it parks the milestone again with `date gate:` that date plus seven days.
  - Otherwise t001 switches the sweep to `delete`. t004 and t005 follow.

## Unblock record and parked again (2026-12-22)

- **The old gate cleared.** Production's pin `96819d121ef8` carries `a3c9a90efe` and `c448206e49`, and w9-routine/m1170/t008 verified the sweep's report mode on 2026-12-22 (UTC). t001's seven days end on 2026-12-29, so the sweep stays in `report`.
- **The parts of t005 that do not need delete mode ran early** ([t005](t005.md) § Evidence).
  - The `alert-triage` command found no unowned alert.
  - The forecast had never run on production: `bex_registry_forecast_bytes` was absent. The operator looked for the push credential under `.dockerconfigjson`, but `scripts/registry-secrets.sh` writes `bex-registry-push` with the key `config.json`. `a757c5f7d9` reads either key.
- **Open gap:** no alert fires when the forecast stops updating. `ZotRegistryForecastOverCapacity` has nothing to compare and stays silent, so this failure went unseen until the check. `bex_registry_forecast_success_timestamp_seconds` is there to alert on; t007 decides whether to.
- **Next, once the gate clears:** t001 reads the week's reports and switches the sweep to `delete`. t005 then plants its orphan and compares the forecast series with a hand calculation.

## Unblock attempt, still parked (2026-12-29)

- **The dispatched gate had cleared, and t001 still could not pass.** Production's pin `84d77a001cb5` carries `a757c5f7d9`, but not `5e8394a4a4`, the fix for the week's false positive. The sweep stays in `report`, and nothing in the registry was changed.
- **The false positive was checked again on production** ([t001](t001.md) § The week's reports). All 48 images the sweep named had an owner.
- **t005 step 2 holds:** the forecast is live and within 1% of a separate calculation ([t005](t005.md) § Evidence).
- **The open gap of 2026-12-22 is closed:** `ZotRegistryForecastStale` warns when no forecast round has finished for three hours ([t007](t007.md) § Evidence).
- **Next, once the gate clears:** t001 reads seven days of reports, counted from the pin that carries `5e8394a4a4`. If that pin rolled out after 2026-12-29, the week ends later than the date gate: park again with the new date.
