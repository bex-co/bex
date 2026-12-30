import { Link, useSearch } from "@tanstack/react-router";
import type {
  OryFlowComponentOverrides,
  OryMessageContentProps,
  OryNodeButtonProps,
} from "@ory/elements-react";
import { getOryComponents } from "@ory/elements-react/theme";
import { useTranslations } from "@/common/hooks/use-translations";
import { EMPTY_LOGIN_SEARCH } from "@/common/lib/auth/auth";
import { oryAuthFormOverrides } from "@/common/lib/ory/auth-form-overrides";
import { OryMessageContent } from "@/common/lib/ory/ory-message-content";
import { ACCOUNT_EXISTS_MESSAGE_ID } from "@/common/lib/ory/sign-up-code";
import {
  SIGN_UP_TERMS_CLASS,
  SignUpTerms,
} from "@/features/legal/components/sign-up-terms";

const OryButton = getOryComponents().Node.Button;

/**
 * Ory's button, with Render's terms line above the form's submit (w7/109).
 * Each step of Kratos's two-step sign-up ends in a `method` submit ("Sign
 * up"), so the line sits above each; "Back" (`screen`) and the provider
 * buttons (`Node.SsoButton`) get none.
 */
export function SignUpNodeButton(props: OryNodeButtonProps) {
  const { name, type } = props.node.attributes;
  return (
    <>
      {type === "submit" && name === "method" ? (
        <p data-testid="sign-up-terms" className={SIGN_UP_TERMS_CLASS}>
          <SignUpTerms />
        </p>
      ) : null}
      <OryButton {...props} />
    </>
  );
}

/** Kratos: an account with this email exists already. */
const EMAIL_TAKEN = new Set([ACCOUNT_EXISTS_MESSAGE_ID, 4000028]);

const messageLinkClass = "font-medium underline underline-offset-4";

/**
 * Ory's message, with the ways in when the email already has an account: the
 * code step has no "Sign in" of its own, and someone who left an earlier
 * sign-up before the password has none to sign in with. Both go on to what the
 * sign-up was for.
 */
function SignUpMessageContent(props: OryMessageContentProps) {
  const { t } = useTranslations();
  const { login_challenge, next } = useSearch({ strict: false });
  if (!EMAIL_TAKEN.has(props.message.id))
    return <OryMessageContent {...props} />;
  return (
    <span className="leading-normal">
      <OryMessageContent {...props} />{" "}
      <Link
        to="/auth/login"
        search={{ ...EMPTY_LOGIN_SEARCH, login_challenge, next }}
        className={messageLinkClass}
      >
        {t("oryCard.registrationFooterLink")}
      </Link>
      {" · "}
      <Link
        to="/auth/forgot-password"
        search={{ flow: undefined, login_challenge, next }}
        className={messageLinkClass}
      >
        {t("auth.registerResetPassword")}
      </Link>
    </span>
  );
}

/**
 * The sign-up page's overrides: the auth flows' own, plus the terms line and
 * the way in for an email that has an account.
 */
// eslint-disable-next-line react-refresh/only-export-components -- Ory override map, not a component
export const oryRegistrationFormOverrides: OryFlowComponentOverrides = {
  ...oryAuthFormOverrides,
  Node: { ...oryAuthFormOverrides.Node, Button: SignUpNodeButton },
  Message: { ...oryAuthFormOverrides.Message, Content: SignUpMessageContent },
};
