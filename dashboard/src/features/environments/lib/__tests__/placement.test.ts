import { describe, expect, it } from "vitest";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import type { EnvironmentView } from "@/features/environments/hooks/use-environments";
import type { Translate } from "@/common/hooks/use-translations";
import { codedGraphQLError } from "@/test/mocks/apollo";
import {
  ENV_GROUP_MOVE_LINKED_SERVICES_CODE,
  PROTECTED_PLACEMENT_CODE,
  SERVICE_MOVE_LINKED_ENV_GROUPS_CODE,
  aclBearing,
  placementErrorMessage,
  servicesHeldByEnvGroups,
} from "../placement";

const env = (over: Partial<EnvironmentView>) =>
  ({
    protectedStatus: "unprotected",
    networkIsolationEnabled: false,
    ipAllowListEntries: [
      { cidrBlock: "0.0.0.0/0", description: "" },
      { cidrBlock: "::/0", description: "" },
    ],
    ...over,
  }) as EnvironmentView;

// w4/355: mirrors bex-api's aclBearing.
describe("aclBearing", () => {
  it("ignores the seeded allow-all default", () => {
    expect(aclBearing(env({}))).toBe(false);
  });
  // bex-api's EnvironmentACLBearing opens only on 0.0.0.0/0 (it admits every
  // IPv4 source and datastore enforcement widens it to ::/0); ::/0 alone or
  // beside a narrow IPv4 range still keeps IPv4 sources out, so it bears.
  it("counts a ::/0-only list and ::/0 beside a narrow IPv4 range", () => {
    expect(
      aclBearing(
        env({ ipAllowListEntries: [{ cidrBlock: "::/0", description: "" }] }),
      ),
    ).toBe(true);
    expect(
      aclBearing(
        env({
          ipAllowListEntries: [
            { cidrBlock: "::/0", description: "" },
            { cidrBlock: "10.0.0.0/8", description: "" },
          ],
        }),
      ),
    ).toBe(true);
  });
  it("opens on 0.0.0.0/0 even beside a narrower entry, as bex-api does", () => {
    expect(
      aclBearing(
        env({
          ipAllowListEntries: [
            { cidrBlock: "0.0.0.0/0", description: "" },
            { cidrBlock: "10.0.0.0/8", description: "" },
          ],
        }),
      ),
    ).toBe(false);
  });
  // Enforcement masks a rule to its prefix, so a host-bit spelling of the
  // IPv4 allow-all (10.0.0.1/0) opens the list exactly as 0.0.0.0/0 does;
  // a host-bit narrow spelling (10.0.0.1/8 = 10.0.0.0/8) still bears.
  it("opens on a host-bit 0.0.0.0/0 spelling, as enforcement masks it", () => {
    expect(
      aclBearing(
        env({
          ipAllowListEntries: [{ cidrBlock: "10.0.0.1/0", description: "" }],
        }),
      ),
    ).toBe(false);
    expect(
      aclBearing(
        env({
          ipAllowListEntries: [{ cidrBlock: "10.0.0.1/8", description: "" }],
        }),
      ),
    ).toBe(true);
  });
  it("counts an emptied (deny-all) list and a narrowing list", () => {
    expect(aclBearing(env({ ipAllowListEntries: [] }))).toBe(true);
    expect(
      aclBearing(
        env({
          ipAllowListEntries: [{ cidrBlock: "10.0.0.0/8", description: "" }],
        }),
      ),
    ).toBe(true);
  });
  it("counts protected and isolated environments", () => {
    expect(aclBearing(env({ protectedStatus: "protected" }))).toBe(true);
    expect(aclBearing(env({ networkIsolationEnabled: true }))).toBe(true);
  });
});

// w3/m281: a raced protected-placement 403 reads as the reason the disabled
// control shows, in the user's language, not the server's English.
describe("placementErrorMessage", () => {
  const t = ((key: string) => `t:${key}`) as Translate;
  const refusal = (code: string, message: string) =>
    new CombinedGraphQLErrors({
      errors: [{ message, extensions: { code } }],
    });

  it("localizes the protected placement refusal", () => {
    expect(
      placementErrorMessage(
        refusal(PROTECTED_PLACEMENT_CODE, "only workspace Admins can …"),
        "generic",
        t,
      ),
    ).toBe("t:environments.protectedPlacementAdminOnly");
  });

  // w1/191: Render's dashboard words each env group link refusal itself.
  it("words the env group link refusals as Render's dashboard does", () => {
    expect(
      placementErrorMessage(
        codedGraphQLError(SERVICE_MOVE_LINKED_ENV_GROUPS_CODE),
        "generic",
        t,
      ),
    ).toBe("t:environments.moveLinkedEnvGroups");
    expect(
      placementErrorMessage(
        codedGraphQLError(ENV_GROUP_MOVE_LINKED_SERVICES_CODE),
        "generic",
        t,
      ),
    ).toBe("t:environments.envGroupMoveLinkedServices");
  });

  it("keeps any other refusal's own words, and the generic copy otherwise", () => {
    expect(
      placementErrorMessage(refusal("CONFLICT", "name taken"), "generic", t),
    ).toBe("Name taken");
    expect(
      placementErrorMessage(new Error("Failed to fetch"), "generic", t),
    ).toBe("generic");
  });
});

// w1/191: only the services the refusal names are held; the rest of its write
// may go again without them.
describe("servicesHeldByEnvGroups", () => {
  it("reads the services a linked env group refusal names", () => {
    expect([
      ...servicesHeldByEnvGroups(
        codedGraphQLError(SERVICE_MOVE_LINKED_ENV_GROUPS_CODE, {
          serviceIds: ["srv-a", 7, "srv-b"],
          envGroupIds: ["evg-1"],
        }),
      ),
    ]).toEqual(["srv-a", "srv-b"]);
  });

  it("holds nothing for any other refusal", () => {
    expect(
      servicesHeldByEnvGroups(
        codedGraphQLError(PROTECTED_PLACEMENT_CODE, { serviceIds: ["srv-a"] }),
      ).size,
    ).toBe(0);
    expect(servicesHeldByEnvGroups(new Error("Failed to fetch")).size).toBe(0);
  });
});
