import {
  bootstrapInviteLink,
  inviteRouteAddress,
  isInviteLink,
  verifiedInvite,
} from "../invite-link-bootstrap";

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
      isInviteLink(`https://dashboard.bex.co/invite#org-invite=${token}`),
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

  it("reads an emailed link's invite from its path", () => {
    for (const [path, kind] of [
      ["team-invite", "workspace"],
      ["org-invite", "organization"],
    ] as const) {
      const link = `https://dashboard.bex.co/${path}/${token}`;
      expect(verifiedInvite(link, {})).toEqual({ kind, token });
      expect(isInviteLink(link)).toBe(true);
      for (const url of [
        `http://dashboard.bex.co/${path}/${token}`,
        `bex://${path}/${token}`,
        `co.bex.mobile:/${path}/${token}`,
        `https://dashboard.bex.co.evil/${path}/${token}`,
        `https://dashboard.bex.co:444/${path}/${token}`,
        `https://user@dashboard.bex.co/${path}/${token}`,
        `https://dashboard.bex.co/${path}/`,
        `https://dashboard.bex.co/${path}/${token}/`,
        `https://dashboard.bex.co/${path}/${token}/members`,
        `https://dashboard.bex.co/${path}/${token}?utm=x`,
        `https://dashboard.bex.co/${path}/${token}#invite=${token}`,
        `https://dashboard.bex.co/${path}/${token.toUpperCase()}`,
        `https://dashboard.bex.co/${path}/${token.slice(1)}`,
        `https://dashboard.bex.co/${path}/${token}0`,
      ]) {
        expect(verifiedInvite(url, {})).toBe(null);
        // Still an invite link, so the screen says it is not valid.
        expect(isInviteLink(url)).toBe(true);
      }
      expect(verifiedInvite(link, { invite: token })).toBe(null);
    }
  });

  it("opens an emailed link on the invite screen without its token", () => {
    for (const address of [
      `https://dashboard.bex.co/team-invite/${token}`,
      `https://dashboard.bex.co/org-invite/${token}`,
      `https://dashboard.bex.co/org-invite/${token}?utm=x#y`,
      `bex://team-invite/${token}`,
      `bex:///team-invite/${token}`,
      `co.bex.mobile:/org-invite/${token}`,
      `/team-invite/${token}`,
    ]) {
      expect(inviteRouteAddress(address)).toBe("/invite");
    }
    // Every other address is the router's own business.
    for (const address of [
      `https://dashboard.bex.co/invite#invite=${token}`,
      "co.bex.mobile:/oauth2redirect?code=c&state=s",
      "bex://services/team-invite/logs",
      "bex://team-invites",
      "/",
      "",
    ]) {
      expect(inviteRouteAddress(address)).toBe(address);
      expect(isInviteLink(address)).toBe(address.includes("#invite="));
    }
  });

  it("detects query and fragment candidates before route parsing", () => {
    expect(
      isInviteLink(`https://dashboard.bex.co/invite?invite=${token}`),
    ).toBe(true);
    expect(
      isInviteLink(`https://dashboard.bex.co/invite#invite=${token}`),
    ).toBe(true);
    expect(isInviteLink("https://dashboard.bex.co/invite#safe")).toBe(false);
    expect(isInviteLink(null)).toBe(false);
  });

  it("scrubs the visible route before unresolved secure storage", async () => {
    const calls: string[] = [];
    let resolve = (_accepted: boolean) => {};
    const pending = bootstrapInviteLink(
      { kind: "workspace", token },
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

  it("scrubs an unverified link and never captures it", async () => {
    const calls: string[] = [];
    const accepted = await bootstrapInviteLink(
      verifiedInvite(`bex://invite?invite=${token}`, { invite: token }),
      () => calls.push("scrub"),
      async () => {
        calls.push("capture");
        return true;
      },
    );
    expect(calls).toEqual(["scrub"]);
    expect(accepted).toBe(false);
  });

  it("scrubs before a capture/storage rejection escapes", async () => {
    const calls: string[] = [];
    let failed = false;
    try {
      await bootstrapInviteLink(
        { kind: "workspace", token },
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
