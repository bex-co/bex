import {
  useCallback,
  useEffect,
  useId,
  useMemo,
  useRef,
  useState,
} from "react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import {
  Check,
  Copy,
  Eye,
  EyeOff,
  Plus,
  ShieldAlert,
  AlertTriangle,
  Loader2,
  RotateCw,
} from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardAction,
  CardContent,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import { Badge } from "@/common/components/ui/badge";
import { PanelCenteredState } from "@/common/components/panel-states";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCopyToClipboard } from "@/common/hooks/use-copy-to-clipboard";
import {
  hasGraphQLErrorCode,
  isForbiddenError,
  type RefusalKind,
} from "@/common/lib/graphql-error";
import { classifySecretStoreError } from "@/features/services/lib/secret-store";
import { HiddenEnvGroupContents } from "@/features/env-groups/components/hidden-env-group-contents";
import { useEnvGroupValuesAccess } from "@/features/env-groups/hooks/use-env-group-values-access";
import { useEnvGroups } from "@/features/env-groups/hooks/use-env-groups";
import { contentsHidden } from "@/features/env-groups/lib/contents-hidden";
import {
  useEnvGroupMutations,
  useRevealEnvGroupSecretFile,
  useRevealEnvGroupVar,
  type LinkChoice,
} from "@/features/env-groups/hooks/use-env-group-mutations";
import {
  LinkChoiceButton,
  UnlinkGroupButton,
} from "@/features/env-groups/components/link-choice-button";
import { useOpenStarted } from "@/features/env-groups/hooks/use-open-started";
import type { DeployChoiceTarget } from "@/features/services/lib/deploy-choices";
import type { EnvGroupView } from "@/features/env-groups/types";
import { newEnvGroupWith } from "@/features/env-groups/hooks/use-handed-env-group-contents";
import {
  useEnvVarKeys,
  useRevealEnvVar,
} from "@/features/services/hooks/use-env-vars";
import {
  useRevealSecretFile,
  useSecretFileNames,
} from "@/features/services/hooks/use-secret-files";
import {
  useCompactEnvLists,
  type CompactEnvList,
} from "@/features/services/hooks/use-compact-env-lists";
import {
  useSensitiveReveals,
  type RevealKind,
} from "@/features/services/hooks/use-sensitive-reveals";
import { MASKED_VALUE } from "@/features/services/lib/environment-draft";
import { compareEnvName } from "@/features/services/lib/env-sort";
import { isDockerBuild } from "@/features/services/lib/service-type";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import {
  adminOnlyErrorMessage,
  isAdminOnlyRefusal,
} from "@/features/capabilities/lib/admin-only";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useServer } from "@/features/services/hooks/use-server";
import {
  environmentNameIn,
  serviceMatchesGroupScope,
} from "@/features/env-groups/lib/scope";
import { useEnvGroupScopeIndex } from "@/features/env-groups/hooks/use-env-group-scope-index";
import {
  CompactListToggle,
  ENV_CARD_ACTION_CLASS,
  ENV_CARD_DESCRIPTION_CLASS,
  ENV_CARD_HEADER_CLASS,
  ENV_LIST_CLASS,
  ENV_LIST_ROWS_CAPPED_CLASS,
  ENV_LIST_ROWS_CLASS,
  ENV_ROW_ACTIONS_CLASS,
  ENV_ROW_CLASS,
  ENV_ROW_NAME_CLASS,
  ENV_ROW_VALUE_CLASS,
  EnvListHead,
} from "@/features/services/components/env-rows-skeleton";
import {
  ENV_GROUP_ACTION_CLASS,
  ENV_GROUP_LIST_CLASS,
  ENV_GROUP_NAME_CLASS,
  ENV_GROUP_ROW_CLASS,
  ENV_GROUPS_LISTS_CLASS,
  ENV_GROUPS_SECTION_CLASS,
  EnvGroupsListSkeleton,
} from "@/features/services/components/env-groups-skeleton";
import { cn } from "@/common/lib/utils/utils";
import { SectionErrorNotice } from "@/features/services/components/section-error-notice";
import { SecretFileContentDialog } from "@/features/services/components/secret-file-content-dialog";
import { OidcRecommendation } from "@/features/services/components/oidc-recommendation";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import {
  recommendedOidcProviders,
  type OidcProvider,
} from "@/features/services/lib/oidc-recommendation";

const NO_PROVIDERS: readonly OidcProvider[] = [];

/**
 * The service Environment tab's Environment Groups section (Render dashboard
 * shape): lists linked groups with read-only variable and secret-file tables
 * (masked values, Show secret, Copy value, View secret file, Show more at 10
 * rows, gated by the viewer's group value permission) alongside available
 * groups to link — all over bex-api's env-groups GraphQL.
 */
