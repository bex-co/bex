import { Trans } from "react-i18next";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  bexLegalUrl,
  type BexLegalPage,
} from "@/features/legal/lib/bex-legal-url";

/** Ory's own link type (its card footer's "Sign in"), so both links match. */
const LINK_CLASS =
  "text-button-link-brand-brand underline transition-colors hover:text-button-link-brand-brand-hover";

/** The line's type: Render's 14 px body in its secondary colour. */
export const SIGN_UP_TERMS_CLASS =
  "text-sm leading-5 text-interface-foreground-default-secondary";

/**
 * Render's "By signing up you agree to our terms of service and privacy
 * policy." above the sign-up form's submit button (w7/109), each phrase a
 * link to bex.co's page in the reader's language, opened in a new tab so the
 * half-filled form stays. The skeleton passes `placeholder` for the same words
 * with nothing to focus or follow.
 */
export function SignUpTerms({
  placeholder = false,
}: {
  placeholder?: boolean;
}) {
  const { i18n } = useTranslations();
  const link = (page: BexLegalPage) =>
    placeholder ? (
      <span className={LINK_CLASS} />
    ) : (
      // eslint-disable-next-line jsx-a11y-x/anchor-has-content -- <Trans> fills the link with its translated phrase
      <a
        href={bexLegalUrl(i18n.language, page)}
        target="_blank"
        rel="noreferrer"
        className={LINK_CLASS}
      />
    );
  return (
    <Trans
      i18nKey="legal.signUpTerms"
      components={{
        terms: link("terms-of-service"),
        privacy: link("privacy-policy"),
      }}
    />
  );
}
