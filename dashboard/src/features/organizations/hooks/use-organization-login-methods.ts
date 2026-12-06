import { useCallback, useState } from "react";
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
  dialogOnSave,
  methodsOf,
  selectionOf,
  SELECTION_LABEL_KEYS,
  type LoginMethodSelection,
  type LoginMethodsDialog,
} from "@/features/organizations/lib/organization-login-methods";
import type { Organization } from "@/features/organizations/types";

export type LoginMethodsState = "idle" | "editing" | LoginMethodsDialog;

export interface OrganizationLoginMethods {
  state: LoginMethodsState;
  /** The selection the checkboxes show: the saved one while idle. */
  selection: LoginMethodSelection;
  /** The org's saved selection. */
  saved: LoginMethodSelection;
  submitting: boolean;
  /** The failure line, in the open dialog and under the section. */
  error: string | null;
  edit: () => void;
  select: (selection: LoginMethodSelection) => void;
  save: () => void;
  confirm: () => void;
  /** Cancel and Close: the saved selection back, and idle. */
  cancel: () => void;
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
  const saved = selectionOf(organization.allowedLoginMethods);
  const [state, setState] = useState<LoginMethodsState>("idle");
  const [draft, setDraft] = useState<LoginMethodSelection>(saved);
  const [error, setError] = useState<string | null>(null);
  // Only Google alone asks it, and only while it is not already saved.
  const hasGoogleLogin = useOwnLoginRequirement(
    "googleLogin",
    state !== "idle" && saved !== "google-sso",
  );
  const [mutate, { loading }] = useMutation(
    UpdateOrgAllowedLoginMethodsDocument,
  );
  const selection = state === "idle" ? saved : draft;
  const { id } = organization;

  const cancel = useCallback(() => {
    setState("idle");
    setError(null);
  }, []);

  const confirm = useCallback(() => {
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
        setState("idle");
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
  }, [saved, state, mutate, draft, id, t]);

  return {
    state,
    selection,
    saved,
    submitting: loading,
    error,
    edit: () => {
      setDraft(saved);
      setError(null);
      setState("editing");
    },
    select: setDraft,
    save: () => {
      if (draft === saved || loading) return;
      setError(null);
      setState(dialogOnSave(draft, hasGoogleLogin));
    },
    confirm,
    cancel,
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
