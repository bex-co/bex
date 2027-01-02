import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { UpdateIs2FaRequiredForOrgDocument } from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import { hasGraphQLErrorCode } from "@/common/lib/graphql-error";
import { useOwnLoginRequirement } from "@/features/workspaces/hooks/use-own-login-requirement";
import {
  useSecuritySettingDraft,
  type SecuritySettingSection,
  type SecuritySettingState,
} from "@/features/organizations/hooks/use-security-setting-draft";
import {
  twoFactorChoiceOf,
  type TwoFactorChoice,
} from "@/features/organizations/lib/organization-login-methods";
import type { Organization } from "@/features/organizations/types";

type TwoFactorDialog = "enforcing-for-everyone" | "two-factor-needed";

export interface OrganizationTwoFactor extends SecuritySettingSection {
  state: SecuritySettingState<TwoFactorDialog>;
  /** What the dropdown shows: the saved value while idle. */
  value: TwoFactorChoice;
  change: (choice: TwoFactorChoice) => void;
  confirm: () => void;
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
 * code, which opens the precondition dialog. A write already in flight is
 * not sent again, though Render's buttons look the same while it runs.
 */
export function useOrganizationTwoFactor(
  organization: Pick<Organization, "id" | "is2FARequired">,
): OrganizationTwoFactor {
  const { t } = useTranslations();
  const setting = useSecuritySettingDraft<TwoFactorChoice, TwoFactorDialog>(
    twoFactorChoiceOf(organization.is2FARequired),
  );
  const { state, setState, draft, saved, setError } = setting;
  // Only enforcing asks it, and only while it is not already saved.
  const otpEnabled = useOwnLoginRequirement(
    "twoFactor",
    state !== "idle" && saved !== "everyone",
  );
  const [mutate, { loading }] = useMutation(UpdateIs2FaRequiredForOrgDocument);
  const { id } = organization;

  const write = (enable: boolean) => {
    if (loading) return;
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
        setting.close();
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
  };

  return {
    editRef: setting.editRef,
    state,
    value: setting.value,
    canSave: setting.canSave,
    error: setting.error,
    submitting: loading,
    change: setting.change,
    edit: setting.edit,
    cancel: setting.cancel,
    save: () => {
      if (!setting.canSave || loading) return;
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
  };
}
