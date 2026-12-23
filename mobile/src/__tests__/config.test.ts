import appConfig from "../../app.json";
import packageJson from "../../package.json";

describe("mobile configuration", () => {
  it("uses only bex-owned identifiers and no dangerous permissions", () => {
    expect(appConfig.expo.name).toBe("bex");
    expect(appConfig.expo.ios.bundleIdentifier).toBe("co.bex.mobile");
    expect(appConfig.expo.android.package).toBe("co.bex.mobile");
    expect(appConfig.expo.android.permissions).toEqual([]);
    expect(appConfig.expo.owner).toBe("puncsky");
    expect(appConfig.expo.extra.eas.projectId).toBe(
      "dba70c4b-4aae-4bf9-a461-a19bcae69b3a",
    );
    expect(JSON.stringify(appConfig)).not.toContain("updates");
  });

  it("keeps package.json and app.json on one version (yarn bump)", () => {
    expect(packageJson.version).toBe(appConfig.expo.version);
  });

  it("claims only the verified production invite URLs", () => {
    expect(appConfig.expo.ios.associatedDomains).toEqual([
      "applinks:dashboard.bex.co",
    ]);
    // Only the invite deep links are claimed HTTPS app links. The OAuth callback
    // deliberately uses the private-use custom scheme (see config.ts / ADR012),
    // so it is NOT an https intent filter here.
    expect(appConfig.expo.android.intentFilters).toEqual([
      {
        action: "VIEW",
        autoVerify: true,
        data: [
          {
            scheme: "https",
            host: "dashboard.bex.co",
            path: "/invite",
          },
          {
            scheme: "https",
            host: "dashboard.bex.co",
            pathPrefix: "/team-invite/",
          },
          {
            scheme: "https",
            host: "dashboard.bex.co",
            pathPrefix: "/org-invite/",
          },
        ],
        category: ["BROWSABLE", "DEFAULT"],
      },
    ]);

    const association = JSON.stringify({
      ios: appConfig.expo.ios.associatedDomains,
      android: appConfig.expo.android.intentFilters,
    });
    expect(association).not.toContain("http:");
    expect(association).not.toContain("bex:");
    expect(association).not.toContain("*");
  });
});
