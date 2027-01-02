import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import { UpdateOrgAllowedLoginMethodsDocument } from "@/graphql/definitions";
import {
  useTranslations,
  type Translate,
} from "@/common/hooks/use-translations";
import {
  graphQLErrorCodes,
  hasGraphQLErrorCode,
} from "@/common/lib/graphql-error";
import { useOwnLoginRequirement } from "@/features/workspaces/hooks/use-own-login-requirement";
import {
  useSecuritySettingDraft,
  type SecuritySettingSection,
  type SecuritySettingState,
} from "@/features/organizations/hooks/use-security-setting-draft";
import {
  dialogOnSave,
  methodsOf,
  selectionOf,
  SELECTION_LABEL_KEYS,
  type LoginMethodSelection,
  type LoginMethodsDialog,
} from "@/features/organizations/lib/organization-login-methods";
import type { Organization } from "@/features/organizations/types";

export interface OrganizationLoginMethods extends SecuritySettingSection {
  state: SecuritySettingState<LoginMethodsDialog>;
  /** The selection the checkboxes show: the saved one while idle. */
  value: LoginMethodSelection;
  /** The org's saved selection. */
  saved: LoginMethodSelection;
  change: (selection: LoginMethodSelection) => void;
  confirm: () => void;
}

/**
 * Enforce Login Method's states (w1/m792), Render's `nt`: idle until Edit;
 * Save opens the dialog its selection needs (`dialogOnSave`), reading
 * `session { hasGoogleLogin }` network-only while editing, as Render reads
 * it; the dialog's confirm writes `updateOrgAllowedLoginMethods`. A written
 * change toasts Render's line and returns to idle; a failure keeps the dialog
 * open with Render's line, or bex's words for its own coded refusals, and
 * the Google lock-out guard opens "Sign in with Google" as Workspace Settings
 * does (w1/m755). Cancel and Close put the saved selection back.
 */
export function useOrganizationLoginMethods(
  organization: Pick<Organization, "id" | "allowedLoginMethods">,
): OrganizationLoginMethods {
  const { t } = useTranslations();
  const setting = useSecuritySettingDraft<
    LoginMethodSelection,
    LoginMethodsDialog
  >(selectionOf(organization.allowedLoginMethods));
  const { state, setState, draft, saved, setError } = setting;
  // Only Google alone asks it, and only while it is not already saved.
  const hasGoogleLogin = useOwnLoginRequirement(
    "googleLogin",
    state !== "idle" && saved !== "google-sso",
  );
  const [mutate, { loading }] = useMutation(
    UpdateOrgAllowedLoginMethodsDocument,
  );
  const { id } = organization;

  const confirm = () => {
    const requiring = state === "requiring";
    setError(null);
    void mutate({
      variables: { loginMethods: methodsOf(draft), orgId: id },
      update: (cache, { data }) => {
        const written = data?.updateOrgAllowedLoginMethods;
        if (!written) return;
        // The workspaces list carries the org's set too, on each
        // workspace's org, where it locks that workspace's own switch.
        cache.modify({
          id: cache.identify({ __typename: "WorkspaceOrganization", id }),
          fields: {
            allowedLoginMethods: () => written.allowedLoginMethods,
            requireGoogleLogin: () =>
              selectionOf(written.allowedLoginMethods) === "google-sso",
          },
        });
      },
    }).then(
      () => {
        toast.success(
          requiring
            ? t("organizations.loginMethodRequiredToast", {
                label: t(SELECTION_LABEL_KEYS[draft]),
              })
            : t("organizations.loginMethodNoLongerRequiredToast", {
                label: t(SELECTION_LABEL_KEYS[saved]),
              }),
        );
        setting.close();
      },
      (err: unknown) => {
        if (
          hasGraphQLErrorCode(err, "WORKSPACE_GOOGLE_LOGIN_ADMIN_NOT_SIGNED_IN")
        ) {
          setState("sign-in-needed");
          return;
        }
        setError(loginMethodsErrorText(graphQLErrorCodes(err), draft, t));
      },
    );
  };

  return {
    editRef: setting.editRef,
    state,
    value: setting.value,
    saved,
    canSave: setting.canSave,
    error: setting.error,
    submitting: loading,
    change: setting.change,
    edit: setting.edit,
    cancel: setting.cancel,
    save: () => {
      if (!setting.canSave || loading) return;
      setError(null);
      setState(dialogOnSave(draft, hasGoogleLogin));
    },
    confirm,
  };
}

/** A failed write's line: bex's words for its own coded refusals, else
 *  Render's. */
function loginMethodsErrorText(
  codes: readonly string[],
  selection: LoginMethodSelection,
  t: Translate,
): string {
  if (codes.includes("WORKSPACE_LOGIN_METHOD_ADMIN_NOT_SIGNED_IN")) {
    return t("organizations.loginMethodErrorOwnerNotSignedIn", {
      label: t(SELECTION_LABEL_KEYS[selection]),
    });
  }
  if (
    codes.includes("WORKSPACE_LOGIN_METHOD_UNAVAILABLE") ||
    codes.includes("WORKSPACE_GOOGLE_LOGIN_UNAVAILABLE")
  ) {
    return t("organizations.loginMethodErrorUnavailable");
  }
  if (codes.includes("PLAN_FEATURE_REQUIRED")) {
    return t("organizations.loginMethodErrorPlan");
  }
  return t("organizations.loginMethodError");
}
