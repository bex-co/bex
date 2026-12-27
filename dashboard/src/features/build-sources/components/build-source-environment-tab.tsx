import { useEffect, useMemo } from "react";
import { Link, useNavigate } from "@tanstack/react-router";
import { Badge } from "@/common/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { isAdminOnlyRefusal } from "@/features/capabilities/lib/admin-only";
import { HiddenEnvGroupContents } from "@/features/env-groups/components/hidden-env-group-contents";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { contentsHidden } from "@/features/env-groups/lib/contents-hidden";
import {
  useEnvGroupMutations,
  type LinkChoice,
} from "@/features/env-groups/hooks/use-env-group-mutations";
import {
  LinkChoiceButton,
  UnlinkGroupButton,
} from "@/features/env-groups/components/link-choice-button";
import { useOpenStarted } from "@/features/env-groups/hooks/use-open-started";
import type { EnvGroupView } from "@/features/env-groups/types";
import type { DeployChoiceTarget } from "@/features/services/lib/deploy-choices";
import {
  ENV_CARD_DESCRIPTION_CLASS,
  ENV_CARD_HEADER_CLASS,
} from "@/features/services/components/env-rows-skeleton";
import {
  EnvGroupsStatePanel,
  LinkedEnvGroupContents,
} from "@/features/services/components/env-groups-panel";
import {
  ENV_GROUP_ACTION_CLASS,
  ENV_GROUP_LIST_CLASS,
  ENV_GROUP_NAME_CLASS,
  ENV_GROUP_ROW_CLASS,
  ENV_GROUPS_LISTS_CLASS,
  ENV_GROUPS_SECTION_CLASS,
  EnvGroupsListSkeleton,
} from "@/features/services/components/env-groups-skeleton";
import { EnvironmentEditor } from "@/features/services/components/service-environment-editor";
import { useEnvVarKeys } from "@/features/services/hooks/use-env-vars";
import { useEnvironmentDraftSave } from "@/features/services/hooks/use-environment-draft-save";
import { useSecretFileNames } from "@/features/services/hooks/use-secret-files";
import { classifySecretStoreError } from "@/features/services/lib/secret-store";
import { compareEnvName } from "@/features/services/lib/env-sort";
import { SECRET_FILES_DESCRIPTION } from "@/features/services/lib/service-type";
import { useBuildSourceDetailContext } from "@/features/build-sources/components/build-source-detail-context";
import {
  useRevealBuildSourceEnvVar,
  useRevealBuildSourceSecretFile,
} from "@/features/build-sources/hooks/use-build-source-env";

/**
 * Build-time Environment tab (`/build-sources/$buildSourceId/environment`,
 * `w2/m614/t005`): git Build Sources only. Image-backed Build Sources redirect
 * cleanly back to `/build-sources/$buildSourceId`. It saves with Render's
 * "Save only" (the main button) or "Save and rebuild" (w1/m700).
 */
export function BuildSourceEnvironmentTab() {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const { buildSource } = useBuildSourceDetailContext();
  const isImage = buildSource.kind === "image";

  useEffect(() => {
    if (!isImage) return;
    void navigate({
      to: "/build-sources/$buildSourceId",
      params: { buildSourceId: buildSource.id },
      replace: true,
    });
  }, [buildSource.id, isImage, navigate]);

  if (isImage) {
    return (
      <Card data-region="build-environment" className="py-6">
        <CardContent className="space-y-2 px-4 text-center">
          <p className="text-sm font-medium">
            {t("buildSources.envImageUnsupportedTitle")}
          </p>
          <p className="text-muted-foreground text-sm">
            {t("buildSources.envImageUnsupportedBody")}
          </p>
        </CardContent>
      </Card>
    );
  }

  return (
    <GitBuildSourceEnvironment
      buildSourceId={buildSource.id}
      buildSourceName={buildSource.name}
      dockerBuild={buildSource.git?.runtime === "docker"}
    />
  );
}

