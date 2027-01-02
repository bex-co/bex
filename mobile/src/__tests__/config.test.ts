import { execFileSync } from "child_process";
import fs from "fs";
import path from "path";

import appConfig from "../../app.json";
import easConfig from "../../eas.json";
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

  it("leaves a library out of Expo's version check only while Expo names an older one", () => {
    // react-native-safe-area-context tells where the controls of an iPad's
    // window are since 5.11 (w42-routine/092), and Expo 57 names 5.7.
    const { exclude } = packageJson.expo.install;
    expect(exclude).toEqual(["react-native-safe-area-context"]);
    const named = JSON.parse(
      fs.readFileSync("node_modules/expo/bundledNativeModules.json", "utf8"),
    );
    for (const name of exclude)
      expect(Object.entries(packageJson.dependencies)).not.toContainEqual([
        name,
        named[name],
      ]);
  });

  it("builds its own native code into the Android app", () => {
    // What it does is tested by the nightly run on an emulator, and beside the
    // HTTP client.
    const { modules } = JSON.parse(
      execFileSync(
        process.execPath,
        [
          "node_modules/expo/bin/autolinking",
          "resolve",
          "--platform=android",
          "--json",
        ],
        { encoding: "utf8" },
      ),
    ) as {
      modules: { packageName: string; projects?: { packages: string[] }[] }[];
    };
    const linked = (name: string) =>
      modules
        .find(({ packageName }) => packageName === name)
        ?.projects?.map(({ packages }) => packages);
    // Found by a `*Package.kt` that names Expo's interface.
    expect(linked("bex-http")).toEqual([["co.bex.http.BexHttpPackage"]]);
    // And an activity, which the manifest names.
    expect(linked("bex-launcher")).toEqual([
      ["co.bex.launcher.TextSizePackage"],
    ]);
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

  it("keeps the app out of Android backups and its data out of a phone transfer", () => {
    // What `expo prebuild` writes into the manifest, every plugin included.
    const { _internal } = JSON.parse(
      execFileSync(
        process.execPath,
        ["node_modules/expo/bin/cli", "config", "--type=introspect", "--json"],
        { encoding: "utf8", env: { ...process.env, EXPO_OFFLINE: "1" } },
      ),
    );
    const application =
      _internal.modResults.android.manifest.manifest.application[0].$;
    expect(application["android:allowBackup"]).toBe("false");
    // From Android 12 on, these rules from expo-secure-store, not `allowBackup`,
    // decide what a transfer to a new phone copies.
    expect(application["android:dataExtractionRules"]).toBe(
      "@xml/secure_store_data_extraction_rules",
    );
    const rules = fs.readFileSync(
      path.resolve(
        "node_modules/expo-secure-store/android/src/main/res/xml/secure_store_data_extraction_rules.xml",
      ),
      "utf8",
    );
    const transfer = rules.split("<device-transfer>")[1] ?? "";
    expect(transfer.match(/<include [^>]*>/g)).toEqual([
      '<include domain="sharedpref" path="."/>',
    ]);
  });

  it("names the Xcode of every iOS build, and not yet Xcode 27", () => {
    // By name: an alias (auto, latest, sdk-57) moves to a new Xcode by itself.
    const image = easConfig.build.base.ios.image;
    const xcode = /^macos-[a-z]+-[\d.]+-xcode-(\d+)\.\d+$/.exec(image)?.[1];
    // Built with 27, an app that starts without scenes does not launch on iOS
    // 27, and Expo's own scene support has a fault: read w42-routine/046 first.
    expect(xcode).toBe("26");
    for (const [name, profile] of Object.entries(easConfig.build)) {
      if (name === "base") continue;
      expect("extends" in profile && profile.extends).toBe("base");
      expect("ios" in profile).toBe(false);
    }
  });
});
