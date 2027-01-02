import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import { PageScroll } from "@/common/components/page-frame";
import { useState } from "react";
import {
  Link,
  useLoaderData,
  useNavigate,
  useParams,
  useRouter,
} from "@tanstack/react-router";
import { ArrowLeft, AlertTriangle, ChevronDown } from "lucide-react";
import { toast } from "sonner";
import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageSections } from "@/common/components/page-sections";
import { useLoaderErrorRetry } from "@/common/hooks/use-loader-error-retry";
import {
  ResourceStatePage,
  ResourceStateView,
} from "@/common/components/resource-not-found";
import {
  resourceJoinHint,
  resourceReadState,
} from "@/common/lib/resource-read-state";
import type { RouteResource } from "@/common/lib/document-head";
import {
  adminOnlyErrorMessage,
  isAdminOnlyRefusal,
} from "@/features/capabilities/lib/admin-only";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  EnvGroupActions,
  EnvGroupFooterActions,
  type EnvGroupActionDialog,
} from "@/features/env-groups/components/env-group-actions";
import { EnvGroupDetailContentSkeleton } from "@/features/env-groups/components/env-group-detail-skeleton";
import { EnvGroupEditors } from "@/features/env-groups/components/env-group-editors";
import { EnvGroupMetadata } from "@/features/env-groups/components/env-group-metadata";
import { LinkedServicesCard } from "@/features/env-groups/components/linked-services-card";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { useEnvGroup } from "@/features/env-groups/hooks/use-env-groups";
import {
  useEnvGroupMutations,
  useRevealEnvGroupSecretFile,
  useRevealEnvGroupVar,
} from "@/features/env-groups/hooks/use-env-group-mutations";
import { newEnvGroupWith } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import { compareEnvName } from "@/features/services/lib/env-sort";
import { classifySecretStoreError } from "@/features/services/lib/secret-store";
import { groupDeploysOnChange } from "@/features/services/lib/deploy-choices";
import { useServices } from "@/features/services/hooks/use-services";
import { useEnvGroupScopeIndex } from "@/features/env-groups/hooks/use-env-group-scope-index";
import { useCachedEnvGroup } from "@/features/env-groups/hooks/use-cached-env-group";
import { contentsHidden } from "@/features/env-groups/lib/contents-hidden";
import { ENV_GROUP_SECTIONS } from "@/features/env-groups/lib/detail-sections";
import { useAdoptResourceWorkspace } from "@/features/workspaces/hooks/use-adopt-resource-workspace";
import {
  environmentLookupStatus,
  environmentNameIn,
  shouldCloneViaCreatePage,
} from "@/features/env-groups/lib/scope";

