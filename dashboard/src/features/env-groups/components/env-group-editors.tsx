import { useTranslations } from "@/common/hooks/use-translations";
import { classifySecretStoreError } from "@/features/services/lib/secret-store";
import { EnvironmentEditor } from "@/features/services/components/service-environment-editor";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import { isAdminOnlyRefusal } from "@/features/capabilities/lib/admin-only";
import {
  envVarKeys,
  secretFileNames,
} from "@/features/env-groups/hooks/use-env-groups";
import {
  useEnvGroupEnvironmentPatch,
  useRevealEnvGroupSecretFile,
  useRevealEnvGroupVar,
} from "@/features/env-groups/hooks/use-env-group-mutations";
import { useEnvGroupValuesAccess } from "@/features/env-groups/hooks/use-env-group-values-access";
import { contentsHidden } from "@/features/env-groups/lib/contents-hidden";
import { envGroupEditorCopy } from "@/features/env-groups/lib/editor-copy";
import type { EnvGroupView } from "@/features/env-groups/types";

export function EnvGroupEditors({
  group,
  loading,
  error,
  refetch,
  autoDeploy,
}: {
  group: EnvGroupView;
  loading: boolean;
  error: Error | undefined;
  refetch: () => Promise<unknown>;
  /**
   * Some linked service that is not suspended deploys on a change (Render's
   * `autoDeployEnabled`): the save button's main choice is then "Save,
   * rebuild, and deploy", and "Save only" otherwise (w1/m700).
   */
  autoDeploy: boolean;
}) {
  const { t } = useTranslations();
  const revealEnv = useRevealEnvGroupVar(group.id);
  const revealFile = useRevealEnvGroupSecretFile(group.id);
  const patch = useEnvGroupEnvironmentPatch(group.id, refetch);
  // In a protected environment only an Admin views or changes a group's
  // variables and secret files (w4/m594).
  const adminOnly = useAdminOnlyActions("envGroup", group.id);
  const revealBlockedReason = adminOnly("view_env_vars");
  const access = useEnvGroupValuesAccess(revealBlockedReason);
  // Lists left out of the answer are not empty lists: each card says its own
  // is hidden, and why.
  const hidden = contentsHidden(group);

  return (
    <EnvironmentEditor
      // A draft belongs to one group: another group starts a fresh editor.
      key={group.id}
      resourceId={group.id}
      resourceName={group.name}
      envKeys={envVarKeys(group)}
      secretFileNames={secretFileNames(group)}
      loading={loading}
      errorKind={hidden ? "forbidden" : classifySecretStoreError(error)}
      refusalBody={
        hidden
          ? (access.settledReason ??
            access.reason ??
            t("capabilities.actionUnavailable"))
          : isAdminOnlyRefusal(error)
            ? t("capabilities.actionAdminOnly")
            : undefined
      }
      writeBlockedReason={adminOnly("update_env_vars")}
      revealBlockedReason={revealBlockedReason}
      revealEnv={revealEnv}
      revealFile={revealFile}
      revision={group.revision}
      saveTarget={{ kind: "envGroup", autoDeploy }}
      // Render's Managed OIDC recommendation shows on a group's page too
      // (w1/m701).
      oidcRecommendation="show"
      saving={patch.saving}
      copy={envGroupEditorCopy(t)}
      save={(environmentPatch, choice, baseRevision) =>
        patch.save(
          environmentPatch,
          choice === "only" ? "save_only" : choice,
          baseRevision,
        )
      }
    />
  );
}
