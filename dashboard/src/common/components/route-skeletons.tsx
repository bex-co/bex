import { useRef } from "react";
import { InvitationFrame } from "@/features/invites/invitation-frame";
import { MetricsStreamBannerSkeleton } from "@/features/metrics/components/metrics-stream-prompt";
import { EnvGroupsTableHeader } from "@/features/env-groups/components/env-groups-table-header";
import { LinkedServiceRowsSkeleton } from "@/features/env-groups/components/linked-service-rows-skeleton";
import { ResourceColumnHeads } from "@/features/projects/components/resource-column-heads";
import { BlueprintPreviewLoading } from "@/features/blueprints/components/blueprint-preview-loading";
import { useOptionalBlueprintDetail } from "@/features/blueprints/lib/blueprint-detail";
import {
  GenerateBlueprintSteps,
  GeneratingBox,
} from "@/features/blueprints/components/generate-blueprint-steps";
import { generateBlueprintTitle } from "@/features/blueprints/lib/blueprint-export";
import { useHandedBlueprintExport } from "@/features/blueprints/hooks/use-handed-blueprint-export";
import {
  blueprintResourceTables,
  blueprintResourcesShape,
  type BlueprintResourceTables,
  type BlueprintResourcesShape,
} from "@/features/blueprints/lib/resource-tables";
import { WebhooksTableHeader } from "@/features/webhooks/components/webhooks-table-header";
import {
  WebhookCreatedByLine,
  WebhookCreatorFrame,
} from "@/features/webhooks/components/webhook-created-by-line";
import { EnvironmentSectionHeader } from "@/features/environments/components/environment-section-header";
import {
  SIGN_UP_TERMS_CLASS,
  SignUpTerms,
} from "@/features/legal/components/sign-up-terms";
import { EnvironmentEmptyCardSkeleton } from "@/features/environments/components/environment-empty-card";
import { EnvironmentSettingsNavigation } from "@/features/environments/components/environment-settings-navigation";
import { ENVIRONMENT_SETTINGS_ROUTE_ID } from "@/features/environments/lib/settings";
import { EnvironmentSettingsCardsSkeleton } from "@/features/environments/components/environment-settings-skeleton";
import { useCachedEnvironment } from "@/features/environments/hooks/use-cached-environment";
import { useEnvironmentSettingsAccess } from "@/features/environments/hooks/use-environment-settings-access";
import {
  EnvironmentResourceSearchSkeleton,
  EnvironmentResourceSwitcherSkeleton,
} from "@/features/projects/components/project-resource-filters";
import {
  PROJECT_HEADER_CLASS,
  PROJECT_HEADER_ROW_CLASS,
} from "@/features/projects/lib/project-header-layout";
import { WebhooksPageHeader } from "@/features/webhooks/components/webhooks-panel";
import { ObservabilityPageHeader } from "@/features/observability/components/observability-page-header";
import { ServiceCreateHeader } from "@/features/services/components/service-create-header";
import {
  ShellHeader,
  ShellLinePending,
  ShellReasonLine,
} from "@/features/services/components/shell-header";
import { ShellRefusalPanel } from "@/features/services/components/shell-refusal";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useParams, useRouter, useRouterState } from "@tanstack/react-router";
import {
  Bell,
  ChevronDown,
  Copy,
  Download,
  ExternalLink,
  FilePlus2,
  FileUp,
  FolderInput,
  KeyRound,
  Pencil,
  Plus,
  RefreshCw,
  Trash2,
  Webhook,
} from "lucide-react";
import { PushNotificationEvent } from "@/graphql/definitions";
import {
  pushEventKeys,
  pushEvents,
} from "@/features/notifications/lib/push-policy";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  PanelCenteredState,
  PanelCenteredStateSkeleton,
} from "@/common/components/panel-states";
import { useWorkspace } from "@/features/workspaces/context";
import { useGettingStartedDismissal } from "@/features/onboarding/hooks/use-getting-started-dismissal";
import { useOverviewShape } from "@/features/onboarding/hooks/use-overview-shape";
import { proFeaturesPlan } from "@/features/workspaces/types";
import {
  CreateActionBarSkeleton,
  CREATE_INPUT_CLASS,
  CreateField,
  CreateFieldSkeleton,
  PlanSummary,
  ProjectSelectsSkeleton,
  SwitchSkeleton,
} from "@/common/components/create-form";
import { CreateDataCenterFieldSkeleton } from "@/common/components/create-data-center-field";
import { CREATE_PLAN_ROWS } from "@/common/components/compute-plan-list";
import {
  DatastorePlanPreview,
  KEY_VALUE_PLAN_SLOTS,
  POSTGRES_PLAN_SLOTS,
  PlanTierSlots,
} from "@/common/components/datastore-plan-preview";
import {
  DatabaseHighAvailabilityPreview,
  DatastoreConnectionsPreview,
  DatastoreMetadataPreview,
  KeyValueNetworkingPreview,
  KeyValuePolicyPreview,
} from "@/common/components/datastore-overview-previews";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import { formatDateLong } from "@/common/lib/format";
import { MaximizeButton } from "@/common/components/maximize-button";
import {
  ShellFrame,
  ShellOverlay,
  ShellStarting,
  ShellWindow,
} from "@/common/components/shell-frame";
import { EditableFieldRowPreview } from "@/features/services/components/editable-field-row";
import {
  ReservedBadge,
  ReservedButton,
  ReservedOryButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import {
  CardSkeleton,
  FieldRowSkeleton,
  FieldRowsSkeleton,
} from "@/common/components/detail-skeletons";
import {
  SECTIONED_BODY_CLASS,
  SECTIONED_GRID_CLASS,
  SECTION_NAVIGATION_ITEMS_CLASS,
  SECTION_NAVIGATION_STICKY_CLASS,
} from "@/common/components/section-navigation";
import { cn } from "@/common/lib/utils/utils";
import {
  TOUCH_TARGET_HEIGHT,
  TOUCH_TARGET_SIZE,
} from "@/common/lib/touch-target";
import {
  arrangeSsoProviders,
  rememberedSsoProviders,
  ssoRowColumns,
} from "@/common/lib/ory/sso-providers";
import { createSlugCasePath } from "@/common/lib/render-alias";
import {
  PageFrame,
  PageHeader,
  PageScroll,
} from "@/common/components/page-frame";
import { UsageNavigation } from "@/features/usage/components/usage-navigation";
import { WorkspaceSettingsNavigation } from "@/features/workspaces/components/workspace-settings-navigation";
import { SettingsNavigation } from "@/features/auth/pages/settings-page/settings-navigation";
import { SettingsSectionHeading } from "@/features/auth/pages/settings-page/settings-section";
import { AccountSettingsFlowSkeleton } from "@/features/auth/pages/settings-page/account-settings-flow-skeleton";
import { AppearanceCardSkeleton } from "@/features/auth/pages/settings-page/appearance-card-skeleton";
import { AccountAvatarCardSkeleton } from "@/features/auth/pages/settings-page/account-avatar-card-skeleton";
import { AccountDeletionCardSkeleton } from "@/features/auth/pages/settings-page/account-deletion-card-skeleton";
import { ConnectGithubCardSkeleton } from "@/features/git/components/connect-github-card-skeleton";
import { ApiKeysPanelSkeleton } from "@/features/api-keys/components/api-keys-panel-skeleton";
import { SSHKeysPanelSkeleton } from "@/features/ssh-keys/components/ssh-keys-panel-skeleton";
import { ConnectedAgentsPanelSkeleton } from "@/features/connected-agents/components/connected-agents-panel-skeleton";
import { ActiveSessionsPanelSkeleton } from "@/features/sessions/components/active-sessions-panel-skeleton";
import { NotificationsNavigation } from "@/features/notifications/components/notifications-navigation";
import {
  DEFAULT_SERVICE_TYPE,
  serviceTypeFromCreatePath,
} from "@/features/services/lib/create-context";
import { LogPanelSkeleton } from "@/features/logs/components/log-panel-skeleton";
import { DEFAULT_DATASTORE_LOG_RANGE } from "@/features/logs/lib/datastore-log-range";
import { parseDatastoreLogSearch } from "@/features/logs/lib/datastore-log-search";
import { isLiveTail, logRangeFromSearch } from "@/features/logs/lib/log-range";
import { CronRunsFrameSkeleton } from "@/features/services/components/cron-runs-frame";
import { AdminAppsPanelSkeleton } from "@/features/databases/components/admin-apps-panel-skeleton";
import { RecoveryPanelSkeleton } from "@/features/databases/components/recovery-panel-skeleton";
import { defaultPostgresDatabaseName } from "@/features/databases/lib/identifiers";
import { useOptionalDatabaseDetail } from "@/features/databases/lib/database-detail";
import { isFreeDatastorePlan } from "@/common/lib/datastore-plan";
import {
  useCachedDatabasePlans,
  useCachedKeyValuePlans,
} from "@/common/hooks/use-cached-datastore-plans";
import { FixedDiskNote } from "@/features/databases/components/fixed-disk-note";
import { planStorageFixed } from "@/features/databases/lib/storage";
import {
  isUpgradeClone,
  upgradeAvailable,
  upgradeRunning,
} from "@/features/databases/lib/version-upgrade";
import type { DatabaseDetailView } from "@/features/databases/types";
import {
  ObservabilityViewHeader,
  ViewActionButtons,
} from "@/features/logs/components/observability-view-header";
import {
  DATASTORE_LOG_ACTIONS_CLASS,
  LOG_ACTIONS_CLASS,
  LOG_FILTER_ACTIONS_CLASS,
  LOG_FILTER_BAR_CLASS,
  LOG_FILTERS_BUTTON_CLASS,
  LOG_ICON_BUTTON_CLASS,
  LOG_SEARCH_ALONE_CLASS,
  LOG_SELECT_WIDTH_CLASS,
} from "@/features/logs/components/log-toolbar-layout";
import { useOpenDocked } from "@/features/logs/hooks/use-open-docked";
import {
  ENV_CARD_ACTION_CLASS,
  ENV_CARD_DESCRIPTION_CLASS,
  ENV_CARD_HEADER_CLASS,
  EnvRowsSkeleton,
  EnvironmentCardsSkeleton,
} from "@/features/services/components/env-rows-skeleton";
import { EnvGroupsListSkeleton } from "@/features/services/components/env-groups-skeleton";
import { useCachedEnvironmentFrame } from "@/features/services/hooks/use-cached-environment-frame";
import { SourcePickerFrame } from "@/features/services/components/source-picker-frame";
import { serviceCreateSourceTabs } from "@/features/services/lib/source-tabs";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import { SERVICE_TAB_DESCRIPTION_CLASS } from "@/features/services/components/service-tab-description";
import type { ShellAccess } from "@/features/services/lib/ssh-remedy";
import { AgentEnvironmentCardSkeleton } from "@/features/agent-environment/components/agent-environment-card-skeleton";
import { AgentSecretsCardSkeleton } from "@/features/agent-environment/components/agent-secrets-card-skeleton";
import { AgentRepoEnvironmentsCardSkeleton } from "@/features/agent-environment/components/agent-repo-environments-card-skeleton";
import { AgentSkillsCardSkeleton } from "@/features/agent-environment/components/agent-skills-card-skeleton";
import { TeamPanelSkeleton } from "@/features/team/components/team-panel-skeleton";
import { BuildPipelineCardSkeleton } from "@/features/usage/components/build-pipeline-card-skeleton";
import { WorkspaceLoginRequirementCardSkeleton } from "@/features/workspaces/components/workspace-login-requirement-card-skeleton";
import { WorkspacePrivacyCardSkeleton } from "@/features/workspaces/components/workspace-privacy-card-skeleton";
import { OverlappingDeployPolicyCardSkeleton } from "@/features/workspaces/components/overlapping-deploy-policy-card-skeleton";
import { WorkspaceDetailsCardSkeleton } from "@/features/workspaces/components/workspace-details-card-skeleton";
import { DeleteWorkspaceCardSkeleton } from "@/features/workspaces/components/delete-workspace-card-skeleton";
import {
  useWorkspaceSettingsSkeletonSections,
  type WorkspaceSettingsPendingSections,
} from "@/features/workspaces/hooks/use-workspace-settings-skeleton-sections";
import { AgentModelCardSkeleton } from "@/features/usage/components/agent-model-card-skeleton";
import { BillingEmailCardSkeleton } from "@/features/usage/components/billing-email-card-skeleton";
import { BillingInfoCardSkeleton } from "@/features/usage/components/billing-info-card-skeleton";
import {
  CreditBalanceCardSkeleton,
  InvoiceHistoryCardSkeleton,
  IncludedUsageSkeleton,
  PaymentMethodCardSkeleton,
  PlanCardSkeleton,
} from "@/features/usage/components/billing-cards-skeleton";
import { WorkspaceNotificationsCardSkeleton } from "@/features/notifications/components/workspace-notifications-card-skeleton";
import { NotificationOverridesCardSkeleton } from "@/features/notifications/components/notification-overrides-card-skeleton";
import { RegistryCredentialsPanelSkeleton } from "@/features/registry-credentials/components/registry-credentials-panel-skeleton";
import { AuditLogPanelSkeleton } from "@/features/audit/components/audit-log-panel-skeleton";
import { DeploysListFrameSkeleton } from "@/features/deploys/components/deploys-list-frame";
import {
  EVENT_BODY_CELL,
  EVENT_FOOTER_CLASS,
  EVENT_ICON_CELL,
  EVENT_ROW_CLASS,
  EVENT_TIME_CELL,
  EVENT_TITLE_CELL,
  EVENT_TOOLBAR_CLASS,
} from "@/features/events/lib/event-row-layout";
import {
  DeployBackLinkSkeleton,
  DeployHeaderFrame,
  DeployLogToolbarSkeleton,
  DeployRollbackSectionSkeleton,
  DeployTimelineCardSkeleton,
} from "@/features/deploys/components/deploy-page-skeletons";
import {
  DEPLOY_BODY_CLASS,
  DEPLOY_PAGE_TOP_CLASS,
} from "@/features/deploys/components/deploy-page-layout";
import { deployLogTypes } from "@/features/deploys/lib/deploy-log-types";
import { CHART_FRAME_STYLE } from "@/features/metrics/components/chart-layout";
import { DATABASE_CHARTS } from "@/features/metrics/lib/database-charts";
import { FreeApplicationMetricsCard } from "@/features/metrics/components/free-application-metrics-card";
import { MonthToDateUsageSkeleton } from "@/features/metrics/components/month-to-date-usage";
import { showsRequestMetrics } from "@/features/metrics/lib/free-plan";
import {
  ComputePlanPickerSkeleton,
  ComputePlanSectionSkeleton,
} from "@/features/services/components/compute-plan-frames";
import {
  AutoscalingLoadingCard,
  DiskScalingNoticeSkeleton,
  ManualScalingSkeleton,
  ScalingRecentMetricsSkeleton,
} from "@/features/services/components/scaling-frames";
import {
  SettingsSectionSkeleton,
  type SettingsSkeletonService,
} from "@/features/services/components/service-settings-skeleton";
import { useServiceBase } from "@/features/services/lib/service-base";
import { useServer } from "@/features/services/hooks/use-server";
import { useFirstResource } from "@/features/projects/hooks/use-first-resource";
import {
  deriveServiceType,
  isCronType,
  isStaticSiteType,
  SECRET_FILES_DESCRIPTION,
  servesRequestLogs,
  supportsScalingType,
} from "@/features/services/lib/service-type";
import {
  logStreamPlan,
  serviceSettingsSections,
} from "@/features/services/lib/settings-sections";
import { useKnownWorkspacePlan } from "@/features/workspaces/hooks/use-known-workspace-plan";
import { FreePlanNote } from "@/common/components/free-plan-note";

/**
 * Route-pending frames for m79. Each exported component names one real page
 * geometry; sharing happens only below that level, through small primitives
 * such as cards and table rows. `data-skeleton-region` is deliberately part of
 * the DOM contract: focused tests and the slow-navigation sweep use it to prove
 * that a pending frame still reserves every always-present ready-state region.
 */

function PendingFrame({
  route,
  className,
  children,
}: {
  route: string;
  className?: string;
  children: React.ReactNode;
}) {
  return (
    <div
      aria-hidden="true"
      data-skeleton-frame="true"
      data-route-skeleton={route}
      className={cn(
        "group animate-pulse motion-reduce:animate-none",
        className,
      )}
    >
      {children}
    </div>
  );
}

/** A pending frame's named region, which the skeleton manifest lists. */
export function Region({
  name,
  className,
  children,
  ...rest
}: {
  name: string;
  className?: string;
  children: React.ReactNode;
} & Omit<React.ComponentProps<"div">, "className" | "children">) {
  return (
    <div data-skeleton-region={name} className={className} {...rest}>
      {children}
    </div>
  );
}

export function TableRowsSkeleton({
  rows = 3,
  columns = 4,
  rowClassName,
}: {
  rows?: number;
  columns?: number;
  rowClassName?: string;
}) {
  return (
    <div className="overflow-hidden rounded-md border">
      <div
        className={cn(
          "grid gap-4 border-b bg-muted/30 px-4 py-3",
          rowClassName,
        )}
        style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}
      >
        {Array.from({ length: columns }, (_, index) => (
          <Skeleton key={index} className="h-3 w-16 max-w-full" />
        ))}
      </div>
      {Array.from({ length: rows }, (_, row) => (
        <div
          key={row}
          className={cn(
            "grid min-h-14 items-center gap-4 border-b px-4 py-3 last:border-b-0",
            rowClassName,
          )}
          style={{ gridTemplateColumns: `repeat(${columns}, minmax(0, 1fr))` }}
        >
          {Array.from({ length: columns }, (_, column) => (
            <Skeleton
              key={column}
              className={
                column === 0 ? "h-4 w-28 max-w-full" : "h-4 w-16 max-w-full"
              }
            />
          ))}
        </div>
      ))}
    </div>
  );
}

function TableCardSkeleton({
  rows = 3,
  columns = 4,
  controls = false,
  description = false,
  action = true,
}: {
  rows?: number;
  columns?: number;
  controls?: boolean;
  description?: boolean;
  action?: boolean;
}) {
  return (
    <Card>
      <CardHeader className="space-y-3">
        <div className="flex items-start justify-between gap-3">
          <div className="space-y-2">
            <Skeleton className="h-5 w-40" />
            {description ? <Skeleton className="h-4 w-64 max-w-full" /> : null}
          </div>
          {action ? <Skeleton className="h-8 w-24" /> : null}
        </div>
        {controls ? (
          <div className="flex flex-col gap-2 sm:flex-row">
            <Skeleton className="h-9 min-w-0 flex-1" />
            <Skeleton className="h-9 w-full sm:w-44" />
          </div>
        ) : null}
      </CardHeader>
      <CardContent>
        <TableRowsSkeleton rows={rows} columns={columns} />
      </CardContent>
    </Card>
  );
}

function ResponsiveSectionNavigationSkeleton({ count }: { count: number }) {
  return (
    <Region
      name="section-navigation"
      className={SECTION_NAVIGATION_STICKY_CLASS}
    >
      <div className={SECTION_NAVIGATION_ITEMS_CLASS}>
        {/* A pill in the bar; in the rail a row as tall as a link's one line
            of text and its py-2 (36px, w3/104). */}
        {Array.from({ length: count }, (_, index) => (
          <Skeleton
            key={index}
            className="h-8 w-24 shrink-0 rounded-full max-lg:h-11 pointer-coarse:h-11 @4xl/page:h-9 @4xl/page:w-full @4xl/page:rounded-md"
          />
        ))}
      </div>
    </Region>
  );
}

function FormCardSkeleton({
  fields,
  tallField = false,
}: {
  fields: number;
  tallField?: boolean;
}) {
  return (
    <Card>
      <CardHeader className="space-y-2">
        <Skeleton className="h-6 w-52 max-w-full" />
        <Skeleton className="h-4 w-80 max-w-full" />
      </CardHeader>
      <CardContent className="space-y-6">
        <FieldRowsSkeleton rows={fields} />
        {tallField ? <Skeleton className="h-32 w-full" /> : null}
        <div className="flex justify-end gap-2 border-t pt-4">
          <Skeleton className="h-9 w-20" />
          <Skeleton className="h-9 w-24" />
        </div>
      </CardContent>
    </Card>
  );
}

/** A Blueprint is built from a repository: no image, no build source. */
const BLUEPRINT_SOURCE_TABS: readonly SourceTab[] = ["github", "git"];

function ToggleRowSkeleton() {
  return (
    <div className="flex items-start justify-between gap-4 rounded-md border p-3">
      <div className="flex-1 space-y-2">
        <Skeleton className="h-4 w-40" />
        <Skeleton className="h-4 w-4/5" />
      </div>
      <Skeleton className="h-6 w-11 shrink-0 rounded-full" />
    </div>
  );
}

/** The ready EventPicker, inert. Its count line is a text-sm paragraph, so the
 * bar reserves that 20px line box, not a 16px glyph height (w4/445). */
