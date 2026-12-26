import fs from "fs";
import path from "path";
import { compileFunction } from "vm";
import {
  DEFAULT_OAUTH_AUDIENCE,
  MOBILE_CLIENT_ID,
  MOBILE_REDIRECT_URI,
  readMobileConfig,
} from "../config";

const { transformFileSync } = require("@babel/core");

/** A file as the bundle of a release build made with `env` has it. */
function releaseCode(
  file: string,
  platform: "ios" | "android",
  env: Record<string, string>,
): string {
  Object.assign(process.env, env);
  try {
    return transformFileSync(file, {
      caller: { name: "metro", platform, isDev: false },
    }).code;
  } finally {
    for (const name of Object.keys(env)) delete process.env[name];
  }
}

describe("mobile auth configuration", () => {
  it("defaults to the fixed first-party public client", () => {
    const config = readMobileConfig({}, false);
    expect(config.oauthClientId).toBe(MOBILE_CLIENT_ID);
    expect(config.oauthRedirectUri).toBe(MOBILE_REDIRECT_URI);
    expect(config.graphqlUrl).toBe("https://api.bex.co/graphql");
    expect(config.oauthAudience).toBe(DEFAULT_OAUTH_AUDIENCE);
    expect(config.dashboardOrigin).toBe("https://dashboard.bex.co");
  });

  it("reads the dashboard origin from the environment, HTTPS only", () => {
    expect(
      readMobileConfig(
        { EXPO_PUBLIC_BEX_DASHBOARD_URL: "https://dashboard.dev.bex.co/" },
        false,
      ).dashboardOrigin,
    ).toBe("https://dashboard.dev.bex.co");
    expect(() =>
      readMobileConfig(
        { EXPO_PUBLIC_BEX_DASHBOARD_URL: "http://dashboard.bex.co" },
        false,
      ),
    ).toThrow(/HTTPS/);
  });

  it("allows plain HTTP only for local development", () => {
    const env = {
      EXPO_PUBLIC_BEX_API_URL: "http://127.0.0.1:8090",
      EXPO_PUBLIC_BEX_OAUTH_ISSUER: "http://localhost:4444",
    };
    expect(readMobileConfig(env, true).apiOrigin).toBe("http://127.0.0.1:8090");
    expect(readMobileConfig(env, true).oauthAudience).toBe(
      "http://127.0.0.1:8090/mcp",
    );
    expect(() => readMobileConfig(env, false)).toThrow(/HTTPS/);
  });

  it("rejects ambient URL credentials and redirect-like suffixes", () => {
    for (const value of [
      "https://user:secret@api.bex.co",
      "https://api.bex.co?next=https://attacker.test",
      "https://api.bex.co#attacker",
    ]) {
      expect(() =>
        readMobileConfig({ EXPO_PUBLIC_BEX_API_URL: value }, false),
      ).toThrow();
    }
  });

  it("preserves the canonical OAuth resource path", () => {
    expect(
      readMobileConfig(
        {
          EXPO_PUBLIC_BEX_OAUTH_AUDIENCE: "https://api.example.test/mcp/",
        },
        false,
      ).oauthAudience,
    ).toBe("https://api.example.test/mcp");
  });
});

describe("a release build", () => {
  const env = {
    EXPO_PUBLIC_BEX_API_URL: "https://api.example.test",
    EXPO_PUBLIC_BEX_DASHBOARD_URL: "https://dashboard.example.test",
    EXPO_PUBLIC_BEX_OAUTH_ISSUER: "https://oauth.example.test",
    EXPO_PUBLIC_BEX_OAUTH_CLIENT_ID: "example-client",
    EXPO_PUBLIC_BEX_OAUTH_AUDIENCE: "https://audience.example.test",
    EXPO_PUBLIC_EAS_PROJECT_ID: "example-project",
  };

  for (const platform of ["ios", "android"] as const) {
    it(`keeps every setting it was built with on ${platform}`, () => {
      const code = releaseCode("src/features/auth/config.ts", platform, env);
      const built = {} as typeof import("../config");
      // On a phone, `process.env` has none of the names.
      compileFunction(code, ["exports", "process"])(built, { env: {} });
      expect(built.mobileConfig).toEqual(readMobileConfig(env, false));
    });
  }

  it("holds the value of every public variable the app names", () => {
    const missing: string[] = [];
    const sources = ["src", "app"].flatMap((root) =>
      fs
        .readdirSync(root, { recursive: true })
        .map((entry) => path.join(root, String(entry)))
        .filter((file) => /\.tsx?$/.test(file) && !file.includes("__tests__")),
    );
    for (const file of sources) {
      const source = fs.readFileSync(file, "utf8");
      const names = [...new Set(source.match(/\bEXPO_PUBLIC_\w+/g))];
      if (names.length === 0) continue;
      const values = names.map((name) => [name, `${name} value`]);
      const code = releaseCode(file, "ios", Object.fromEntries(values));
      for (const [name, value] of values)
        if (!code.includes(value)) missing.push(`${file}: ${name}`);
    }
    expect(missing).toEqual([]);
  });
});
