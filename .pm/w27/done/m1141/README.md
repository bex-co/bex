# w27 · m1141 — Eight dashboard pages and their loading frames draw from one layout

**Worker:** worker27 **Goal:** a section added to one of these pages appears in its loading frame by itself, and forgetting it fails a test. **Status:** done (2026-12-25)

## Tasks (in order)

| id | title | est | depends_on |
| --- | --- | --- | --- |
| [t001](done/t001.md) | A shared way to draw a page and its loading frame from one section list — **DONE** | 1h15m | — |
| [t002](done/t002.md) | A service's Shell, Environment and Metrics pages share their loading frame — **DONE** | 2h | t001 |
| [t003](done/t003.md) | Environment group detail and the Postgres and Key Value create pages share their loading frame — **DONE** | 1h45m | t001 |
| [t004](done/t004.md) | Workspace Settings and Billing share their loading frame — **DONE** | 1h15m | t001 |
| [t005](done/t005.md) | Delete the replaced frames, and stop the skeleton file from growing — **DONE** | 30m | t002, t003, t004 |
| [t006](done/t006.md) | Render parity — **DONE** | 30m | t005 |
| [t007](done/t007.md) | Simplify — **DONE** | 20m | t006 |
| [t008](done/t008.md) | Test coverage — **DONE** | 45m | t007 |
| [t009](done/t009.md) | Closeout — **DONE** | 10m | t008 |

Total: **9 tasks, ~8h30m**.

## Definition of done

1. On a service's Shell, Environment and Metrics, an environment group, the Postgres and Key Value create pages, Workspace Settings and Billing, the loading frame and the ready page have the same sections in the same order (tests).
2. The eight pages were compared side by side, loading and ready, at 390px and 1440px, and the result is recorded.
3. Adding a section to one of these pages alone fails a test.
4. `dashboard/src/common/components/route-skeletons.tsx` has at most 4,000 lines (5,071 on 2026-12-24) and a test that keeps it from growing.
5. The frames still paint on a cold load, and the client's first download grows by no more than 2 KB compressed.

## Source + Goal linkage

- **Source:** `/pm-brainstorm biggest opportunities for simplification` (2026-12-24), item 5.
- **Evidence:** `route-skeletons.tsx` is a second, hand-written layout that grew by 130% in under three months, and feature directories hold another 9,880 lines of frames. By an estimate from titles, at least 30 closed board items fixed a loading frame that did not match its page. [w5/m124](../../../w5/done/m124/README.md) shows that one list works.
- **Goal linkage:** the dashboard feels like Render's, with no layout jump on navigation ([ADR018](../../../../docs/ADR018-render-parity.md)).
- **Expected outcome:** changing one of these pages no longer means editing a second layout.
- **Why now:** every parity change to a page is made twice today, and the file grows with each.
- **Risk:** a frame that moves into a lazy chunk never paints on a cold load ([w3-routine/066](../../../w3-routine/done/066.md)). A shared layout has to stay small enough for the route's reference file.
- **Render parity applies:** the pages are user-facing.

## What shipped (2026-12-25)

- **One list of section ids per page**, in the feature's `lib/` (`shell-sections.ts`, `environment-sections.ts`, `metrics-sections.ts`, `detail-sections.ts`, `settings-sections.ts`, `billing-sections.ts`; `common/lib/datastore-create.ts` for the two create forms, whose list also holds each field's label and description). The page draws it with `PageSections` and the frame with `PageSectionsSkeleton` (`dashboard/src/common/components/page-sections.tsx`). A section on the list with no frame of its own is drawn as a plain card, so it is in the frame without another edit.
- **One test helper**, `expectSameSections(page, frame)` in `dashboard/src/test/page-sections.ts`: it compares what both draw, top to bottom, with the number of cards in a section and anything written beside the list. Its message says where to make the change. A service's Settings test uses it too.
- **The frames left `route-skeletons.tsx`** for their features. Its length is now a limit in `route-skeletons-size.test.ts`: a new frame goes to its page's feature, or makes room there.
- **The skeleton manifest** names a page's list in place of a copy of its regions (14 entries).

The tests found frames that did not match, and these changed with the move:

- **Metrics:** the frame now has the event timeline beside its charts from 920px, the stream footer, the third filter button (Path) on a phone's line, the line under Outbound Bandwidth, and the reason a Billing member sees in place of the charts.
- **Billing:** the frame shows a Contributor or Viewer the page's reason once the role is known, not nine cards the page then drops.
- **Workspace Settings:** while the role is being read, Build Pipeline and an organization's Workspace privacy hold their place on the page. A known denial holds through the re-read a tab's focus starts, so neither shows for a member who may not see it.
- **Environment group:** the frame takes its row counts from the group the list already read.

## Definition of done, checked

1. **Holds.** `expectSameSections` runs for every case in which a page's sections differ: each service type, suspended, Free and not loaded yet for Shell, Environment and Metrics, and a role that may not read activity for Metrics; an empty group and a full one; both create pages at their own URL, for a workspace's first resource and at an environment's URL; and each role and a role still being read for Settings and Billing, with a role read again for Settings.
2. **Holds.** 33 cases at 390px and 1440px, loading and ready, on production builds against `scripts/local-bex.mjs`; the result is below.
3. **Holds.** On each of the eight pages, a card added to the page alone, a section taken from the frame alone and two swapped in the frame each fail that page's test with the helper's message (24 of 24).
4. **Holds.** 3,869 lines. One more line fails `route-skeletons-size.test.ts`.
5. **Holds.** The first download is 563,139 bytes gzipped, 561,753 before (+1,386). With an empty cache and every read and later script held, the service pages and Settings show their frames, already in the server's HTML, and the create forms and Billing arrive with their sections drawn. `yarn test:built-server`: 19 of 19.

### The comparison

**The ready pages did not change.** Against a build from before the milestone, at both widths, in light and dark, every page has the same pixels but for noise of up to 30 in 4 million, which the old build shows against itself. The Metrics charts were compared on the same answers, replayed.

**Loading to ready, nothing moves** on Shell (any type), New Key Value, New Postgres at 1440px, and Metrics for a cron job or static site. Elsewhere a section moves only by what the frame cannot know yet:

| page | what differs | cause |
| --- | --- | --- |
| Environment | the lists' heights | how many variables, files and groups there are, on a first visit |
| environment group | the variables card's buttons (44px at 390px) and the picker under Linked services (60px, 88px at 390px) | the fixture's group is in a protected environment, so its cards are read-only, and every service is linked already |
| Metrics | the instance filter's row at 390px (52px) | drawn only when the read names an instance; the fixture has none |
| Metrics, web | 20px under Total Requests | its legend, which a service with no requests does not have |
| Metrics | the timeline's height (22px) | the number of events |
| New Postgres at 390px | Storage and High Availability, 16px and 20px | the preselected plan decides their notes, and the plan catalog is not read yet |
| Workspace Settings | Team, Agents, Audit Log | the number of rows; the fixture answers the agent settings with an error |
| Billing | Included usage and Charges; Payment method, 6px | the number of rows; the badge a Stripe test-mode workspace has |

One frame cannot match: a Free service whose caller may not open a shell shows Render's refusal in place of the sample terminal, and the frame does not know the decision.

**Render parity:** REST, GraphQL and MCP did not change, and no ADR018 row describes these frames. A Postgres's Metrics frame lacks the event timeline its page opens with, which was so before: [w27/011](../../011.md).