function WebhookEventPickerSkeleton() {
  return (
    <div className="space-y-2">
      <Skeleton data-event-count className="h-5 w-28" />
      <div className="overflow-hidden rounded-md border">
        <div className="space-y-2 border-b p-2">
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-7 w-32" />
        </div>
        <div className="h-72 space-y-2 p-3">
          {Array.from({ length: 8 }, (_, index) => (
            <div key={index} className="flex items-center gap-3">
              <Skeleton className="size-4 shrink-0" />
              <Skeleton className={index % 3 === 0 ? "h-4 w-40" : "h-4 w-56"} />
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}

function ReservedCardSkeleton({
  height,
  className,
}: {
  height?: number;
  className?: string;
}) {
  return (
    <Card className={className} style={height ? { height } : undefined}>
      <CardHeader>
        <Skeleton className="h-5 w-40" />
      </CardHeader>
      <CardContent className="min-h-0 flex-1">
        <Skeleton className="h-full min-h-10 w-full" />
      </CardContent>
    </Card>
  );
}

/**
 * The Overview body of a workspace with no resources: the getting-started card
 * (unless dismissed) and the empty state with its Create action. Shared by the
 * route's pending frame and the page's own first-load state.
 */
export function OverviewEmptySkeleton() {
  const { currentWorkspaceId } = useWorkspace();
  const { dismissed } = useGettingStartedDismissal(currentWorkspaceId);
  return (
    <>
      {dismissed ? null : (
        <Region
          name="getting-started"
          className="flex flex-col gap-4 rounded-xl border bg-card p-5"
        >
          <div className="flex flex-col gap-1">
            <Skeleton className="h-4 w-36" />
            <div className="flex h-5 items-center">
              <Skeleton className="h-3.5 w-48" />
            </div>
          </div>
          <div className="flex flex-col gap-2">
            {/* The GitHub item wraps to two lines below `sm` (en). */}
            <Skeleton className="h-5 w-72 max-w-full" />
            <Skeleton className="h-10 w-72 max-w-full sm:h-5" />
            <Skeleton className="h-5 w-72 max-w-full" />
          </div>
        </Region>
      )}
      <Region name="empty-state" className="flex flex-col items-center py-8">
        <div className="flex h-6 items-center">
          <Skeleton className="h-4 w-32" />
        </div>
        <div className="flex h-10 w-full items-center justify-center sm:h-5">
          <Skeleton className="h-9 w-96 max-w-full sm:h-3.5" />
        </div>
        <Skeleton className="mt-4 h-8 w-36" />
      </Region>
    </>
  );
}

/**
 * A resource list's selection toolbar (w4/m550): the count, the 192px Move
 * picker and Move. The count and Move are the ready toolbar's own words, laid
 * out invisibly, so it wraps where the toolbar does in every language. At
 * English widths, an environment section at 390px (358px wide) kept Move on
 * the first row in Spanish, Portuguese, Russian and German too, where the
 * ready toolbar wraps it and the table landed 52px lower (w1/m682).
 */
function SelectionToolbarSkeleton({
  touch = false,
  move = true,
}: {
  /** In a touch region (a project's environment card, w3/099): the picker
   *  and Move are 44px below 64rem or on a coarse pointer. */
  touch?: boolean;
  /** False where the list has no Move (a Blueprint's Resources, w3/m680):
   *  the count alone, on the toolbar's 32px row. */
  move?: boolean;
}) {
  const { t } = useTranslations();
  const touchHeight = touch ? TOUCH_TARGET_HEIGHT : undefined;
  return (
    <div
      data-skeleton-item="selection-toolbar"
      className="flex min-h-8 flex-wrap items-center gap-2"
    >
      <span className="relative text-sm">
        <ReservedText>{t("projects.selectedCount", { count: 0 })}</ReservedText>
      </span>
      {move ? (
        <ReservedButton variant="outline" size="sm" className={touchHeight}>
          <FolderInput aria-hidden="true" />
          {t("projects.moveSelected")}
        </ReservedButton>
      ) : null}
    </div>
  );
}

/**
 * Shared loading preview for Render's unified `ResourceTable` (`ServicesTable`,
 * w3/m721): checkbox, Type icon, Service Name, Status, Runtime pill, Region,
 * Updated, and Actions — one single-line row geometry shared across Overview,
 * project environments, and Blueprint Resources at 1440 and 390 px.
 */
function ResourceTablePreviewSkeleton({
  rows,
  touch = false,
}: {
  rows: number;
  touch?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead className="w-10">
            <Skeleton className="size-4 rounded-[4px]" />
          </TableHead>
          <ResourceColumnHeads touch={touch} />
          <TableHead className="w-0 text-right">
            <span className="sr-only">{t("projects.colActions")}</span>
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {Array.from({ length: rows }, (_, row) => (
          <TableRow key={row} data-skeleton-item="resource-row">
            <TableCell className="w-10">
              <Skeleton className="size-4 rounded-[4px]" />
            </TableCell>
            <TableCell className="w-8 pr-0">
              <Skeleton className="size-4 rounded-sm" />
            </TableCell>
            <TableCell>
              <Skeleton className="h-5 w-32 max-w-40" />
            </TableCell>
            <TableCell>
              <ReservedBadge variant="secondary">
                {t("services.statusRunning")}
              </ReservedBadge>
            </TableCell>
            <TableCell className="hidden md:table-cell">
              <Skeleton className="h-5 w-16 rounded-full" />
            </TableCell>
            <TableCell className="hidden lg:table-cell">
              <Skeleton className="h-4 w-16" />
            </TableCell>
            <TableCell className="hidden sm:table-cell">
              <Skeleton className="h-4 w-10" />
            </TableCell>
            <TableCell className="text-right">
              <Skeleton
                className={cn(
                  "ml-auto size-8 rounded-md",
                  touch && TOUCH_TARGET_SIZE,
                )}
              />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

/**
 * The Overview resource list at the size this workspace last had: one card per
 * project plus the "New project" card (98px; alone, the new-project card is
 * 86px), then, when there were ungrouped resources, the selection toolbar
 * and the unified `ResourceTable` preview (w3/m721).
 */
export function OverviewPopulatedSkeleton({
  projects,
  rows,
}: {
  projects: number;
  rows: number;
}) {
  return (
    <>
      <Region name="projects" className="space-y-3">
        <div className="flex h-5 items-center">
          <Skeleton className="h-3.5 w-20" />
        </div>
        <div className="grid grid-cols-1 gap-4 @xl:grid-cols-2 @4xl:grid-cols-3">
          {Array.from({ length: projects }, (_, index) => (
            <Skeleton
              key={index}
              data-skeleton-item="project-card"
              className="min-h-[98px] w-full rounded-xl"
            />
          ))}
          <Skeleton
            data-skeleton-item="new-project-card"
            className="min-h-[86px] w-full rounded-xl"
          />
        </div>
      </Region>
      {rows > 0 ? (
        <Region name="resources" className="space-y-3">
          <div className="flex h-5 items-center">
            <Skeleton className="h-3.5 w-36" />
          </div>
          <SelectionToolbarSkeleton />
          <ResourceTablePreviewSkeleton rows={rows} />
        </Region>
      ) : null}
    </>
  );
}

export function OverviewPageSkeleton() {
  const { t } = useTranslations();
  const { currentWorkspaceId } = useWorkspace();
  const shape = useOverviewShape(currentWorkspaceId);
  return (
    <PageFrame
      pending="overview"
      width="wide"
      header={
        <PageHeader
          title={t("projects.overviewTitle")}
          actions={
            <ReservedButton variant="default" size="sm">
              <Plus />
              {t("projects.newButton")}
            </ReservedButton>
          }
        />
      }
    >
      {shape.kind === "empty" ? (
        <OverviewEmptySkeleton />
      ) : (
        <OverviewPopulatedSkeleton
          projects={shape.projects}
          rows={shape.rows}
        />
      )}
    </PageFrame>
  );
}

/**
 * The Billing page's pending frame (w4/707): each region down to Charges keeps
 * its ready card's structure and height for the current month at every width,
 * read from the workspace the shell already holds. Invoice history keeps its
 * ready table's header and row geometry for three invoices (w6/m625).
 */
export function BillingPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="billing"
      header={
        <PageHeader
          title={t("usage.pageTitle")}
          description={t("usage.pageSubtitle")}
          actions={<Skeleton className="h-8 w-44" />}
        />
      }
      navigation={<UsageNavigation />}
    >
      <Region name="plan">
        <PlanCardSkeleton />
      </Region>
      <Region name="payment-method">
        <PaymentMethodCardSkeleton />
      </Region>
      <Region name="billing-email">
        <BillingEmailCardSkeleton />
      </Region>
      <Region name="billing-info">
        <BillingInfoCardSkeleton />
      </Region>
      <Region name="included-usage" className="space-y-6">
        <IncludedUsageSkeleton />
      </Region>
      {/* The charge tree's categories and lines are the month's data: a
          fixed frame, whose height the ready card does not keep. */}
      <Region name="charges">
        <CardSkeleton rows={7} />
      </Region>
      <Region name="agent-model">
        <AgentModelCardSkeleton />
      </Region>
      <Region name="credit-balance">
        <CreditBalanceCardSkeleton />
      </Region>
      <Region name="invoice-history">
        <InvoiceHistoryCardSkeleton />
      </Region>
    </PageFrame>
  );
}

export function NotificationsPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="notifications"
      header={
        <PageHeader
          title={t("notifications.title")}
          description={t("notifications.pageDescription")}
        />
      }
      navigation={<NotificationsNavigation />}
    >
      <Region name="email-notifications">
        <EmailNotificationsCardSkeleton />
      </Region>
      <Region name="push-notifications">
        <PushNotificationsCardSkeleton />
      </Region>
      <Region name="web-push">
        <WebPushCardSkeleton />
      </Region>
    </PageFrame>
  );
}

/** A ready switch row: label and hint beside the switch, in the row's frame. */
function SwitchRowSkeleton({ label, hint }: { label: string; hint: string }) {
  return (
    <div className="flex items-center justify-between rounded-md border p-3">
      <div className="space-y-0.5 pr-4">
        <ReservedLabel>{label}</ReservedLabel>
        <ReservedHelp>{hint}</ReservedHelp>
      </div>
      <Skeleton className="h-5 w-9 shrink-0 rounded-full" />
    </div>
  );
}

const EMAIL_NOTIFICATION_ROWS = [
  ["notifications.deployFailed", "notifications.deployFailedHint"],
] as const;

/** Mirrors `NotificationSettingsPanel`: the one deploy-email switch row. */
function EmailNotificationsCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="relative w-fit">
          <ReservedText>{t("notifications.emailTitle")}</ReservedText>
        </CardTitle>
        <CardDescription className="relative">
          <ReservedText>{t("notifications.description")}</ReservedText>
        </CardDescription>
      </CardHeader>
      <CardContent>
        <div className="space-y-3">
          {EMAIL_NOTIFICATION_ROWS.map(([label, hint]) => (
            <SwitchRowSkeleton key={label} label={t(label)} hint={t(hint)} />
          ))}
        </div>
      </CardContent>
    </Card>
  );
}

/** A ready push fieldset's legend (a 20px `text-sm font-medium` line). */
function ReservedLegend({ children }: { children: React.ReactNode }) {
  return (
    <legend className="relative text-sm font-medium">
      <ReservedText>{children}</ReservedText>
    </legend>
  );
}

/** A ready schedule or overrides fieldset's legend and hint, one block. */
function PushFieldsetHeading({ title, hint }: { title: string; hint: string }) {
  return (
    <div>
      <ReservedLegend>{title}</ReservedLegend>
      <ReservedHelp>{hint}</ReservedHelp>
    </div>
  );
}

const PUSH_FIELD_LABELS = [
  "notifications.pushMinimumUrgency",
  "notifications.pushTimezone",
  "notifications.pushMaxDeferral",
] as const;

const PUSH_SCHEDULE_EDITORS = [
  ["notifications.pushWorkingHours", "notifications.pushWorkingHoursHint"],
  ["notifications.pushQuietHours", "notifications.pushQuietHoursHint"],
] as const;

/**
 * Events bex-api publishes as `sent: false` (its `unsentPushEvents`, w4/349):
 * the ready option carries a "not sent yet" line under the name. A copy of
 * server data the pending frame cannot fetch: when bex-api starts sending one,
 * drop it here or that row stays 16px taller than the ready option.
 */
const UNSENT_PUSH_EVENTS = new Set<PushNotificationEvent>([
  PushNotificationEvent.AgentNeedsDecision,
]);

/**
 * Mirrors `PushNotificationSettingsPanel`'s form, which is the same height
 * whether push is on or off (off disables the controls, it does not hide
 * them): the enable row, one option per selectable event in two columns, the
 * urgency/time-zone/deferral fields, the working- and quiet-hours editors
 * with no ranges, the overrides editor's add select and Save. The optional
 * banners (unavailable, dropped selections, validation) stay out.
 */
function PushNotificationsCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <div className="flex items-center gap-2">
          <CardTitle className="relative w-fit">
            <ReservedText>{t("notifications.pushTitle")}</ReservedText>
          </CardTitle>
          <span className="relative rounded-full px-2 py-0.5 text-xs font-medium">
            <ReservedText>{t("notifications.bexExtension")}</ReservedText>
          </span>
        </div>
        <CardDescription className="relative">
          <ReservedText>{t("notifications.pushDescription")}</ReservedText>
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        <SwitchRowSkeleton
          label={t("notifications.pushEnabled")}
          hint={t("notifications.pushEnabledHint")}
        />
        <fieldset className="space-y-2">
          <ReservedLegend>{t("notifications.pushEvents")}</ReservedLegend>
          <ReservedHelp>{t("notifications.pushEventsHint")}</ReservedHelp>
          <div className="grid grid-cols-1 gap-2 sm:grid-cols-2">
            {pushEvents.map((event) => (
              <div
                key={event}
                data-push-event-skeleton
                className="flex items-start gap-2 rounded-md border p-2 text-sm"
              >
                <Skeleton className="mt-0.5 size-4 shrink-0 rounded-[4px]" />
                <span className="min-w-0 flex-1">
                  <span className="relative flex flex-wrap items-baseline justify-between gap-x-2">
                    <span className="invisible">{t(pushEventKeys[event])}</span>
                    <span className="invisible text-xs">
                      {t("notifications.pushUrgencyImportant")}
                    </span>
                    <Skeleton className="absolute inset-0" />
                  </span>
                  {UNSENT_PUSH_EVENTS.has(event) ? (
                    <span className="relative block text-xs">
                      <ReservedText>
                        {t("notifications.pushEventNotSentYet")}
                      </ReservedText>
                    </span>
                  ) : null}
                </span>
              </div>
            ))}
          </div>
        </fieldset>
        <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
          {PUSH_FIELD_LABELS.map((label) => (
            <div key={label} className="space-y-2">
              <ReservedLabel>{t(label)}</ReservedLabel>
              <Skeleton className="h-9 w-full" />
            </div>
          ))}
        </div>
        {PUSH_SCHEDULE_EDITORS.map(([title, hint]) => (
          <fieldset key={title} className="space-y-3">
            <PushFieldsetHeading title={t(title)} hint={t(hint)} />
            <div>
              <ReservedButton variant="outline" size="sm">
                <Plus /> {t("notifications.pushAddRange")}
              </ReservedButton>
            </div>
          </fieldset>
        ))}
        <fieldset className="space-y-3">
          <PushFieldsetHeading
            title={t("notifications.pushOverrides")}
            hint={t("notifications.pushOverridesHint")}
          />
          <Skeleton className="h-9 w-full" />
        </fieldset>
        <div className="flex items-center justify-end gap-3">
          <ReservedButton variant="default">
            {t("notifications.pushSave")}
          </ReservedButton>
        </div>
      </CardContent>
    </Card>
  );
}

/** Mirrors `WebPushSettingsPanel` in its usual state: the status line beside
 *  the Enable button. */
function WebPushCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="relative w-fit">
          <ReservedText>{t("notifications.webPushTitle")}</ReservedText>
        </CardTitle>
        <CardDescription className="relative">
          <ReservedText>{t("notifications.webPushDescription")}</ReservedText>
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-3">
        <div className="flex items-center justify-between gap-3">
          <div className="relative text-sm">
            <ReservedText>{t("notifications.webPushOff")}</ReservedText>
          </div>
          <ReservedButton variant="default">
            <Bell className="size-4" />
            {t("notifications.webPushEnable")}
          </ReservedButton>
        </div>
      </CardContent>
    </Card>
  );
}

export function BlueprintsListPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="blueprints-list"
      header={
        <PageHeader
          title={t("blueprints.pageTitle")}
          actions={
            <ReservedButton variant="default" size="sm">
              <Plus />
              {t("blueprints.createButton")}
            </ReservedButton>
          }
        />
      }
    >
      <Region name="blueprints-table">
        <BlueprintsTableSkeleton />
      </Region>
    </PageFrame>
  );
}

export function BlueprintsTableSkeleton() {
  return <TableCardSkeleton rows={3} columns={5} action={false} />;
}

/**
 * The Blueprint layout's header row, ready and pending alike (w3/m680):
 * Manual sync under the name on a phone and beside it from sm, where the name
 * truncates. A wrapping row's height followed the name's length, which the
 * frame cannot know before the Blueprint is read.
 */
export const BLUEPRINT_HEADER_ROW =
  "flex flex-col items-start gap-3 border-b px-4 py-4 sm:flex-row sm:items-center sm:justify-between sm:px-6";

/**
 * A Blueprint layout's header while its Blueprint loads (w3/m677): the name
 * and status, then Manual sync's reserved box, at the ready header's sizes.
 */
export function BlueprintHeaderSkeleton() {
  const { t } = useTranslations();
  return (
    <div
      data-skeleton-region="resource-header"
      className={BLUEPRINT_HEADER_ROW}
    >
      <div
        data-skeleton-region="resource-title"
        className="flex min-w-0 max-w-full items-center gap-2"
      >
        {/* The h1's text-xl line box is 28px (w4/m209); the status badge is
            22px. */}
        <Skeleton className="h-7 w-48" />
        <Skeleton className="h-[22px] w-16" />
      </div>
      <div
        data-skeleton-region="resource-actions"
        // The ready header's action container's classes.
        className="flex shrink-0 items-center gap-2"
      >
        <ReservedButton variant="default" size="sm">
          {t("blueprints.syncButton")}
          <RefreshCw aria-hidden="true" />
        </ReservedButton>
      </div>
    </div>
  );
}

/**
 * One sync card's placeholder, in the ready card's own boxes (w3/m678,
 * blueprint-sync-card.tsx): the 18px state icon, the commit line and View
 * details (20px each) beside the start time on a wide page, the time under
 * them on a narrow one.
 */
function BlueprintSyncCardSkeleton({ details = true }: { details?: boolean }) {
  return (
    <div className="flex items-start gap-3 rounded-lg border bg-card px-4 py-3">
      <span className="flex h-5 items-center">
        <Skeleton className="size-[18px] rounded-full" />
      </span>
      <div className="flex min-w-0 flex-1 flex-col gap-2 md:flex-row md:items-center md:justify-between md:gap-4">
        <div className="min-w-0 space-y-1">
          <div className="flex h-5 items-center leading-5">
            <Skeleton className="h-4 w-64 max-w-full" />
          </div>
          {details ? (
            <div className="flex h-5 items-center leading-5">
              <Skeleton className="h-4 w-20" />
            </div>
          ) : null}
        </div>
        <div className="flex min-h-[22px] shrink-0 items-center gap-3">
          <span className="flex h-5 items-center leading-5">
            <Skeleton className="h-4 w-16" />
          </span>
        </div>
      </div>
    </div>
  );
}

/** Three sync cards, Syncs' list while its first page loads. */
function BlueprintSyncCardList() {
  return [0, 1, 2].map((i) => <BlueprintSyncCardSkeleton key={i} />);
}

/**
 * Syncs' list while its first page loads (w3/m678), inside its ready page.
 */
export function BlueprintSyncCardsSkeleton() {
  return (
    <div
      aria-hidden="true"
      data-skeleton-region="sync-history-rows"
      className="space-y-3 animate-pulse motion-reduce:animate-none"
    >
      <BlueprintSyncCardList />
    </div>
  );
}

/** Before the Blueprint is read: its services in one table of three rows. */
const UNREAD_BLUEPRINT_RESOURCES: BlueprintResourcesShape = {
  resources: 3,
  buildSources: 0,
  envGroups: 0,
};

/**
 * A Blueprint's Resources page while it loads (w3/m680): the tables that
 * Blueprint has, each with its rows, from the Blueprint the layout already
 * holds (`tables`, or the open page's on a page switch); before the Blueprint
 * is read, one resource table of three rows.
 */
export function BlueprintResourcesSkeleton({
  tables,
}: {
  tables?: BlueprintResourceTables;
}) {
  const detail = useOptionalBlueprintDetail();
  const known =
    tables ??
    (detail ? blueprintResourceTables(detail.blueprint.resources) : null);
  return (
    <PendingFrame route="blueprint-resources">
      <BlueprintResourcesFrame
        shape={
          known ? blueprintResourcesShape(known) : UNREAD_BLUEPRINT_RESOURCES
        }
      />
    </PendingFrame>
  );
}

/**
 * The Resources page's frame for `shape`, the route's pending frame and the
 * page's own while its reads answer: each table the page will draw, in its
 * order and with its rows, or Render's empty card.
 */
export function BlueprintResourcesFrame({
  shape,
}: {
  shape: BlueprintResourcesShape;
}) {
  const { t } = useTranslations();
  if (shape.resources + shape.buildSources + shape.envGroups === 0) {
    return (
      <Region name="resources" aria-hidden="true">
        <Card>
          <CardContent className="text-sm">
            <span className="relative">
              <ReservedText>{t("blueprints.resourcesEmpty")}</ReservedText>
            </span>
          </CardContent>
        </Card>
      </Region>
    );
  }
  return (
    <Region name="resources" className="space-y-8">
      {shape.resources > 0 ? (
        <BlueprintResourceTableFrame rows={shape.resources} />
      ) : null}
      {shape.buildSources > 0 ? (
        <BlueprintBuildSourcesFrame rows={shape.buildSources} />
      ) : null}
      {shape.envGroups > 0 ? (
        <BlueprintEnvGroupsFrame rows={shape.envGroups} />
      ) : null}
    </Region>
  );
}

