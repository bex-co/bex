import { useCallback, useState } from "react";
import { useMutation } from "@apollo/client/react";
import { toast } from "sonner";
import {
  CreateSandboxGroupDocument,
  type CreateSandboxGroupMutation,
} from "@/graphql/definitions";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  graphQLErrorExtensions,
  hasGraphQLErrorCode,
  isNotFoundError,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import { PROTECTED_PLACEMENT_CODE } from "@/features/environments/lib/placement";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/** The longest group name bex-api accepts (`maxGroupName`, in characters). */
export const SANDBOX_GROUP_NAME_MAX = 100;

/** The error codes bex-api answers a refused group create with. */
const NAME_TAKEN = "SANDBOX_GROUP_NAME_TAKEN";
const NAME_INVALID = "SANDBOX_GROUP_NAME_INVALID";
/** Render's own `errorCode`: the workspace is at its sandbox group limit. */
const LIMIT_REACHED = "sandbox_group_limit_reached";
const PAYMENT_REQUIRED = "PAYMENT_REQUIRED";

export type SandboxGroup = NonNullable<
  CreateSandboxGroupMutation["createSandboxGroup"]
>;

/**
 * Why the last create was refused, for inline display: a name refusal sits
 * beside the name field, an environment refusal under the environment select,
 * and the group-limit, payment-method and fallback refusals are form-level
 * alerts.
 */
export interface SandboxGroupRefusal {
  kind: "name" | "limit" | "environment" | "payment" | "generic";
  message: string;
}

export interface UseCreateSandboxGroupResult {
  /**
   * Fires createSandboxGroup, in the project environment `environmentId` names
   * when given (none otherwise: the variable is left out, as an official Render
   * client's create leaves it out); resolves the new group, or null on failure.
   */
  create: (
    name: string,
    environmentId?: string | null,
  ) => Promise<SandboxGroup | null>;
  busy: boolean;
  /** The last refusal worth showing inline; null once cleared or on success. */
  refusal: SandboxGroupRefusal | null;
  /** Clear `refusal` (on input change). */
  clearRefusal: () => void;
}

/**
 * Wires the "New Sandbox Group" page to bex-api's `createSandboxGroup`
 * (ADR104, w22/m311, w3/156). Scoped to the switcher's selected workspace, as
 * every other create hook is.
 *
 * A duplicate name, the workspace's group limit, a missing payment method, and
 * a refused environment (a protected one for a non-Admin, or one deleted since
 * the list was read) are keyed on bex-api's error code (never its English
 * prose), localized here and shown inline. Any other failure relays the
 * server's own reason, or Render's generic copy for a transport failure, as an
 * inline alert. Success toasts "Sandbox Group Created".
 */
export function useCreateSandboxGroup(): UseCreateSandboxGroupResult {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const [mutate] = useMutation(CreateSandboxGroupDocument);
  const [busy, setBusy] = useState(false);
  const [refusal, setRefusal] = useState<SandboxGroupRefusal | null>(null);
  const clearRefusal = useCallback(() => setRefusal(null), []);

  const create = useCallback(
    async (name: string, environmentId?: string | null) => {
      // Never sent with a null ownerId, which bex-api would silently route to
      // the caller's default workspace (mirrors useCreateApiKey).
      if (currentWorkspaceId == null) {
        setRefusal({ kind: "generic", message: t("sandboxGroups.createError") });
        return null;
      }
      setBusy(true);
      setRefusal(null);
      try {
        const res = await mutate({
          // No region: bex-api places every group in the platform's region
          // and reports it, as services report theirs (w32/016).
          variables: {
            name,
            ownerId: currentWorkspaceId,
            ...(environmentId ? { environmentId } : {}),
          },
        });
        const group = res.data?.createSandboxGroup;
        if (!group?.id) throw new Error("createSandboxGroup returned no id");
        toast.success(t("sandboxGroups.createdTitle"));
        return group;
      } catch (err) {
        setRefusal(inlineRefusal(err, Boolean(environmentId), t));
        return null;
      } finally {
        setBusy(false);
      }
    },
    [mutate, t, currentWorkspaceId],
  );

  return { create, busy, refusal, clearRefusal };
}

/** The localized inline refusal for a create failure. */
function inlineRefusal(
  err: unknown,
  placed: boolean,
  t: ReturnType<typeof useTranslations>["t"],
): SandboxGroupRefusal {
  if (graphQLErrorExtensions(err, NAME_TAKEN)) {
    return {
      kind: "name",
      message: t("sandboxGroups.errorNameTaken"),
    };
  }
  const invalid = graphQLErrorExtensions(err, NAME_INVALID);
  if (invalid) {
    const max = invalid["maxLength"];
    return {
      kind: "name",
      message: t("sandboxGroups.errorNameInvalid", {
        max: typeof max === "number" ? max : SANDBOX_GROUP_NAME_MAX,
      }),
    };
  }
  if (hasGraphQLErrorCode(err, PROTECTED_PLACEMENT_CODE)) {
    return {
      kind: "environment",
      message: t("environments.protectedPlacementAdminOnly"),
    };
  }
  // The only thing a create looks up is its environment, so a not-found
  // answers a chosen environment that no longer exists.
  if (placed && isNotFoundError(err)) {
    return {
      kind: "environment",
      message: t("sandboxGroups.errorEnvironmentGone"),
    };
  }
  if (graphQLErrorExtensions(err, LIMIT_REACHED)) {
    return {
      kind: "limit",
      message: t("sandboxGroups.errorLimitReachedGeneric"),
    };
  }
  if (hasGraphQLErrorCode(err, PAYMENT_REQUIRED)) {
    return {
      kind: "payment",
      message: t("sandboxGroups.errorPaymentRequired"),
    };
  }
  return {
    kind: "generic",
    message: mutationErrorMessage(err, t("sandboxGroups.createError")),
  };
}
