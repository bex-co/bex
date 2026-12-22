import {
  isValidInviteSubject,
  parseInviteToken,
  parseStoredInvite,
} from "../invite-token";

const token = "0123456789abcdef0123456789abcdef";

describe("invite bearer validation", () => {
  it("accepts only one exact lowercase 128-bit hex token", () => {
    expect(parseInviteToken(token)).toBe(token);
    for (const value of [
      token.toUpperCase(),
      token.slice(1),
      `${token}0`,
      ` ${token}`,
      [token],
      null,
      undefined,
    ]) {
      expect(parseInviteToken(value)).toBe(null);
    }
  });

  it("rejects malformed, extended, and unbound stored envelopes", () => {
    expect(parseStoredInvite({ version: 1, token, subject: null })).toEqual({
      version: 2,
      kind: "workspace",
      token,
      subject: null,
    });
    expect(
      parseStoredInvite({ version: 1, token, subject: "identity-a" }),
    ).toEqual({
      version: 2,
      kind: "workspace",
      token,
      subject: "identity-a",
    });
    const organization = {
      version: 2,
      kind: "organization",
      token,
      subject: null,
    };
    expect(parseStoredInvite(organization)).toEqual(organization);
    expect(parseStoredInvite({ ...organization, kind: "team" })).toBe(null);
    expect(
      parseStoredInvite({ version: 1, token, subject: null, extra: true }),
    ).toBe(null);
    expect(parseStoredInvite({ version: 2, token, subject: null })).toBe(null);
    expect(parseStoredInvite({ version: 1, token, subject: "" })).toBe(null);
  });

  it("uses one exact subject predicate for capture and persisted envelopes", () => {
    expect(isValidInviteSubject(null)).toBe(true);
    expect(isValidInviteSubject("identity-a")).toBe(true);
    expect(isValidInviteSubject("")).toBe(false);
    expect(isValidInviteSubject("a".repeat(257))).toBe(false);
    expect(isValidInviteSubject("identity\nother")).toBe(false);
    expect(isValidInviteSubject(["identity-a"])).toBe(false);
  });
});
