import { redirect } from "@tanstack/react-router";
import { UnavailableError } from "@/common/lib/unavailable-error";
import type { RouterContext } from "@/common/types/router-context";

/**
 * The /auth/login route's search params, all unset. TanStack Router's typed
 * search makes every navigate spell out each key — share one literal so adding
 * a param (as w4/m9's `login_challenge` did) is a one-line change, not an
 * every-call-site edit.
 */
export const EMPTY_LOGIN_SEARCH = {
  next: undefined,
  flow: undefined,
  login_challenge: undefined,
  aal: undefined,
} as const;

/** The login page's address for an app's sign-in (Hydra's `login_challenge`): it
 *  goes on with it, or says that it is over. */
export const appSignInPath = (challenge: string): string =>
  `/auth/login?${new URLSearchParams({ login_challenge: challenge })}`;

/** The challenge in a root-relative address that `appSignInPath` gave. */
export function appSignInChallenge(path: string | undefined) {
  if (!path?.startsWith("/auth/login?")) return undefined;
  const query = path.slice(path.indexOf("?")).split("#")[0];
  return new URLSearchParams(query).get("login_challenge") ?? undefined;
}

/**
 * What `requireAuth` reads off the root route's context — narrowed from the
 * real `RouterContext` rather than restated, so the guard provably reads what
 * the root's `beforeLoad` actually supplies.
 */
export type AuthContext = Pick<
  RouterContext,
  "session" | "aal2Required" | "sessionUnknown"
>;

/**
 * Creates a beforeLoad function that checks authentication using the root route context.
 * The root route's beforeLoad fetches the Kratos session once and passes it down via
 * context, so this function avoids duplicate network requests.
 *
 * Someone owing a second factor has no usable session either (`whoami` 403s), but
 * they are already signed in — a sign-in form is not what they need. The session
 * fetch already knows which case this is, so say so in the redirect (`aal=aal2`)
 * rather than leave the login page to rediscover it by minting a trial flow (w4/m17).
 *
 * When the check itself failed, nobody is known to be signed out: it throws an
 * `UnavailableError`, which the route error page draws in place as a retry, so
 * the URL and the session both stay (w39/m3).
 *
 * `next` defaults to the REQUESTED href (w1/m45) so query/hash survive the
 * login bounce — `/?new=project` reopens its dialog, `/w/{tea-id}/settings`
 * re-selects its workspace. An explicit `redirectPath` still wins (legacy call
 * sites pass static paths — some literal `$param` patterns; migrating them to
 * the no-arg form is `w1/027`).
 */
export const requireAuth = (redirectPath?: string) => {
  return ({
    context,
    location,
  }: {
    context: AuthContext;
    location: { href: string };
  }): void => {
    if (context.sessionUnknown) throw new UnavailableError("session check");
    if (!context.session) {
      throw redirect({
        to: "/auth/login",
        search: {
          ...EMPTY_LOGIN_SEARCH,
          next: redirectPath ?? location.href,
          aal: context.aal2Required ? "aal2" : undefined,
        },
      });
    }
  };
};