function GitBuildSourceEnvironment({
  buildSourceId,
  buildSourceName,
  dockerBuild,
}: {
  buildSourceId: string;
  buildSourceName: string;
  dockerBuild: boolean;
}) {
  const { t } = useTranslations();
  const env = useEnvVarKeys(buildSourceId);
  const files = useSecretFileNames(buildSourceId);
  const revealEnv = useRevealBuildSourceEnvVar(buildSourceId);
  const revealFile = useRevealBuildSourceSecretFile(buildSourceId);
  const { save, saving } = useEnvironmentDraftSave();

  return (
    <div data-region="build-environment" className="space-y-6">
      <p className="text-muted-foreground text-sm">
        {t("buildSources.envSaveNote")}
      </p>

      <EnvironmentEditor
        key={buildSourceId}
        headingLevel="h2"
        resourceId={buildSourceId}
        resourceName={buildSourceName}
        saveTarget={{ kind: "buildSource", name: buildSourceName }}
        // Render's build source Export menu offers it too (w4/m739).
        offerCreateEnvGroup
        // No Managed OIDC recommendation (oidcRecommendation unset): a build
        // source's builds get no OIDC token (ADR116 D12), so there is
        // nothing to switch to (w1/m701).
        copy={{
          envDescription: t("buildSources.envVarsDescription"),
          // Render's card for a build source: "during builds" (w4/m738).
          secretFilesDescription: t(
            SECRET_FILES_DESCRIPTION["build-time-only"],
          ),
          ...(dockerBuild
            ? {
                secretFileDialogDescription: t(
                  "services.secretFileContentDialogDescriptionDocker",
                ),
              }
            : {}),
        }}
        envKeys={env.keys}
        secretFileNames={files.names}
        loading={
          (env.loading && env.keys.length === 0) ||
          (files.loading && files.names.length === 0)
        }
        errorKind={
          classifySecretStoreError(env.error) ??
          classifySecretStoreError(files.error)
        }
        refusalBody={
          isAdminOnlyRefusal(env.error ?? files.error)
            ? t("capabilities.actionAdminOnly")
            : undefined
        }
        onRetry={() => {
          void env.refetch().catch(() => undefined);
          void files.refetch().catch(() => undefined);
        }}
        revealEnv={revealEnv}
        revealFile={revealFile}
        saving={saving}
        // "Save and rebuild" saves and starts one build in one call; a build
        // that did not start keeps the save and says why, as a service's
        // rebuild does (w4/793).
        save={async (patch, choice) => {
          const rebuild = choice === "rebuild";
          const { refreshFailed, rolledOut, rolloutError, buildId } =
            await save(buildSourceId, patch, rebuild ? "rebuild" : "save_only");
          return {
            rolloutFailed: rebuild && !rolledOut,
            rolloutError,
            refreshFailed,
            started: { buildId },
          };
        }}
      />

      <BuildSourceEnvGroupsPanel
        buildSourceId={buildSourceId}
        buildSourceName={buildSourceName}
        dockerBuild={dockerBuild}
      />
    </div>
  );
}

/**
 * Workspace-level environment groups linked to this Build Source. A link or
 * unlink waits for the next build unless the owner picks "Link and rebuild"
 * (w4/m740). Environment-scoped groups are ineligible on Render.
 */
function BuildSourceEnvGroupsPanel({
  buildSourceId,
  buildSourceName,
  dockerBuild,
}: {
  buildSourceId: string;
  buildSourceName: string;
  dockerBuild: boolean;
}) {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const { canCreate } = capabilities;
  const createReasonKey = capabilities.reasonKey("can_create");
  const createReason = createReasonKey ? t(createReasonKey) : undefined;
  const { groups, loading, error, refetch } = useEnvGroups();
  // "Link and rebuild" opens the build it started, as Render's does (w4/773).
  const openStarted = useOpenStarted();
  const { linkGroup, unlinkGroup, busy } = useEnvGroupMutations(refetch, {
    openStarted,
  });
  // A refused change's warning names the build source (w4/777).
  const target = useMemo<DeployChoiceTarget>(
    () => ({ kind: "buildSource", name: buildSourceName }),
    [buildSourceName],
  );

  const errorKind = classifySecretStoreError(error);
  const initialLoading = loading && groups.length === 0 && !error;

  const workspaceGroups = useMemo(
    () => groups.filter((g) => g.environmentId == null),
    [groups],
  );
  const linkedGroups = useMemo(
    () => workspaceGroups.filter((g) => g.serviceLinks.includes(buildSourceId)),
    [workspaceGroups, buildSourceId],
  );
  const availableGroups = useMemo(
    () =>
      workspaceGroups.filter((g) => !g.serviceLinks.includes(buildSourceId)),
    [workspaceGroups, buildSourceId],
  );

  return (
    <Card data-region="build-env-groups">
      <CardHeader className={ENV_CARD_HEADER_CLASS}>
        <div>
          <CardTitle>{t("buildSources.fieldEnvGroups")}</CardTitle>
          <CardDescription className={ENV_CARD_DESCRIPTION_CLASS}>
            {t("buildSources.envGroupsPanelDescription")}
          </CardDescription>
        </div>
      </CardHeader>
      <CardContent>
        {errorKind ? (
          <EnvGroupsStatePanel
            kind={errorKind}
            onRetry={() => void refetch().catch(() => undefined)}
          />
        ) : initialLoading ? (
          // The service card's lists, with this card's rows (w1/210).
          <EnvGroupsListSkeleton rows="buildSource" />
        ) : (
          <div className={ENV_GROUPS_LISTS_CLASS}>
            <section className={ENV_GROUPS_SECTION_CLASS}>
              <h3 className="text-sm font-medium">
                {t("services.envGroupsLinkedCount", {
                  count: linkedGroups.length,
                })}
              </h3>
              {linkedGroups.length === 0 ? (
                <p className="text-muted-foreground rounded-md border border-dashed p-4 text-sm">
                  {t("buildSources.envGroupsNoneLinked")}
                </p>
              ) : (
                <ul className={ENV_GROUP_LIST_CLASS}>
                  {linkedGroups.map((group) => (
                    <BuildSourceEnvGroupRow
                      key={group.id}
                      group={group}
                      target={target}
                      linked
                      dockerBuild={dockerBuild}
                      canCreate={canCreate}
                      createReason={createReason}
                      busy={busy}
                      onToggle={(choice) =>
                        unlinkGroup(group.id, buildSourceId, choice)
                      }
                    />
                  ))}
                </ul>
              )}
            </section>

            <section className={ENV_GROUPS_SECTION_CLASS}>
              <h3 className="text-sm font-medium">
                {t("services.envGroupsAvailableCount", {
                  count: availableGroups.length,
                })}
              </h3>
              {availableGroups.length === 0 ? (
                <p className="text-muted-foreground rounded-md border border-dashed p-4 text-sm">
                  {t("buildSources.fieldEnvGroupsEmpty")}
                </p>
              ) : (
                <ul className={ENV_GROUP_LIST_CLASS}>
                  {availableGroups.map((group) => (
                    <BuildSourceEnvGroupRow
                      key={group.id}
                      group={group}
                      target={target}
                      linked={false}
                      canCreate={canCreate}
                      createReason={createReason}
                      busy={busy}
                      onToggle={(choice) =>
                        linkGroup(group.id, buildSourceId, choice)
                      }
                    />
                  ))}
                </ul>
              )}
            </section>
          </div>
        )}
      </CardContent>
    </Card>
  );
}