/**
 * The resource table of a Blueprint's services and datastores while it loads
 * (w3/m680, w3/m721): the selection toolbar's count (no Move), then the
 * unified `ResourceTable` preview (Type icon, Service Name, Status, Runtime
 * pill, Region, Updated, Actions).
 */
export function BlueprintResourceTableFrame({ rows }: { rows: number }) {
  return (
    <Region name="resource-table" aria-hidden="true" className="space-y-3">
      <SelectionToolbarSkeleton move={false} />
      <ResourceTablePreviewSkeleton rows={rows} />
    </Region>
  );
}

/**
 * A Blueprint's Build Sources table while it loads (w3/m680, w3/142): its four
 * columns, one collapsible project row and the build sources' rows under it.
 */
export function BlueprintBuildSourcesFrame({ rows }: { rows: number }) {
  const { t } = useTranslations();
  return (
    <Region name="build-sources" aria-hidden="true">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t("blueprints.colBuildSourceName")}</TableHead>
            <TableHead>{t("blueprints.colBuildSourceLatestBuild")}</TableHead>
            <TableHead className="hidden md:table-cell">
              {t("buildSources.colSource")}
            </TableHead>
            <TableHead className="hidden sm:table-cell">
              {t("buildSources.colUpdated")}
            </TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          <TableRow>
            <TableCell colSpan={4}>
              <span className="flex h-5 items-center gap-2">
                <Skeleton className="size-4" />
                <Skeleton className="size-4" />
                <Skeleton className="h-4 w-24" />
              </span>
            </TableCell>
          </TableRow>
          {Array.from({ length: rows }, (_, row) => (
            <TableRow key={row}>
              <TableCell className="pl-8">
                <span className="flex min-h-[22px] items-center gap-2">
                  <Skeleton className="size-4" />
                  <Skeleton className="h-4 w-32" />
                </span>
              </TableCell>
              <TableCell>
                <span className="flex min-h-[22px] items-center gap-1.5">
                  <Skeleton className="size-4 rounded-full" />
                  <Skeleton className="h-4 w-28" />
                </span>
              </TableCell>
              <TableCell className="hidden md:table-cell">
                <Skeleton className="h-4 w-40" />
              </TableCell>
              <TableCell className="hidden sm:table-cell">
                <Skeleton className="h-4 w-10" />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </Region>
  );
}

/** A Blueprint's Environment Groups table while it loads (w3/m680). */
export function BlueprintEnvGroupsFrame({ rows }: { rows: number }) {
  return (
    <Region name="env-groups" aria-hidden="true">
      <Table>
        <EnvGroupsTableHeader />
        <EnvGroupsTableRowsSkeleton rows={rows} />
      </Table>
    </Region>
  );
}

/**
 * A Blueprint's Syncs page while it loads (w3/m678): its sync cards. The
 * heading is the layout's.
 */
export function BlueprintSyncsSkeleton() {
  return (
    <PendingFrame route="blueprint-syncs" className="space-y-6">
      <Region name="sync-history" className="space-y-3">
        <BlueprintSyncCardList />
      </Region>
    </PendingFrame>
  );
}

/**
 * A sync's page while it loads (w3/m678, blueprint-sync-page.tsx): its
 * heading's 28px line, its card without View details, and the card of its
 * actions with two rows.
 */
export function BlueprintSyncPageSkeleton() {
  return (
    <PendingFrame route="blueprint-sync" className="space-y-6">
      <Region name="sync-heading">
        <span className="flex h-7 items-center">
          <Skeleton className="h-5 w-36" />
        </span>
      </Region>
      <Region name="sync-card">
        <BlueprintSyncCardSkeleton details={false} />
      </Region>
      <Region name="sync-actions">
        <Card>
          <CardContent className="space-y-3">
            {[0, 1].map((i) => (
              <span key={i} className="flex h-5 items-center gap-3">
                <Skeleton className="size-4 rounded-full" />
                <Skeleton className="h-4 w-48 max-w-full" />
              </span>
            ))}
          </CardContent>
        </Card>
      </Region>
    </PendingFrame>
  );
}

// The Details card's labels, in its order (w3/m679): bex's read-only facts
// under Render's Settings card.
const BLUEPRINT_DETAILS_FIELDS = [
  "blueprints.metaRepo",
  "blueprints.metaCreated",
  "blueprints.metaUpdated",
] as const;

/**
 * A Blueprint's Settings page while it loads (w3/m679): Render's Settings
 * card, which heads the page, with its four rows (Auto Sync a select), the
 * Details card, the manifest's eight lines, the Validate card and Disconnect
 * Blueprint.
 */
export function BlueprintSettingsSkeleton() {
  const { t } = useTranslations();
  return (
    <PendingFrame route="blueprint-settings" className="space-y-6">
      <Region name="settings">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">
              {t("blueprints.navSettings")}
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-6">
            <EditableFieldRowPreview
              label={t("blueprints.createNameLabel")}
              hint={t("blueprints.settingsNameHint")}
            />
            <EditableFieldRowPreview
              label={t("blueprints.settingsAutoSync")}
              hint={t("blueprints.settingsAutoSyncHint")}
              select={{ narrowLines: 1 }}
            />
            <EditableFieldRowPreview
              label={t("blueprints.settingsBranch")}
              hint={t("blueprints.settingsBranchHint")}
            />
            <EditableFieldRowPreview
              label={t("blueprints.settingsPath")}
              hint={t("blueprints.settingsPathHint")}
            />
          </CardContent>
        </Card>
      </Region>
      <Region name="details">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">
              {t("blueprints.detailsTitle")}
            </CardTitle>
          </CardHeader>
          <CardContent>
            <dl className="grid grid-cols-2 gap-x-6 gap-y-3 text-sm sm:grid-cols-3">
              {BLUEPRINT_DETAILS_FIELDS.map((labelKey, index) => (
                <div
                  key={labelKey}
                  className={cn(
                    index === 0 && "col-span-2 min-w-0 sm:col-span-1",
                  )}
                >
                  <dt className="text-muted-foreground">{t(labelKey)}</dt>
                  <dd className="flex h-5 items-center">
                    <Skeleton className="h-4 w-24 max-w-full" />
                  </dd>
                </div>
              ))}
            </dl>
          </CardContent>
        </Card>
      </Region>
      <Region name="manifest">
        <Card>
          <CardHeader>
            <CardTitle className="text-base">
              {t("blueprints.manifestTitle")}
            </CardTitle>
          </CardHeader>
          <CardContent>
            {/* The pre's p-4 and its text-xs leading-relaxed lines. */}
            <div className="rounded-md bg-muted p-4 text-xs leading-relaxed">
              {Array.from({ length: 8 }, (_, line) => (
                <span key={line} className="flex h-[1.625em] items-center">
                  <Skeleton
                    className={cn(
                      "h-3",
                      line % 3 === 0
                        ? "w-40"
                        : line % 3 === 1
                          ? "w-56"
                          : "w-32",
                    )}
                  />
                </span>
              ))}
            </div>
          </CardContent>
        </Card>
      </Region>
      <Region name="validation">
        <Card>
          <CardHeader className="flex flex-row items-center justify-between pb-2">
            <CardTitle className="text-base">
              {t("blueprints.validateTitle")}
            </CardTitle>
            <ReservedButton variant="outline" size="sm">
              {t("blueprints.validateRun")}
            </ReservedButton>
          </CardHeader>
        </Card>
      </Region>
      <Region name="disconnect">
        <ReservedButton variant="destructive">
          {t("blueprints.disconnectButton")}
        </ReservedButton>
      </Region>
    </PendingFrame>
  );
}

export function BlueprintCreatePageSkeleton({
  linkedRepo,
  path,
}: {
  /** A deploy link opens the form on this public repo, its file under review. */
  linkedRepo?: string;
  path?: string;
}) {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="blueprint-create"
      width="standard"
      header={
        <PageHeader
          title={t("blueprints.createTitle")}
          description={t("blueprints.createDescription")}
        />
      }
      footer={
        <Region name="actions">
          <CreateActionBarSkeleton
            submitLabel={t("blueprints.createAction")}
            cancelLabel={t("blueprints.createCancel")}
            blocked={t(
              linkedRepo
                ? "blueprints.createBlockedReviewing"
                : "blueprints.createBlockedSource",
            )}
          />
        </Region>
      }
    >
      <Region name="blueprint-form" className="space-y-8">
        <Region name="source-picker">
          <CreateFieldSkeleton label={t("blueprints.createSourceTitle")}>
            <SourcePickerFrame
              tabs={BLUEPRINT_SOURCE_TABS}
              gitUrl={linkedRepo}
            />
          </CreateFieldSkeleton>
        </Region>
        <Region name="settings" className="space-y-8">
          <CreateFieldSkeleton
            label={t("blueprints.createNameLabel")}
            description={t("blueprints.createNameDescription")}
          />
          <CreateFieldSkeleton
            label={t("blueprints.createBranchLabel")}
            description={t("blueprints.createBranchHint")}
          />
          <CreateFieldSkeleton
            label={t("blueprints.createPathLabel")}
            description={t("blueprints.createPathHint")}
          />
        </Region>
        <Region
          name="preview"
          className="space-y-4 rounded-lg border p-4 sm:p-6"
        >
          <p className="relative w-fit text-base font-semibold">
            <ReservedText>{t("blueprints.previewTitle")}</ReservedText>
          </p>
          {linkedRepo ? (
            <BlueprintPreviewLoading path={path} />
          ) : (
            <p className="relative text-sm">
              <ReservedText>{t("blueprints.previewSelectSource")}</ReservedText>
            </p>
          )}
        </Region>
      </Region>
    </PageFrame>
  );
}

/**
 * The Create Blueprint page's frame (w3/m681): its title, which reads the
 * environment the page came from once the navigation's state can be read,
 * then the page's own three steps with the first one generating, as the page
 * draws them until `generateBlueprint` answers.
 */
export function BlueprintGeneratePageSkeleton() {
  const { t } = useTranslations();
  const handed = useHandedBlueprintExport();
  return <BlueprintGenerateFrame title={generateBlueprintTitle(t, handed)} />;
}

export function BlueprintGenerateFrame({ title }: { title: string }) {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="blueprint-generate"
      width="standard"
      header={<PageHeader title={title} />}
    >
      <GenerateBlueprintSteps
        pending
        exportBody={<GeneratingBox />}
        exportActions={
          <div className="flex flex-wrap gap-2">
            <ReservedButton variant="default" size="sm">
              <Download />
              {t("blueprints.generateDownload")}
            </ReservedButton>
            <ReservedButton variant="outline" size="sm">
              <Copy />
              {t("blueprints.generateCopy")}
            </ReservedButton>
          </div>
        }
        connectAction={
          <ReservedButton variant="default" size="sm">
            {t("blueprints.generateConnect")}
            <ExternalLink />
          </ReservedButton>
        }
      />
    </PageFrame>
  );
}

export function EnvGroupsListPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="env-groups-list"
      header={
        <PageHeader
          title={t("envGroups.pageTitle")}
          description={t("envGroups.pageDescription")}
          actions={
            <ReservedButton variant="default" size="sm">
              <Plus />
              {t("envGroups.newButton")}
            </ReservedButton>
          }
        />
      }
    >
      <EnvGroupsContentSkeleton />
    </PageFrame>
  );
}

export function EnvGroupsContentSkeleton() {
  return (
    <div className="space-y-4">
      <Region name="search">
        <Skeleton className="h-9 w-full max-w-md" />
      </Region>
      <Region name="env-groups-table">
        {/* The ready table's own columns and scroll container (w4/m220). */}
        <div className="rounded-md border">
          <Table>
            <EnvGroupsTableHeader />
            <EnvGroupsTableRowsSkeleton rows={3} />
          </Table>
        </div>
      </Region>
    </div>
  );
}

/** The Environment Groups table's rows (`EnvGroupsTable`), each as tall as
 *  its ready row: the name's 20px line over its 16px id line, then four
 *  one-line cells. */
function EnvGroupsTableRowsSkeleton({ rows }: { rows: number }) {
  return (
    <TableBody>
      {Array.from({ length: rows }, (_, row) => (
        <TableRow key={row}>
          <TableCell className="min-w-48">
            <Skeleton className="h-5 w-32" />
            <Skeleton className="h-4 w-48" />
          </TableCell>
          <TableCell className="min-w-40">
            <Skeleton className="h-5 w-24" />
          </TableCell>
          <TableCell>
            <Skeleton className="ml-auto h-5 w-4" />
          </TableCell>
          <TableCell>
            <Skeleton className="ml-auto h-5 w-4" />
          </TableCell>
          <TableCell className="whitespace-nowrap">
            <Skeleton className="ml-auto h-5 w-28" />
          </TableCell>
        </TableRow>
      ))}
    </TableBody>
  );
}

const ENV_GROUP_METADATA_LABELS = [
  "envGroups.ownerLabel",
  "envGroups.environmentLabel",
  "envGroups.createdAtLabel",
  "envGroups.updatedAtLabel",
] as const;

export function EnvGroupDetailContentSkeleton({
  linkedServices,
}: {
  /** How many services the group links, when the browser already knows
   *  (w1/214); one representative row otherwise. */
  linkedServices?: number;
}) {
  const { t } = useTranslations();
  const { canCreate } = useCapabilities();
  return (
    <PendingFrame route="env-group-detail" className="space-y-6">
      {/* Ready Group Metadata: one row of four fields at `sm+`, stacked below. */}
      <Region name="metadata">
        <Card>
          <CardHeader>
            <CardTitle className="relative w-fit">
              <ReservedText>{t("envGroups.metadataTitle")}</ReservedText>
            </CardTitle>
          </CardHeader>
          <CardContent>
            <dl className="grid gap-3 text-sm sm:grid-cols-4">
              {ENV_GROUP_METADATA_LABELS.map((labelKey) => (
                <div key={labelKey} className="min-w-0">
                  <dt className="text-muted-foreground relative w-fit max-w-full text-xs font-medium">
                    <ReservedText>{t(labelKey)}</ReservedText>
                  </dt>
                  <dd className="flex h-4 items-center font-mono text-xs">
                    <Skeleton className="h-3 w-24 max-w-full" />
                  </dd>
                </div>
              ))}
            </dl>
          </CardContent>
        </Card>
      </Region>

      {/* Ready Environment Variables card: Export + Edit actions and one row. */}
      <Region name="environment-editor">
        <Card>
          <CardHeader className={ENV_CARD_HEADER_CLASS}>
            <div>
              <CardTitle className="relative w-fit max-w-full">
                <ReservedText>{t("envGroups.varsTitle")}</ReservedText>
              </CardTitle>
              <CardDescription
                className={cn(ENV_CARD_DESCRIPTION_CLASS, "relative w-fit")}
              >
                <ReservedText>{t("envGroups.varsDescription")}</ReservedText>
              </CardDescription>
            </div>
            <CardAction className={ENV_CARD_ACTION_CLASS}>
              <div className="flex flex-wrap gap-2 @2xl/page:justify-end">
                <ReservedButton variant="outline" size="sm">
                  <Download />
                  {t("services.envExport")}
                  <ChevronDown />
                </ReservedButton>
                <ReservedButton variant="outline" size="sm">
                  <Pencil />
                  {t("services.environmentEdit")}
                </ReservedButton>
              </div>
            </CardAction>
          </CardHeader>
          <CardContent>
            <EnvRowsSkeleton rows={1} />
          </CardContent>
        </Card>
      </Region>

      {/* Ready Secret Files card: empty-state footprint (common case; an
          editable empty card starts directly in edit mode with Add secret
          file and Upload files in the header, w35/006). */}
      <Region name="secret-files">
        <Card>
          <CardHeader className={ENV_CARD_HEADER_CLASS}>
            <div>
              <CardTitle className="relative w-fit max-w-full">
                <ReservedText>{t("envGroups.filesTitle")}</ReservedText>
              </CardTitle>
              <CardDescription
                className={cn(ENV_CARD_DESCRIPTION_CLASS, "relative w-fit")}
              >
                <ReservedText>{t("envGroups.filesDescription")}</ReservedText>
              </CardDescription>
            </div>
            {canCreate ? (
              <CardAction className={ENV_CARD_ACTION_CLASS}>
                <div className="flex flex-wrap gap-2 @2xl/page:justify-end">
                  <ReservedButton variant="outline" size="sm">
                    <FilePlus2 /> {t("services.secretFileAdd")}
                  </ReservedButton>
                  <ReservedButton variant="outline" size="sm">
                    <FileUp /> {t("services.secretFileUpload")}
                  </ReservedButton>
                </div>
              </CardAction>
            ) : null}
          </CardHeader>
          <CardContent>
            <div className="py-6 text-center">
              <p className="relative mx-auto w-fit max-w-full font-medium">
                <ReservedText>{t("envGroups.filesEmptyTitle")}</ReservedText>
              </p>
              <p className="text-muted-foreground relative mx-auto mt-1 w-fit max-w-full text-sm text-pretty max-md:text-base">
                <ReservedText>{t("envGroups.filesEmptyBody")}</ReservedText>
              </p>
            </div>
          </CardContent>
        </Card>
      </Region>

      {/* Ready Linked Services card: description, picker + Link Service, then
          the group's linked rows, or the empty state's box when it links
          none (w1/214). */}
      <Region name="linked-services">
        <Card>
          <CardHeader>
            <CardTitle className="relative w-fit max-w-full">
              <ReservedText>{t("envGroups.servicesTitle")}</ReservedText>
            </CardTitle>
            <CardDescription className="relative">
              <ReservedText>{t("envGroups.servicesDescription")}</ReservedText>
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="flex flex-wrap items-center gap-2">
              <span className="relative inline-flex h-9 min-w-56 items-center justify-between gap-2 rounded-md border px-3 py-2 text-sm whitespace-nowrap">
                <ReservedText>{t("envGroups.selectService")}</ReservedText>
                <ChevronDown className="invisible size-4 shrink-0" />
              </span>
              <ReservedButton variant="default" size="sm">
                {t("envGroups.linkButton")}
              </ReservedButton>
            </div>
            {linkedServices === 0 ? (
              <div className="flex items-center gap-3 rounded-md border border-dashed p-4 text-sm">
                <Skeleton className="size-5 shrink-0" />
                <span className="relative min-w-0">
                  <ReservedText>{t("envGroups.noLinkedServices")}</ReservedText>
                </span>
              </div>
            ) : (
              <LinkedServiceRowsSkeleton count={linkedServices ?? 1} />
            )}
          </CardContent>
        </Card>
      </Region>

      {/* Ready footer buttons below Linked Services: Delete Env Group and
          Clone Env Group (w35/007). */}
      <Region name="footer-actions">
        <div className="flex flex-wrap items-center gap-3">
          <ReservedButton variant="destructive">
            <Trash2 />
            {t("envGroups.deleteConfirm")}
          </ReservedButton>
          <ReservedButton variant="outline">
            <Copy />
            {t("envGroups.cloneEnvGroupButton")}
          </ReservedButton>
        </div>
      </Region>
    </PendingFrame>
  );
}

/** Integrations › Observability's pending frame: its heading and the Log Streams card. */
export function ObservabilityPageSkeleton() {
  return (
    <PageFrame pending="observability" header={<ObservabilityPageHeader />}>
      <Region name="metrics-stream">
        <CardSkeleton rows={3} />
      </Region>
      <Region name="log-streams">
        <CardSkeleton rows={6} />
      </Region>
    </PageFrame>
  );
}

export function WebhooksListPageSkeleton() {
  return (
    <PageFrame pending="webhooks-list" header={<WebhooksPageHeader pending />}>
      <Region name="webhooks-card">
        <WebhooksCardPreview />
      </Region>
    </PageFrame>
  );
}

/**
 * The ready WebhooksPanel's own card body, inert: the search field and its
 * help, then the five-column table — so the swap moves no search or table
 * (w4/m220 a832). A workspace known to be below Pro always settles to the
 * panel's plan gate, so it previews that instead (w4/432).
 */
