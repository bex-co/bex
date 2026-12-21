import { describe, it, expect, vi } from "vitest";
import { readdirSync, readFileSync } from "node:fs";
import { join } from "node:path";

// Vitest stubs CSS imports (including `?url`) to empty strings; distinct
// sentinel URLs let this test verify that root's `appCssHref` precedes Ory's
// `oryElementsCssHref` in the merged head links. Real `/_assets/*.css` URLs
// and SSR `<link rel="stylesheet">` order are checked in check-built-server.mjs.
vi.mock("../../style.css?url", () => ({
  default: "/_assets/style-test.css",
}));
vi.mock("@ory/elements-react/theme/styles.css?url", () => ({
  default: "/_assets/ory-elements-test.css",
}));

import { Route as RootRoute } from "../__root";
import { Route as ForgotPasswordRoute } from "../auth.forgot-password";
import { Route as LoginRoute } from "../auth.login";
import { Route as ResetPasswordRoute } from "../auth.reset-password";
import { Route as SignUpRoute } from "../auth.sign-up";
import { Route as VerificationRoute } from "../auth.verification";
import { Route as SettingsRoute } from "../settings";
import { oryThemeLink } from "@/common/lib/ory/theme-styles";

/**
 * The Ory theme-CSS scoping and `?url` stylesheet ordering guard (w36/m1146 t004).
 *
 * `@ory/elements-react/theme/styles.css` is ~54 KiB raw and `style.css` is
 * ~204 KiB raw. Both load via `?url` `<link rel="stylesheet">` so neither is
 * inlined into the client JS entry chunk or duplicated into uncacheable SSR
 * HTML documents, and only the 6 Ory-flow routes request Ory's sheet.
 *
 * Declaration order sets CSS `@layer` precedence: `appCssHref` from `__root`
 * must precede `oryThemeLink` from any Ory route so `@layer ory-elements`
 * stays after Tailwind's `@layer base`.
 */
const ROUTES_DIR = join(import.meta.dirname, "..");
const THEME_STYLES_PATH = join(
  import.meta.dirname,
  "../../common/lib/ory/theme-styles.ts",
);

const ORY_FLOW_ROUTES = [
  "auth.forgot-password.tsx",
  "auth.login.tsx",
  "auth.reset-password.tsx",
  "auth.sign-up.tsx",
  "auth.verification.tsx",
  "settings.tsx",
];

function routeFiles(): string[] {
  return readdirSync(ROUTES_DIR)
    .filter((f) => f.endsWith(".tsx") && !f.startsWith("api."))
    .sort();
}

type HeadLink = { rel?: string; href?: string };

function headLinksOf(
  route: { options: { head?: (...args: never[]) => unknown } },
  arg: Record<string, unknown>,
): HeadLink[] {
  const head = route.options.head as
    | ((ctx: unknown) => {
        links?: HeadLink[];
        styles?: unknown[];
      })
    | undefined;
  return head?.(arg)?.links ?? [];
}

describe("Ory theme style scoping and ?url stylesheet ordering", () => {
  it("the root route never imports the Ory theme sheet and serves style.css via ?url", () => {
    const root = readFileSync(join(ROUTES_DIR, "__root.tsx"), "utf8");
    expect(root).not.toMatch(/@ory\/elements-react\/theme\/styles\.css/);
    expect(root).toMatch(/style\.css\?url/);
    expect(root).not.toMatch(/style\.css\?inline/);

    const themeStyles = readFileSync(THEME_STYLES_PATH, "utf8");
    expect(themeStyles).toMatch(
      /@ory\/elements-react\/theme\/styles\.css\?url/,
    );
    expect(themeStyles).not.toMatch(/\?inline/);
  });

  it("exactly the Ory-flow routes inject oryThemeLink", () => {
    const injecting = routeFiles().filter((file) =>
      /^import\s+\{\s*oryThemeLink\s*\}/m.test(
        readFileSync(join(ROUTES_DIR, file), "utf8"),
      ),
    );
    expect(injecting).toEqual(ORY_FLOW_ROUTES);

    // No route imports the retired inline style export.
    const stale = routeFiles().filter((file) =>
      /\boryThemeStyle\b/.test(readFileSync(join(ROUTES_DIR, file), "utf8")),
    );
    expect(stale).toEqual([]);
  });

  it("emits appCss stylesheet ahead of oryElementsCss in head() links for every Ory route", () => {
    const rootHead = (
      RootRoute.options.head as (ctx: {
        loaderData?: { dashboardOrigin?: string; language?: string };
      }) => { links?: HeadLink[]; styles?: unknown[] }
    )({
      loaderData: {
        dashboardOrigin: "https://dashboard.bex.co",
        language: "en",
      },
    });

    expect(rootHead.styles ?? []).toEqual([]);
    const rootStylesheets = (rootHead.links ?? []).filter(
      (link) => link.rel === "stylesheet",
    );
    expect(rootStylesheets).toHaveLength(1);
    const appCssHref = rootStylesheets[0]?.href;
    expect(appCssHref).toBeTruthy();
    expect(oryThemeLink.rel).toBe("stylesheet");
    expect(oryThemeLink.href).toBeTruthy();
    expect(oryThemeLink.href).not.toBe(appCssHref);

    const oryRoutes = [
      ForgotPasswordRoute,
      LoginRoute,
      ResetPasswordRoute,
      SignUpRoute,
      VerificationRoute,
      SettingsRoute,
    ];
    for (const route of oryRoutes) {
      // Mirrors TanStack Router's headContentUtils `matches.flatMap`: root
      // match links come first, leaf match links come after.
      const combined = [
        ...(rootHead.links ?? []),
        ...headLinksOf(route, { match: {} }),
      ].filter((link) => link.rel === "stylesheet");
      const appIdx = combined.findIndex((link) => link.href === appCssHref);
      const oryIdx = combined.findIndex(
        (link) => link.href === oryThemeLink.href,
      );
      expect(appIdx).toBe(0);
      expect(oryIdx).toBeGreaterThan(appIdx);
    }
  });
});
