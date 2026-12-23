import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { INVITE_LINK_PATHS } from "@/common/lib/invite-token";
import { Route as OrgInviteRoute } from "@/routes/org-invite.$";
import { Route as TeamInviteRoute } from "@/routes/team-invite.$";

const CODE = "0123456789abcdef".repeat(2);

/** What the route answers a link carrying `code` with. */
function redirectFor(
  route: { options: { beforeLoad?: unknown } },
  code: string,
): { href?: string; replace?: boolean } {
  const beforeLoad = route.options.beforeLoad as (ctx: {
    params: { _splat: string };
  }) => void;
  try {
    beforeLoad({ params: { _splat: code } });
  } catch (thrown) {
    return (thrown as { options: { href?: string } }).options;
  }
  throw new Error("the invite link did not redirect");
}

// w10/079: invite emails link to Render's paths. The redirect moves the token
// into the fragment of the /invite handoff, which no later request carries.
describe("the emailed invite links", () => {
  it.each([
    ["/team-invite", TeamInviteRoute, "invite"],
    ["/org-invite", OrgInviteRoute, "org-invite"],
  ])("%s/<token> hands the token off in the fragment", (_, route, key) => {
    expect(redirectFor(route, CODE)).toMatchObject({
      href: `/invite#${key}=${CODE}`,
      replace: true,
    });
    // Nothing of a malformed code is echoed; the empty token opens nothing.
    for (const malformed of ["nope", `${CODE}/x`, CODE.toUpperCase()]) {
      expect(redirectFor(route, malformed).href).toBe(`/invite#${key}=`);
    }
    // Switch accounts returns to the bare path: the tab holds the token.
    expect(redirectFor(route, "").href).toBe("/invite");
  });

  it("are served by an Ingress whose requests the edge does not log", () => {
    const unlogged = readFileSync(
      join(import.meta.dirname, "../../../deploy/ingress.yaml"),
      "utf8",
    )
      .split(/^---$/m)
      .filter((doc) =>
        /^ {4}traefik\.ingress\.kubernetes\.io\/router\.observability\.accesslogs: "false"$/m.test(
          doc,
        ),
      );
    expect(unlogged).toHaveLength(1);
    const paths = [
      ...unlogged[0].matchAll(/^ +- path: (\S+)\n +pathType: Prefix$/gm),
    ].map((match) => match[1]);
    expect(paths.sort()).toEqual(Object.values(INVITE_LINK_PATHS).sort());
  });
});