function WebhooksCardPreview() {
  const { t } = useTranslations();
  const { currentWorkspace } = useWorkspace();
  if (currentWorkspace && !proFeaturesPlan(currentWorkspace.plan)) {
    return (
      <Card inert aria-busy="true">
        <CardContent>
          <PanelCenteredState
            icon={<Webhook />}
            title={t("webhooks.emptyTitle")}
            body={t("webhooks.planGate")}
          />
        </CardContent>
      </Card>
    );
  }
  return (
    <Card inert aria-busy="true">
      <CardContent>
        <div className="space-y-4">
          <div className="max-w-md space-y-1.5">
            <Skeleton className="h-9 w-full" />
            <ReservedHelp className="text-xs">
              {t("webhooks.searchEndpointsHelp")}
            </ReservedHelp>
          </div>
          <Table>
            <WebhooksTableHeader />
            <TableBody>
              {Array.from({ length: 3 }, (_, row) => (
                <TableRow key={row}>
                  <TableCell>
                    <Skeleton className="h-5 w-40" />
                  </TableCell>
                  <TableCell>
                    <Skeleton className="h-5 w-16" />
                  </TableCell>
                  <TableCell>
                    <Skeleton className="h-5 w-20" />
                  </TableCell>
                  <TableCell>
                    <Skeleton className="h-5 w-9 rounded-full" />
                  </TableCell>
                  <TableCell>
                    <Skeleton className="ml-auto size-8" />
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      </CardContent>
    </Card>
  );
}

export function WebhookCreatePageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="webhook-create"
      width="form"
      header={
        <PageHeader
          leading={<Skeleton className="size-9" />}
          title={t("webhooks.newTitle")}
          description={t("webhooks.createDescription")}
        />
      }
    >
      <Region name="webhook-form">
        <Card>
          <CardContent className="space-y-6">
            <Region name="identity" className="space-y-6">
              <FieldRowSkeleton hint />
              <FieldRowSkeleton hint />
            </Region>
            <Region name="events" className="space-y-2">
              <Skeleton className="h-4 w-28" />
              <Skeleton className="h-4 w-4/5" />
              <WebhookEventPickerSkeleton />
            </Region>
            <Region name="status">
              <ToggleRowSkeleton />
            </Region>
            <Region name="actions">
              <div className="flex justify-end">
                <Skeleton className="h-9 w-32" />
              </div>
            </Region>
          </CardContent>
        </Card>
      </Region>
    </PageFrame>
  );
}

/**
 * The project page while its route loads (w4/715, w1/m682): Render's header
 * (the eyebrow's own 16px line over the name row with + Add environment at
 * its ready box, under a rule) over one environment section at its ready
 * rows, the representative count before the project's environments are
 * known.
 */
export function ProjectOverviewPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageScroll>
      <PendingFrame route="project-overview" className="w-full space-y-10">
        <Region name="project-header" className={PROJECT_HEADER_CLASS}>
          <p className="relative w-fit text-xs font-semibold uppercase tracking-wide">
            <ReservedText>{t("projects.eyebrow")}</ReservedText>
          </p>
          <div className={PROJECT_HEADER_ROW_CLASS}>
            <div className="flex h-7 items-center gap-2">
              <Skeleton className="h-6 w-48" />
              <Skeleton className="size-4" />
            </div>
            <ReservedButton
              variant="outline"
              size="sm"
              className={TOUCH_TARGET_HEIGHT}
            >
              <Plus />
              {t("projects.addEnvironment")}
            </ReservedButton>
          </div>
        </Region>
        <Region name="environments" className="space-y-16">
          <ProjectEnvironmentSectionSkeleton />
        </Region>
      </PendingFrame>
    </PageScroll>
  );
}

/**
 * An environment section while its environment loads (w4/715, w1/m682): the
 * ready section's own header (`EnvironmentSectionHeader`: the 28px name line,
 * then the three switcher pills with the ••• menu at its ready box), the
 * full-width search box, then the selection toolbar, the rows and Render's
 * New row under them (w1/m684). So the toolbar starts at the same y pending
 * and ready, at 1440px and at 390px.
 *
 * `rows` is how many resources the project's read named (w1/249): this
 * section's row count in a project with one environment, apart from its
 * sandbox groups, and an upper bound with more. The route's frame previews
 * three rows before that read answers. A known empty project reserves its
 * empty card instead of a table.
 */
export function ProjectEnvironmentSectionSkeleton({
  rows,
  offerMove = false,
}: {
  rows?: number;
  offerMove?: boolean;
}) {
  return (
    <div data-skeleton-item="environment-section" className="space-y-4">
      <EnvironmentSectionHeader
        titleAs="div"
        title={<Skeleton className="h-5 w-32" />}
        switcher={<EnvironmentResourceSwitcherSkeleton />}
        actions={<Skeleton className={cn("size-8", TOUCH_TARGET_SIZE)} />}
      />
      <EnvironmentResourceSearchSkeleton />
      {rows === 0 ? (
        <EnvironmentEmptyCardSkeleton offerMove={offerMove} />
      ) : (
        <div className="space-y-3">
          <SelectionToolbarSkeleton touch />
          <ResourceTablePreviewSkeleton rows={rows ?? 3} touch />
          {/* Render's New row under the table (w1/m684), at its ready box, its
              bar where the ready label starts (w1/190). */}
          <div className="flex h-12 items-center border-t px-3">
            <Skeleton className="h-4 w-14" />
          </div>
        </div>
      )}
    </div>
  );
}

/**
 * Mirrors `ProjectSettingsPage` in read mode (w4/294): the `text-xl` heading,
 * the name card's title, wrapping description and input + Edit row, and the
 * delete card's title, description and button. Static copy is reserved with
 * its own translated text; the unresolved project name never appears.
 */
export function ProjectSettingsPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="project-settings"
      width="form"
      header={<PageHeader title={t("projects.settingsTitle")} />}
    >
      <Region name="project-name">
        <Card>
          <CardHeader>
            <CardTitle className="relative w-fit">
              <ReservedText>{t("projects.nameCardTitle")}</ReservedText>
            </CardTitle>
            <CardDescription className="relative">
              <ReservedText>{t("projects.nameCardDescription")}</ReservedText>
            </CardDescription>
          </CardHeader>
          <CardContent>
            <div
              data-skeleton-region="project-name-row"
              className="flex items-center gap-2"
            >
              <Skeleton
                className={cn("h-9 min-w-0 flex-1", TOUCH_TARGET_HEIGHT)}
              />
              <ReservedButton
                variant="outline"
                size="sm"
                className={TOUCH_TARGET_HEIGHT}
              >
                <Pencil />
                {t("projects.editNameButton")}
              </ReservedButton>
            </div>
          </CardContent>
        </Card>
      </Region>
      <Region name="danger-zone">
        <Card className="border-destructive/50">
          <CardHeader>
            <CardTitle className="relative w-fit text-destructive">
              <ReservedText>{t("projects.deleteCardTitle")}</ReservedText>
            </CardTitle>
            <CardDescription className="relative">
              <ReservedText>{t("projects.deleteCardDescription")}</ReservedText>
            </CardDescription>
          </CardHeader>
          <CardContent data-skeleton-region="project-delete-action">
            <ReservedButton
              variant="destructive"
              className={TOUCH_TARGET_HEIGHT}
            >
              {t("projects.deleteCardButton")}
            </ReservedButton>
          </CardContent>
        </Card>
      </Region>
    </PageFrame>
  );
}

/**
 * An environment's settings page while it loads (w1/m683): the ready page's
 * frame, heading and section navigation, and each card in read mode. The role
 * and the plan are known before the environment's read answers, and so is the
 * environment itself when its project's list is cached, as it is from the
 * section's ••• menu: the frame previews the page about to show.
 */
export function EnvironmentSettingsPageSkeleton() {
  const { t } = useTranslations();
  const { projectId = "", environmentId = "" } = useParams({
    strict: false,
  }) as { projectId?: string; environmentId?: string };
  const known = useCachedEnvironment(projectId, environmentId);
  const access = useEnvironmentSettingsAccess(known?.environment);
  return (
    <PageFrame
      pending="environment-settings"
      header={<PageHeader title={t("environments.settingsPageTitle")} />}
      navigation={<EnvironmentSettingsNavigation sections={access.sections} />}
    >
      <EnvironmentSettingsCardsSkeleton access={access} known={known} />
    </PageFrame>
  );
}

/** Parent project loading chooses the child shape the URL will reveal. */
export function ProjectRouteSkeleton() {
  const routeId = useRouterState({
    select: (state) => state.matches.at(-1)?.routeId,
  });
  let child: React.ReactNode;
  if (routeId === "/project/$projectId/settings") {
    child = <ProjectSettingsPageSkeleton />;
  } else if (routeId === ENVIRONMENT_SETTINGS_ROUTE_ID) {
    child = <EnvironmentSettingsPageSkeleton />;
  } else if (
    routeId === "/project/$projectId/observability/logs/application" ||
    routeId === "/project/$projectId/observability/logs/request"
  ) {
    child = <ProjectLogViewPageSkeleton />;
  } else if (routeId === "/project/$projectId/observability/metrics") {
    child = <ProjectMetricsViewPageSkeleton />;
  } else {
    child = <ProjectOverviewPageSkeleton />;
  }
  return (
    <PendingFrame
      route="project-active-child"
      className="flex min-h-0 flex-1 flex-col"
    >
      {/* The layout's touch region (w3/099), which this frame stands in
          for while the project loads. */}
      <Region name="active-child" className="contents" data-touch-region="">
        {child}
      </Region>
    </PendingFrame>
  );
}

/**
 * A project observability view (w3/m505) while its route or its saved search
 * loads: the ready page's frame and header with the view's name reserved and
 * its Edit view, Duplicate and Delete buttons (w3/m507) disabled, the
 * log explorer's toolbar rows (one on a desktop, [search] then [range |
 * Maximize | Options] on a phone, w3/m509), and the log panel at its own
 * height.
 */
export function ProjectLogViewPageSkeleton() {
  return (
    <PageFrame
      pending="project-log-view"
      width="wide"
      header={
        <ObservabilityViewHeader
          name={<Skeleton className="h-6 w-44" />}
          actions={<ViewActionButtons disabled />}
        />
      }
    >
      <div className="space-y-4">
        <Region
          name="log-toolbar"
          className="flex flex-wrap items-center gap-3 max-sm:gap-2"
        >
          <Skeleton
            className={cn(
              "h-9 min-w-48 flex-1 max-sm:min-w-0 max-sm:basis-full",
              TOUCH_TARGET_HEIGHT,
            )}
          />
          <Skeleton
            className={cn(
              "h-8 w-40 max-sm:w-auto max-sm:min-w-0 max-sm:flex-1",
              TOUCH_TARGET_HEIGHT,
            )}
          />
          <div className={LOG_ACTIONS_CLASS}>
            <Skeleton className={LOG_ICON_BUTTON_CLASS} />
            <Skeleton className={LOG_ICON_BUTTON_CLASS} />
          </div>
        </Region>
        <Region name="log-panel">
          <LogPanelSkeleton fillViewport />
        </Region>
      </div>
    </PageFrame>
  );
}

/**
 * A project's Service Metrics view (w3/m508, w2/m853, w2/m854) while its
 * route or its saved search loads: the view header with its buttons
 * disabled, the range picker and Resource type control, and the Application
 * and Network sections (the ones Render's page draws before it knows the
 * project's resources) with their real titles (Application's with its
 * Aggregation), each chart's title row (with Total Requests' Group by) over a
 * frame at the chart's own ratio, as the ready sections draw while their
 * reads are in flight.
 */
export function ProjectMetricsViewPageSkeleton() {
  const { t } = useTranslations();
  const cards: {
    region: string;
    title: string;
    /** The width of a control beside the title. */
    control?: string;
    charts: { title: string; control?: string }[];
  }[] = [
    {
      region: "application-metrics",
      title: t("metrics.applicationTitle"),
      control: "w-40",
      charts: [
        { title: t("metrics.memory") },
        { title: t("metrics.cpu") },
        { title: t("metrics.diskUsageTitle") },
      ],
    },
    {
      region: "network-metrics",
      title: t("metrics.networkTitle"),
      charts: [
        { title: t("metrics.totalRequests"), control: "w-44" },
        { title: t("metrics.responseTimes") },
        { title: t("metrics.outboundBandwidth") },
      ],
    },
  ];
  return (
    <PageFrame
      pending="project-metrics-view"
      width="wide"
      header={
        <ObservabilityViewHeader
          name={<Skeleton className="h-6 w-44" />}
          actions={<ViewActionButtons disabled />}
        />
      }
    >
      <div className="space-y-6">
        <Region
          name="metrics-toolbar"
          className="flex flex-wrap items-center gap-3"
        >
          <Skeleton className={cn("h-8 w-40", TOUCH_TARGET_HEIGHT)} />
          <Skeleton className={cn("h-8 w-44", TOUCH_TARGET_HEIGHT)} />
        </Region>
        {cards.map((card) => (
          <Region key={card.region} name={card.region}>
            <Card>
              <CardHeader>
                <CardTitle>{card.title}</CardTitle>
                {card.control ? (
                  <CardAction>
                    <Skeleton
                      className={cn("h-7", card.control, TOUCH_TARGET_HEIGHT)}
                    />
                  </CardAction>
                ) : null}
              </CardHeader>
              <CardContent className="space-y-6">
                {card.charts.map((chart) => (
                  <div key={chart.title}>
                    <div className="mb-2 flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
                      <div className="text-sm font-medium text-foreground">
                        {chart.title}
                      </div>
                      {chart.control ? (
                        <Skeleton
                          className={cn(
                            "h-8",
                            chart.control,
                            TOUCH_TARGET_HEIGHT,
                          )}
                        />
                      ) : null}
                    </div>
                    <Skeleton
                      className="w-full rounded-md"
                      style={CHART_FRAME_STYLE}
                    />
                  </div>
                ))}
              </CardContent>
            </Card>
          </Region>
        ))}
      </div>
    </PageFrame>
  );
}

/** A datastore create page's frame, at `/new/…` or an environment's URL. */
interface DatastoreCreateFrameProps {
  /** The URL names the environment, so the form opens with it chosen. */
  environmentChosen?: boolean;
}

/**
 * A datastore form's Project row, left out where the form leaves it out: for a
 * workspace's first resource (w1/m686), unless its environment is chosen.
 */
function ProjectRowSkeleton({ environmentChosen }: DatastoreCreateFrameProps) {
  const { t } = useTranslations();
  const first = useFirstResource();
  if (first && !environmentChosen) return null;
  return (
    <Region name="project-environment">
      <CreateFieldSkeleton
        label={t("environments.assignmentTitle")}
        description={t("environments.assignmentDescription")}
        optional
      >
        <ProjectSelectsSkeleton />
      </CreateFieldSkeleton>
    </Region>
  );
}

/**
 * Whether the plan a datastore form preselects, the catalog's first, is Free:
 * assumed while the loader's catalog read has not landed, as the form assumes
 * it while its catalog loads.
 */
function preselectsFree(plans: readonly { id: string; name: string }[]) {
  const plan = plans.at(0);
  return plan == null || isFreeDatastorePlan(plan.id, plan.name);
}

export function KeyValueCreatePageSkeleton({
  environmentChosen,
}: DatastoreCreateFrameProps) {
  const { t } = useTranslations();
  // The loader's catalog read, once it lands (w1/182).
  const plans = useCachedKeyValuePlans();
  const free = preselectsFree(plans);
  return (
    <PageFrame
      pending="keyvalue-create"
      width="standard"
      header={
        <PageHeader
          title={t("keyvalue.createTitle")}
          description={t("keyvalue.createDescription")}
        />
      }
      footer={
        <Region name="actions">
          <CreateActionBarSkeleton
            submitLabel={t("keyvalue.createSubmit")}
            cancelLabel={t("keyvalue.createCancel")}
            summary={<PlanSummary plan={plans.at(0)} loading reserved />}
            blocked={t("common.createBlockedName")}
          />
        </Region>
      }
    >
      <Region name="keyvalue-form" className="space-y-8">
        <Region name="name">
          <CreateFieldSkeleton
            label={t("keyvalue.fieldName")}
            description={t("keyvalue.fieldNameDescription")}
          />
        </Region>
        <ProjectRowSkeleton environmentChosen={environmentChosen} />
        <Region name="data-center">
          <CreateDataCenterFieldSkeleton />
        </Region>
        <Region name="memory-policy">
          <CreateFieldSkeleton
            label={t("keyvalue.fieldMaxmemoryPolicy")}
            description={t("keyvalue.fieldMaxmemoryPolicyHint")}
          />
        </Region>
        {/* Free, the preselected plan, locks persistence at Off and carries
            Render's note under the list (w4/m726). */}
        <Region name="persistence">
          <CreateFieldSkeleton
            label={t("keyvalue.fieldPersistenceMode")}
            description={t(
              free
                ? "keyvalue.persistenceFreeHint"
                : "keyvalue.fieldPersistenceModeHint",
            )}
          />
        </Region>
        <Region name="plan-picker">
          <CreateFieldSkeleton
            label={t("keyvalue.fieldPlan")}
            description={t("keyvalue.fieldPlanDescription")}
          >
            {/* Each row's specs, connection limit and price wrap onto a
                second line at 390 px: reserved once the catalog is read. */}
            <PlanTierSlots
              count={KEY_VALUE_PLAN_SLOTS}
              connections
              collapsedCount={CREATE_PLAN_ROWS}
              tiers={plans}
            />
            {free ? <FreePlanNote note={t("keyvalue.freePlanNote")} /> : null}
          </CreateFieldSkeleton>
        </Region>
        <Region name="public-access">
          <CreateFieldSkeleton
            label={t("keyvalue.fieldPublic")}
            description={t("keyvalue.fieldPublicHint")}
          >
            <SwitchSkeleton />
          </CreateFieldSkeleton>
        </Region>
      </Region>
    </PageFrame>
  );
}

export function DatabaseCreatePageSkeleton({
  environmentChosen,
}: DatastoreCreateFrameProps) {
  const { t } = useTranslations();
  // The loader's catalog read, once it lands (w1/182): the form preselects
  // its first plan, whose disk and high availability decide two rows.
  const plans = useCachedDatabasePlans();
  const plan = plans.at(0);
  return (
    <PageFrame
      pending="database-create"
      width="standard"
      header={
        <PageHeader
          title={t("databases.createTitle")}
          description={t("databases.createDescription")}
        />
      }
      footer={
        <Region name="actions">
          <CreateActionBarSkeleton
            submitLabel={t("databases.createSubmit")}
            cancelLabel={t("databases.createCancel")}
            summary={<PlanSummary plan={plan} loading reserved />}
            blocked={t("common.createBlockedName")}
          />
        </Region>
      }
    >
      <Region name="database-form" className="space-y-8">
        <Region name="name">
          <CreateFieldSkeleton
            label={t("databases.fieldName")}
            description={t("databases.fieldNameDescription")}
          />
        </Region>
        <ProjectRowSkeleton environmentChosen={environmentChosen} />
        <Region name="physical-names" className="space-y-8">
          <CreateFieldSkeleton
            label={t("databases.fieldDatabaseName")}
            description={t("databases.fieldDatabaseNameDescription")}
            optional
          />
          <CreateFieldSkeleton
            label={t("databases.fieldDatabaseUser")}
            description={t("databases.fieldDatabaseUserDescription")}
            optional
          />
        </Region>
        <Region name="data-center">
          <CreateDataCenterFieldSkeleton />
        </Region>
        <Region name="version">
          <CreateFieldSkeleton
            label={t("databases.fieldVersion")}
            description={t("databases.fieldVersionDescription")}
          />
        </Region>
        {/* Render's Datadog API Key and Datadog Region follow the version
            (w6/m1098). */}
        <Region name="datadog" className="space-y-8">
          <CreateFieldSkeleton
            label={t("databases.datadogKeyLabel")}
            description={t("databases.datadogKeyHelp")}
            optional
          />
          <CreateFieldSkeleton
            label={t("databases.datadogSiteLabel")}
            description={t("databases.datadogSiteHelp")}
            optional
          />
        </Region>
        <Region name="plan-picker">
          <CreateFieldSkeleton
            label={t("databases.fieldPlan")}
            description={t("databases.fieldPlanDescription")}
          >
            {preselectsFree(plans) ? (
              <FreePlanNote note={t("databases.planPickerFree")} />
            ) : null}
            <PlanTierSlots
              count={POSTGRES_PLAN_SLOTS}
              collapsedCount={CREATE_PLAN_ROWS}
              tiers={plans}
            />
          </CreateFieldSkeleton>
        </Region>
        <Region name="storage">
          <CreateFieldSkeleton
            label={t("databases.fieldDisk")}
            description={t("databases.fieldDiskDescription")}
          >
            {/* A fixed disk (Free's) is a sentence that wraps at 390 px;
                any other plan's is the size input. */}
            {plan && planStorageFixed(plan) ? (
              <FixedDiskNote>
                <span className="relative">
                  <ReservedText>
                    {t("databases.fieldDiskFixed", { size: plan.storageGB })}
                  </ReservedText>
                </span>
              </FixedDiskNote>
            ) : (
              <Skeleton className={cn(CREATE_INPUT_CLASS, "w-40 rounded-md")} />
            )}
          </CreateFieldSkeleton>
        </Region>
        <Region name="high-availability">
          <CreateFieldSkeleton
            label={t("databases.fieldHighAvailability")}
            description={t("databases.fieldHighAvailabilityHint")}
          >
            <SwitchSkeleton />
            {plan == null ? (
              // The plan decides whether a reason follows: hold its line, as
              // the form does until the catalog loads.
              <span aria-hidden className="flex h-5 items-center">
                <Skeleton className="h-3.5 w-3/4" />
              </span>
            ) : plan.supportsHighAvailability ? null : (
              <p className="relative text-sm">
                <ReservedText>
                  {t("databases.fieldHighAvailabilityPlanUnsupported", {
                    name: plan.name,
                  })}
                </ReservedText>
              </p>
            )}
          </CreateFieldSkeleton>
        </Region>
        <Region name="public-access">
          <CreateFieldSkeleton
            label={t("databases.fieldPublic")}
            description={t("databases.fieldPublicHint")}
          >
            <SwitchSkeleton />
          </CreateFieldSkeleton>
        </Region>
      </Region>
    </PageFrame>
  );
}

export function WorkspaceCreatePageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="workspace-create"
      header={
        <PageHeader
          title={t("workspaces.createTitle")}
          description={t("workspaces.createDescription")}
        />
      }
    >
      <div className="space-y-8">
        <Region name="workspace-details" className="space-y-4">
          <Skeleton className="h-7 w-44" />
          <FieldRowsSkeleton rows={3} />
        </Region>
        <Region name="workspace-plans" className="space-y-2">
          <Skeleton className="h-4 w-24" />
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-2">
            {Array.from({ length: 4 }, (_, index) => (
              <Skeleton key={index} className="h-56 w-full rounded-xl" />
            ))}
          </div>
        </Region>
        <Region name="payment-method" className="space-y-3">
          <div className="space-y-2">
            <Skeleton className="h-7 w-40" />
            <Skeleton className="h-4 w-[32rem] max-w-full" />
          </div>
          <Skeleton className="h-24 w-full rounded-lg" />
        </Region>
        <Region name="actions" className="flex justify-end gap-2 border-t pt-4">
          <Skeleton className="h-9 w-20" />
          <Skeleton className="h-9 w-24" />
        </Region>
      </div>
    </PageFrame>
  );
}

