import {
  bootstrapInviteLink,
  hasInviteLinkingParameter,
  verifiedInvite,
} from "../invite-link-bootstrap";
import { parseInviteToken } from "../invite-token";

const token = "0123456789abcdef0123456789abcdef";

describe("invite link bootstrap", () => {
  it("accepts only the exact verified URL matching the router parameter", () => {
    expect(
      verifiedInvite(`https://dashboard.bex.co/invite?invite=${token}`, {
        invite: token,
      }),
    ).toEqual({ kind: "workspace", token });

    expect(
      verifiedInvite(`https://dashboard.bex.co/invite#invite=${token}`, {}),
    ).toEqual({ kind: "workspace", token });

    for (const [url, parameter] of [
      [`http://dashboard.bex.co/invite?invite=${token}`, token],
      [`bex://invite?invite=${token}`, token],
      [`co.bex.mobile://invite?invite=${token}`, token],
      [`https://dashboard.bex.co.evil/invite?invite=${token}`, token],
      [`https://dashboard.bex.co./invite?invite=${token}`, token],
      [`https://dashboard.bex.co:444/invite?invite=${token}`, token],
      [`https://user@dashboard.bex.co/invite?invite=${token}`, token],
      [`https://dashboard.bex.co/invite/?invite=${token}`, token],
      [`https://dashboard.bex.co/other?invite=${token}`, token],
      [`https://dashboard.bex.co/invite?invite=${token}&utm=x`, token],
      [
        `https://dashboard.bex.co/invite?invite=${token}&invite=${token}`,
        token,
      ],
      [`https://dashboard.bex.co/invite?invite=${token}#fragment`, token],
      [`https://dashboard.bex.co/invite?invite=${token}#`, token],
      [`https://dashboard.bex.co/invite#invite=${token}&utm=x`, undefined],
      [
        `https://dashboard.bex.co/invite?invite=${token}`,
        "abcdef0123456789abcdef0123456789",
      ],
      [`https://dashboard.bex.co/invite?invite=${token}`, [token]],
      [null, token],
    ] as const) {
      expect(verifiedInvite(url, { invite: parameter as string })).toBe(null);
    }
  });

  it("reads an organization link as an organization invite", () => {
    const organization = { kind: "organization", token };
    expect(
      verifiedInvite(`https://dashboard.bex.co/invite#org-invite=${token}`, {}),
    ).toEqual(organization);
    expect(
      verifiedInvite(`https://dashboard.bex.co/invite?org-invite=${token}`, {
        "org-invite": token,
      }),
    ).toEqual(organization);
    expect(
      hasInviteLinkingParameter(
        `https://dashboard.bex.co/invite#org-invite=${token}`,
      ),
    ).toBe(true);
    // One link names one invite, and the router must agree on which.
    for (const [url, parameters] of [
      [
        `https://dashboard.bex.co/invite#invite=${token}&org-invite=${token}`,
        {},
      ],
      [
        `https://dashboard.bex.co/invite#org-invite=${token}`,
        { invite: token },
      ],
      [`https://dashboard.bex.co/invite#team-invite=${token}`, {}],
    ] as const) {
      expect(verifiedInvite(url, parameters)).toBe(null);
    }
  });

  it("detects query and fragment candidates before route parsing", () => {
    expect(
      hasInviteLinkingParameter(
        `https://dashboard.bex.co/invite?invite=${token}`,
      ),
    ).toBe(true);
    expect(
      hasInviteLinkingParameter(
        `https://dashboard.bex.co/invite#invite=${token}`,
      ),
    ).toBe(true);
    expect(
      hasInviteLinkingParameter("https://dashboard.bex.co/invite#safe"),
    ).toBe(false);
    expect(hasInviteLinkingParameter(null)).toBe(false);
  });

  it("scrubs the visible route before unresolved secure storage", async () => {
    const calls: string[] = [];
    let resolve = (_accepted: boolean) => {};
    const pending = bootstrapInviteLink(
      "0123456789abcdef0123456789abcdef",
      () => calls.push("scrub"),
      async () => {
        calls.push("capture");
        return new Promise<boolean>((done) => {
          resolve = done;
        });
      },
    );

    expect(calls).toEqual(["scrub", "capture"]);
    resolve(true);
    expect(await pending).toBe(true);
  });

  it("scrubs but refuses malformed and unverified values", async () => {
    for (const value of [
      [token],
      token.toUpperCase(),
      `https://evil.example/invite?invite=${token}`,
      `bex://invite?invite=${token}`,
    ]) {
      const calls: string[] = [];
      const accepted = await bootstrapInviteLink(
        value,
        () => calls.push("scrub"),
        async (candidate) => {
          calls.push("capture");
          return parseInviteToken(candidate) !== null;
        },
      );
      expect(calls).toEqual(["scrub", "capture"]);
      expect(accepted).toBe(false);
    }
  });

  it("scrubs before a capture/storage rejection escapes", async () => {
    const calls: string[] = [];
    let failed = false;
    try {
      await bootstrapInviteLink(
        token,
        () => calls.push("scrub"),
        async () => {
          calls.push("capture");
          throw new Error("storage unavailable");
        },
      );
    } catch {
      failed = true;
    }
    expect(failed).toBe(true);
    expect(calls).toEqual(["scrub", "capture"]);
  });
});