function BuildSourceEnvGroupRow({
  group,
  target,
  linked,
  dockerBuild = false,
  canCreate,
  createReason,
  busy,
  onToggle,
}: {
  group: EnvGroupView;
  target: DeployChoiceTarget;
  linked: boolean;
  dockerBuild?: boolean;
  canCreate: boolean;
  createReason?: string;
  busy: boolean;
  /** Links the group, or unlinks a linked one, with the owner's choice. */
  onToggle: (choice: LinkChoice) => Promise<boolean>;
}) {
  const { t } = useTranslations();
  const sortedEnvVarKeys = useMemo(
    () => [...group.envVarKeys].sort(compareEnvName),
    [group.envVarKeys],
  );
  const sortedSecretFileNames = useMemo(
    () => [...group.secretFileNames].sort(compareEnvName),
    [group.secretFileNames],
  );
  const empty =
    sortedEnvVarKeys.length === 0 && sortedSecretFileNames.length === 0;

  return (
    <li className={ENV_GROUP_ROW_CLASS}>
      <div className="contents">
        <div className={ENV_GROUP_NAME_CLASS}>
          <Link
            to="/env-groups/$groupId"
            params={{ groupId: group.id }}
            className="font-medium break-all hover:underline"
          >
            {group.name}
          </Link>
          {linked ? (
            <Badge variant="success">{t("services.envGroupLinked")}</Badge>
          ) : null}
        </div>
        {contentsHidden(group) ? (
          <HiddenEnvGroupContents groupId={linked ? group.id : null} />
        ) : empty ? (
          <p className="text-muted-foreground col-span-2 text-sm max-md:text-base">
            {t("services.envGroupEmptyContents")}
          </p>
        ) : linked ? (
          // Render's `hle` serves ArtifactSource with the same read-only
          // tables as Server (w35/005), with no OIDC recommendation because
          // build sources get no OIDC token (ADR116 D12).
          <LinkedEnvGroupContents
            group={group}
            envVarKeys={sortedEnvVarKeys}
            secretFileNames={sortedSecretFileNames}
            dockerBuild={dockerBuild}
          />
        ) : (
          <div className="col-span-2 flex flex-wrap gap-1">
            {sortedEnvVarKeys.map((key) => (
              <Badge key={`k-${key}`} variant="secondary" className="font-mono">
                {key}
              </Badge>
            ))}
            {sortedSecretFileNames.map((name) => (
              <Badge key={`f-${name}`} variant="outline" className="font-mono">
                {name}
              </Badge>
            ))}
          </div>
        )}
      </div>

      <div className={ENV_GROUP_ACTION_CLASS}>
        <PermissionTooltip reason={createReason}>
          {/* The tooltip takes one element; both controls render fragments. */}
          <div>
            {linked ? (
              <UnlinkGroupButton
                target={target}
                groupName={group.name}
                busy={busy}
                disabled={!canCreate}
                onUnlink={onToggle}
              />
            ) : (
              <LinkChoiceButton
                verb="link"
                target={target}
                groupName={group.name}
                busy={busy}
                disabled={!canCreate}
                onPick={(choice) => void onToggle(choice)}
              />
            )}
          </div>
        </PermissionTooltip>
      </div>
    </li>
  );
}