/** Workspace Settings' sections while the page or its workspace loads: the
 *  route's pending frame and the page's own inline skeleton draw this one
 *  body, so the two cannot drift apart. */
export function WorkspaceSettingsSkeletonSections({
  sections,
}: {
  sections: WorkspaceSettingsPendingSections;
}) {
  // A known non-admin's cards are drawn as the ready page draws them for
  // that caller (w7/094); an admin and an unknown role keep the Admin's.
  const canManage = sections.canManage ?? true;
  const readOnly = sections.canManage === false;
  return (
    <>
      <Region name="general">
        <WorkspaceDetailsCardSkeleton planOwner={sections.planOwner} />
      </Region>
      {sections.privacy ? (
        <Region name="privacy">
          <WorkspacePrivacyCardSkeleton />
        </Region>
      ) : null}
      {sections.buildPipeline ? (
        <Region name="build-pipeline">
          <BuildPipelineCardSkeleton />
        </Region>
      ) : null}
      {/* Overlapping Deploy Policy (w4/653): every member reads it. */}
      <Region name="overlapping-deploy-policy">
        <OverlappingDeployPolicyCardSkeleton canManage={canManage} />
      </Region>
      {/* Two-factor authentication (w22/m402) and Google login (w7/m465):
          every member sees both cards. */}
      <Region name="two-factor">
        <WorkspaceLoginRequirementCardSkeleton
          requirement="twoFactor"
          status={sections.loginRequirementStatus?.twoFactor}
          belowPro={sections.belowPro}
          organization={sections.organization}
          notice={sections.loginRequirementNotice.twoFactor}
        />
      </Region>
      <Region name="google-login">
        <WorkspaceLoginRequirementCardSkeleton
          requirement="googleLogin"
          status={sections.loginRequirementStatus?.googleLogin}
          belowPro={sections.belowPro}
          organization={sections.organization}
          organizationLoginMethods={sections.organizationLoginMethods}
          notice={sections.loginRequirementNotice.googleLogin}
        />
      </Region>
      <Region name="team">
        <TeamPanelSkeleton canManage={canManage} />
      </Region>
      <Region name="notifications" className="space-y-6">
        <WorkspaceNotificationsCardSkeleton readOnly={readOnly} />
        <NotificationOverridesCardSkeleton />
      </Region>
      <Region name="agents" className="space-y-6">
        <AgentEnvironmentCardSkeleton
          readOnly={readOnly}
          billingDenied={sections.billingDenied}
        />
        <AgentSecretsCardSkeleton canManage={sections.canManage} />
        <AgentRepoEnvironmentsCardSkeleton canManage={sections.canManage} />
        <AgentSkillsCardSkeleton canManage={sections.canManage} />
      </Region>
      <Region name="registry-credentials">
        <RegistryCredentialsPanelSkeleton />
      </Region>
      {sections.auditLogs ? (
        <Region name="audit-logs">
          <AuditLogPanelSkeleton />
        </Region>
      ) : null}
      <Region name="danger-zone">
        <DeleteWorkspaceCardSkeleton workspaceName={sections.workspaceName} />
      </Region>
    </>
  );
}

export function WorkspaceSettingsPageSkeleton() {
  const { t } = useTranslations();
  const sections = useWorkspaceSettingsSkeletonSections();
  return (
    <PageFrame
      pending="workspace-settings"
      header={
        <PageHeader
          title={t("workspaces.settingsTitle")}
          description={t("workspaces.settingsDescription")}
        />
      }
      navigation={
        <WorkspaceSettingsNavigation
          showAuditLogs={sections.auditLogs}
          showBuildPipeline={sections.buildPipeline}
          showPrivacy={sections.privacy}
        />
      }
    >
      <WorkspaceSettingsSkeletonSections sections={sections} />
    </PageFrame>
  );
}

/** An Account Settings section: its real heading over its cards' frames. */
function SettingsSectionRegion({
  name,
  title,
  description,
  children,
}: {
  name: string;
  title: string;
  description: string;
  children: React.ReactNode;
}) {
  return (
    <Region name={name} className="space-y-4">
      <SettingsSectionHeading title={title} description={description} />
      {children}
    </Region>
  );
}

/**
 * Account Settings while the page's chunk loads (w3/067): each section's real
 * heading over the frames its cards draw while they load, so a section stands
 * as tall as it will once ready. The Kratos flow's six cards are the page's own
 * flow frame. Residuals are the account's data: rows past each table's first,
 * an empty agents list, a connected GitHub account's list, and the account's
 * second factors.
 */
export function AccountSettingsPageSkeleton() {
  const { t } = useTranslations();
  return (
    <PageFrame
      pending="account-settings"
      header={
        <PageHeader
          title={t("auth.settingsTitle")}
          description={t("auth.settingsSubtitle")}
        />
      }
      navigation={<SettingsNavigation />}
    >
      <div className="space-y-10">
        <SettingsSectionRegion
          name="account"
          title={t("auth.accountSection")}
          description={t("auth.accountSectionSubtitle")}
        >
          <AccountSettingsFlowSkeleton />
          <AccountAvatarCardSkeleton />
        </SettingsSectionRegion>
        <SettingsSectionRegion
          name="appearance"
          title={t("auth.appearanceSection")}
          description={t("auth.appearanceSectionSubtitle")}
        >
          <AppearanceCardSkeleton />
        </SettingsSectionRegion>
        <SettingsSectionRegion
          name="integrations"
          title={t("auth.integrationsSection")}
          description={t("auth.integrationsSectionSubtitle")}
        >
          <ConnectGithubCardSkeleton />
        </SettingsSectionRegion>
        <SettingsSectionRegion
          name="access"
          title={t("auth.accessSection")}
          description={t("auth.accessSectionSubtitle")}
        >
          <ApiKeysPanelSkeleton />
          <SSHKeysPanelSkeleton />
        </SettingsSectionRegion>
        <SettingsSectionRegion
          name="security"
          title={t("auth.securityComplianceSection")}
          description={t("auth.securityComplianceSectionSubtitle")}
        >
          <ConnectedAgentsPanelSkeleton />
          <ActiveSessionsPanelSkeleton />
        </SettingsSectionRegion>
        <SettingsSectionRegion
          name="danger-zone"
          title={t("auth.dangerZoneSection")}
          description={t("auth.dangerZoneSectionSubtitle")}
        >
          <AccountDeletionCardSkeleton />
        </SettingsSectionRegion>
      </div>
    </PageFrame>
  );
}

function AuthFeatureRailSkeleton() {
  return (
    <Region
      name="feature-rail"
      className="hidden flex-1 items-center justify-center bg-muted/30 px-4 py-12 sm:px-6 lg:flex lg:px-8"
    >
      <div className="w-full max-w-md space-y-8">
        {Array.from({ length: 3 }, (_, index) => (
          <div key={index} className="space-y-4">
            <Skeleton className="size-16 rounded-full" />
            <div className="space-y-2">
              <Skeleton className="h-6 w-48" />
              <Skeleton className="h-4 w-full" />
              <Skeleton className="h-4 w-4/5" />
            </div>
          </div>
        ))}
      </div>
    </Region>
  );
}

/** The flows whose Ory card has a loading frame. */
type OryCardFlow = "login" | "registration" | "recovery" | "verification";

/** Ory's "a, b or c" (`joinWithCommaOr` in its theme). */
function joinWithOr(parts: readonly string[], or: string): string {
  if (parts.length < 2) return parts[0] ?? "";
  return `${parts.slice(0, -1).join(", ")} ${or} ${parts.at(-1)}`;
}

/**
 * The words Ory's card draws for a flow's first step, in the page's language
 * from the mirrored catalog (`ory-copy/keys.ts`, w7/092): the header
 * (`useCardHeaderText` in `@ory/elements-react`'s theme) and, on login and
 * sign-up, the footer's link to the other one. Login's subtitle names the
 * e-mail and password (Ory passes the literal "email" in every language),
 * sign-up's the e-mail field by the label the forms give it (`useOryConfig`),
 * and both add "a social provider" when the card offers one, in Ory's order.
 */
function useOryCardCopy(
  flow: OryCardFlow,
  hasSso: boolean,
): { title: string; subtitle: string; footer?: string } {
  const { t } = useTranslations();
  const sso = hasSso ? [t("oryCard.oidcPart")] : [];
  switch (flow) {
    case "login":
      return {
        title: t("oryCard.loginTitle"),
        subtitle: t("oryCard.loginSubtitle", {
          parts: joinWithOr(
            [t("oryCard.passwordPart", { identifierLabel: "email" }), ...sso],
            t("oryCard.or"),
          ),
        }),
        footer: `${t("oryCard.loginFooterLabel")} ${t("oryCard.loginFooterLink")}`,
      };
    case "registration":
      return {
        title: t("oryCard.registrationTitle"),
        subtitle: t("oryCard.registrationSubtitle", {
          parts: joinWithOr(
            [
              ...sso,
              t("oryCard.identifierPart", {
                identifierLabel: t("auth.profileEmailLabel"),
              }),
            ],
            t("oryCard.or"),
          ),
        }),
        footer: `${t("oryCard.registrationFooterLabel")} ${t("oryCard.registrationFooterLink")}`,
      };
    case "recovery":
      return {
        title: t("oryCard.recoveryTitle"),
        subtitle: t("oryCard.recoverySubtitle"),
      };
    case "verification":
      return {
        title: t("oryCard.verificationTitle"),
        subtitle: t("oryCard.verificationSubtitle"),
      };
  }
}

/**
 * Ory's flow card while its flow loads, at the ready card's geometry under the
 * dashboard's overrides (`style.css`): the header, the card's parts 24 px
 * apart, and the footer link when the card has one. The header and footer
 * reserve Ory's own words in its font and type scale, so they wrap to as many
 * lines as the card's do at any width and in every language (w7/092). Below
 * `sm` Ory's card is square with only its bottom border.
 */
function OryCardSkeleton({
  flow,
  hasSso = false,
  children,
}: {
  flow: OryCardFlow;
  hasSso?: boolean;
  children: React.ReactNode;
}) {
  const { title, subtitle, footer } = useOryCardCopy(flow, hasSso);
  return (
    <Region
      name="auth-widget"
      className="grid gap-6 border-b bg-card p-6 shadow-sm [font-family:var(--font-sans-default)] sm:rounded-xl sm:border sm:p-8"
    >
      <div data-skeleton-card-header className="flex flex-col gap-2">
        <span className="relative w-fit max-w-full text-lg leading-normal font-semibold">
          <ReservedText>{title}</ReservedText>
        </span>
        <span className="relative w-fit max-w-full text-base leading-normal">
          <ReservedText>{subtitle}</ReservedText>
        </span>
      </div>
      {children}
      {footer ? (
        <span
          data-skeleton-card-footer
          className="relative w-fit max-w-full text-base leading-normal"
        >
          <ReservedText>{footer}</ReservedText>
        </span>
      ) : null}
    </Region>
  );
}

/**
 * A labelled field as Ory's `DefaultLabel` draws it: the label's words and the
 * link Ory sets beside them (login's "Recover Account") at the row's two ends
 * in its 16 px type, then the h-9 input. The words are reserved, so at phone
 * width the row wraps to the lines the card's does (w7/093).
 */
function FieldSkeleton({
  label,
  action,
  inputClassName = "h-9",
}: {
  label: string;
  action?: string;
  inputClassName?: string;
}) {
  return (
    <div className="flex flex-col gap-1">
      <span className="flex items-start justify-between text-base leading-normal">
        <span data-skeleton-field-label className="relative">
          <ReservedText>{label}</ReservedText>
        </span>
        {action ? (
          <span data-skeleton-field-action className="relative">
            <ReservedText>{action}</ReservedText>
          </span>
        ) : null}
      </span>
      <Skeleton className={cn("w-full", inputClassName)} />
    </div>
  );
}

/** The recovery and verification cards: the e-mail field and "Continue", 32 px
 *  apart, and no footer. */
export function AuthWidgetSkeleton({
  flow,
}: {
  flow: "recovery" | "verification";
}) {
  const { t } = useTranslations();
  return (
    <OryCardSkeleton flow={flow}>
      <div className="grid gap-8">
        <FieldSkeleton label={t("oryCard.emailLabel")} />
        <ReservedOryButton afterInput data-skeleton-submit>
          {t("oryCard.continue")}
        </ReservedOryButton>
      </div>
    </OryCardSkeleton>
  );
}

/**
 * The login or sign-up card, in Render's order as `sso-buttons.tsx` lays it
 * out: the labelled fields and the submit button 32 px apart, then "Or
 * continue with" (its words between two rules) and the installation's
 * provider buttons (Render's first row, then the "More options" line when it
 * hides GitLab and Bitbucket), and the footer link. The subtitle names "a
 * social provider" when the card offers one. `ssoProviders` is
 * `loadSsoProviders`' answer; null (not known) draws no providers.
 */
function OryAuthCardSkeleton({
  flow,
  ssoProviders,
  children,
}: {
  flow: "login" | "registration";
  ssoProviders: readonly string[] | null;
  children: React.ReactNode;
}) {
  const providers = ssoProviders ?? [];
  const { primary, more } = arrangeSsoProviders(providers);
  const hasSso = providers.length > 0;
  return (
    <OryCardSkeleton flow={flow} hasSso={hasSso}>
      <div className="grid gap-8">{children}</div>
      {hasSso ? (
        <>
          <div data-skeleton-sso-divider className="flex items-center gap-3">
            <div className="h-px flex-1 bg-border" />
            <Skeleton className="h-5 w-28" />
            <div className="h-px flex-1 bg-border" />
          </div>
          <div data-skeleton-sso={primary.length} className="grid gap-3">
            <div className={cn("grid gap-3", ssoRowColumns(primary.length))}>
              {primary.map((provider) => (
                <Skeleton key={provider} className="h-9 w-full" />
              ))}
            </div>
            {more.length > 0 ? (
              <Skeleton
                data-skeleton-sso-more
                className="h-5 w-24 justify-self-center"
              />
            ) : null}
          </div>
        </>
      ) : null}
    </OryCardSkeleton>
  );
}

/** Login: e-mail (with "Recover Account" beside its label), the password box
 *  (38 px with its show/hide toggle), and "Sign in with password". */
export function LoginWidgetSkeleton({
  ssoProviders,
}: {
  ssoProviders: readonly string[] | null;
}) {
  const { t } = useTranslations();
  return (
    <OryAuthCardSkeleton flow="login" ssoProviders={ssoProviders}>
      <FieldSkeleton
        label={t("auth.profileEmailLabel")}
        action={t("oryCard.recoverAccount")}
      />
      <FieldSkeleton
        label={t("orySettings.passwordLabel")}
        inputClassName="h-[38px]"
      />
      <ReservedOryButton afterInput data-skeleton-submit>
        {t("oryCard.loginSubmit")}
      </ReservedOryButton>
    </OryAuthCardSkeleton>
  );
}

/** Sign-up's first step: e-mail and name, Render's terms line (w7/109), then
 *  "Sign up" (Kratos asks for the password on the next one). */
export function RegistrationWidgetSkeleton({
  ssoProviders,
}: {
  ssoProviders: readonly string[] | null;
}) {
  const { t } = useTranslations();
  return (
    <OryAuthCardSkeleton flow="registration" ssoProviders={ssoProviders}>
      <FieldSkeleton label={t("auth.profileEmailLabel")} />
      <FieldSkeleton label={t("auth.profileNameLabel")} />
      <span
        data-skeleton-sign-up-terms
        className={cn("relative w-fit max-w-full", SIGN_UP_TERMS_CLASS)}
      >
        <ReservedText>
          <SignUpTerms placeholder />
        </ReservedText>
      </span>
      <ReservedOryButton afterInput data-skeleton-submit>
        {t("oryCard.registrationSubmit")}
      </ReservedOryButton>
    </OryAuthCardSkeleton>
  );
}

function AuthRouteSkeleton({
  route,
  featureRail = false,
  children,
}: {
  route: string;
  featureRail?: boolean;
  children: React.ReactNode;
}) {
  return (
    <PendingFrame
      route={route}
      className="relative flex min-h-screen bg-background"
    >
      <Region name="language-action" className="absolute right-4 top-4 z-10">
        <Skeleton className="h-9 w-24" />
      </Region>
      {/* min-w-0: the page header bars must not widen the column past a
          narrow viewport. */}
      <div className="flex min-w-0 flex-1 items-center justify-center px-6 py-12 lg:px-8">
        <div className="w-full max-w-[30rem] space-y-8">
          <Region name="page-header" className="space-y-2">
            <Skeleton className="h-9 w-64 max-w-full" />
            <Skeleton className="h-5 w-96 max-w-full" />
          </Region>
          {children}
        </div>
      </div>
      {featureRail ? <AuthFeatureRailSkeleton /> : null}
    </PendingFrame>
  );
}

// The route's pending frame has no loader data yet: it draws the providers
// this browser last read from a login or sign-up flow.
export function LoginRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="auth-login" featureRail>
      <LoginWidgetSkeleton ssoProviders={rememberedSsoProviders()} />
    </AuthRouteSkeleton>
  );
}

export function RegistrationRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="auth-registration" featureRail>
      <RegistrationWidgetSkeleton ssoProviders={rememberedSsoProviders()} />
    </AuthRouteSkeleton>
  );
}

export function RecoveryRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="auth-recovery">
      <AuthWidgetSkeleton flow="recovery" />
    </AuthRouteSkeleton>
  );
}

export function VerificationRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="auth-verification">
      <AuthWidgetSkeleton flow="verification" />
    </AuthRouteSkeleton>
  );
}

export function LogoutRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="auth-logout">
      <Region name="logout-card">
        <Card>
          <CardContent className="flex flex-col items-center gap-6 py-8">
            <Skeleton className="size-28 rounded-full" />
            <div className="flex gap-3">
              <Skeleton className="h-9 w-24" />
              <Skeleton className="h-9 w-24" />
            </div>
          </CardContent>
        </Card>
      </Region>
    </AuthRouteSkeleton>
  );
}

export function AccountDeletedRouteSkeleton() {
  return <AuthStatusRouteSkeleton route="account-deleted" />;
}

/** `/auth/error` — Kratos's error page (w5/161): the same single status card
 *  as `/auth/account-deleted`. */
export function AuthErrorRouteSkeleton() {
  return <AuthStatusRouteSkeleton route="auth-error" />;
}

/** One status card: an icon beside a two-line message, then one button. */
function AuthStatusRouteSkeleton({ route }: { route: string }) {
  return (
    <AuthRouteSkeleton route={route}>
      <Region name="status-card">
        <Card>
          <CardContent className="space-y-6 p-6 sm:p-8">
            <div className="flex items-start gap-3">
              <Skeleton className="size-6 shrink-0 rounded-full" />
              <div className="flex-1 space-y-2">
                <Skeleton className="h-4 w-full" />
                <Skeleton className="h-4 w-4/5" />
              </div>
            </div>
            <Skeleton className="h-9 w-32" />
          </CardContent>
        </Card>
      </Region>
    </AuthRouteSkeleton>
  );
}

/** `/setup/payment` — the sign-up payment wall: hero + one card (title row,
 *  description, the workspace line, the Checkout button, the hosted note, and
 *  the self-host/sign-out footer), matching PaymentSetupPage's ready state. The
 *  footer's first item previews "Delete this account and self-host" — a link-
 *  styled button at text height, so the row's geometry is unchanged from when it
 *  was an anchor (w3/m163). */
export function PaymentSetupRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="payment-setup">
      <Region name="payment-setup-card">
        <Card>
          <CardHeader className="space-y-2">
            <Skeleton className="h-5 w-48" />
            <Skeleton className="h-4 w-full" />
            <Skeleton className="h-4 w-11/12" />
          </CardHeader>
          <CardContent className="space-y-4">
            <div className="space-y-3">
              <Skeleton className="h-5 w-2/3" />
              <Skeleton className="h-10 w-full" />
              <Skeleton className="h-4 w-4/5" />
            </div>
            <div className="space-y-2 border-t pt-4">
              <Skeleton className="h-4 w-full" />
              <div className="flex gap-4">
                <Skeleton className="h-4 w-52" />
                <Skeleton className="h-4 w-16" />
              </div>
            </div>
          </CardContent>
        </Card>
      </Region>
    </AuthRouteSkeleton>
  );
}

export function ConsentRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="oauth-consent">
      <Region name="consent-card">
        <FormCardSkeleton fields={3} tallField />
      </Region>
    </AuthRouteSkeleton>
  );
}

export function DeviceConfirmRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="oauth-device-confirm">
      <Region name="device-card">
        <FormCardSkeleton fields={1} tallField />
      </Region>
    </AuthRouteSkeleton>
  );
}

export function DeviceSuccessRouteSkeleton() {
  return (
    <AuthRouteSkeleton route="oauth-device-success">
      <Region name="terminal" className="space-y-6">
        <div className="overflow-hidden rounded-xl border bg-zinc-950">
          <div className="flex h-9 items-center gap-2 border-b border-zinc-800 px-4">
            {Array.from({ length: 3 }, (_, index) => (
              <Skeleton
                key={index}
                className="size-2.5 rounded-full bg-zinc-700"
              />
            ))}
          </div>
          <div className="space-y-2 px-4 py-4">
            {Array.from({ length: 4 }, (_, index) => (
              <Skeleton key={index} className="h-4 w-3/4 bg-zinc-800" />
            ))}
          </div>
        </div>
        <Skeleton className="h-10 w-full" />
        <Skeleton className="h-8 w-32" />
      </Region>
    </AuthRouteSkeleton>
  );
}

