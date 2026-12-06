import { useCallback, useMemo, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { toast } from "sonner";
import {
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
import { useTranslations } from "@/common/hooks/use-translations";
import type { RefusalKind } from "@/common/lib/graphql-error";
import { classifySecretStoreError } from "@/features/services/lib/secret-store";
import {
  useEnvGroups,
  useEnvGroupMutations,
  type LinkChoice,
} from "@/features/env-groups/hooks/use-env-groups";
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
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useServer } from "@/features/services/hooks/use-server";
import {
  environmentNameIn,
  serviceMatchesGroupScope,
} from "@/features/env-groups/lib/scope";
import { useEnvGroupScopeIndex } from "@/features/env-groups/hooks/use-env-group-scope-index";
import {
  ENV_CARD_ACTION_CLASS,
  ENV_CARD_DESCRIPTION_CLASS,
  ENV_CARD_HEADER_CLASS,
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
import { OidcRecommendation } from "@/features/services/components/oidc-recommendation";
import { useOidcRecommendedProviders } from "@/features/services/hooks/use-oidc-recommendation";
import {
  detectOidcProviders,
  type OidcProvider,
} from "@/features/services/lib/oidc-recommendation";

/**
 * The service Environment tab's Environment Groups section (Render dashboard
 * shape): lists all env groups, shows each group's env-var keys + secret-file
 * names (read-only), and links/unlinks the CURRENT service to a group — all over
 * bex-api's env-groups GraphQL. A group is a reusable bundle shared across
 * services, so the list is service-independent; only membership is per-service.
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
          serviceEnvKeys.map(async ({ key }) => ({
            key,
            value: await revealEnv(key),
          })),
        ),
        Promise.all(
          serviceFileNames.map(async ({ name }) => ({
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

/** The banner spans the row under the group's badges, at the row's gap. */
const OIDC_IN_ROW_CLASS = "col-span-2 mt-0";

/** One env-group list item: name, contents preview, and service-local link state. */
function EnvGroupItem({
  group,
  serviceId,
  serviceKeys,
  serviceFiles,
  shadowedKeys,
  shadowedFiles,
  outOfScopeNotice,
  oidcProviders = [],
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
  // Only a *linked* group actually feeds the service, so only there can a
  // duplicate key be shadowed by the service's own variable.
  const overridden = linked
    ? group.envVarKeys.filter((key) => serviceKeys.has(key))
    : [];

  // A name can be shadowed two ways. The service's own value always wins
  // (checked first — it beats every group), otherwise a later-linked group may.
  const keyShadow = (key: string): string | null => {
    if (!linked) return null;
    if (serviceKeys.has(key))
      return t("services.envGroupKeyOverridden", { key });
    const winner = shadowedKeys?.get(key);
    return winner
      ? t("services.envGroupKeyShadowedByGroup", { key, group: winner })
      : null;
  };
  // Render draws a linked group's variables and secret files as two
  // read-only tables, each judged by its names alone under its own banner
  // (w1/212); bex's badges are both tables, so both banners follow them.
  // No value is loaded here.
  const oidcFound = (names: readonly string[], isFile: boolean) =>
    linked && oidcProviders.length > 0
      ? detectOidcProviders(
          names.map((key) => ({ key, value: null })),
          { isFile },
        ).filter((provider) => oidcProviders.includes(provider))
      : [];
  const envOidc = oidcFound(group.envVarKeys, false);
  const filesOidc = oidcFound(group.secretFileNames, true);
  const fileShadow = (name: string): string | null => {
    if (!linked) return null;
    if (serviceFiles.has(name))
      return t("services.envGroupFileOverridden", { name });
    const winner = shadowedFiles?.get(name);
    return winner
      ? t("services.envGroupFileShadowedByGroup", { name, group: winner })
      : null;
  };

  return (
    // Link/Unlink shares the first line with the name it acts on, at every
    // width (on a phone it took a row of its own); the group's keys and notes
    // run the full width under both.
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
        {group.envVarKeys.length === 0 && group.secretFileNames.length === 0 ? (
          <p className="text-muted-foreground col-span-2 text-sm max-md:text-base">
            {t("services.envGroupEmptyContents")}
          </p>
        ) : (
          <>
            <div className="col-span-2 flex flex-wrap gap-1">
              {group.envVarKeys.map((key) => {
                const reason = keyShadow(key);
                return reason ? (
                  <Badge
                    key={`k-${key}`}
                    variant="outline"
                    className="text-muted-foreground font-mono"
                    title={reason}
                  >
                    <s>{key}</s>
                    <span className="sr-only"> ({reason})</span>
                  </Badge>
                ) : (
                  <Badge
                    key={`k-${key}`}
                    variant="secondary"
                    className="font-mono"
                  >
                    {key}
                  </Badge>
                );
              })}
              {group.secretFileNames.map((name) => {
                const reason = fileShadow(name);
                return reason ? (
                  <Badge
                    key={`f-${name}`}
                    variant="outline"
                    className="text-muted-foreground font-mono"
                    title={reason}
                  >
                    <s>{name}</s>
                    <span className="sr-only"> ({reason})</span>
                  </Badge>
                ) : (
                  <Badge
                    key={`f-${name}`}
                    variant="outline"
                    className="font-mono"
                  >
                    {name}
                  </Badge>
                );
              })}
            </div>
            {overridden.length > 0 && (
              <p className="text-muted-foreground col-span-2 text-sm text-pretty max-md:text-base">
                {t("services.envGroupOverriddenNote")}
              </p>
            )}
            {envOidc.length > 0 && (
              <OidcRecommendation
                providers={envOidc}
                className={OIDC_IN_ROW_CLASS}
              />
            )}
            {filesOidc.length > 0 && (
              <OidcRecommendation
                providers={filesOidc}
                className={OIDC_IN_ROW_CLASS}
              />
            )}
          </>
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