export function EnvGroupDetailPage() {
  const { groupId = "" } = useParams({ strict: false });
  const { t } = useTranslations();
  const navigate = useNavigate();
  const router = useRouter();
  const {
    group: loaded,
    loading,
    error,
    stale,
    refetch,
  } = useEnvGroup(groupId);
  // Judge this page's controls in the group's own workspace (w4/641, as
  // w6/091 for services): until it is the selection, the skeleton stays up so
  // no role-gated control paints for the wrong workspace first.
  const adopting = useAdoptResourceWorkspace(groupId, loaded?.ownerId);
  const group = adopting ? null : loaded;
  const {
    services,
    loading: servicesLoading,
    error: servicesError,
  } = useServices();
  const scope = useEnvGroupScopeIndex();
  const cached = useCachedEnvGroup(groupId);
  const [deleteInFlight, setDeleteInFlight] = useState(false);
  const [actionDialog, setActionDialog] = useState<{
    groupId: string;
    kind: EnvGroupActionDialog;
  } | null>(null);
  const activeDialog =
    actionDialog?.groupId === groupId ? actionDialog.kind : null;
  const setActiveDialog = (kind: EnvGroupActionDialog | null) =>
    setActionDialog(kind ? { groupId, kind } : null);
  const [cloningToCreatePage, setCloningToCreatePage] = useState(false);
  const revealEnvGroupVar = useRevealEnvGroupVar(groupId);
  const revealEnvGroupSecretFile = useRevealEnvGroupSecretFile(groupId);
  const mutations = useEnvGroupMutations(refetch, {
    skipRenameRefetch: true,
  });
  // Render's `E` in `EditableEnvGroup-*.js` (w35/007): when the workspace has
  // no projects, Clone reveals the group's variables and secret files and
  // opens `/new/env-group` pre-filled with them. Fails closed if any reveal
  // rejects and skips navigation if the user already left the page.
  const cloneGroupToCreatePage = async () => {
    if (!group || cloningToCreatePage) return;
    // Hidden contents would open an empty copy: there is nothing to clone.
    if (contentsHidden(group)) {
      toast.error(t("envGroups.cloneError"), {
        description: t("envGroups.contentsHidden"),
      });
      return;
    }
    const startPath = router.state.location.pathname;
    setCloningToCreatePage(true);
    try {
      const [envVars, secretFiles] = await Promise.all([
        Promise.all(
          [...group.envVarKeys].sort(compareEnvName).map(async (key) => ({
            key,
            value: await revealEnvGroupVar(key),
          })),
        ),
        Promise.all(
          [...group.secretFileNames].sort(compareEnvName).map(async (name) => ({
            name,
            content: await revealEnvGroupSecretFile(name),
          })),
        ),
      ]);
      if (router.state.location.pathname === startPath) {
        void navigate(newEnvGroupWith({ envVars, secretFiles }));
      }
    } catch (err) {
      toast.error(t("envGroups.cloneError"), {
        description: adminOnlyErrorMessage(err, "", t) || undefined,
      });
    } finally {
      setCloningToCreatePage(false);
    }
  };
  const renameGroup = async (id: string, name: string) => {
    const renamed = await mutations.renameGroup(id, name);
    if (renamed) void router.invalidate();
    return renamed;
  };
  const deleteGroup = async (id: string, name?: string) => {
    // Deleting evicts this detail query before the action callback navigates
    // back to the collection. Hold the frame during that intentional gap so
    // the not-found page cannot flash before the collection navigation.
    setDeleteInFlight(true);
    const deleted = await mutations.deleteGroup(id, name);
    if (!deleted) setDeleteInFlight(false);
    return deleted;
  };
  const errorKind = classifySecretStoreError(error);
  const environmentId = group?.environmentId;
  const environmentName = environmentId
    ? environmentNameIn(scope, environmentId)
    : undefined;
  // A name (including a last-good one kept across a refresh) always wins.
  // Without one, "Unknown Environment" is only honest once a lookup has
  // succeeded without the id; a lookup in flight or a failed first read is
  // its own status, never a claim that the Environment is gone (w4/304).
  const environmentStatus =
    environmentId && !environmentName
      ? environmentLookupStatus(scope)
      : undefined;
  const environmentLabel = !environmentId
    ? t("envGroups.workspaceScope")
    : (environmentName ??
      t("envGroups.unknownEnvironment", { id: environmentId }));

  // A dead id — a not-found-shaped error, or a null row with no error at all —
  // keeps its URL and draws Render's Page not found; a refused read (a
  // protected environment's admin-only refusal included) draws Access denied
  // and any other failure "An error occurred", so an outage never masquerades
  // as a deleted group (w3/m706). A deployment without a secret store keeps
  // its own notice below. A roll-window loader failure re-runs once (w1/m52)
  // so the title recovers.
  const loaderData = useLoaderData({ strict: false }) as
    RouteResource<unknown> | undefined;
  const readState =
    deleteInFlight || adopting
      ? null
      : resourceReadState(loaded, loading, error, loaderData?.state);
  const state =
    readState === "error" && isAdminOnlyRefusal(error)
      ? "forbidden"
      : readState;
  useLoaderErrorRetry(loaderData, groupId);

  if (state && errorKind !== "unavailable") {
    return (
      <ResourceStatePage>
        <ResourceStateView
          state={state}
          id={groupId}
          joinHintWorkspaceId={resourceJoinHint(error, loaderData)}
        />
      </ResourceStatePage>
    );
  }

  return (
    <DashboardLayout>
      <div
        data-page-header=""
        data-skeleton-region={!group ? "page-header" : undefined}
        className="flex items-center justify-between gap-3 border-b px-4 py-4 sm:px-6"
      >
        <div className="flex min-w-0 flex-1 items-center gap-3">
          <Button variant="ghost" size="icon" asChild>
            <Link to="/env-groups" aria-label={t("envGroups.backToList")}>
              <ArrowLeft />
            </Link>
          </Button>
          <div className="min-w-0">
            {group ? (
              <>
                <h1 className="truncate text-xl font-semibold">{group.name}</h1>
                <p className="truncate font-mono text-xs text-muted-foreground">
                  {groupId}
                </p>
              </>
            ) : (
              <div data-skeleton-region="resource-title" className="min-w-0">
                {/* Reserve the h1's 28px line box and the id's 16px line box
                    so the header stays the same height across the swap (w3/168). */}
                <div className="flex h-7 items-center">
                  <Skeleton className="h-5 w-48 max-w-full" />
                </div>
                <p className="relative truncate font-mono text-xs">
                  <ReservedText>{groupId}</ReservedText>
                </p>
              </div>
            )}
          </div>
        </div>
        {group ? (
          <EnvGroupActions
            key={group.id}
            group={group}
            environments={scope.environments}
            projects={scope.projects}
            projectsLoading={scope.loading}
            projectsError={Boolean(scope.error)}
            renameGroup={renameGroup}
            moveGroup={mutations.moveGroup}
            cloneGroup={mutations.cloneGroup}
            deleteGroup={deleteGroup}
            busy={mutations.busy}
            takenName={mutations.takenName}
            activeDialog={activeDialog}
            onActiveDialogChange={setActiveDialog}
            onCloneToCreatePage={cloneGroupToCreatePage}
            cloningToCreatePage={cloningToCreatePage}
            onDeleted={() => {
              // Render lands an environment-scoped group on its environment's
              // settings page (`/project/<id>/environment/<envId>/settings`,
              // shipped by w1/m683) and a workspace-level one on `/env-groups`
              // (w35/m1086).
              const deletedEnv = group.environmentId
                ? scope.byId.get(group.environmentId)
                : undefined;
              if (deletedEnv?.projectId) {
                void navigate({
                  to: "/project/$projectId/environment/$environmentId/settings",
                  params: {
                    projectId: deletedEnv.projectId,
                    environmentId: deletedEnv.id,
                  },
                  replace: true,
                });
                return;
              }
              void navigate({ to: "/env-groups", replace: true });
            }}
            onMoved={(target) => {
              // Render lands a move into an environment on that environment's
              // settings page and stays on the group page when moving to
              // workspace scope (`qe` in `EditableEnvGroup-*.js`, w35/007).
              if (target) {
                void navigate({
                  to: "/project/$projectId/environment/$environmentId/settings",
                  params: target,
                });
              }
            }}
            onCloned={(cloneId, target) => {
              // Render lands a clone into an environment on that environment's
              // settings page and a workspace-level clone on the new group's
              // page (`qe` in `EditableEnvGroup-*.js`, w35/007).
              if (target) {
                void navigate({
                  to: "/project/$projectId/environment/$environmentId/settings",
                  params: target,
                });
                return;
              }
              void navigate({
                to: "/env-groups/$groupId",
                params: { groupId: cloneId },
              });
            }}
          />
        ) : (
          <div data-skeleton-region="resource-actions" className="shrink-0">
            <ReservedButton variant="outline" size="sm">
              {t("envGroups.manageButton")} <ChevronDown />
            </ReservedButton>
          </div>
        )}
      </div>

      <PageScroll>
        <div className="mx-auto w-full max-w-5xl space-y-6">
          {stale ? <RefreshErrorNotice onRetry={refetch} /> : null}
          {errorKind === "unavailable" && !group ? (
            <div className="flex flex-col items-center gap-2 py-12 text-center">
              <AlertTriangle className="size-8 text-destructive" />
              <p className="font-medium">{t("envGroups.unavailableTitle")}</p>
              <p className="text-sm text-muted-foreground">
                {t("envGroups.unavailableBody")}
              </p>
            </div>
          ) : !group ? (
            <EnvGroupDetailContentSkeleton group={loaded ?? cached} />
          ) : (
            <PageSections
              sections={ENV_GROUP_SECTIONS}
              draw={{
                metadata: (
                  <Card>
                    <CardHeader>
                      <CardTitle>{t("envGroups.metadataTitle")}</CardTitle>
                    </CardHeader>
                    <CardContent>
                      <EnvGroupMetadata
                        group={group}
                        environmentLabel={environmentLabel}
                        environmentStatus={environmentStatus}
                      />
                    </CardContent>
                  </Card>
                ),
                // Keyed by group: a draft, its base revision, and a pending
                // rollout retry belong to one group and never carry across a
                // route-param switch to another (w4/m161).
                "environment-editor": (
                  <EnvGroupEditors
                    key={group.id}
                    group={group}
                    loading={loading}
                    error={error}
                    refetch={refetch}
                    autoDeploy={groupDeploysOnChange(
                      services,
                      group.serviceLinks,
                    )}
                  />
                ),
                "linked-services": (
                  <LinkedServicesCard
                    group={group}
                    services={services}
                    linkGroup={mutations.linkGroup}
                    unlinkGroup={mutations.unlinkGroup}
                    busy={mutations.busy || servicesLoading || scope.loading}
                    error={servicesError ?? scope.error}
                    serviceEnvironmentById={scope.serviceEnvironmentById}
                    scopeReady={!scope.loading && !scope.error}
                    servicesLoading={servicesLoading}
                  />
                ),
                "footer-actions": (
                  <EnvGroupFooterActions
                    groupId={group.id}
                    busy={mutations.busy}
                    cloning={cloningToCreatePage}
                    onDelete={() => setActiveDialog("delete")}
                    onClone={() => {
                      if (
                        shouldCloneViaCreatePage(
                          group,
                          scope.projects,
                          scope.loading,
                          Boolean(scope.error),
                        )
                      ) {
                        void cloneGroupToCreatePage();
                        return;
                      }
                      setActiveDialog("clone");
                    }}
                  />
                ),
              }}
            />
          )}
        </div>
      </PageScroll>
    </DashboardLayout>
  );
}