export function InviteRouteSkeleton({
  authenticated = true,
}: { authenticated?: boolean } = {}) {
  return (
    <InvitationFrame>
      <div
        data-route-skeleton="invite"
        aria-busy="true"
        className="flex flex-1 flex-col gap-6"
      >
        <div className="space-y-3">
          {authenticated && <Skeleton className="h-5 w-40" />}
          <Skeleton className="h-8 w-4/5" />
          <Skeleton className="h-5 w-full" />
          <Skeleton className="h-5 w-4/5" />
          {authenticated && <Skeleton className="h-5 w-3/5" />}
        </div>
        <div className="mt-auto space-y-3">
          <Skeleton className="h-9 w-full" />
          <Skeleton className="h-9 w-full" />
          {!authenticated && <Skeleton className="h-9 w-full" />}
        </div>
      </div>
    </InvitationFrame>
  );
}

/**
 * The service create page before it loads: its heading and the Source Code
 * row the ready page opens on — the settings and the action bar appear only
 * once a source is chosen, so neither is drawn here.
 */
export function ServiceCreatePageSkeleton() {
  const { t } = useTranslations();
  const pathname = useRouterState({
    select: (state) => state.location.pathname,
  });
  // `/WORKER/new` paints the page the browser is about to move it to.
  const serviceType =
    serviceTypeFromCreatePath(createSlugCasePath(pathname) ?? pathname) ??
    DEFAULT_SERVICE_TYPE;

  return (
    <PageFrame
      pending="service-create"
      width="standard"
      header={<ServiceCreateHeader serviceType={serviceType} />}
    >
      <Region name="service-form" className="space-y-8">
        <Region name="source-picker">
          <CreateField label={t("services.createSourceTitle")}>
            <SourcePickerFrame tabs={serviceCreateSourceTabs(serviceType)} />
          </CreateField>
        </Region>
      </Region>
    </PageFrame>
  );
}

export function DeploysListSkeleton({
  notice,
  banner,
  commits,
  manualBuild,
  manualDeploy,
}: {
  /** Render's spin-down notice the ready page opens on for a Free web
   *  service (w4/m727), shown as is like the banner. */
  notice?: React.ReactNode;
  /** The auto-deploy-off banner the ready page shows above the list
   *  (w3/064): its own content is already known, so the pending state shows
   *  it as is and matches at every width. */
  banner?: React.ReactNode;
  /** False when the cached service is image-backed: no commit lines. */
  commits?: boolean;
  /** A repo-backed cron job's list has Manual Build (w3/m555). */
  manualBuild?: boolean;
  /** A Build-Source-linked cron job's list has Manual Deploy (w22/m849). */
  manualDeploy?: boolean;
} = {}) {
  return (
    <PendingFrame route="deploys-list" className="space-y-4">
      {notice ? <Region name="free-spin-down-notice">{notice}</Region> : null}
      {banner ? <Region name="auto-deploy-off-banner">{banner}</Region> : null}
      <Region name="deploys-table">
        <DeploysListFrameSkeleton
          commits={commits}
          manualBuild={manualBuild}
          manualDeploy={manualDeploy}
        />
      </Region>
    </PendingFrame>
  );
}

/** A deploy's page: the deploy header, with the cached deploy's title and
 *  the controls beside it (w1/172), then the log and the timeline. */
export function DeployDetailSkeleton() {
  const { serviceId = "", deployId = "" } = useParams({
    strict: false,
  }) as { serviceId?: string; deployId?: string };
  // The service layout's loader already read it: this is a cache read.
  const { service } = useServer(serviceId, { poll: false });
  return (
    <PendingFrame route="deploy-detail" className="space-y-6">
      <Region name="deploy-header" className={DEPLOY_PAGE_TOP_CLASS}>
        <DeployBackLinkSkeleton />
        <DeployHeaderFrame deployId={deployId} serviceType={service?.type} />
      </Region>
      <div className={DEPLOY_BODY_CLASS}>
        <Region name="deploy-logs" className="space-y-3">
          <DeployLogToolbarSkeleton
            typeMenu={deployLogTypes(service).length > 1}
          />
          <LogPanelSkeleton fillViewport="flush" />
        </Region>
        <Region name="deploy-timeline">
          <DeployTimelineCardSkeleton />
        </Region>
      </div>
    </PendingFrame>
  );
}

/** A deploy's Confirm Rollback page (w1/m646): the deploy header, with the
 *  cached deploy's title and no controls (w1/172), then the rollback section
 *  in place of the log and timeline, with the notices the ready section
 *  shows for this service: a static site's, and the Auto-Deploy warning when
 *  the cached service has auto-deploy on (w1/m660). */
export function DeployRollbackSkeleton() {
  const base = useServiceBase();
  const { serviceId = "", deployId = "" } = useParams({
    strict: false,
  }) as { serviceId?: string; deployId?: string };
  // The service layout's loader already read it: this is a cache read.
  const { service } = useServer(serviceId, { poll: false });
  return (
    <PendingFrame route="deploy-rollback" className="space-y-6">
      <Region name="deploy-header" className={DEPLOY_PAGE_TOP_CLASS}>
        <DeployBackLinkSkeleton />
        <DeployHeaderFrame deployId={deployId} rollback />
      </Region>
      <Region name="deploy-rollback">
        <DeployRollbackSectionSkeleton
          staticSite={base === "/static"}
          autoDeployOn={service?.autoDeploy === true}
        />
      </Region>
    </PendingFrame>
  );
}

/** A cron job's Runs page (w3/m556): the search's box, then the list's
 *  header and a full page of rows, on the ready page's own frame. */
export function ServiceCronRunsSkeleton() {
  return (
    <PendingFrame route="cron-runs">
      <Region name="cron-runs-list">
        <CronRunsFrameSkeleton />
      </Region>
    </PendingFrame>
  );
}

// A typical feed's mix of detail lines per row — a restart's one, a finished
// deploy's commit and pre-deploy lines, a started deploy's one, then
// configuration changes with an outcome line each — and how many of its meta
// lines wrap onto a second line in a phone's narrower column.
const EVENT_ROW_BODY_LINES = [
  { lines: 1, phoneWraps: 0 },
  { lines: 3, phoneWraps: 0 },
  { lines: 1, phoneWraps: 1 },
  { lines: 2, phoneWraps: 0 },
  { lines: 2, phoneWraps: 1 },
  { lines: 2, phoneWraps: 1 },
];
const EVENT_BODY_BAR_WIDTHS = ["w-56", "w-44", "w-40"];

/**
 * The feed's rows while its first page loads, on the loaded rows' grid: the
 * icon disc, the title line, the time (a line under the title, or two lines
 * in its own column in the wide layout), the detail lines, then the Load
 * older slot.
 */
export function ServiceEventRowsSkeleton() {
  return (
    <>
      <div className="divide-y">
        {EVENT_ROW_BODY_LINES.map(({ lines, phoneWraps }, index) => (
          <div key={index} className={EVENT_ROW_CLASS}>
            <Skeleton className={EVENT_ICON_CELL} />
            <div className={EVENT_TITLE_CELL}>
              <Skeleton className="h-3.5 w-36" />
            </div>
            <div className={EVENT_TIME_CELL}>
              <div className="flex h-5 items-center">
                <Skeleton className="h-3 w-28" />
              </div>
              <div className="hidden h-5 items-center @2xl/page:flex">
                <Skeleton className="h-3 w-16" />
              </div>
            </div>
            <div className={EVENT_BODY_CELL}>
              {Array.from({ length: lines + phoneWraps }, (_, line) => (
                <div
                  key={line}
                  className={cn(
                    "flex h-5 items-center",
                    // The phone-only wraps come first: `space-y` spaces every
                    // line but the last, so a hidden last line would leave
                    // its neighbour's gap behind on a wider screen.
                    line < phoneWraps && "@md/page:hidden",
                  )}
                >
                  <Skeleton
                    className={`h-3 max-w-full ${EVENT_BODY_BAR_WIDTHS[line % EVENT_BODY_BAR_WIDTHS.length]}`}
                  />
                </div>
              ))}
            </div>
          </div>
        ))}
      </div>
      <div className={EVENT_FOOTER_CLASS}>
        <Skeleton className="h-8 w-40 max-lg:h-11 pointer-coarse:h-11" />
      </div>
    </>
  );
}

export function ServiceEventsSkeleton({
  notice,
}: {
  /** Render's spin-down notice the ready feed opens on for a Free web
   *  service (w4/m727): its copy is already known, so it shows as is. */
  notice?: React.ReactNode;
} = {}) {
  return (
    <PendingFrame route="service-events" className="space-y-4">
      {notice ? <Region name="free-spin-down-notice">{notice}</Region> : null}
      <Region name="event-feed">
        <Card className="gap-0 overflow-hidden py-0">
          {/* The count on the left, the filter on the right, as loaded. */}
          <div className={EVENT_TOOLBAR_CLASS}>
            <Skeleton className="h-4 w-36" />
            <Skeleton className="h-8 w-32 max-lg:h-11 pointer-coarse:h-11" />
          </div>
          <ServiceEventRowsSkeleton />
        </Card>
      </Region>
    </PendingFrame>
  );
}

export function ServiceLogsSkeleton({
  servesRequests = true,
}: {
  /** False for a private service, worker or cron job: no type dropdown. */
  servesRequests?: boolean;
}) {
  return (
    <PendingFrame route="service-logs">
      <ServiceLogsBodySkeleton servesRequests={servesRequests} />
    </PendingFrame>
  );
}

// A filter-bar control's height: 32px, or the 44px touch target.
const LOG_CONTROL = "h-8 max-lg:h-11 pointer-coarse:h-11";

/**
 * The Logs tab's loading body, control for control: the filter bar at its
 * controls' widths and heights (two rows on a phone, as loaded, with
 * Maximize and Options at the end, w3/m509), then the log panel at its
 * screen-filling height. The route's pending frame and the tab's
 * own hold (while it checks the service is not a static site) both show it,
 * so the bar never appears late above a panel that then drops. A service
 * with one log type has no type dropdown, and its search takes that column
 * on a phone (w3/122).
 */
export function ServiceLogsBodySkeleton({
  servesRequests = true,
}: {
  servesRequests?: boolean;
}) {
  const frameRef = useRef<HTMLDivElement>(null);
  useOpenDocked(frameRef);
  return (
    <div ref={frameRef} data-log-frame="" className="space-y-4">
      <Region
        name="log-filters"
        data-log-dock=""
        className={LOG_FILTER_BAR_CLASS}
      >
        {servesRequests ? (
          <Skeleton className={cn(LOG_SELECT_WIDTH_CLASS, LOG_CONTROL)} />
        ) : null}
        <Skeleton
          className={cn(
            "min-w-48 flex-1 max-sm:min-w-0",
            !servesRequests && LOG_SEARCH_ALONE_CLASS,
            LOG_CONTROL,
          )}
        />
        <Skeleton className={cn(LOG_SELECT_WIDTH_CLASS, LOG_CONTROL)} />
        <Skeleton
          className={cn("w-[5.25rem]", LOG_FILTERS_BUTTON_CLASS, LOG_CONTROL)}
        />
        {/* Maximize (inside Options on a phone), then Options. */}
        <div className={LOG_FILTER_ACTIONS_CLASS}>
          <Skeleton className={cn(LOG_ICON_BUTTON_CLASS, "max-sm:hidden")} />
          <Skeleton className={LOG_ICON_BUTTON_CLASS} />
        </div>
      </Region>
      <Region name="log-panel">
        <LogPanelSkeleton fillViewport />
      </Region>
    </div>
  );
}

// A ready control's touch rule (style.css): below lg or on a coarse pointer a
// select, button or input in the service layout's touch region is at least
// 44 px tall, and a segmented control's tabs grow to 44 px (the Application
// card's own TOUCH_SEGMENTS_CLASS).
const TOUCH_MIN_HEIGHT = "max-lg:min-h-11 pointer-coarse:min-h-11";

/**
 * A ready `Select` trigger's box (`size="sm"`: 32 px, 44 px under the touch
 * rule) around its label, value and chevron laid out invisibly, so it is as
 * wide as the ready one in every language and wraps where it does (w3/124).
 */
function ReservedSelect({
  label,
  value,
  className,
}: {
  label: string;
  value: string;
  /** The ready trigger's own width and flex classes. */
  className?: string;
}) {
  return (
    <span
      className={cn(
        "relative flex h-8 w-fit items-center justify-between gap-2 rounded-md border border-transparent px-3 py-2 text-sm whitespace-nowrap",
        TOUCH_MIN_HEIGHT,
        className,
      )}
    >
      <span className="invisible">{label}</span>
      <span className="invisible">{value}</span>
      <span className="size-4 shrink-0" />
      <SkeletonSpan />
    </span>
  );
}

/**
 * A ready segmented control (`TabsList` of `TabsTrigger`s) as one bar: its
 * 3 px padding around each tab's label laid out invisibly, 36 px tall, and
 * 50 px where the touch rule grows each tab to 44 px (w3/124).
 */
function ReservedSegments({ labels }: { labels: readonly string[] }) {
  return (
    <span className="relative inline-flex h-9 w-fit items-center rounded-lg p-[3px] max-lg:h-auto pointer-coarse:h-auto">
      {labels.map((label) => (
        <span
          key={label}
          className={cn(
            "invisible inline-flex h-[calc(100%-1px)] items-center justify-center border border-transparent px-2 py-1 text-sm font-medium whitespace-nowrap",
            TOUCH_MIN_HEIGHT,
          )}
        >
          {label}
        </span>
      ))}
      <SkeletonSpan className="rounded-lg" />
    </span>
  );
}

/**
 * One chart section of a service metrics card, on MetricSection's geometry:
 * the title row (the section's title laid out invisibly, so it wraps with the
 * row's controls where the ready one does), 8 px under it the empty 24 px
 * event lane, and the plot at the chart's own ratio (w4/446, w3/124).
 */
function MetricSectionSkeleton({
  title,
  extra,
}: {
  title: string;
  /** The row's controls and figures, beside the title. */
  extra?: React.ReactNode;
}) {
  return (
    <div>
      <div className="mb-2 flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
        <div className="relative text-sm font-medium [overflow-wrap:normal]">
          <ReservedText>{title}</ReservedText>
        </div>
        {extra}
      </div>
      <div className="h-6" />
      <Skeleton className="w-full" style={CHART_FRAME_STYLE} />
    </div>
  );
}

/**
 * ApplicationMetricsCard's frame (w3/124): the title alone on its row, then
 * the instance filter and the two segmented controls wrapping under it, and
 * Memory, CPU and Total Instances, each with its limit and latest figure.
 */
function ApplicationMetricsCardSkeleton({
  instanceFilter,
}: {
  /** The service runs instances, so the card draws its instance filter. */
  instanceFilter: boolean;
}) {
  const { t } = useTranslations();
  const figure = <Skeleton className="h-4 w-32" />;
  return (
    <Card>
      <CardHeader className="flex-row flex-wrap items-center justify-between gap-3">
        <Skeleton className="h-4 w-40" />
        <div className="flex flex-wrap items-center gap-2">
          {instanceFilter ? (
            <Skeleton className={cn("h-9 w-36", TOUCH_TARGET_HEIGHT)} />
          ) : null}
          <ReservedSegments
            labels={[
              t("metrics.aggregateRaw"),
              t("metrics.aggregateMin"),
              t("metrics.aggregateMax"),
              t("metrics.aggregateAvg"),
            ]}
          />
          <ReservedSegments
            labels={[t("metrics.filterPercentage"), t("metrics.filterTotal")]}
          />
        </div>
      </CardHeader>
      <CardContent className="space-y-6">
        <MetricSectionSkeleton title={t("metrics.memory")} extra={figure} />
        <MetricSectionSkeleton title={t("metrics.cpu")} extra={figure} />
        <MetricSectionSkeleton
          title={t("metrics.totalInstances")}
          extra={figure}
        />
      </CardContent>
    </Card>
  );
}

/**
 * NetworkMetricsCard's frame (w3/124): its title, and for a paid web service
 * the subtitle, the Status Code, Host and Path filters, Total Requests (its
 * count and Group by) and Response Times (its Percentile). Every type has
 * Outbound Bandwidth and the month-to-date line under it (w4/613, w3/103,
 * w4/m728, w4/766).
 */
function NetworkMetricsCardSkeleton({
  servesRequests,
}: {
  servesRequests: boolean;
}) {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader className="flex-row items-start justify-between gap-2">
        <div className="space-y-1.5">
          <Skeleton className="h-4 w-32" />
          {servesRequests ? (
            <CardDescription className="relative">
              <ReservedText>{t("metrics.networkDescription")}</ReservedText>
            </CardDescription>
          ) : null}
        </div>
        {servesRequests ? (
          // The two selects share a phone's line and the path field takes the
          // next; below 24rem each takes its own.
          <div className="flex flex-wrap items-center gap-2">
            <ReservedSelect
              label={t("metrics.statusCode")}
              value={t("metrics.statusCodeAll")}
              className="min-w-36 max-sm:min-w-0 max-sm:flex-1 max-[24rem]:basis-full"
            />
            <ReservedSelect
              label={t("metrics.host")}
              value={t("metrics.hostAll")}
              className="max-w-72 min-w-36 max-sm:min-w-0 max-sm:flex-1 max-[24rem]:basis-full"
            />
            <Skeleton
              className={cn("h-8 w-40 max-sm:basis-full", TOUCH_TARGET_HEIGHT)}
            />
          </div>
        ) : null}
      </CardHeader>
      <CardContent className="space-y-6">
        {servesRequests ? (
          <>
            <MetricSectionSkeleton
              title={t("metrics.totalRequests")}
              extra={
                <div className="flex flex-wrap items-center gap-2">
                  <Skeleton className="h-4 w-20" />
                  <ReservedSelect
                    label={t("metrics.groupBy")}
                    value={t("metrics.groupByAllRequests")}
                    className="min-w-40"
                  />
                </div>
              }
            />
            <MetricSectionSkeleton
              title={t("metrics.responseTimes")}
              extra={
                <ReservedSelect
                  label={t("metrics.percentile")}
                  value="p90"
                  className="min-w-36"
                />
              }
            />
          </>
        ) : null}
        <MetricSectionSkeleton title={t("metrics.outboundBandwidth")} />
        <MonthToDateUsageSkeleton />
      </CardContent>
    </Card>
  );
}

export function ServiceMetricsSkeleton({
  staticSite = false,
  servesRequests = true,
  cronJob = false,
  runsInstances = true,
  freeServiceId,
}: {
  /** A static site's page: Outbound Bandwidth alone, with no Application
   *  card and no request charts (w5/m48, w4/766). */
  staticSite?: boolean;
  /** False for a worker, cron job or private service: its Network card is
   *  Outbound Bandwidth alone, with no request controls (w4/613). */
  servesRequests?: boolean;
  /** A cron job's page: the range picker and Outbound Bandwidth alone, with
   *  no event controls and no Application card (w3/103). */
  cronJob?: boolean;
  /** False while the service is suspended or asleep: its Application card
   *  has no instance filter (w3/124). */
  runsInstances?: boolean;
  /** A Free service's id (w4/m728): its page is Outbound Bandwidth alone and
   *  then the greyed Application Metrics card, which needs no data, so the
   *  frame draws it as it is. */
  freeServiceId?: string;
}) {
  return (
    <PendingFrame
      route={staticSite ? "static-metrics" : "service-metrics"}
      className="space-y-6"
    >
      {staticSite ? null : <MetricsStreamBannerSkeleton />}
      {cronJob ? (
        <Region name="metrics-filters" className="flex items-center">
          <Skeleton className="h-8 w-40 max-lg:h-11 pointer-coarse:h-11" />
        </Region>
      ) : (
        // MetricsFilters' row (w37/020): the range select on the left and
        // Render's events picker (icon-only on phones) + timeline toggle on the
        // right, each 44 px tall below lg or on a coarse pointer.
        <Region
          name="metrics-filters"
          className="flex flex-wrap items-center gap-3 max-sm:flex-nowrap max-sm:gap-2"
        >
          <Skeleton className="h-8 w-40 max-lg:h-11 pointer-coarse:h-11 max-sm:w-auto max-sm:flex-1" />
          <div className="ml-auto flex shrink-0 items-center gap-3 max-sm:gap-2">
            <Skeleton className="h-8 w-36 max-lg:h-11 pointer-coarse:h-11 max-sm:size-11" />
            <Skeleton className="h-8 w-[38px] max-lg:size-11 pointer-coarse:size-11" />
          </div>
        </Region>
      )}
      {!staticSite && !cronJob && !freeServiceId ? (
        <Region name="application-metrics">
          <ApplicationMetricsCardSkeleton instanceFilter={runsInstances} />
        </Region>
      ) : null}
      <Region name="network-metrics">
        <NetworkMetricsCardSkeleton
          servesRequests={
            servesRequests && !staticSite && !cronJob && !freeServiceId
          }
        />
      </Region>
      {freeServiceId ? (
        // Inert, as every ready control a frame draws: its links wait for
        // the page.
        <Region name="free-application-metrics" inert>
          <FreeApplicationMetricsCard serviceId={freeServiceId} />
        </Region>
      ) : null}
    </PendingFrame>
  );
}

