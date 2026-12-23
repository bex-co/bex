import fs from "fs";
import path from "path";
import { Kind, parse } from "graphql";
import {
  VERIFIED_INVITE_ORIGIN,
  VERIFIED_INVITE_PATH,
  VERIFIED_INVITE_PATH_PREFIXES,
} from "../invite-link-bootstrap";

describe("mobile invite operation", () => {
  it("reads received invites and redeems one, and administers nothing", () => {
    const parsed = parse(
      fs.readFileSync(
        path.resolve(process.cwd(), "src/features/invites/api/invites.graphql"),
        "utf8",
      ),
    );
    const roots = parsed.definitions.flatMap((definition) =>
      definition.kind === Kind.OPERATION_DEFINITION
        ? definition.selectionSet.selections.map((selection) =>
            selection.kind === Kind.FIELD
              ? `${definition.operation}:${selection.name.value}`
              : selection.kind,
          )
        : [definition.kind],
    );
    expect(roots).toEqual([
      "query:viewerWorkspaceInvites",
      "query:viewerOrganizationInvites",
      "mutation:acceptWorkspaceInvite",
      "mutation:acceptOrganizationInvite",
    ]);
  });

  it("keeps the bearer out of user-visible and non-secure utility paths", () => {
    const featureRoot = path.resolve(process.cwd(), "src/features/invites");
    const productionFiles = fs
      .readdirSync(featureRoot, { recursive: true })
      .map(String)
      .filter((file) => /\.(?:ts|tsx)$/.test(file))
      .filter((file) => !file.includes("__tests__"));
    const sources = productionFiles
      .map((file) => fs.readFileSync(path.join(featureRoot, file), "utf8"))
      .join("\n");
    expect(/console\.|AsyncStorage|Clipboard|\bShare\b/.test(sources)).toBe(
      false,
    );
    const screen = fs.readFileSync(
      path.join(featureRoot, "invite-screen.tsx"),
      "utf8",
    );
    expect(/pending\.token|state\.token|content\.token/.test(screen)).toBe(
      false,
    );
    const client = fs.readFileSync(
      path.join(featureRoot, "graphql-client.ts"),
      "utf8",
    );
    expect(client.includes('fetchPolicy: "no-cache"')).toBe(true);
  });

  it("keeps runtime source verification aligned with the OS claims", () => {
    const config = JSON.parse(
      fs.readFileSync(path.resolve(process.cwd(), "app.json"), "utf8"),
    ) as {
      expo: {
        ios: { associatedDomains: string[] };
        android: { intentFilters: unknown[] };
      };
    };
    const origin = new URL(VERIFIED_INVITE_ORIGIN);
    expect(config.expo.ios.associatedDomains).toEqual([
      `applinks:${origin.host}`,
    ]);
    const source = { scheme: origin.protocol.slice(0, -1), host: origin.host };
    expect(config.expo.android.intentFilters).toEqual([
      {
        action: "VIEW",
        autoVerify: true,
        data: [
          { ...source, path: VERIFIED_INVITE_PATH },
          ...VERIFIED_INVITE_PATH_PREFIXES.map(([pathPrefix]) => ({
            ...source,
            pathPrefix,
          })),
        ],
        category: ["BROWSABLE", "DEFAULT"],
      },
    ]);

    const screen = fs.readFileSync(
      path.resolve(process.cwd(), "src/features/invites/invite-screen.tsx"),
      "utf8",
    );
    expect(screen.includes("useLinkingURL()")).toBe(true);
    // Replacing the route remounts the screen, which captured the link forever.
    expect(screen.includes('replace("/invite")')).toBe(false);
    expect(screen.includes("verifiedInvite(linkingURL, parameters)")).toBe(
      true,
    );
  });
});
