import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { UpdateIs2FaRequiredForOrgDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { hasGraphQLErrorCode } from "@/common/lib/graphql-error";
import { useOwnLoginRequirement } from "@/features/workspaces/hooks/use-own-login-requirement";
import {
  twoFactorChoiceOf,
  type TwoFactorChoice,
} from "@/features/organizations/lib/organization-login-methods";
import type { Organization } from "@/features/organizations/types";

export type TwoFactorState =
  | "idle"
  | "editing"
  | "enforcing-for-everyone"
  | "two-factor-needed";

export interface OrganizationTwoFactor {
  state: TwoFactorState;
  /** What the dropdown shows: the saved value while idle. */
  choice: TwoFactorChoice;
  saved: TwoFactorChoice;
  submitting: boolean;
  /** The failure line under the section. */
  error: string | null;
  edit: () => void;
  choose: (choice: TwoFactorChoice) => void;
  save: () => void;
  confirm: () => void;
  /** Cancel and each dialog's Close: the saved value back, and idle. */
  cancel: () => void;
}

/**
 * Enforce Two-Factor Authentication (2FA)'s states (w1/m792), Render's: idle
 * until Edit; Save with "Enforce 2FA for all users" reads `user { otpEnabled }`
 * network-only while editing and opens "Enforce two-factor authentication"
 * when it is true, else (unanswered included) "You do not have two-factor
 * authentication enabled"; Save with "Do not enforce 2FA" writes at once.
 * The write is `updateIs2FARequiredForOrg`: a written change toasts Render's
 * line and returns to idle; a failure closes the dialog and shows Render's
 * line under the section with the row still editing, except bex's lock-out
 * code, which opens the precondition dialog.
 */
export function useOrganizationTwoFactor(
  organization: Pick<Organization, "id" | "is2FARequired">,
): OrganizationTwoFactor {
  const { t } = useTranslations();
  const saved = twoFactorChoiceOf(organization.is2FARequired);
  const [state, setState] = useState<TwoFactorState>("idle");
  const [draft, setDraft] = useState<TwoFactorChoice>(saved);
  const [error, setError] = useState<string | null>(null);
  // Only enforcing asks it, and only while it is not already saved.
  const otpEnabled = useOwnLoginRequirement(
    "twoFactor",
    state !== "idle" && saved !== "everyone",
  );
  const [mutate, { loading }] = useMutation(UpdateIs2FaRequiredForOrgDocument);
  const { id } = organization;

  const write = useCallback(
    (enable: boolean) => {
      setError(null);
      void mutate({
        variables: { enable, orgId: id },
        update: (cache) => {
          cache.modify({
            id: cache.identify({ __typename: "WorkspaceOrganization", id }),
            fields: { requireTwoFactor: () => enable },
          });
        },
      }).then(
        () => {
          toast.success(
            t(
              enable
                ? "organizations.twoFactorEnforcedToast"
                : "organizations.twoFactorAllowedToast",
            ),
          );
          setState("idle");
        },
        (err: unknown) => {
          if (hasGraphQLErrorCode(err, "WORKSPACE_2FA_ADMIN_NOT_ENROLLED")) {
            setState("two-factor-needed");
            return;
          }
          setError(t("organizations.twoFactorError"));
          setState("editing");
        },
      );
    },
    [mutate, id, t],
  );

  const cancel = useCallback(() => {
    setState("idle");
    setError(null);
  }, []);

  return {
    state,
    choice: state === "idle" ? saved : draft,
    saved,
    submitting: loading,
    error,
    edit: () => {
      setDraft(saved);
      setError(null);
      setState("editing");
    },
    choose: setDraft,
    save: () => {
      if (draft === saved || loading) return;
      setError(null);
      if (draft === "none") {
        write(false);
        return;
      }
      setState(
        otpEnabled === true ? "enforcing-for-everyone" : "two-factor-needed",
      );
    },
    confirm: () => write(true),
    cancel,
  };
}
