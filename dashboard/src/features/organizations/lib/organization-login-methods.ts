import type { en } from "@/i18n";
import type { LoginRefusalOrganization } from "@/common/apollo/auth-error-link";
import type { Translate } from "@/common/hooks/use-translations";
import { LoginType } from "@/graphql/definitions";

/**
 * Org Settings -> Security -> Enforce Login Method (w1/m792,
 * docs/ADR012-auth.md 9c), as Render's org Settings page draws it: the org's
 * allowed login methods over "pwd" (email and password) and "google" (Sign
 * in with Google). Render names each selection (its `authenticationMethod`)
 * and words every title, toast and sudo phrase with that name; SAML SSO is
 * not offered (.pm/DO_NOT_DO.md).
 */
export type LoginMethodSelection =
  | "none"
  | "pwd"
  | "google-sso"
  | "pwd-google-sso";

/** The two checkboxes, in Render's order. */
export const LOGIN_METHOD_OPTIONS = [
  { value: "pwd", labelKey: "organizations.loginMethodOptionPassword" },
  { value: "google", labelKey: "organizations.loginMethodOptionGoogle" },
] as const satisfies readonly { value: string; labelKey: keyof typeof en }[];

/** A set of methods as Render names it (its `et`). */
export function selectionOf(methods: readonly string[]): LoginMethodSelection {
  const pwd = methods.includes("pwd");
  const google = methods.includes("google");
  if (pwd && google) return "pwd-google-sso";
  if (pwd) return "pwd";
  if (google) return "google-sso";
  return "none";
}

/** A selection's methods, in the order Render's write sends them (its `$`). */
export function methodsOf(selection: LoginMethodSelection): string[] {
  switch (selection) {
    case "pwd":
      return ["pwd"];
    case "google-sso":
      return ["google"];
    case "pwd-google-sso":
      return ["pwd", "google"];
    case "none":
      return [];
  }
}

/** A selection's methods as enforcedLoginCheck takes them. */
export function loginTypesOf(selection: LoginMethodSelection): LoginType[] {
  return methodsOf(selection).map((m) =>
    m === "pwd" ? LoginType.Password : LoginType.Google,
  );
}

/** A selection's name in the user's language: "email and password",
 *  "Google", "password or Sign in with Google", "Any enabled login method". */
export const SELECTION_LABEL_KEYS: Readonly<
  Record<LoginMethodSelection, keyof typeof en>
> = {
  none: "organizations.loginMethodLabelNone",
  pwd: "organizations.loginMethodLabelPassword",
  "google-sso": "organizations.loginMethodLabelGoogle",
  "pwd-google-sso": "organizations.loginMethodLabelPasswordGoogle",
};

/** Render's English names, which its sudo phrases carry in every language,
 *  as bex's other sudo phrases do. */
const SELECTION_ENGLISH: Readonly<Record<LoginMethodSelection, string>> = {
  none: "Any enabled login method",
  pwd: "email and password",
  "google-sso": "Google",
  "pwd-google-sso": "password or Sign in with Google",
};

/** "sudo require email and password", Render's phrase before requiring. */
export function requirePhrase(selection: LoginMethodSelection): string {
  return `sudo require ${SELECTION_ENGLISH[selection]}`;
}

/** Render's phrase before allowing any method again. */
export const ALLOW_ANY_PHRASE = "sudo allow any login method";

/** What Save does with a changed selection (Render's `v`): Google alone asks
 *  whether this session signed in with Google first; any set with a password
 *  goes straight to its confirmation; none to "Allow any login method". */
export type LoginMethodsDialog = "requiring" | "empty-allow" | "sign-in-needed";

export function dialogOnSave(
  selection: LoginMethodSelection,
  hasGoogleLogin: boolean | null,
): LoginMethodsDialog {
  switch (selection) {
    case "none":
      return "empty-allow";
    case "google-sso":
      // Render: anything but a true answer, unanswered included.
      return hasGoogleLogin === true ? "requiring" : "sign-in-needed";
    default:
      return "requiring";
  }
}

/**
 * The blocked page's heading and explanation for an org's allowed login
 * methods (w1/m792): the org and its methods ("email and password", "password
 * or Sign in with Google").
 */
export function loginMethodBlockedCopy(
  t: Translate,
  organization: Pick<LoginRefusalOrganization, "name"> | null,
  loginMethods: readonly string[],
): { title: string; description: string } {
  return {
    title: t("workspaces.loginMethodBlockedOrganizationTitle", {
      organization: organization?.name ?? "",
      methods: t(SELECTION_LABEL_KEYS[selectionOf(loginMethods)]),
    }),
    description: t("workspaces.loginMethodBlockedOrganizationBody"),
  };
}

/** Render's two 2FA choices, the dropdown's values. */
export type TwoFactorChoice = "none" | "everyone";

/** The dropdown's value for the org's `is2FARequired`. */
export function twoFactorChoiceOf(is2FARequired: boolean): TwoFactorChoice {
  return is2FARequired ? "everyone" : "none";
}
