import type {
  OryFlowComponentOverrides,
  OryNodeButtonProps,
} from "@ory/elements-react";
import { getOryComponents } from "@ory/elements-react/theme";
import { oryAuthFormOverrides } from "@/common/lib/ory/auth-form-overrides";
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

/**
 * The sign-up page's overrides: the auth flows' own, plus the terms line. Kept
 * out of `auth-form-overrides.tsx`, which the other auth pages' tests load
 * under a mocked `@ory/elements-react/theme`.
 */
// eslint-disable-next-line react-refresh/only-export-components -- Ory override map, not a component
export const oryRegistrationFormOverrides: OryFlowComponentOverrides = {
  ...oryAuthFormOverrides,
  Node: { ...oryAuthFormOverrides.Node, Button: SignUpNodeButton },
};
