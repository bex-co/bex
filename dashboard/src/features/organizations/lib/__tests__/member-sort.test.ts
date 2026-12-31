import { describe, expect, it } from "vitest";
import {
  searchMembers,
  sortMembers,
} from "@/features/organizations/lib/member-sort";
import { DEFAULT_MEMBER_SORT } from "@/features/organizations/types";

// Render's org Members tab (w10/075): searched on the email, sorted by Member
// email first or by how many workspaces each member is in, ties by email. A
// member whose email could not be looked up goes by their usr- id.
const MEMBERS = [
  { email: "cy@example.com", userId: "usr-cy", workspaces: ["tea-a"] },
  { email: "Amy@example.com", userId: "usr-amy", workspaces: ["tea-a"] },
  { email: null, userId: "usr-zed", workspaces: [] },
  {
    email: "bo@example.com",
    userId: "usr-bo",
    workspaces: ["tea-a", "tea-b", "tea-c"],
  },
];
const names = (rows: readonly { email: string | null; userId: string }[]) =>
  rows.map((row) => row.email ?? row.userId);

describe("sortMembers", () => {
  it("starts by email, any case, the usr- id standing in for a missing one, and reverses", () => {
    expect(names(sortMembers(MEMBERS, DEFAULT_MEMBER_SORT))).toEqual([
      "Amy@example.com",
      "bo@example.com",
      "cy@example.com",
      "usr-zed",
    ]);
    expect(
      names(sortMembers(MEMBERS, { key: "email", direction: "descending" })),
    ).toEqual([
      "usr-zed",
      "cy@example.com",
      "bo@example.com",
      "Amy@example.com",
    ]);
  });

  it("sorts by the workspace count, ties by email whichever the direction", () => {
    expect(
      names(
        sortMembers(MEMBERS, { key: "workspaces", direction: "ascending" }),
      ),
    ).toEqual([
      "usr-zed",
      "Amy@example.com",
      "cy@example.com",
      "bo@example.com",
    ]);
    expect(
      names(
        sortMembers(MEMBERS, { key: "workspaces", direction: "descending" }),
      ),
    ).toEqual([
      "bo@example.com",
      "Amy@example.com",
      "cy@example.com",
      "usr-zed",
    ]);
  });

  it("leaves the list it was given alone", () => {
    const given = [...MEMBERS];
    sortMembers(given, DEFAULT_MEMBER_SORT);
    expect(given).toEqual(MEMBERS);
  });
});

describe("searchMembers", () => {
  it("keeps the members whose name holds the search, any case, trimmed", () => {
    expect(names(searchMembers(MEMBERS, "  AMY@ "))).toEqual([
      "Amy@example.com",
    ]);
    expect(names(searchMembers(MEMBERS, "example.com"))).toEqual([
      "cy@example.com",
      "Amy@example.com",
      "bo@example.com",
    ]);
    // A member with no email is found by the usr- id their row shows.
    expect(names(searchMembers(MEMBERS, "usr-zed"))).toEqual(["usr-zed"]);
    // Only the shown name is searched: another member's usr- id is not.
    expect(searchMembers(MEMBERS, "usr-cy")).toEqual([]);
  });

  it("keeps everyone for an empty or blank search", () => {
    expect(searchMembers(MEMBERS, "")).toBe(MEMBERS);
    expect(searchMembers(MEMBERS, "   ")).toBe(MEMBERS);
  });
});