export function ServiceEnvironmentSkeleton() {
  const { t } = useTranslations();
  const cached = useCachedEnvironmentFrame("serviceId");
  return (
    <PendingFrame route="service-environment" className="space-y-6">
      {/* The tab's name is the layout's heading; this is its description,
          laid out invisibly so it wraps where the ready one does (w1/211). */}
      <Region
        name="page-header"
        className={cn("relative", SERVICE_TAB_DESCRIPTION_CLASS)}
      >
        <ReservedText>{t("services.environmentPageDescription")}</ReservedText>
      </Region>
      <Region name="environment-editor" className="space-y-6">
        {/* Variables, then Secret Files, as the loaded cards lay them out,
            each with the service's own rows when an earlier visit left them
            in the cache, and the Secret Files card this service has
            (w1/211). */}
        <EnvironmentCardsSkeleton
          counts={cached}
          envDescription={t("services.envDescription")}
          secretFilesDescription={t(
            SECRET_FILES_DESCRIPTION[cached.secretFilesAccess ?? "default"],
          )}
        />
      </Region>
      <Region name="environment-groups">
        <Card>
          {/* The ready card's header, its copy laid out in this language,
              and Create environment group. */}
          <CardHeader className={ENV_CARD_HEADER_CLASS}>
            <div>
              <CardTitle as="h3" className="relative w-fit max-w-full">
                <ReservedText>
                  {t("services.envGroupsLinkedTitle")}
                </ReservedText>
              </CardTitle>
              <CardDescription
                className={cn(ENV_CARD_DESCRIPTION_CLASS, "relative w-fit")}
              >
                <ReservedText>
                  {t("services.envGroupsDescription")}
                </ReservedText>
              </CardDescription>
            </div>
            <CardAction
              className={cn(ENV_CARD_ACTION_CLASS, "justify-self-start")}
            >
              <ReservedButton
                variant="outline"
                size="sm"
                className={TOUCH_TARGET_HEIGHT}
              >
                <Plus />
                {t("services.envCreateEnvGroup")}
              </ReservedButton>
            </CardAction>
          </CardHeader>
          {/* The card draws the same lists while its groups load (w1/210). */}
          <CardContent>
            <EnvGroupsListSkeleton />
          </CardContent>
        </Card>
      </Region>
    </PendingFrame>
  );
}

// A service whose Settings page is not known yet (its parent is still loading):
// the common shapes, a repo-backed web service and a static site. Every
// service has a data center (ADR128), so General reserves that row too; only
// a Free plan's notice, unknown until the read lands, can still grow the card
// (w1/284).
const REPRESENTATIVE_DATA_CENTER = { id: "fsn1", name: "Falkenstein" };
const REPRESENTATIVE_SERVICE: SettingsSkeletonService = {
  type: "web_service",
  repo: "https://github.com/example/app",
  runtime: "node",
  dataCenter: REPRESENTATIVE_DATA_CENTER,
};
const REPRESENTATIVE_STATIC_SITE: SettingsSkeletonService = {
  type: "static_site",
  repo: "https://github.com/example/site",
  dataCenter: REPRESENTATIVE_DATA_CENTER,
};

export { SettingsSectionSkeleton };

/**
 * A service's Settings page while it loads: one region per section of
 * serviceSettingsSections, the list the page renders and its navigation links,
 * so the three cannot drift apart (w5/m124). service is the parent route's
 * service when it has loaded; otherwise the common shape of the route's base
 * stands in (staticSite). The workspace's plan, as the shell knows it, decides
 * the Log Stream section as the page does while it reads eligibility
 * (w1/m1125).
 */
export function ServiceSettingsSkeleton({
  service,
  staticSite = false,
}: {
  service?: SettingsSkeletonService;
  staticSite?: boolean;
}) {
  const plan = useKnownWorkspacePlan();
  const shape =
    service ??
    (staticSite ? REPRESENTATIVE_STATIC_SITE : REPRESENTATIVE_SERVICE);
  const sections = serviceSettingsSections(shape, {
    logStream: logStreamPlan(plan),
  });

  return (
    <PendingFrame
      route={
        isStaticSiteType(shape.type) ? "static-settings" : "service-settings"
      }
      className={cn("service-settings-layout", SECTIONED_GRID_CLASS)}
    >
      <ResponsiveSectionNavigationSkeleton count={sections.length} />
      <div className={SECTIONED_BODY_CLASS}>
        {sections.map((section) => (
          <Region key={section} name={section}>
            <SettingsSectionSkeleton section={section} service={shape} />
          </Region>
        ))}
      </div>
    </PendingFrame>
  );
}

/**
 * A cron job's plan page, Render's `/cron/<id>/plan` (w3/105): its Compute
 * section with the plan cards open, as CronPlanPage draws it.
 */
export function ServiceCronPlanSkeleton({
  currentPlan,
}: {
  /** Undefined while unknown. */
  currentPlan?: string | null;
}) {
  return (
    <PendingFrame route="cron-plan">
      <Region name="plan-picker">
        <ComputePlanPickerSkeleton
          serviceType="cron_job"
          currentPlan={currentPlan}
        />
      </Region>
    </PendingFrame>
  );
}

/**
 * The Compute page (w6/m483): the Compute section with its plan row, then —
 * for a scalable type — Autoscaling, Manual Scaling and Recent Metrics, the
 * order the ready page draws them in. A cron job has a compute plan but no
 * scaling, so its frame stops after the Compute section. An undecided type
 * (null) reserves the scaling sections every other compute type has.
 */
export function ServiceComputeSkeleton({
  serviceType = null,
  currentPlan,
  hasDisk = false,
}: {
  serviceType?: string | null;
  /** Undefined while unknown. */
  currentPlan?: string | null;
  /** True when the loaded service has a persistent disk (w4/753). */
  hasDisk?: boolean;
}) {
  const { t } = useTranslations();
  const { currentWorkspace } = useWorkspace();
  const scalable =
    serviceType === null || supportsScalingType(deriveServiceType(serviceType));
  return (
    <PendingFrame route="service-compute" className="space-y-6">
      <Region name="compute-plan">
        <ComputePlanSectionSkeleton
          serviceType={serviceType}
          currentPlan={currentPlan}
          title={t("services.planPickerTitle")}
        />
      </Region>
      {scalable ? (
        <>
          {hasDisk ? (
            <Region name="scaling-disk-notice">
              <DiskScalingNoticeSkeleton />
            </Region>
          ) : (
            <>
              {/* The scaling cards' own loading frames, which hold the ready
                  cards' geometry in the autoscaling-off state (w4/688). */}
              <Region name="autoscaling">
                <AutoscalingLoadingCard
                  plan={currentPlan}
                  workspacePlan={currentWorkspace?.plan}
                />
              </Region>
              <Region name="manual-scaling">
                <ManualScalingSkeleton plan={currentPlan} />
              </Region>
            </>
          )}
          <Region name="recent-metrics">
            <ScalingRecentMetricsSkeleton />
          </Region>
        </>
      ) : null}
    </PendingFrame>
  );
}

/**
 * A service's Disk tab: its description, then the disk card, or nothing more
 * on a Free service (`upgrade`, w1/m693), whose page is the description under
 * Render's upgrade dialog. The dialog floats over the page, so the frame
 * leaves it out.
 */
export function ServiceDiskSkeleton({
  upgrade = false,
}: {
  upgrade?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <PendingFrame route="service-disk" className="space-y-6">
      {/* The page's own line, laid out invisibly, so it wraps where the
          ready one does: on Free it is all the page has. */}
      <Region
        name="disk-description"
        className={cn("relative", SERVICE_TAB_DESCRIPTION_CLASS)}
      >
        <ReservedText>{t("services.diskDescription")}</ReservedText>
      </Region>
      {upgrade ? null : (
        <Region name="disk-card">
          <Card>
            <CardContent>
              <PanelCenteredStateSkeleton />
            </CardContent>
          </Card>
        </Region>
      )}
    </PendingFrame>
  );
}

/**
 * A service's One-Off Jobs page while it loads (w6/m999): Render's spinner,
 * drawn as the first rows of its list, which is what the page reads next.
 */
export function ServiceJobsSkeleton() {
  return (
    <PendingFrame route="service-jobs">
      <Region name="jobs-list">
        <div className="divide-y rounded-lg border">
          {[0, 1, 2].map((row) => (
            <div key={row} className="flex items-center gap-3 px-4 py-3">
              <Skeleton className="size-4" />
              <Skeleton className="h-4 w-40" />
              <Skeleton className="ml-auto h-5 w-20" />
            </div>
          ))}
        </div>
      </Region>
    </PendingFrame>
  );
}

/**
 * A service's Shell page: its description, then what the page will draw for
 * this service (w3/124): the Web Shell, its header's line still a bar
 * (w1/198) or, before the first release goes live, refused (w1/201),
 * Render's sample terminal on Free (w1/m693), or the one "Shell access isn't
 * available" card a suspended or shell-less service lands on.
 * Unknown access draws the terminal, maximized when the URL says
 * `?mode=maximize` (w1/m763).
 */
export function ServiceShellSkeleton({
  access = null,
  maximized = false,
}: {
  access?: ShellAccess | null;
  maximized?: boolean;
}) {
  const { t } = useTranslations();
  return (
    <PendingFrame route="service-shell" className="space-y-6">
      {/* The tab's name is the layout's heading; this is its description. */}
      <Region
        name="page-header"
        className={cn("relative", SERVICE_TAB_DESCRIPTION_CLASS)}
      >
        <ReservedText>{t("services.shellDescription")}</ReservedText>
      </Region>
      <ServiceShellCardsSkeleton access={access} maximized={maximized} />
    </PendingFrame>
  );
}

/**
 * ServiceShellPage's cards on their ready geometry (w3/124): the copy is laid
 * out invisibly, so each description wraps where the ready one does, and the
 * unavailable card keeps the ready card's reading measure (`max-w-3xl`). The
 * Web Shell opens with the page's own header and Render's placeholder bar for
 * its line (w1/198), as the page does until the shell decision and the
 * caller's SSH keys answer, over Render's frame (w1/250). The terminal's box
 * is measured by the page's rule, under a disabled Maximize and Render's
 * divider (w1/235), or over the whole window under a disabled Minimize
 * (w1/m763), and shows Render's starting spinner, whose clock the page's
 * carries on (w1/203). Before the service's first release goes live, the
 * shell decision can only refuse, so the Shell is the page's refused one, in
 * the page whatever the URL's `mode`: the line's sentence, the empty picker
 * row and the refusal's box (w1/201).
 */
export function ServiceShellCardsSkeleton({
  access = null,
  maximized = false,
}: {
  access?: ShellAccess | null;
  maximized?: boolean;
}) {
  const { t } = useTranslations();
  if (access && !access.eligible && access.upgrade) {
    // A Free service's sample terminal, in the box the page draws under its
    // upgrade dialog (w1/m693), Render's 300 px. The dialog floats over the
    // page, so the frame leaves it out.
    return (
      <Region name="sample-terminal">
        <ShellFrame size="sample">
          <Skeleton className="absolute inset-2 bg-zinc-800" />
        </ShellFrame>
      </Region>
    );
  }
  if (access && !access.eligible) {
    // The ready card names the remedy a suspended service has, and otherwise
    // the general reason and the SSH keys link.
    const remedy = access.remedy.action ? access.remedy : null;
    return (
      <Region name="ssh-connection">
        <Card className="max-w-3xl">
          <CardHeader>
            <Skeleton className="h-4 w-52" />
            <CardDescription className="relative">
              <ReservedText>
                {t(remedy ? remedy.reason : "services.shellUnavailableBody")}
              </ReservedText>
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <ReservedButton variant="outline" size="sm" data-touch-spacer>
              {remedy?.action ? (
                t(remedy.action.label)
              ) : (
                <>
                  <KeyRound />
                  {t("services.shellManageKeys")}
                </>
              )}
            </ReservedButton>
          </CardContent>
        </Card>
      </Region>
    );
  }
  const reason = access?.unreleased
    ? access.cron
      ? "services.shellHeaderCronRedeploy"
      : "services.shellHeaderRedeploy"
    : access?.offline
      ? "services.shellHeaderOffline"
      : null;
  const header = (
    <ShellHeader>
      {reason ? (
        <ShellReasonLine reason={reason}>
          <div className="relative">
            <ReservedText>{t("services.shellHeaderWithoutSsh")}</ReservedText>
          </div>
        </ShellReasonLine>
      ) : (
        <ShellLinePending />
      )}
    </ShellHeader>
  );
  if (access?.unreleased) {
    return (
      <Region name="web-terminal">
        {header}
        <ShellRefusalPanel />
      </Region>
    );
  }
  return (
    <Region name="web-terminal">
      {header}
      <ShellWindow
        controls={
          // Render's frame draws the picker alone: its words are inside the
          // button (w1/199).
          <>
            <Skeleton
              className={cn("h-8 w-[220px] min-w-0", TOUCH_TARGET_HEIGHT)}
            />
            {maximized ? null : (
              <MaximizeButton
                surface="shell"
                maximized={false}
                disabled
                className="ml-auto"
              />
            )}
          </>
        }
      >
        {/* The terminal's box as it starts, with Render's spinner and
            "Connecting…" at its first cell and no status bar, as the page
            draws it until the shell writes (w1/203). */}
        <ShellOverlay
          maximized={maximized}
          minimize={<MaximizeButton surface="shell" maximized disabled />}
        >
          <ShellFrame size={maximized ? "maximized" : "page"}>
            <ShellStarting />
          </ShellFrame>
        </ShellOverlay>
      </ShellWindow>
    </Region>
  );
}

export function StaticEdgeRulesSkeleton() {
  return (
    <PendingFrame route="static-edge-rules">
      <Region name="rules-editor">
        <Card>
          <CardContent>
            <StaticEdgeRulesEditorSkeleton />
          </CardContent>
        </Card>
      </Region>
    </PendingFrame>
  );
}

export function StaticEdgeRulesEditorSkeleton() {
  return (
    <div aria-hidden="true" className="space-y-3">
      <div className="flex items-center justify-between gap-2">
        <div className="space-y-1.5">
          <Skeleton className="h-4 w-32" />
          <Skeleton className="h-3 w-64 max-w-full" />
        </div>
        <Skeleton className="h-8 w-24" />
      </div>
      {/* Same 40rem minimum as the ready rule tables, clipped to the card. */}
      <TableRowsSkeleton rows={2} columns={4} rowClassName="min-w-[40rem]" />
      <div className="flex justify-end">
        <Skeleton className="h-9 w-20" />
      </div>
    </div>
  );
}

export function WebhookActivitySkeleton() {
  return (
    <PendingFrame route="webhook-activity">
      <Region name="deliveries">
        <TableCardSkeleton rows={3} columns={7} controls description />
      </Region>
    </PendingFrame>
  );
}

/** A ready `Label`'s line box (`text-sm leading-none font-medium`). */
function ReservedLabel({ children }: { children: React.ReactNode }) {
  return (
    <div className="relative flex w-fit text-sm leading-none font-medium">
      <ReservedText>{children}</ReservedText>
    </div>
  );
}

/** A ready muted help paragraph, wrapping as its translated copy does. */
function ReservedHelp({
  children,
  className = "text-sm",
}: {
  children: React.ReactNode;
  className?: string;
}) {
  return (
    <div className={cn("relative text-muted-foreground", className)}>
      <ReservedText>{children}</ReservedText>
    </div>
  );
}

/**
 * Mirrors `WebhookSettingsCard` (w4/295): the plain status row (label + help
 * beside the switch), Name, Destination URL and the masked signing secret as
 * label → help → input (w3/m282) — each static string reserved with its own
 * translated copy so it wraps as the ready page does. No endpoint value shows.
 */
export function WebhookSettingsSkeleton() {
  const { t } = useTranslations();
  return (
    <PendingFrame route="webhook-settings" className="space-y-6">
      <Region name="settings-general">
        <Card>
          <CardHeader>
            <CardTitle className="relative w-fit">
              <ReservedText>{t("webhooks.settingsGeneral")}</ReservedText>
            </CardTitle>
          </CardHeader>
          <CardContent className="space-y-6">
            <div
              data-skeleton-region="settings-status"
              className="flex items-start justify-between gap-4"
            >
              <div>
                <ReservedLabel>{t("webhooks.settingsStatus")}</ReservedLabel>
                <ReservedHelp>{t("webhooks.settingsStatusHelp")}</ReservedHelp>
              </div>
              <Skeleton className="h-5 w-9 shrink-0 rounded-full" />
            </div>
            {(
              [
                ["webhooks.fieldName", "webhooks.fieldNameHelp"],
                ["webhooks.fieldUrl", "webhooks.fieldUrlHelp"],
              ] as const
            ).map(([label, help]) => (
              <div
                key={label}
                data-skeleton-region="settings-field"
                className="space-y-2"
              >
                <ReservedLabel>{t(label)}</ReservedLabel>
                <ReservedHelp>{t(help)}</ReservedHelp>
                <Skeleton className="h-9 w-full" />
              </div>
            ))}
            <div data-skeleton-region="settings-secret" className="space-y-2">
              <ReservedLabel>{t("webhooks.secretLabel")}</ReservedLabel>
              <ReservedHelp>{t("webhooks.secretHelp")}</ReservedHelp>
              <Skeleton className="h-9 w-full" />
            </div>
          </CardContent>
        </Card>
      </Region>
      <Region name="settings-events">
        <Card>
          <CardHeader>
            <CardTitle className="relative w-fit">
              <ReservedText>{t("webhooks.settingsEvents")}</ReservedText>
            </CardTitle>
            <CardDescription className="relative">
              <ReservedText>{t("webhooks.fieldEventsHelp")}</ReservedText>
            </CardDescription>
          </CardHeader>
          <CardContent className="space-y-4">
            <WebhookEventPickerSkeleton />
            <div className="flex justify-end">
              <ReservedButton variant="default">
                {t("webhooks.saveChanges")}
              </ReservedButton>
            </div>
          </CardContent>
        </Card>
      </Region>
      <Region name="danger-zone">
        <Card>
          <CardHeader>
            <CardTitle className="relative w-fit text-destructive">
              <ReservedText>{t("webhooks.deleteSection")}</ReservedText>
            </CardTitle>
            <CardDescription className="relative">
              <ReservedText>{t("webhooks.deleteConfirmBody")}</ReservedText>
            </CardDescription>
          </CardHeader>
          <CardContent>
            <ReservedButton variant="destructive">
              {t("webhooks.delete")}
            </ReservedButton>
          </CardContent>
        </Card>
      </Region>
    </PendingFrame>
  );
}

// A date and an id of typical width for the frame's header rows; the date is
// zone-less, so the server and the browser word it alike.
const PROVENANCE_SAMPLE_DATE = "2026-01-15T12:00:00";
const PROVENANCE_SAMPLE_WEBHOOK_ID = "whk-0000000000000000000a";

/** The webhook header's id row, invisible under one bar: its label in this
 *  language, an id (every one is as long), and the copy button's 32 px, so it
 *  wraps where the ready one does. */
function WebhookIdFrame() {
  const { t } = useTranslations();
  return (
    <span className="relative flex items-center gap-1">
      <span className="invisible contents">
        {t("webhooks.idLabel")}{" "}
        <code className="font-mono text-xs">
          {PROVENANCE_SAMPLE_WEBHOOK_ID}
        </code>
        <span className="size-8 shrink-0" />
      </span>
      <SkeletonSpan />
    </span>
  );
}

/** The webhook header's "Created by" line, invisible under one bar, with a
 *  20 px avatar's room: it wraps as the ready line does. */
function WebhookProvenanceFrame() {
  const { i18n } = useTranslations();
  return (
    <WebhookCreatedByLine
      frame
      creator={<WebhookCreatorFrame />}
      date={formatDateLong(PROVENANCE_SAMPLE_DATE, i18n.language) ?? ""}
    />
  );
}

export function WebhookDetailShellSkeleton() {
  const routeId = useRouterState({
    select: (state) => state.matches.at(-1)?.routeId,
  });
  const settings = routeId === "/webhook/$webhookId/settings";
  return (
    <PendingFrame
      route="webhook-active-tab"
      className="flex min-h-0 flex-1 flex-col"
    >
      {/* The ready header's rows at their heights (w1/m756): the kicker's
          16 px over the name's 28, the id and URL at their copy buttons' 32
          px, the "Created by" line as it wraps with a 20 px avatar, and one
          line of 22 px event chips. */}
      <Region
        name="webhook-header"
        className="space-y-3 border-b px-4 py-4 sm:px-6"
      >
        <div className="flex items-center gap-3">
          <Skeleton className="size-9 shrink-0" />
          <div>
            <div className="flex h-4 items-center">
              <Skeleton className="h-3 w-24" />
            </div>
            <div className="flex h-7 items-center gap-2">
              <Skeleton className="h-6 w-48" />
              <Skeleton className="h-5 w-16 rounded-full" />
            </div>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-x-6 gap-y-2 pl-12 text-sm">
          <WebhookIdFrame />
          <Skeleton className="h-8 w-48 max-w-full" />
          <WebhookProvenanceFrame />
        </div>
        <div className="flex flex-wrap gap-2 pl-12">
          {Array.from({ length: 3 }, (_, index) => (
            <Skeleton key={index} className="h-[22px] w-20 rounded-full" />
          ))}
        </div>
      </Region>
      <Region name="tabs" className="flex gap-4 border-b px-4 py-2 sm:px-6">
        <Skeleton className="h-[21px] w-16" />
        <Skeleton className="h-[21px] w-16" />
      </Region>
      <PageScroll>
        <Region name="active-tab" className="mx-auto w-full max-w-5xl">
          {settings ? <WebhookSettingsSkeleton /> : <WebhookActivitySkeleton />}
        </Region>
      </PageScroll>
    </PendingFrame>
  );
}