export function EnvGroupsPanel({ serviceId }: { serviceId: string }) {
  const { t } = useTranslations();
  const { groups, loading, error, refetch } = useEnvGroups();
  const {
    service,
    loading: serviceLoading,
    error: serviceError,
    refetch: refetchService,
  } = useServer(serviceId, { poll: false });
  // Link order is a Server fact a link/unlink/create does not return (its
  // result is a bare boolean or a group), so after one the group list and the
  // Server are both re-read. Until the Server read lands, which group wins is
  // unknown, and a failed read keeps it unknown with a retry — never the cached
  // order painted over fresh membership (w4/322).
  const [orderRead, setOrderRead] = useState<"settled" | "reading" | "failed">(
    "settled",
  );
  const readOrder = useCallback(async () => {
    setOrderRead("reading");
    try {
      const views = await refetchService();
      setOrderRead(views.length > 0 ? "settled" : "failed");
    } catch {
      setOrderRead("failed");
    }
  }, [refetchService]);
  const refreshMembership = useCallback(async () => {
    const order = readOrder();
    try {
      return await refetch();
    } finally {
      await order;
    }
  }, [readOrder, refetch]);
  // A deploying link or unlink opens the deploy it started, as Render's
  // Environment page does (w4/773).
  const openStarted = useOpenStarted();
  const { linkGroup, unlinkGroup, busy } = useEnvGroupMutations(
    refreshMembership,
    { openStarted },
  );
  // Render's Link control and Unlink dialog offer this service's kind its
  // own choices, preselected from its Auto-Deploy setting (w4/m740).
  const linkTarget: DeployChoiceTarget = { ...service, kind: "service" };
  const dockerBuild = Boolean(service && isDockerBuild(service));
  // The service's own env-var keys, to flag linked-group keys the service
  // overrides at runtime (w6/067; last envFrom source wins — the service's).
  // Same query the environment editor on this page runs, so Apollo shares it.
  // The markers fail open to "none" while loading or on error; Create
  // environment group, which copies these lists, refuses to.
  const serviceEnv = useEnvVarKeys(serviceId);
  const serviceEnvKeys = serviceEnv.keys;
  const serviceKeys = new Set(serviceEnvKeys.map((entry) => entry.key));
  // The service's own secret files shadow a linked group's file of the same
  // name, the same rule as env vars — the operator projects the service's own
  // files Secret last into /etc/secrets (w2/m94/t002).
  const serviceFileList = useSecretFileNames(serviceId);
  const serviceFileNames = serviceFileList.names;
  const serviceFiles = useMemo(
    () => new Set(serviceFileNames.map((entry) => entry.name)),
    [serviceFileNames],
  );
  // The service's own Environment decides which groups it can link and which
  // scope a new group must be minted in — bex-api refuses a cross-scope link
  // (w4/m111 t002, w4/217). The scope index supplies the environment options,
  // but it is a copied workspace snapshot that can predate this service
  // (w4/220), so the resolved Server relationship is authoritative for the
  // current service: undefined = unresolved (never Workspace), null = known
  // Workspace, a string = that Environment.
  const scope = useEnvGroupScopeIndex();
  const currentServiceId = service?.id || serviceId;
  const serviceEnvironmentId = service?.environmentId;
  const relationKnown = serviceEnvironmentId !== undefined;
  const relationFailed =
    !relationKnown && !serviceLoading && (Boolean(serviceError) || !!service);
  const serviceEnvironmentById = useMemo(() => {
    if (serviceEnvironmentId === undefined) return scope.serviceEnvironmentById;
    const index = new Map(scope.serviceEnvironmentById);
    if (serviceEnvironmentId === null) index.delete(currentServiceId);
    else index.set(currentServiceId, serviceEnvironmentId);
    return index;
  }, [scope.serviceEnvironmentById, serviceEnvironmentId, currentServiceId]);
  // A known Environment the authorized index lacks (created after the index
  // was copied) gets one automatic refresh, then an explicit retry — never a
  // Workspace fallback or a mismatched submit.
  const environmentMissing =
    scope.ready &&
    typeof serviceEnvironmentId === "string" &&
    !scope.environments.some(
      (environment) => environment.id === serviceEnvironmentId,
    );
  const missingKey = `${scope.ownerId}:${serviceEnvironmentId}`;
  const [refreshedFor, setRefreshedFor] = useState<string | null>(null);
  // Render-phase update (both states belong to this component): the refresh
  // starts in the same pass, so the failed state never paints before it.
  if (environmentMissing && !scope.loading && refreshedFor !== missingKey) {
    setRefreshedFor(missingKey);
    scope.retry();
  }
  const environmentMissingFailed =
    environmentMissing && !scope.loading && refreshedFor === missingKey;
  const compatibilityReady =
    scope.ready && relationKnown && !environmentMissing;
  const compatibilityError =
    (Boolean(scope.error) && !scope.ready) ||
    relationFailed ||
    environmentMissingFailed;
  const retryCompatibility = () => {
    scope.retry();
    void readOrder();
  };
  const navigate = useNavigate();
  const revealEnv = useRevealEnvVar(serviceId);
  const revealFile = useRevealSecretFile(serviceId);
  const capabilities = useCapabilities();
  const createReasonKey = capabilities.reasonKey("can_create");
  const sensitiveReasonKey = capabilities.reasonKey("can_view_sensitive");
  const createGroupReason = createReasonKey
    ? t(createReasonKey)
    : sensitiveReasonKey
      ? t(sensitiveReasonKey)
      : undefined;
  const [copying, setCopying] = useState(false);
  // Render's Environment page button (createEnvironmentGroup with
  // includeSecretFiles): it reads the service's variables and secret files
  // and opens New Environment Group filled with them, linking no service, so
  // nothing deploys. A failed read opens nothing, as Export's does (w6/211).
  async function createGroupFromService() {
    // A list that did not load is not the service's whole environment.
    if (serviceEnv.error || serviceFileList.error) {
      toast.error(t("services.envExportError"));
      return;
    }
    setCopying(true);
    try {
      const [envVars, secretFiles] = await Promise.all([
        Promise.all(
          [...serviceEnvKeys]
            .sort((a, b) => compareEnvName(a.key, b.key))
            .map(async ({ key }) => ({
              key,
              value: await revealEnv(key),
            })),
        ),
        Promise.all(
          [...serviceFileNames]
            .sort((a, b) => compareEnvName(a.name, b.name))
            .map(async ({ name }) => ({
              name,
              content: await revealFile(name),
            })),
        ),
      ]);
      void navigate(newEnvGroupWith({ envVars, secretFiles }));
    } catch {
      toast.error(t("services.envExportError"));
    } finally {
      setCopying(false);
    }
  }

  // Render's Managed OIDC recommendation under each linked group, whatever
  // the service's kind (w1/212). The list waits for the enabled providers
  // with the groups, so a banner never pushes the card down after it drew;
  // the editor above asks the same, so it is one read.
  const oidc = useOidcRecommendedProviders(false);
  const errorKind = classifySecretStoreError(error);
  const initialLoading =
    (loading && groups.length === 0 && !error) || oidc.loading;
  const gated = errorKind === "unavailable" || errorKind === "forbidden";
  // The button waits for the lists it copies, as the cards above do.
  const createDisabled =
    gated ||
    copying ||
    !capabilities.canCreate ||
    !capabilities.canViewSensitive ||
    (serviceEnv.loading && serviceEnvKeys.length === 0) ||
    (serviceFileList.loading && serviceFileNames.length === 0);
  // Precedence order, not list order. linkedEnvGroupIds is spec.envFromSecrets
  // order, which bex-api keeps oldest-created first, and Kubernetes lets the
  // LAST envFrom source win, so the most recently created group is the one
  // whose value the service runs, as on Render (w4/m355). Show the winner
  // first. null means the API did not report link order (older
  // backend) — then we keep the server's order and claim no precedence at all
  // rather than inventing one, which is what the page did before w2/m94 when it
  // listed the LOSING group first purely by accident (w1/091).
  const reportedOrder = service?.linkedEnvGroupIds ?? null;
  const linked = useMemo(() => {
    const items = groups.filter((group) =>
      group.serviceLinks.includes(currentServiceId),
    );
    // An order read in flight or failed, or one that disagrees with current
    // membership, is not evidence of which group wins.
    const orderKnown =
      orderRead === "settled" &&
      reportedOrder !== null &&
      items.length === reportedOrder.length &&
      items.every((group) => reportedOrder.includes(group.id));
    return { items, order: orderKnown ? reportedOrder : null };
  }, [groups, currentServiceId, reportedOrder, orderRead]);
  const linkOrder = linked.order;
  const linkedGroups = useMemo(() => {
    const items = linked.items;
    if (!linkOrder) return items;
    const rank = new Map(linkOrder.map((id, index) => [id, index]));
    return [...items].sort(
      (a, b) => (rank.get(b.id) ?? -1) - (rank.get(a.id) ?? -1),
    );
  }, [linked.items, linkOrder]);

  // Walking the list in precedence order, the first group to claim a name wins
  // it; every later (lower-precedence) group's copy is shadowed and records the
  // winner for the tooltip. Skipped entirely when link order is unknown.
  const shadowed = useMemo(() => {
    const byGroup = new Map<
      string,
      { keys: Map<string, string>; files: Map<string, string> }
    >();
    if (!linkOrder) return byGroup;
    const winningKey = new Map<string, string>();
    const winningFile = new Map<string, string>();
    for (const group of linkedGroups) {
      const keys = new Map<string, string>();
      const files = new Map<string, string>();
      for (const key of group.envVarKeys) {
        const winner = winningKey.get(key);
        if (winner) keys.set(key, winner);
        else winningKey.set(key, group.name);
      }
      for (const name of group.secretFileNames) {
        const winner = winningFile.get(name);
        if (winner) files.set(name, winner);
        else winningFile.set(name, group.name);
      }
      byGroup.set(group.id, { keys, files });
    }
    return byGroup;
  }, [linkedGroups, linkOrder]);
  // bex-api links a group only to services in its own Environment scope, so
  // only those are offered (w4/217: a group from another environment showed
  // an enabled Link that always failed). Until the service's relationship and
  // the index both resolve nothing is offered: an unresolved service must not
  // read as workspace-scoped.
  const unlinked = useMemo(
    () =>
      groups.filter((group) => !group.serviceLinks.includes(currentServiceId)),
    [groups, currentServiceId],
  );
  const available = useMemo(
    () =>
      compatibilityReady
        ? unlinked.filter((group) =>
            serviceMatchesGroupScope(
              serviceEnvironmentById,
              currentServiceId,
              group,
            ),
          )
        : [],
    [unlinked, compatibilityReady, serviceEnvironmentById, currentServiceId],
  );

  // w4/m238: a linked group whose scope no longer matches this service (the
  // state a move creates) says so next to its Unlink, naming both scopes.
  // Only once the compatibility read settles — while it is pending the row
  // shows nothing, exactly as the group page gates on scopeReady.
  const outOfScopeNotice = (group: EnvGroupView): string | undefined => {
    if (!compatibilityReady) return undefined;
    if (
      serviceMatchesGroupScope(serviceEnvironmentById, currentServiceId, group)
    ) {
      return undefined;
    }
    const groupScope =
      group.environmentId == null
        ? t("services.envGroupWorkspaceScope")
        : (environmentNameIn(scope, group.environmentId) ??
          scope.byId.get(group.environmentId)?.name ??
          group.environmentId);
    if (serviceEnvironmentId == null) {
      return t("services.envGroupOutOfScopeNoEnvironment", { groupScope });
    }
    const serviceScope =
      environmentNameIn(scope, serviceEnvironmentId) ??
      scope.byId.get(serviceEnvironmentId)?.name ??
      serviceEnvironmentId;
    return t("services.envGroupOutOfScope", { groupScope, serviceScope });
  };

  return (
    <Card>
      <CardHeader className={ENV_CARD_HEADER_CLASS}>
        {/* Title and description share one cell, as in the variables and
            secret-files cards above: as two grid items, the card header's
            action column put the description beside the title on a phone,
            three words to a line. */}
        <div>
          {/* Under the tab's h2, as the variables and secret-files cards. */}
          <CardTitle as="h3">{t("services.envGroupsLinkedTitle")}</CardTitle>
          <CardDescription className={ENV_CARD_DESCRIPTION_CLASS}>
            {t("services.envGroupsDescription")}
          </CardDescription>
        </div>
        <CardAction className={cn(ENV_CARD_ACTION_CLASS, "justify-self-start")}>
          <PermissionTooltip reason={createGroupReason}>
            <Button
              variant="outline"
              size="sm"
              disabled={createDisabled}
              onClick={() => void createGroupFromService()}
            >
              {copying ? <Loader2 className="animate-spin" /> : <Plus />}
              {t("services.envCreateEnvGroup")}
            </Button>
          </PermissionTooltip>
        </CardAction>
      </CardHeader>
      <CardContent>
        {errorKind ? (
          <EnvGroupsStatePanel
            kind={errorKind}
            onRetry={() => void refreshMembership().catch(() => undefined)}
          />
        ) : initialLoading ? (
          // The route frame's lists (w1/210).
          <EnvGroupsListSkeleton />
        ) : (
          <div className={ENV_GROUPS_LISTS_CLASS}>
            <section className={ENV_GROUPS_SECTION_CLASS}>
              <h4 className="text-sm font-medium">
                {t("services.envGroupsLinkedCount", {
                  count: linkedGroups.length,
                })}
              </h4>
              {orderRead !== "settled" && linkedGroups.length > 1 ? (
                <div
                  className="flex flex-wrap items-center gap-2 text-sm max-md:text-base"
                  role={orderRead === "failed" ? "alert" : "status"}
                >
                  <p
                    className={
                      orderRead === "failed"
                        ? "text-destructive"
                        : "text-muted-foreground"
                    }
                  >
                    {t(
                      orderRead === "failed"
                        ? "services.envGroupsOrderFailed"
                        : "services.envGroupsOrderReading",
                    )}
                  </p>
                  {orderRead === "failed" ? (
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => void readOrder()}
                    >
                      {t("common.tryAgain")}
                    </Button>
                  ) : null}
                </div>
              ) : null}
              {linkedGroups.length === 0 ? (
                <p className="text-muted-foreground rounded-md border border-dashed p-4 text-sm max-md:text-base">
                  {t("services.envGroupsNoneLinked")}
                </p>
              ) : (
                <ul className={ENV_GROUP_LIST_CLASS}>
                  {linkedGroups.map((group) => (
                    <EnvGroupItem
                      key={group.id}
                      group={group}
                      serviceId={currentServiceId}
                      serviceKeys={serviceKeys}
                      serviceFiles={serviceFiles}
                      shadowedKeys={shadowed.get(group.id)?.keys}
                      shadowedFiles={shadowed.get(group.id)?.files}
                      outOfScopeNotice={outOfScopeNotice(group)}
                      oidcProviders={oidc.providers}
                      dockerBuild={dockerBuild}
                      linkTarget={linkTarget}
                      onLink={linkGroup}
                      onUnlink={unlinkGroup}
                      busy={busy}
                    />
                  ))}
                </ul>
              )}
            </section>
            <section className={ENV_GROUPS_SECTION_CLASS}>
              <h4 className="text-sm font-medium">
                {compatibilityReady
                  ? t("services.envGroupsAvailableCount", {
                      count: available.length,
                    })
                  : t("services.envGroupsAvailableTitle")}
              </h4>
              {!compatibilityReady && compatibilityError ? (
                // The page's one inline error shape, as the variables and
                // secret-files cards use for a failed read.
                <SectionErrorNotice
                  error={{
                    kind: "generic",
                    title: t(
                      scope.error || relationFailed
                        ? "services.envGroupsScopeError"
                        : "services.envGroupsScopeEnvironmentMissing",
                    ),
                    onRetry: retryCompatibility,
                  }}
                />
              ) : !compatibilityReady ? (
                <p
                  className="text-muted-foreground rounded-md border border-dashed p-4 text-sm max-md:text-base"
                  role="status"
                >
                  {t("services.envGroupsScopeLoading")}
                </p>
              ) : available.length === 0 ? (
                <p className="text-muted-foreground rounded-md border border-dashed p-4 text-sm max-md:text-base">
                  {groups.length === 0
                    ? t("services.envGroupsNoneAvailableCreate")
                    : unlinked.length > 0
                      ? t("services.envGroupsNoneInScope")
                      : t("services.envGroupsNoneAvailable")}
                </p>
              ) : (
                <ul className={ENV_GROUP_LIST_CLASS}>
                  {available.map((group) => (
                    <EnvGroupItem
                      key={group.id}
                      group={group}
                      serviceId={currentServiceId}
                      serviceKeys={serviceKeys}
                      serviceFiles={serviceFiles}
                      linkTarget={linkTarget}
                      onLink={linkGroup}
                      onUnlink={unlinkGroup}
                      busy={busy}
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

/** One env-group list item: name, read-only tables (when linked) or key badges (when available), and link state. */
function EnvGroupItem({
  group,
  serviceId,
  serviceKeys,
  serviceFiles,
  shadowedKeys,
  shadowedFiles,
  outOfScopeNotice,
  oidcProviders = NO_PROVIDERS,
  dockerBuild = false,
  linkTarget,
  onLink,
  onUnlink,
  busy,
}: {
  group: EnvGroupView;
  serviceId: string;
  /** The service's own env-var keys — a linked group's matching key is
   *  overridden at runtime (service wins), so it's marked here (w6/067). */
  serviceKeys: ReadonlySet<string>;
  /** The service's own secret-file names — same rule as serviceKeys, for files
   *  (w2/m94/t002: the operator projects the service's files Secret last). */
  serviceFiles: ReadonlySet<string>;
  /** key -> name of the later-linked group that wins it. Undefined when link
   *  order is unknown, in which case no group-vs-group marker is claimed. */
  shadowedKeys?: ReadonlyMap<string, string>;
  /** secret-file name -> name of the later-linked group that wins it. */
  shadowedFiles?: ReadonlyMap<string, string>;
  /** w4/m238: set on a linked row whose group scope no longer matches the
   *  service; rendered next to Unlink. Undefined while the scope read is
   *  pending and for in-scope links. */
  outOfScopeNotice?: string;
  /** The providers bex-api enables Managed OIDC's recommendation for, on a
   *  linked row (w1/212). */
  oidcProviders?: readonly OidcProvider[];
  /** Whether this service builds from a Dockerfile (for the secret-file dialog
   *  description, w8/253). */
  dockerBuild?: boolean;
  /** The service the Link and Unlink choices are built for. */
  linkTarget: DeployChoiceTarget;
  onLink: (
    id: string,
    serviceId: string,
    choice: LinkChoice,
  ) => Promise<boolean>;
  onUnlink: (
    id: string,
    serviceId: string,
    choice: LinkChoice,
  ) => Promise<boolean>;
  busy: boolean;
}) {
  const { t } = useTranslations();
  const linked = group.serviceLinks.includes(serviceId);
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
    // Link/Unlink shares the first line with the name it acts on, at every
    // width (on a phone it took a row of its own); the group's tables or key
    // badges run the full width under both.
    <li className={ENV_GROUP_ROW_CLASS}>
      <div className="contents">
        <div className={ENV_GROUP_NAME_CLASS}>
          {/* A long name breaks inside its column, beside the control. */}
          <Button
            asChild
            variant="link"
            className="h-auto min-h-6 min-w-0 shrink justify-start p-0 font-medium whitespace-normal"
          >
            <a href={`/env-groups/${group.id}`}>
              <span className="break-all">{group.name}</span>
            </a>
          </Button>
          {linked && (
            <Badge variant="success">{t("services.envGroupLinked")}</Badge>
          )}
        </div>
        {outOfScopeNotice ? (
          <p className="text-destructive col-span-2 text-sm max-md:text-base">
            {outOfScopeNotice}
          </p>
        ) : null}
        {contentsHidden(group) ? (
          <HiddenEnvGroupContents groupId={linked ? group.id : null} />
        ) : empty ? (
          <p className="text-muted-foreground col-span-2 text-sm max-md:text-base">
            {t("services.envGroupEmptyContents")}
          </p>
        ) : linked ? (
          <LinkedEnvGroupContents
            group={group}
            envVarKeys={sortedEnvVarKeys}
            secretFileNames={sortedSecretFileNames}
            serviceKeys={serviceKeys}
            serviceFiles={serviceFiles}
            shadowedKeys={shadowedKeys}
            shadowedFiles={shadowedFiles}
            oidcProviders={oidcProviders}
            secretFileDialogDescription={
              dockerBuild
                ? t("services.secretFileContentDialogDescriptionDocker")
                : undefined
            }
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
        {linked ? (
          <UnlinkGroupButton
            target={linkTarget}
            groupName={group.name}
            busy={busy}
            onUnlink={(choice) => onUnlink(group.id, serviceId, choice)}
          />
        ) : (
          <LinkChoiceButton
            verb="link"
            target={linkTarget}
            groupName={group.name}
            busy={busy}
            onPick={(choice) => void onLink(group.id, serviceId, choice)}
          />
        )}
      </div>
    </li>
  );
}

const EMPTY_STRING_SET: ReadonlySet<string> = new Set();

/**
 * Read-only variable and secret-file tables for one linked environment group
 * (Render's linked-group cards with `editable: false`, w35/m1084; shared with
 * build sources' Environment tab, w35/005): masked values, Show secret / Hide
 * secret, Copy value, View secret file, Show more from 10 rows, gated by the
 * same server-side group permission as the group page (`useCapabilities` +
 * `useAdminOnlyActions("envGroup", group.id)`).
 */
export function LinkedEnvGroupContents({
  group,
  envVarKeys,
  secretFileNames,
  serviceKeys = EMPTY_STRING_SET,
  serviceFiles = EMPTY_STRING_SET,
  shadowedKeys,
  shadowedFiles,
  oidcProviders = NO_PROVIDERS,
  secretFileDialogDescription,
}: {
  group: EnvGroupView;
  envVarKeys: readonly string[];
  secretFileNames: readonly string[];
  serviceKeys?: ReadonlySet<string>;
  serviceFiles?: ReadonlySet<string>;
  shadowedKeys?: ReadonlyMap<string, string>;
  shadowedFiles?: ReadonlyMap<string, string>;
  oidcProviders?: readonly OidcProvider[];
  /** The file dialog's sentence, where it is not a native service's. */
  secretFileDialogDescription?: string;
}) {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  // Same server-side permission the group page uses (w4/m594, w36/m921):
  // covers role capabilities, scoped API keys and protected-environment Admin
  // rules for this exact group.
  const adminOnly = useAdminOnlyActions("envGroup", group.id);
  const {
    denied: sensitiveDenied,
    reason: sensitiveReason,
    settledReason: deniedNote,
  } = useEnvGroupValuesAccess(adminOnly("view_env_vars"));

  const revealEnv = useRevealEnvGroupVar(group.id);
  const revealFile = useRevealEnvGroupSecretFile(group.id);
  const liveAccess = useRef<{ generation: number; allowed: boolean } | null>(
    null,
  );
  useEffect(() => {
    liveAccess.current = {
      generation: capabilities.generation,
      allowed: !sensitiveDenied,
    };
    return () => {
      liveAccess.current = null;
    };
  }, [capabilities.generation, sensitiveDenied]);
  const [refusal, setRefusal] = useState<{
    generation: number;
    message: string;
  } | null>(null);
  const racedRefusal =
    refusal?.generation === capabilities.generation ? refusal.message : null;
  const revealFailed = useCallback(
    (kind: RevealKind, err: unknown) => {
      const message = adminOnlyErrorMessage(
        err,
        t(
          kind === "env"
            ? "services.envRevealError"
            : "services.secretFileLoadError",
        ),
        t,
      );
      toast.error(message);
      if (
        isAdminOnlyRefusal(err) ||
        isForbiddenError(err) ||
        hasGraphQLErrorCode(err, "api_key_permission_denied")
      ) {
        setRefusal({ generation: capabilities.generation, message });
      }
    },
    [capabilities.generation, t],
  );
  const reveals = useSensitiveReveals(
    { env: revealEnv, file: revealFile },
    revealFailed,
  );
  const focusNext = useFocusNext();
  const [viewingFile, setViewingFile] = useState<string | null>(null);
  const lists = useCompactEnvLists(0, false, {
    env: envVarKeys.length,
    files: secretFileNames.length,
  });

  const hasOverridden = envVarKeys.some((key) => serviceKeys.has(key));
  const keyShadow = (key: string): string | null => {
    if (serviceKeys.has(key))
      return t("services.envGroupKeyOverridden", { key });
    const winner = shadowedKeys?.get(key);
    return winner
      ? t("services.envGroupKeyShadowedByGroup", { key, group: winner })
      : null;
  };
  const fileShadow = (name: string): string | null => {
    if (serviceFiles.has(name))
      return t("services.envGroupFileOverridden", { name });
    const winner = shadowedFiles?.get(name);
    return winner
      ? t("services.envGroupFileShadowedByGroup", { name, group: winner })
      : null;
  };

  // Render's Managed OIDC recommendation under each table (w1/212): judges
  // keys/file names plus any value the member revealed, never loading values
  // on its own.
  const readRevealed = reveals.value;
  const envOidc = useMemo(
    () =>
      recommendedOidcProviders(
        envVarKeys.map((key) => ({
          key,
          value: sensitiveDenied ? null : (readRevealed("env", key) ?? null),
        })),
        { isFile: false },
        oidcProviders,
      ),
    [envVarKeys, oidcProviders, sensitiveDenied, readRevealed],
  );
  const filesOidc = useMemo(
    () =>
      recommendedOidcProviders(
        secretFileNames.map((name) => ({ key: name, value: null })),
        { isFile: true },
        oidcProviders,
      ),
    [secretFileNames, oidcProviders],
  );

  // Copies an already-revealed value or loads it on demand while leaving the
  // row masked, surfacing the server's refusal on failure. Drops the answer if
  // the component unmounts or access changes while the reveal is in flight.
  async function readEnvForCopy(key: string): Promise<string | null> {
    if (sensitiveDenied) return null;
    setRefusal(null);
    const shown = reveals.value("env", key);
    if (shown !== undefined) return shown;
    const startedGeneration = capabilities.generation;
    try {
      const value = await revealEnv(key);
      if (
        liveAccess.current?.generation !== startedGeneration ||
        !liveAccess.current.allowed
      ) {
        return null;
      }
      return value;
    } catch (err) {
      if (liveAccess.current?.generation === startedGeneration) {
        revealFailed("env", err);
      }
      return null;
    }
  }

  return (
    <div className="col-span-2 min-w-0 space-y-4 pt-1">
      {deniedNote ? (
        <p className="text-muted-foreground text-sm max-md:text-base">
          {deniedNote}
        </p>
      ) : racedRefusal ? (
        <p className="text-destructive text-sm max-md:text-base" role="alert">
          {racedRefusal}
        </p>
      ) : null}

      {envVarKeys.length > 0 ? (
        <LinkedEnvTable
          list={lists.env}
          head={{
            name: t("services.envColKey"),
            value: t("services.envColValue"),
          }}
          after={
            <>
              {hasOverridden ? (
                <p className="text-muted-foreground mt-2 text-sm text-pretty max-md:text-base">
                  {t("services.envGroupOverriddenNote")}
                </p>
              ) : null}
              {envOidc.length > 0 ? (
                <OidcRecommendation providers={envOidc} className="mt-4" />
              ) : null}
            </>
          }
        >
          {envVarKeys.map((key) => (
            <LinkedEnvVarRow
              key={key}
              name={key}
              shadowReason={keyShadow(key)}
              value={sensitiveDenied ? undefined : reveals.value("env", key)}
              loading={reveals.busy("env", key)}
              revealDisabled={sensitiveDenied}
              revealReason={sensitiveReason}
              onToggle={(button) => {
                if (sensitiveDenied) return;
                setRefusal(null);
                reveals.toggle("env", key);
                // It is off while the value loads.
                focusNext(() => button);
              }}
              onRead={() => readEnvForCopy(key)}
            />
          ))}
        </LinkedEnvTable>
      ) : null}

      {secretFileNames.length > 0 ? (
        <LinkedEnvTable
          list={lists.files}
          head={{
            name: t("services.secretFileColName"),
            value: t("services.secretFileColContent"),
          }}
          after={
            filesOidc.length > 0 ? (
              <OidcRecommendation providers={filesOidc} className="mt-4" />
            ) : null
          }
        >
          {secretFileNames.map((name) => (
            <LinkedSecretFileRow
              key={name}
              name={name}
              shadowReason={fileShadow(name)}
              revealDisabled={sensitiveDenied}
              revealReason={sensitiveReason}
              onView={() => {
                if (!sensitiveDenied) setViewingFile(name);
              }}
            />
          ))}
        </LinkedEnvTable>
      ) : null}

      {viewingFile && !sensitiveDenied ? (
        <SecretFileContentDialog
          key={viewingFile}
          open
          readOnly
          name={viewingFile}
          content={null}
          description={secretFileDialogDescription}
          reveal={() => revealFile(viewingFile)}
          onOpenChange={(open) => {
            if (!open) setViewingFile(null);
          }}
        />
      ) : null}
    </div>
  );
}

function LinkedEnvTable({
  list,
  head,
  after,
  children,
}: {
  list: CompactEnvList;
  head: { name: string; value: string };
  after?: React.ReactNode;
  children: React.ReactNode;
}) {
  const rowsID = useId();
  return (
    <div className="min-w-0">
      <div id={list.id} className={ENV_LIST_CLASS}>
        <EnvListHead {...head} />
        <div
          id={rowsID}
          className={cn(
            ENV_LIST_ROWS_CLASS,
            list.capped && ENV_LIST_ROWS_CAPPED_CLASS,
          )}
        >
          {children}
        </div>
      </div>
      <CompactListToggle list={list} controlsId={rowsID} />
      {after}
    </div>
  );
}

/** A linked group row's variable key or file name, preserving override hints. */
function LinkedEnvName({
  name,
  shadowReason,
}: {
  name: string;
  shadowReason: string | null;
}) {
  return (
    <code
      className={cn(
        "min-w-0 text-sm font-medium wrap-anywhere",
        shadowReason && "text-muted-foreground",
        ENV_ROW_NAME_CLASS,
      )}
      title={shadowReason ?? undefined}
    >
      {shadowReason ? (
        <>
          <s>{name}</s>
          <span className="sr-only"> ({shadowReason})</span>
        </>
      ) : (
        name
      )}
    </code>
  );
}

/** One read-only variable row in a linked group: key, masked value, Copy value, Show secret. */
function LinkedEnvVarRow({
  name,
  shadowReason,
  value,
  loading,
  revealDisabled,
  revealReason,
  onToggle,
  onRead,
}: {
  name: string;
  shadowReason: string | null;
  value: string | undefined;
  loading: boolean;
  revealDisabled: boolean;
  revealReason?: string;
  onToggle: (button: HTMLElement) => void;
  onRead: () => Promise<string | null>;
}) {
  const { t } = useTranslations();
  const { copied, copy } = useCopyToClipboard({
    successText: t("services.envCopyOneSuccess", { name }),
    errorText: t("services.envCopyOneError"),
  });
  const [copying, setCopying] = useState(false);
  const visible = value !== undefined;

  async function handleCopy() {
    if (revealDisabled || copying) return;
    setCopying(true);
    try {
      const read = await onRead();
      if (read != null) await copy(read);
    } finally {
      setCopying(false);
    }
  }

  return (
    <div className={ENV_ROW_CLASS}>
      <LinkedEnvName name={name} shadowReason={shadowReason} />
      <div className={ENV_ROW_VALUE_CLASS}>
        <code
          className="block max-h-48 min-w-0 flex-1 overflow-auto whitespace-pre-wrap break-all text-sm"
          aria-label={visible ? value : t("services.environmentMaskedValue")}
        >
          {visible ? value : MASKED_VALUE}
        </code>
      </div>
      <div className={ENV_ROW_ACTIONS_CLASS}>
        <PermissionTooltip reason={revealDisabled ? revealReason : undefined}>
          <Button
            type="button"
            size="icon"
            variant="ghost"
            // Not off while it copies: that would take the keyboard from it.
            disabled={loading || revealDisabled}
            aria-label={t("services.envCopyValueOne", { name })}
            title={revealDisabled ? undefined : t("services.envCopyValue")}
            onClick={() => void handleCopy()}
          >
            {copying ? (
              <Loader2 className="animate-spin" />
            ) : copied ? (
              <Check />
            ) : (
              <Copy />
            )}
          </Button>
        </PermissionTooltip>
        <PermissionTooltip
          reason={!visible && revealDisabled ? revealReason : undefined}
        >
          <Button
            type="button"
            size="icon"
            variant="ghost"
            disabled={loading || (!visible && revealDisabled)}
            aria-label={t(
              visible
                ? "services.envHideSecretOne"
                : "services.envShowSecretOne",
              { name },
            )}
            title={
              !visible && revealDisabled
                ? undefined
                : t(
                    visible
                      ? "services.envHideSecret"
                      : "services.envShowSecret",
                  )
            }
            onClick={(event) => onToggle(event.currentTarget)}
          >
            {loading ? (
              <Loader2 className="animate-spin" />
            ) : visible ? (
              <EyeOff />
            ) : (
              <Eye />
            )}
          </Button>
        </PermissionTooltip>
      </div>
    </div>
  );
}

/** One read-only secret-file row in a linked group: file name and View secret file. */
function LinkedSecretFileRow({
  name,
  shadowReason,
  revealDisabled,
  revealReason,
  onView,
}: {
  name: string;
  shadowReason: string | null;
  revealDisabled: boolean;
  revealReason?: string;
  onView: () => void;
}) {
  const { t } = useTranslations();
  return (
    <div className={ENV_ROW_CLASS}>
      <LinkedEnvName name={name} shadowReason={shadowReason} />
      <div className="col-span-2 row-start-2 flex flex-wrap items-center gap-2 @2xl/page:col-span-2 @2xl/page:row-start-auto">
        {revealDisabled ? (
          <div className={cn(ENV_ROW_VALUE_CLASS, "min-w-28 flex-1")}>
            <code
              className="block min-w-0 flex-1 text-sm"
              aria-label={t("services.environmentMaskedValue")}
            >
              {MASKED_VALUE}
            </code>
          </div>
        ) : null}
        <PermissionTooltip reason={revealDisabled ? revealReason : undefined}>
          <Button
            type="button"
            size="sm"
            variant="outline"
            disabled={revealDisabled}
            aria-label={t("services.secretFileViewSecretFileOne", { name })}
            onClick={onView}
          >
            <Eye />
            {t("services.secretFileViewSecretFile")}
          </Button>
        </PermissionTooltip>
      </div>
    </div>
  );
}

/**
 * The unavailable (503) / forbidden (403) / generic error states, in the same
 * centred shape as the variables and secret-files cards' errors. Only a
 * generic failure offers Try again: a refusal or an unconfigured store does
 * not change by asking twice. Shared with the build-source environment tab,
 * which links the same groups onto a build source instead of a service.
 */
export function EnvGroupsStatePanel({
  kind,
  onRetry,
}: {
  kind: RefusalKind;
  onRetry: () => void;
}) {
  const { t } = useTranslations();
  const copy = {
    unavailable: {
      icon: <AlertTriangle />,
      title: t("services.envGroupsUnavailableTitle"),
      body: t("services.envGroupsUnavailableBody"),
    },
    forbidden: {
      icon: <ShieldAlert />,
      title: t("services.envGroupsForbiddenTitle"),
      body: t("services.envGroupsForbiddenBody"),
    },
    generic: {
      icon: <AlertTriangle />,
      title: t("services.envGroupsErrorTitle"),
      body: t("services.envGroupsErrorBody"),
    },
  }[kind];
  return (
    <div role="alert">
      <PanelCenteredState
        icon={copy.icon}
        title={copy.title}
        body={copy.body}
        action={
          kind === "generic" ? (
            <Button variant="outline" size="sm" onClick={onRetry}>
              <RotateCw aria-hidden="true" /> {t("common.tryAgain")}
            </Button>
          ) : undefined
        }
      />
    </div>
  );
}
