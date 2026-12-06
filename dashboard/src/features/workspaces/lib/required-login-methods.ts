import type { en } from "@/i18n";

/** The login methods bex enforces, in the order Render's "Sign in with … to
 *  access this team" dialog names them (its `pwd`, `google`, … list). */
const METHOD_ORDER = ["pwd", "google"] as const;
export type LoginMethod = (typeof METHOD_ORDER)[number];

/** Each method as Render's dialog names it: "your email and password",
 *  "Google". */
export const METHOD_NAME_KEYS: Readonly<Record<LoginMethod, keyof typeof en>> =
  {
    pwd: "workspaces.loginMethodNamePassword",
    google: "workspaces.loginMethodNameGoogle",
  };

/**
 * The methods a login refusal requires, in Render's order: the org's allowed
 * methods that `WORKSPACE_LOGIN_METHOD_REQUIRED` names, or Google alone for
 * `WORKSPACE_GOOGLE_LOGIN_REQUIRED`, which names none (w1/219). bex-api
 * refuses only a sign-in that is none of them, so these are all the dialog
 * lists, the same set Render lists after checking the session's
 * `loginMethods` itself.
 */
export function requiredLoginMethods(
  loginMethods: readonly string[] | undefined,
): LoginMethod[] {
  const allowed = loginMethods ?? ["google"];
  const known = METHOD_ORDER.filter((method) => allowed.includes(method));
  return known.length > 0 ? known : ["google"];
}
