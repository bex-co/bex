import { describe, expect, it } from "vitest";
import {
  searchEventPickerItems,
  toggleAllEvents,
  toggleEventGroup,
  toggleEventType,
  type EventPickerItem,
} from "@/features/metrics/lib/event-picker";

// w37/m1007: Render's events picker (its tree picker in
// `filterPickerSearch-*.js`, read 2026-12-11), as pure logic.

const ITEMS: EventPickerItem[] = [
  {
    id: "DatabaseRestarted",
    group: "status",
    labelKey: "Database Restarted",
    keywords: ["reboot"],
  },
  {
    id: "DatabaseUnavailable",
    group: "status",
    labelKey: "Database Unavailable",
    keywords: ["down", "out of memory"],
  },
  {
    id: "DatabaseBackupStarted",
    group: "backups",
    labelKey: "Backup Started",
  },
];
const LABELS: Record<string, string> = { status: "Database Status" };
const search = (query: string) =>
  searchEventPickerItems(
    ITEMS,
    query,
    (item) => item.labelKey,
    (group) => LABELS[group] ?? group,
  ).map((item) => item.id);

describe("searchEventPickerItems", () => {
  it("shows every item for an empty query", () => {
    expect(search("  ")).toHaveLength(3);
  });

  it("matches the label, the id and the group, ignoring case", () => {
    expect(search("backup s")).toEqual(["DatabaseBackupStarted"]);
    expect(search("databaseunav")).toEqual(["DatabaseUnavailable"]);
    expect(search("database status")).toEqual([
      "DatabaseRestarted",
      "DatabaseUnavailable",
    ]);
  });

  it("matches a keyword's start or a word in it from three letters", () => {
    expect(search("reb")).toEqual(["DatabaseRestarted"]);
    expect(search("re")).toEqual(["DatabaseRestarted"]); // its label only
    expect(search("mem")).toEqual(["DatabaseUnavailable"]);
    expect(search("emo")).toEqual([]);
  });
});

describe("the picker's checkboxes", () => {
  const all = ITEMS.map((item) => item.id);

  it("All events clears a pick holding any type, else picks every one", () => {
    expect(toggleAllEvents(all, all)).toEqual([]);
    expect(toggleAllEvents(["DatabaseRestarted"], all)).toEqual([]);
    expect(toggleAllEvents([], all)).toEqual(all);
  });

  it("a group clears its types when any is picked, else picks them all", () => {
    const group = ["DatabaseRestarted", "DatabaseUnavailable"];
    expect(
      toggleEventGroup(["DatabaseRestarted", "DatabaseBackupStarted"], group),
    ).toEqual(["DatabaseBackupStarted"]);
    expect(toggleEventGroup(["DatabaseBackupStarted"], group)).toEqual([
      "DatabaseBackupStarted",
      ...group,
    ]);
  });

  it("a type toggles itself", () => {
    expect(toggleEventType(all, "DatabaseRestarted")).toEqual([
      "DatabaseUnavailable",
      "DatabaseBackupStarted",
    ]);
    expect(toggleEventType([], "DatabaseRestarted")).toEqual([
      "DatabaseRestarted",
    ]);
  });
});
