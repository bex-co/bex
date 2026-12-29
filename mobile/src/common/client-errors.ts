import Constants from "expo-constants";
import { store } from "expo-router/build/global-state/store";
import { Platform } from "react-native";
import { mobileConfig } from "@/features/auth/config";
import { request } from "./request";
import { withinTimeLimit } from "./time-limit";

/**
 * The app's own errors, told to the dashboard's log (`/api/client-errors`,
 * `dashboard/src/common/server-fn/client-errors.ts`). An error screen keeps a
 * crash out of the stores' crash reports, so this is its only record.
 *
 * A report says what broke and where in the bundle, never what was on the page:
 * an error's message may quote a name, an id or a token, so it stays here.
 */

/** An app in a crash loop reports this many different errors, then stops. */
const MAX_PER_LAUNCH = 10;

/** How long the app stays open for the report of the error that closes it. */
const SEND_LIMIT_MS = 2_000;

/** `route`: a page was lost to an error screen. `script`: any other error. */
type Kind = "route" | "script";

const sent = new Set<string>();

function className(error: unknown): string {
  if (!(error instanceof Error)) return "NonError";
  const react = /^Minified React error #(\d{1,4})/.exec(error.message)?.[1];
  if (react) return `React${react}`;
  return error.name.replace(/\W/g, "").slice(0, 60) || "Error";
}

// `at draw (/…/bex.app/main.jsbundle:198498:53)` on iOS, whose folders hold an
// id of the device's own, and `at draw (address at index.android.bundle:1:1655443)`.
const FRAME =
  /^\s*at (.*) \((?:address at )?(?:.*\/)?((?:main\.jsbundle|index\.android\.bundle):\d+:\d+)\)$/m;

/** The innermost of the app's own functions, which a release build still names. */
function place(error: unknown): { fn?: string; at?: string } {
  if (!(error instanceof Error) || !error.stack) return {};
  // The stack begins with the message, which could look like a frame.
  const [, fn, at] = FRAME.exec(error.stack.replace(error.message, "")) ?? [];
  return { fn: fn?.replace(/[^\w$]/g, "").slice(0, 80), at };
}

/**
 * A screen's file or segments as the endpoint reads a route:
 * `(app)/services/[serviceId]/logs` is `/services/$serviceId/logs`.
 */
export function routeTemplate(path: string): string {
  const parts = path
    .split("/")
    .filter((part) => part && part !== "index" && !part.startsWith("("))
    .map((part) => part.replace(/^\[(.*)\]$/, "$$$1").replace(/[^\w$.-]/g, ""));
  return `/${parts.join("/")}`;
}

/**
 * Sends a report, once for each different error. Never fails or outlasts 2 s.
 * Without a `route` it names the page in front.
 */
export async function reportCrash(
  kind: Kind,
  error: unknown,
  route?: string,
): Promise<void> {
  try {
    const body = JSON.stringify({
      kind,
      name: className(error),
      ...place(error),
      route: route ?? routeTemplate(store.getRouteInfo().segments.join("/")),
      platform: Platform.OS,
      version: Constants.expoConfig?.version,
    });
    // A developer sees the error itself, and the log is about customers.
    if (__DEV__ || sent.has(body) || sent.size >= MAX_PER_LAUNCH) return;
    sent.add(body);
    await withinTimeLimit(
      (signal) =>
        request(`${mobileConfig.dashboardOrigin}/api/client-errors`, {
          method: "POST",
          credentials: "omit",
          headers: { "Content-Type": "application/json" },
          body,
          signal,
        }),
      { limitMs: SEND_LIMIT_MS },
    );
  } catch {
    // A lost report must not cost more than itself.
  }
}

/** Reports an uncaught error before the app closes on it. */
export function installCrashReports(): void {
  const closeApp = ErrorUtils.getGlobalHandler();
  ErrorUtils.setGlobalHandler((error, isFatal) => {
    // Closed at once, the app would take the request with it.
    void reportCrash("script", error).then(() => closeApp(error, isFatal));
  });
}
