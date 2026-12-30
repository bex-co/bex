import type { MouseEvent } from "react";
import { Link } from "@tanstack/react-router";
import { useIntl } from "react-intl";
import { FlowType, type LoginFlow } from "@ory/client-fetch";
import {
  useOryFlow,
  type OryFlowComponentOverrides,
} from "@ory/elements-react";
import { getOryComponents } from "@ory/elements-react/theme";
import { useSignOutTo } from "@/common/hooks/use-sign-out";
import { oryAuthFormOverrides } from "@/common/lib/ory/auth-form-overrides";
import { purposeOf } from "@/common/lib/ory/flow-submit";
import { currentHrefWith } from "@/common/lib/safe-next";

const OryFooter = getOryComponents().Card.Footer;

/**
 * Ory's footer on the forms that ask someone signed in for more: the password
 * again (`refresh`), or the second factor.
 *
 * Its "Logout" is Kratos's own address, which forgets the app or the page that
 * the form is for. Here it is the dashboard's sign-out, and the same sign-in
 * starts again after it.
 *
 * Ory leaves its way to a reset off a form for someone signed in, so whoever
 * forgot the password had none. Kratos resets no password in such a browser,
 * and the page behind the link says so and offers the sign-out.
 */
function SignedInFooter({ flow }: { flow: LoginFlow }) {
  const intl = useIntl();
  const { login_challenge, next } = purposeOf(flow);
  const { signOut, signingOut } = useSignOutTo(
    currentHrefWith({ login_challenge, next }),
  );
  const asksForPassword = flow.ui.nodes.some(
    ({ group }) => group === "password",
  );

  const signOutHere = (event: MouseEvent<HTMLElement>) => {
    // Ory's one link here. A click for another tab or window stays the browser's.
    if (!(event.target as Element).closest("a")) return;
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey)
      return;
    event.preventDefault();
    signOut();
  };

  return (
    <div className="flex flex-col items-start gap-2">
      {asksForPassword ? (
        <Link
          to="/auth/forgot-password"
          search={{ flow: undefined, login_challenge, next }}
          className="text-button-link-brand-brand underline transition-colors hover:text-button-link-brand-brand-hover"
        >
          {intl.formatMessage({
            id: "forms.label.forgot-password",
            defaultMessage: "Forgot Password?",
          })}
        </Link>
      ) : null}
      <div aria-busy={signingOut || undefined} onClickCapture={signOutHere}>
        <OryFooter />
      </div>
    </div>
  );
}

/** Ory's card footer, with what `SignedInFooter` adds for someone signed in. */
export function LoginFooter() {
  const { flow, flowType } = useOryFlow();
  return flowType === FlowType.Login &&
    (flow.refresh || flow.requested_aal === "aal2") ? (
    <SignedInFooter flow={flow} />
  ) : (
    <OryFooter />
  );
}

/**
 * The sign-in page's overrides: the auth flows' own, plus what the forms for
 * someone signed in offer below them.
 */
// eslint-disable-next-line react-refresh/only-export-components -- Ory override map, not a component
export const oryLoginFormOverrides: OryFlowComponentOverrides = {
  ...oryAuthFormOverrides,
  Card: { ...oryAuthFormOverrides.Card, Footer: LoginFooter },
};
