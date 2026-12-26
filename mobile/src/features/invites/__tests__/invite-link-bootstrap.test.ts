import {
  inviteRouteAddress,
  isInviteLink,
  verifiedInvite,
} from "../invite-link-bootstrap";

const token = "0123456789abcdef0123456789abcdef";

describe("invite link bootstrap", () => {
  it("accepts only the exact verified URL with the token as its one parameter", () => {
    for (const [name, kind] of [
      ["invite", "workspace"],
      ["org-invite", "organization"],
    ] as const)
      for (const mark of ["?", "#"]) {
        const link = `https://dashboard.bex.co/invite${mark}${name}=${token}`;
        expect(verifiedInvite(link)).toEqual({ kind, token });
        expect(isInviteLink(link)).toBe(true);
      }

    for (const url of [
      `http://dashboard.bex.co/invite?invite=${token}`,
      `bex://invite?invite=${token}`,
      `co.bex.mobile://invite?invite=${token}`,
      `https://dashboard.bex.co.evil/invite?invite=${token}`,
      `https://dashboard.bex.co./invite?invite=${token}`,
      `https://dashboard.bex.co:444/invite?invite=${token}`,
      `https://user@dashboard.bex.co/invite?invite=${token}`,
      `https://dashboard.bex.co/invite/?invite=${token}`,
      `https://dashboard.bex.co/invite?invite=${token}&utm=x`,
      `https://dashboard.bex.co/invite?invite=${token}&invite=${token}`,
      `https://dashboard.bex.co/invite?invite=${token.slice(1)}`,
      `https://dashboard.bex.co/invite#invite=${token}&utm=x`,
      // One link names one invite.
      `https://dashboard.bex.co/invite#invite=${token}&org-invite=${token}`,
      // The query and the fragment together, whatever either holds.
      `https://dashboard.bex.co/invite?invite=${token}#fragment`,
      `https://dashboard.bex.co/invite?invite=${token}#`,
      `https://dashboard.bex.co/invite?utm=x#invite=${token}`,
      `https://dashboard.bex.co/invite?invite=bogus#invite=${token}`,
      `https://dashboard.bex.co/invite?#invite=${token}`,
    ]) {
      expect(verifiedInvite(url)).toBe(null);
      // Still an invite link, so the screen says it is not valid.
      expect(isInviteLink(url)).toBe(true);
    }
    for (const url of [
      `https://dashboard.bex.co/other?invite=${token}`,
      `https://dashboard.bex.co/invite#team-invite=${token}`,
    ]) {
      expect(verifiedInvite(url)).toBe(null);
      expect(isInviteLink(url)).toBe(false);
    }
    expect(isInviteLink(null)).toBe(false);
  });

  it("reads an emailed link's invite from its path", () => {
    for (const [path, kind] of [
      ["team-invite", "workspace"],
      ["org-invite", "organization"],
    ] as const) {
      const link = `https://dashboard.bex.co/${path}/${token}`;
      expect(verifiedInvite(link)).toEqual({ kind, token });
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
        expect(verifiedInvite(url)).toBe(null);
        // Still an invite link, so the screen says it is not valid.
        expect(isInviteLink(url)).toBe(true);
      }
    }
  });

  it("opens every invite link on the invite screen without its token", () => {
    for (const address of [
      `https://dashboard.bex.co/team-invite/${token}`,
      `https://dashboard.bex.co/org-invite/${token}`,
      `https://dashboard.bex.co/org-invite/${token}?utm=x#y`,
      `bex://team-invite/${token}`,
      `bex:///team-invite/${token}`,
      `co.bex.mobile:/org-invite/${token}`,
      `/team-invite/${token}`,
      `https://dashboard.bex.co/invite?invite=${token}`,
      `https://dashboard.bex.co/invite#invite=${token}`,
      `https://dashboard.bex.co/invite#org-invite=${token}`,
      `https://dashboard.bex.co/invite?utm=x#invite=${token}`,
      `https://dashboard.bex.co/invite/?invite=${token}`,
      `bex://invite?invite=${token}`,
      `co.bex.mobile:/invite?invite=${token}`,
      `/invite?invite=${token}`,
      `/invite#invite=${token}`,
    ]) {
      expect(inviteRouteAddress(address)).toBe("/invite");
      expect(isInviteLink(address)).toBe(true);
    }
    // The screen itself, without an invite.
    for (const address of [
      "https://dashboard.bex.co/invite",
      "https://dashboard.bex.co/invite#safe",
    ]) {
      expect(inviteRouteAddress(address)).toBe("/invite");
      expect(isInviteLink(address)).toBe(false);
    }
    // Every other address is the router's own business. A sign-in callback
    // stays with its screen whatever else it carries.
    for (const address of [
      "co.bex.mobile:/oauth2redirect?code=c&state=s",
      `bex://oauth2redirect?code=c&state=s&invite=${token}`,
      `bex://oauth2redirect?next=/invite#invite=${token}`,
      "bex://services/team-invite/logs",
      "bex://services/invite",
      "bex://team-invites",
      "bex://invites?invite=x",
      "/",
      "",
    ]) {
      expect(inviteRouteAddress(address)).toBe(address);
      expect(isInviteLink(address)).toBe(false);
    }
  });
});
