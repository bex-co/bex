import { useIntl } from "react-intl";
import type { UiText } from "@ory/client-fetch";
import { uiTextToFormattedMessage } from "@ory/elements-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { conjunctionList } from "@/common/lib/format/language";
import { PROVIDER_UNVERIFIED_MESSAGE_ID } from "@/common/lib/ory/sign-up-code";
import { SUBMIT_THROTTLED_MESSAGE_ID } from "@/common/lib/ory/submit-throttle";
import {
  SIGNED_IN_MEANWHILE_MESSAGE_ID,
  SUBMIT_UNANSWERED_MESSAGE_ID,
} from "@/common/lib/ory/submit-unanswered";

/**
 * bex's own messages that need no more than their id, by that id: the edge's
 * refusal of a submit past its budget (submit-throttle.ts), a submit nobody
 * answered or one from a browser signed in meanwhile (submit-unanswered.ts) and
 * the refusals of bex-api's Kratos web hooks
 * (`lego/backend/internal/settingsguard`) that this dashboard's pages can meet.
 * Kratos leaves the 41xxxxx range to web hooks, so Ory Elements has no
 * translation for them and would show their English `text`; the dashboard words
 * them itself.
 */
const BEX_MESSAGES: ReadonlyMap<number, string> = new Map([
  [SUBMIT_THROTTLED_MESSAGE_ID, "auth.submitThrottled"],
  [SUBMIT_UNANSWERED_MESSAGE_ID, "auth.submitUnanswered"],
  [SIGNED_IN_MEANWHILE_MESSAGE_ID, "auth.signedInMeanwhile"],
  // An email change, attached to the profile form's `traits.email` node.
  [4100001, "auth.emailChangeOff"],
  // Linking a provider before the email is verified.
  [4100004, "auth.settingsGuardLinkUnverified"],
  // A sign-up through a provider that has not verified the account's email.
  [PROVIDER_UNVERIFIED_MESSAGE_ID, "auth.providerEmailUnverified"],
]);

/**
 * The guard's refusal of disconnecting Google while the member belongs to a
 * workspace that requires Google login (Render's "can't disconnect", w7/m465).
 * `context.workspaces` is the list of workspaces to leave first.
 */
const UNLINK_REFUSED_MESSAGE_ID = 4100002;

/**
 * Kratos's refusal of a field left empty, which `context.property` names. Ory
 * Elements has words for some fields only and would put any other's internal
 * name in the sentence (w28-routine/014).
 */
const PROPERTY_MISSING_MESSAGE_ID = 4000002;

/** The field for the name of a new security key. */
export const SECURITY_KEY_NAME = "webauthn_register_displayname";

/** Kratos's refusal of a new security key without a name. */
export const SECURITY_KEY_NAME_MISSING: UiText = {
  id: PROPERTY_MISSING_MESSAGE_ID,
  type: "error",
  text: `Property ${SECURITY_KEY_NAME} is missing.`,
  context: { property: SECURITY_KEY_NAME },
};

/** The workspace names a guard refusal carries, or null when it carries none. */
function guardWorkspaces(message: UiText): string[] | null {
  const workspaces = (message.context as { workspaces?: unknown } | undefined)
    ?.workspaces;
  if (!Array.isArray(workspaces)) return null;
  const names = workspaces.filter(
    (name): name is string => typeof name === "string" && name !== "",
  );
  return names.length > 0 ? names : null;
}

/**
 * A Kratos UI message in the dashboard's language: the edge's "Too many
 * attempts" and the settings guard's refusals from the dashboard's own
 * catalog, a refused disconnect with the workspaces listed the language's way
 * ("A, B and C"), and a new security key without a name; everything else as Ory
 * Elements words it, with an authenticator's and a recovery code as its "code".
 * A refused disconnect that names no workspace keeps the server's text, which
 * does. Must render inside an Ory flow or `OryIntl` (it reads Ory's react-intl
 * context).
 */
export function useOryMessageText(message: UiText): string {
  const intl = useIntl();
  const { t, i18n } = useTranslations();
  const key = BEX_MESSAGES.get(message.id);
  if (key) return t(key);
  if (message.id === UNLINK_REFUSED_MESSAGE_ID) {
    const names = guardWorkspaces(message);
    if (names)
      return t("auth.settingsGuardUnlinkRefused", {
        workspaces: conjunctionList(i18n.language).format(names),
      });
  }
  if (message.id === PROPERTY_MISSING_MESSAGE_ID) {
    const { property } = (message.context ?? {}) as { property?: string };
    if (property === SECURITY_KEY_NAME) return t("auth.securityKeyNameMissing");
    if (property === "totp_code" || property === "lookup_secret")
      return uiTextToFormattedMessage(
        { ...message, context: { property: "code" } },
        intl,
      );
  }
  return uiTextToFormattedMessage(message, intl);
}