/**
 * A Postgres database's Info page before the database resolves (w3/m641):
 * its cards in its order (General, Connections, Access control, the SQL
 * console, then the danger zone's actions), each at the ready card's bounds.
 */
export function DatabaseInfoSkeleton() {
  return (
    <PendingFrame route="database-info" className="space-y-6">
      <Region name="metadata">
        <DatastoreMetadataPreview kind="postgres" />
      </Region>
      <Region name="connection">
        <DatastoreConnectionsPreview kind="postgres" />
      </Region>
      <Region name="access-control">
        <ReservedCardSkeleton height={240} />
      </Region>
      {/* The mounted SQL console's height, measured: 439 px stacked at a
          390 px phone, 375 px from sm. Its deferred slot reserves the same. */}
      <Region name="sql-console">
        <ReservedCardSkeleton className="h-[439px] sm:h-[375px]" />
      </Region>
      {/* Delete, Restart and Suspend, at the ready buttons' widths (157,
          162 and 172 px): Suspend wraps to a second row below `sm`. */}
      <Region
        name="danger-zone"
        className="flex min-h-[5.25rem] flex-wrap items-center gap-3 sm:min-h-9"
      >
        <Skeleton className="h-9 w-[9.8125rem]" />
        <Skeleton className="h-9 w-[10.125rem]" />
        <Skeleton className="h-9 w-[10.75rem]" />
      </Region>
    </PendingFrame>
  );
}

/**
 * A Postgres database's Plan page (w3/m641): the plan card (its tiers, the
 * Storage row and the Storage Autoscaling row), then High Availability.
 */
export function DatabasePlanSkeleton() {
  // A Free database's plan card carries Render's note (w4/m727): the open
  // database decides it on a page switch.
  const open = useOptionalDatabaseDetail()?.database;
  return (
    <PendingFrame route="database-plan" className="space-y-6">
      <Region name="plan">
        <DatastorePlanPreview
          kind="postgres"
          free={isFreeDatastorePlan(open?.plan)}
        />
      </Region>
      <Region name="high-availability">
        <DatabaseHighAvailabilityPreview />
      </Region>
    </PendingFrame>
  );
}

/** A Postgres database's Apps page (w3/m641): pgAdmin and PgHero. */
export function DatabaseAppsSkeleton() {
  return (
    <PendingFrame route="database-apps">
      <Region name="apps">
        <AdminAppsPanelSkeleton />
      </Region>
    </PendingFrame>
  );
}

/**
 * A Postgres database's Recovery page (w3/m641). Whether backups run and the
 * database an export names decide the card's shape, so it reads them off the
 * database when one is known: the layout passes what its cache holds, and a
 * page switch reads the open database. Before either, the scope line names
 * the database a create that names none gets, from `databaseId` (w3/121).
 */
export function DatabaseRecoverySkeleton({
  database,
  databaseId,
}: {
  database?: Pick<DatabaseDetailView, "backupsEnabled" | "databaseName"> | null;
  /** The URL's database, which the layout passes on a cold load. */
  databaseId?: string;
}) {
  const open = useOptionalDatabaseDetail()?.database;
  const known = database ?? open;
  const exportScope = known
    ? known.databaseName
    : databaseId
      ? defaultPostgresDatabaseName(databaseId)
      : null;
  return (
    <PendingFrame route="database-recovery">
      <Region name="recovery">
        <RecoveryPanelSkeleton
          backupsEnabled={known?.backupsEnabled !== false}
          exportScope={exportScope}
        />
      </Region>
    </PendingFrame>
  );
}

/**
 * A Postgres database's guided version-upgrade page (w3/m676): the versions
 * card, with Render's steps under it while a newer major exists, else its
 * one-line "latest supported version". The database the layout's cache holds,
 * or the open one on a page switch, decides which.
 */
export function DatabaseVersionUpgradeSkeleton({
  database,
}: {
  database?: Pick<
    DatabaseDetailView,
    | "plan"
    | "name"
    | "version"
    | "backupsEnabled"
    | "versionUpgradeAvailable"
    | "lastUpgradeRun"
  > | null;
}) {
  const open = useOptionalDatabaseDetail()?.database;
  const known = database ?? open;
  const latest =
    known != null &&
    !upgradeAvailable(known) &&
    !upgradeRunning(known.lastUpgradeRun);
  // A paid database has backups, so the clone step and the PITR change lead
  // unless the database says otherwise.
  const backups = known ? known.backupsEnabled : true;
  const cloneStep = backups && !(known && isUpgradeClone(known.name));
  return (
    <PendingFrame route="database-version-upgrade" className="space-y-6">
      <Region name="versions">
        <Card>
          <CardHeader>
            <Skeleton className="h-4 w-48" />
            {/* The current-version badge. */}
            <Skeleton className="mt-1 h-[22px] w-52" />
          </CardHeader>
          <CardContent>
            {latest ? (
              <Skeleton className="h-5 w-full max-w-[28rem]" />
            ) : (
              <div className="space-y-6">
                <div className="space-y-1">
                  <Skeleton className="h-6 w-32" />
                  <Skeleton className="h-5 w-72 max-w-full" />
                </div>
                {/* What the upgrade changes for good: its title and one line
                    per change (PITR when backups are enabled, extension updates,
                    and no downgrade), wrapped on a phone. */}
                <Skeleton
                  className={cn(
                    "w-full rounded-lg",
                    backups
                      ? "h-[11rem] sm:h-[7.125rem]"
                      : "h-[8rem] sm:h-[5.75rem]",
                  )}
                />
                <div>
                  {cloneStep ? (
                    <div className="flex gap-4 pb-6">
                      <Skeleton className="size-7 shrink-0 rounded-full" />
                      <div className="min-w-0 flex-1 space-y-2">
                        <Skeleton className="mt-1 h-5 w-80 max-w-full" />
                        <Skeleton className="h-[3.75rem] w-full sm:h-10" />
                        <Skeleton className="h-9 w-40" />
                      </div>
                    </div>
                  ) : null}
                  <div className="flex gap-4">
                    <Skeleton className="size-7 shrink-0 rounded-full" />
                    <div className="min-w-0 flex-1 space-y-2">
                      <Skeleton className="mt-1 h-5 w-44" />
                      <Skeleton className="h-[5rem] w-full sm:h-10" />
                      <Skeleton className="h-9 w-48" />
                      {/* Read release notes. */}
                      <Skeleton className="h-5 w-36" />
                    </div>
                  </div>
                </div>
              </div>
            )}
          </CardContent>
        </Card>
      </Region>
    </PendingFrame>
  );
}

/**
 * A Postgres database's Metrics page (w3/m641): the metrics card, then
 * Insights, which Render keeps below its charts.
 */
export function DatabaseMetricsSkeleton() {
  return (
    <PendingFrame route="database-metrics" className="space-y-6">
      <MetricsStreamBannerSkeleton />
      <Region name="datastore-metrics">
        <DatastoreMetricsCardSkeleton kind="database" />
      </Region>
      <Region name="insights">
        <ReservedCardSkeleton height={360} />
      </Region>
    </PendingFrame>
  );
}

function DatastoreLogsSkeletonFrame({ live }: { live: boolean }) {
  return (
    <PendingFrame
      route="datastore-logs"
      className="mx-auto w-full max-w-5xl space-y-4"
    >
      {/* DatastoreLogViewer's toolbar, control for control: Render's
          search box (w4/824), range, then Maximize and Options (w3/m509),
          which a phone puts on the range's row, the search on its own row
          under them. The page is no touch region, so only the icon buttons
          grow on a touch layout. */}
      <Region name="log-filters" className="flex flex-wrap items-center gap-3">
        <Skeleton className="h-9 min-w-56 flex-1 max-sm:basis-full" />
        <Skeleton className="h-8 w-40 max-sm:order-first" />
        <div className={DATASTORE_LOG_ACTIONS_CLASS}>
          <Skeleton className={LOG_ICON_BUTTON_CLASS} />
          <Skeleton className={LOG_ICON_BUTTON_CLASS} />
        </div>
      </Region>
      <Region name="log-lines" className="min-h-64">
        <LogPanelSkeleton showStreamStatus={live} />
      </Region>
    </PendingFrame>
  );
}

function RouterDatastoreLogsSkeleton() {
  const live = useRouterState({
    select: (state) => {
      const search = parseDatastoreLogSearch(
        (state.location.search ?? {}) as Record<string, unknown>,
      );
      return isLiveTail(
        logRangeFromSearch(search, DEFAULT_DATASTORE_LOG_RANGE),
      );
    },
  });
  return <DatastoreLogsSkeletonFrame live={live} />;
}

/**
 * A Postgres database's or Key Value instance's Logs loading frame (w3/173):
 * draws the stream status line under the log panel only when the URL names
 * Live tail (`range=live` or Render's `r=live`), matching `DatastoreLogViewer`.
 * Renders safely outside a router (defaulting to Last hour) for standalone
 * skeleton tests.
 */
export function DatastoreLogsSkeleton() {
  const router = useRouter({ warn: false });
  return router ? (
    <RouterDatastoreLogsSkeleton />
  ) : (
    <DatastoreLogsSkeletonFrame live={false} />
  );
}

// DatastoreMetricsPanel's sections, in its order.
const DATASTORE_METRIC_SECTIONS = {
  keyvalue: [
    { title: "metrics.diskTitle" },
    { title: "metrics.diskActivityTitle" },
    { title: "metrics.datastoreCpuTitle" },
    { title: "metrics.memoryTitle" },
    { title: "metrics.connectionsTitle" },
  ],
  database: [
    { title: "metrics.diskTitle" },
    { title: "metrics.diskActivityTitle" },
    { title: "metrics.diskOperationsTitle", legend: true },
    { title: "metrics.datastoreCpuTitle" },
    { title: "metrics.memoryTitle" },
    { title: "metrics.networkActivityTitle" },
    // Replication Lag appears only with a read replica (w6/m871), which the
    // preview cannot know of, so it previews the database without one.
    ...DATABASE_CHARTS.filter((chart) => chart.id !== "replication-lag"),
  ],
} as const;

/**
 * DatastoreMetricsPanel before its resource resolves (w4/m209): the panel's
 * real description and section headings (the parent layout renders the page's
 * h2, w3-routine/207), its range picker's and Percentage/Total switch's slots
 * (w7/072, w6/m871), and each plot at the populated chart's responsive
 * 600:180 ratio, so nothing moves when the panel and then its series arrive.
 */
export function DatastoreMetricsSkeleton({
  kind,
}: {
  kind: "database" | "keyvalue";
}) {
  return (
    <PendingFrame
      route={`${kind}-metrics`}
      className="mx-auto w-full max-w-5xl"
    >
      <Region name="datastore-metrics" className="space-y-6">
        <MetricsStreamBannerSkeleton />
        <DatastoreMetricsCardSkeleton kind={kind} />
        <DatastoreNetworkMetricsCardSkeleton />
      </Region>
    </PendingFrame>
  );
}

function DatastoreMetricsCardSkeleton({
  kind,
}: {
  kind: "database" | "keyvalue";
}) {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardDescription>
          {t("metrics.datastoreMetricsDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-6">
        <Region
          name="metrics-range"
          className="flex flex-wrap items-center gap-3"
        >
          <Skeleton className="h-8 w-40" />
          {kind === "database" ? (
            <>
              <span
                aria-hidden
                className="relative inline-flex h-9 shrink-0 items-center p-[3px] text-sm font-medium max-lg:h-[50px] pointer-coarse:h-[50px]"
              >
                <span className="invisible whitespace-nowrap border border-transparent px-2">
                  {t("metrics.filterPercentage")}
                </span>
                <span className="invisible whitespace-nowrap border border-transparent px-2">
                  {t("metrics.filterTotal")}
                </span>
                <SkeletonSpan className="rounded-lg" />
              </span>
              <ReservedButton
                variant="outline"
                size="sm"
                className="font-normal"
              >
                {t("metrics.databaseChartPicker")}
                <ChevronDown aria-hidden />
              </ReservedButton>
            </>
          ) : (
            <Skeleton className="h-8 w-44" />
          )}
        </Region>
        {DATASTORE_METRIC_SECTIONS[kind].map((chart) => (
          <div key={chart.title}>
            <div className="mb-2 flex flex-wrap items-center justify-between gap-x-2 gap-y-1">
              <div className="text-sm font-medium text-foreground [overflow-wrap:normal]">
                {t(chart.title)}
              </div>
            </div>
            {"description" in chart && (
              <p className="mb-2 text-xs text-muted-foreground">
                {t(chart.description)}
              </p>
            )}
            {kind === "database" && <div className="h-6" />}
            <Skeleton className="w-full rounded-md" style={CHART_FRAME_STYLE} />
            {"legend" in chart && <div aria-hidden className="min-h-5" />}
          </div>
        ))}
      </CardContent>
    </Card>
  );
}

/** The Network Metrics card under a datastore's panel (w6/m868). */
function DatastoreNetworkMetricsCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("metrics.networkTitle")}</CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        <MetricSectionSkeleton title={t("metrics.outboundBandwidth")} />
        <MonthToDateUsageSkeleton />
      </CardContent>
    </Card>
  );
}

/**
 * A Key Value instance's Info page before the instance resolves (w3/m649):
 * its cards in Render's order (Details, Maxmemory policy and Persistence
 * mode, which Render folds into General, then the plan, Connections,
 * Networking and the danger zone's actions), each at the ready card's bounds.
 */
export function KeyValueInfoSkeleton() {
  return (
    <PendingFrame route="keyvalue-info" className="space-y-6">
      <Region name="metadata">
        <DatastoreMetadataPreview kind="keyvalue" />
      </Region>
      <Region name="maxmemory-policy">
        <KeyValuePolicyPreview policy="maxmemory" />
      </Region>
      <Region name="persistence-mode">
        <KeyValuePolicyPreview policy="persistence" />
      </Region>
      <Region name="plan">
        <DatastorePlanPreview kind="keyvalue" />
      </Region>
      <Region name="connection">
        <DatastoreConnectionsPreview kind="keyvalue" />
      </Region>
      <Region name="networking">
        <KeyValueNetworkingPreview />
      </Region>
      <Region
        name="danger-zone"
        className="flex min-h-[5.25rem] flex-wrap gap-2 sm:min-h-9"
      >
        <Skeleton className="h-9 w-32" />
        <Skeleton className="h-9 w-36" />
      </Region>
    </PendingFrame>
  );
}

/**
 * A Key Value instance's full-page plan chooser, Render's `/r/<id>/plan`
 * (w3/127): the plan card alone, matching KeyValuePlanPage.
 */
export function KeyValuePlanSkeleton() {
  return (
    <PendingFrame route="keyvalue-plan">
      <Region name="plan">
        <DatastorePlanPreview kind="keyvalue" />
      </Region>
    </PendingFrame>
  );
}

type ServiceRouteSkeletonKind =
  | "cron-runs"
  | "deploy-detail"
  | "deploys"
  | "disk"
  | "environment"
  | "events"
  | "jobs"
  | "logs"
  | "compute"
  | "metrics"
  | "rules"
  | "settings"
  | "shell";

const SERVICE_ROUTE_SKELETON_BY_ID = {
  "/services/$serviceId": "deploys",
  "/services/$serviceId/": "deploys",
  "/services/$serviceId/builds/$": "deploys",
  "/services/$serviceId/compute": "compute",
  "/services/$serviceId/deploys/": "deploys",
  "/services/$serviceId/deploys/$deployId": "deploy-detail",
  "/services/$serviceId/disk": "disk",
  "/services/$serviceId/env": "environment",
  "/services/$serviceId/events": "events",
  "/services/$serviceId/headers": "rules",
  "/services/$serviceId/jobs": "jobs",
  "/services/$serviceId/logs": "logs",
  "/services/$serviceId/metrics": "metrics",
  "/services/$serviceId/redirects": "rules",
  "/services/$serviceId/runs": "cron-runs",
  "/services/$serviceId/settings": "settings",
  "/services/$serviceId/shell": "shell",
  "/services/$serviceId/shell/$instance": "shell",
  "/static/$serviceId": "deploys",
  "/static/$serviceId/": "deploys",
  "/static/$serviceId/compute": "compute",
  "/static/$serviceId/deploys/": "deploys",
  "/static/$serviceId/deploys/$deployId": "deploy-detail",
  "/static/$serviceId/disk": "disk",
  "/static/$serviceId/env": "environment",
  "/static/$serviceId/events": "events",
  "/static/$serviceId/headers": "rules",
  "/static/$serviceId/logs": "logs",
  "/static/$serviceId/metrics": "metrics",
  "/static/$serviceId/redirects": "rules",
  "/static/$serviceId/settings": "settings",
  "/static/$serviceId/shell": "shell",
  "/static/$serviceId/shell/$instance": "shell",
} as const satisfies Record<string, ServiceRouteSkeletonKind>;

/**
 * Where a cron job's URL lands instead (w3/m554): its bare URL on Runs and its
 * Compute URL on Settings, so the frame previews the page that will render.
 */
function cronLanding(
  kind: ServiceRouteSkeletonKind | undefined,
  routeId: string | undefined,
  serviceType: string | null,
): ServiceRouteSkeletonKind | undefined {
  if (serviceType === null || !isCronType(serviceType)) return kind;
  if (routeId === "/services/$serviceId" || routeId === "/services/$serviceId/")
    return "cron-runs";
  return kind === "compute" ? "settings" : kind;
}

/** Select the tab frame that a service/static parent loader is blocking. */
export function ServiceRouteContentSkeleton({
  base,
  serviceType = null,
  runsInstances = null,
  shellAccess = null,
  shellMaximized = false,
  freeServiceId,
  diskUpgrade = false,
  deploys,
  events,
}: {
  base: "/services" | "/static";
  /** The service's type when already known (cache), for type-shaped tabs. */
  serviceType?: string | null;
  /** Whether it runs instances now, when known (cache): Metrics' instance
   *  filter (w3/124). */
  runsInstances?: boolean | null;
  /** What its Shell page draws, when known (cache, w3/124). */
  shellAccess?: ShellAccess | null;
  /** The URL maximizes the Shell's terminal (`?mode=maximize`, w1/m763). */
  shellMaximized?: boolean;
  /** The service's id when the cache says its Metrics page is the Free one,
   *  with the greyed Application Metrics card (w4/m728). */
  freeServiceId?: string;
  /** Whether the cache says its Disk tab is Render's upgrade dialog (w1/m693). */
  diskUpgrade?: boolean;
  /** The deploy history's own pending state, drawn from the cached service
   *  (its auto-deploy-off banner, w3/064), so this frame and the route's
   *  skeleton that replaces it match. */
  deploys?: React.ReactNode;
  /** The Events feed's own pending state, drawn from the cached service (a
   *  Free web service's spin-down notice, w4/m727), likewise. */
  events?: React.ReactNode;
}) {
  const routeId = useRouterState({
    select: (state) => state.matches.at(-1)?.routeId,
  });
  const kind = cronLanding(
    routeId
      ? SERVICE_ROUTE_SKELETON_BY_ID[
          routeId as keyof typeof SERVICE_ROUTE_SKELETON_BY_ID
        ]
      : undefined,
    routeId,
    serviceType,
  );

  switch (kind) {
    case "cron-runs":
      return <ServiceCronRunsSkeleton />;
    case "deploy-detail":
      return <DeployDetailSkeleton />;
    case "deploys":
      return deploys ?? <DeploysListSkeleton />;
    case "disk":
      return <ServiceDiskSkeleton upgrade={diskUpgrade} />;
    case "environment":
      return <ServiceEnvironmentSkeleton />;
    case "events":
      return events ?? <ServiceEventsSkeleton />;
    case "jobs":
      return <ServiceJobsSkeleton />;
    case "logs":
      return (
        <ServiceLogsSkeleton
          servesRequests={
            base !== "/static" &&
            (serviceType == null || servesRequestLogs(serviceType))
          }
        />
      );
    case "metrics":
      return (
        <ServiceMetricsSkeleton
          staticSite={base === "/static"}
          servesRequests={showsRequestMetrics(
            serviceType == null ? null : { type: serviceType },
          )}
          cronJob={serviceType != null && isCronType(serviceType)}
          runsInstances={runsInstances ?? true}
          freeServiceId={freeServiceId}
        />
      );
    case "compute":
      return <ServiceComputeSkeleton serviceType={serviceType} />;
    case "rules":
      return <StaticEdgeRulesSkeleton />;
    case "settings":
      return <ServiceSettingsSkeleton staticSite={base === "/static"} />;
    case "shell":
      return (
        <ServiceShellSkeleton access={shellAccess} maximized={shellMaximized} />
      );
    default:
      return base === "/static" ? (
        <ServiceEventsSkeleton />
      ) : (
        <DeploysListSkeleton />
      );
  }
}

export function WorkspaceAliasSkeleton({
  destination,
  page,
}: {
  destination: "overview" | "billing" | "settings";
  /** A destination page's own pending frame, drawn instead of the
   *  destination's (Render's plan pages under billing, w3/m708). */
  page?: React.ReactNode;
}) {
  return (
    <PendingFrame
      route="workspace-alias-destination"
      className="flex min-h-0 flex-1 flex-col"
    >
      <Region name="destination-page" className="contents">
        {page ? (
          page
        ) : destination === "billing" ? (
          <BillingPageSkeleton />
        ) : destination === "settings" ? (
          <WorkspaceSettingsPageSkeleton />
        ) : (
          <OverviewPageSkeleton />
        )}
      </Region>
    </PendingFrame>
  );
}
