import { describe, expect, it } from "vitest";
import {
  invitableSearch,
  rowIdentity,
  searchTeamRows,
  sortTeamRows,
  teamRows,
  type TeamRow,
} from "@/features/team/lib/team-rows";
import type { InviteView, MemberView, Role } from "@/features/team/types";

function member(
  email: string,
  role: Role,
  userId = `usr-${email}`,
): MemberView {
  return {
    userId,
    email,
    role,
    createdAt: null,
    mfaEnabled: false,
    identityResolved: true,
    isSelf: false,
  };
}

function invite(email: string, role: Role): InviteView {
  return { id: `inv-${email}`, email, role, expiresAt: null };
}

const LABELS: Record<Role, string> = {
  VIEWER: "Viewer",
  CONTRIBUTOR: "Contributor",
  DEVELOPER: "Developer",
  ADMIN: "Admin",
  BILLING: "Billing",
};
const label = (role: Role) => LABELS[role];
const names = (rows: readonly TeamRow[]) => rows.map(rowIdentity);

// Render's Team table (WorkspaceSettings bundle, read 2026-12-14): members
// and pending invites merged and sorted by email.
describe("teamRows", () => {
  it("merges members and invites in one email order, any case", () => {
    const rows = teamRows(
      [member("zed@example.com", "ADMIN"), member("Bob@example.com", "VIEWER")],
      [invite("amy@example.com", "DEVELOPER")],
    );
    expect(names(rows)).toEqual([
      "amy@example.com",
      "Bob@example.com",
      "zed@example.com",
    ]);
    expect(rows.map((row) => row.kind)).toEqual(["invite", "member", "member"]);
  });

  it("names a member with no email by their usr- id", () => {
    expect(names(teamRows([member("", "VIEWER", "usr-x")], []))).toEqual([
      "usr-x",
    ]);
  });
});

describe("searchTeamRows", () => {
  const rows = teamRows(
    [member("alice@example.com", "ADMIN", "usr-alice")],
    [invite("pending@example.com", "DEVELOPER")],
  );

  it("matches an email anywhere, any case, members and invites alike", () => {
    expect(names(searchTeamRows(rows, " PEND "))).toEqual([
      "pending@example.com",
    ]);
    expect(names(searchTeamRows(rows, "example"))).toHaveLength(2);
  });

  it("matches a member's usr- id, but no other field", () => {
    expect(names(searchTeamRows(rows, "usr-alice"))).toEqual([
      "alice@example.com",
    ]);
    expect(searchTeamRows(rows, "admin")).toEqual([]);
  });

  it("keeps every row for an empty search", () => {
    expect(searchTeamRows(rows, "   ")).toBe(rows);
  });
});

describe("sortTeamRows", () => {
  const rows = teamRows(
    [
      member("c@example.com", "VIEWER"),
      member("a@example.com", "ADMIN"),
      member("d@example.com", "ADMIN"),
    ],
    [invite("b@example.com", "DEVELOPER")],
  );

  it("sorts by email both ways", () => {
    expect(
      names(
        sortTeamRows(rows, { key: "email", direction: "descending" }, label),
      ),
    ).toEqual([
      "d@example.com",
      "c@example.com",
      "b@example.com",
      "a@example.com",
    ]);
  });

  it("sorts by the role's shown name, ties in email order either way", () => {
    expect(
      names(sortTeamRows(rows, { key: "role", direction: "ascending" }, label)),
    ).toEqual([
      "a@example.com",
      "d@example.com",
      "b@example.com",
      "c@example.com",
    ]);
    expect(
      names(
        sortTeamRows(rows, { key: "role", direction: "descending" }, label),
      ),
    ).toEqual([
      "c@example.com",
      "b@example.com",
      "a@example.com",
      "d@example.com",
    ]);
  });

  it("sorts by the label a language shows, not the enum", () => {
    // In German, Betrachter (Viewer) sorts before Entwickler (Developer).
    const german: Record<Role, string> = {
      ...LABELS,
      VIEWER: "Betrachter",
      DEVELOPER: "Entwickler",
    };
    expect(
      names(
        sortTeamRows(
          rows,
          { key: "role", direction: "ascending" },
          (role) => german[role],
        ),
      ),
    ).toEqual([
      "a@example.com",
      "d@example.com",
      "c@example.com",
      "b@example.com",
    ]);
  });
});

// Render offers `Invite <email>` only when the search is an address.
describe("invitableSearch", () => {
  it.each([
    ["new@example.com", "new@example.com"],
    ["  new@example.com ", "new@example.com"],
    ["new@example", null],
    ["new", null],
    ["two words@example.com", null],
    ["", null],
  ])("%j → %j", (query, want) => {
    expect(invitableSearch(query)).toBe(want);
  });
});
