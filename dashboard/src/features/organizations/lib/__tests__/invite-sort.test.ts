import { describe, expect, it } from "vitest";
import {
  DEFAULT_INVITE_SORT,
  sortInvites,
} from "@/features/organizations/lib/invite-sort";

// Render's org Pending invites table (w10/m1108): by email first, or by
// Invite expiry either way round, an invite with no expiry last, ties by
// email.
const INVITES = [
  { email: "cy@example.com", expiresAt: "2026-12-20T00:00:00Z" },
  { email: "Amy@example.com", expiresAt: "2026-12-20T00:00:00Z" },
  { email: "bo@example.com", expiresAt: null },
  { email: "di@example.com", expiresAt: "2026-12-10T00:00:00Z" },
];
const emails = (rows: { email: string }[]) => rows.map((row) => row.email);

describe("sortInvites", () => {
  it("starts by email, any case, and reverses", () => {
    expect(emails(sortInvites(INVITES, DEFAULT_INVITE_SORT))).toEqual([
      "Amy@example.com",
      "bo@example.com",
      "cy@example.com",
      "di@example.com",
    ]);
    expect(
      emails(sortInvites(INVITES, { key: "email", direction: "descending" })),
    ).toEqual([
      "di@example.com",
      "cy@example.com",
      "bo@example.com",
      "Amy@example.com",
    ]);
  });

  it("sorts by expiry with no expiry last whichever the direction, ties by email", () => {
    expect(
      emails(sortInvites(INVITES, { key: "expiry", direction: "ascending" })),
    ).toEqual([
      "di@example.com",
      "Amy@example.com",
      "cy@example.com",
      "bo@example.com",
    ]);
    expect(
      emails(sortInvites(INVITES, { key: "expiry", direction: "descending" })),
    ).toEqual([
      "Amy@example.com",
      "cy@example.com",
      "di@example.com",
      "bo@example.com",
    ]);
  });

  it("leaves the list it was given alone", () => {
    const given = [...INVITES];
    sortInvites(given, DEFAULT_INVITE_SORT);
    expect(given).toEqual(INVITES);
  });
});
