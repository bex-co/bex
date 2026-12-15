import { safeHttpHref } from "@/common/lib/external-url";
import type { ReactNode } from "react";
import type { DataCenterRef } from "@/common/lib/data-center";
import {
  ArrowRightLeft,
  ChevronDown,
  Eraser,
  Plus,
  RotateCw,
  Tags,
} from "lucide-react";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Separator } from "@/common/components/ui/separator";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import {
  ReservedBadge,
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { InboundIPLevelsSkeleton } from "@/common/components/inbound-ip-levels";
import { RuleRowSkeleton } from "@/common/components/ip-allow-list-editor";
import { Input } from "@/common/components/ui/input";
import {
  ALLOW_ALL_ENTRIES,
  isAllowAllRule,
  toIPAllowListDrafts,
  type IPAllowListEntryDraft,
} from "@/common/lib/ip-allow-list";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  TOUCH_TARGET_HEIGHT,
  TOUCH_TARGET_SIZE,
} from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS } from "@/features/notifications/lib/notification-levels";
import { ComputePlanSectionSkeleton } from "@/features/services/components/compute-plan-frames";
import { FreeUsageNoticeSkeleton } from "@/features/services/components/free-service-notices";
import { PaidOnlyFooterSkeleton } from "@/features/services/components/paid-only-section";
import { EdgeCachingFileTypesHelp } from "@/features/services/components/edge-caching-copy";
import {
  commandPromptPrefix,
  rootDirPrefix,
} from "@/features/services/lib/format";
import {
  EDGE_CACHE_PROFILE_COPY,
  edgeCachePlanState,
} from "@/features/services/lib/edge-cache-state";
import {
  DEFAULT_SERVICE_PORT,
  settingsPort,
} from "@/features/services/lib/port";
import { formatRepoLabel } from "@/features/services/lib/repo";
import { describeCronRun } from "@/features/services/lib/cron-schedule-words";
import {
  isCronCommandOperational,
  isNativeCronCommand,
  RUNTIME_DEFS,
} from "@/features/services/lib/runtime";
import {
  isCronType,
  isDockerBuild,
  isStaticSiteType,
  publiclyRoutable,
  runsBuildCommand,
  supportsMaxShutdownDelay,
} from "@/features/services/lib/service-type";
import {
  hasRegistryCredentialRow,
  hasRuntimeRow,
  type ServiceSettingsSectionId,
  type SettingsSectionsService,
} from "@/features/services/lib/settings-sections";
import {
  isImageSettingsSource,
  settingsSourceDescription,
  settingsSourceTitleKey,
} from "@/features/services/lib/settings-source";
import { useKnownWorkspacePlan } from "@/features/workspaces/hooks/use-known-workspace-plan";
import { inboundIpRulesPlan } from "@/features/workspaces/types";

/** What a service's Settings skeleton reads from the parent route's service. */
export type SettingsSkeletonService = SettingsSectionsService & {
  id?: string;
  dataCenter?: DataCenterRef | null;
  /** Its environment, whose inbound IP rules its Networking card lists. */
  environmentId?: string | null;
  /** Its own inbound IP rules, a row each in its Networking card. */
  ipAllowListEntries?: ReadonlyArray<{
    cidrBlock: string;
    description: string | null;
  } | null> | null;
  plan?: string | null;
  runningPlan?: string | null;
  cacheProfile?: string | null;
  savedCacheProfile?: string | null;
  suspended?: boolean;
  crashLoopSuspended?: boolean;
  preDeployCommand?: string | null;
  pushDeliveryMethod?: string | null;
  autoDeploy?: boolean | null;
  autoDeployTrigger?: string | null;
  schedule?: string | null;
  hasDisk?: boolean;
  imagePorts?: boolean;
  portDetected?: boolean;
  port?: number | null;
  configuredPort?: number | null;
  url?: string | null;
  renderSubdomainPolicy?: string | null;
  maintenanceMode?: { enabled: boolean } | null;
  buildFilter?: { paths: string[]; ignoredPaths: string[] } | null;
  branch?: string | null;
  imagePath?: string | null;
  registryCredentialId?: string | null;
  rootDir?: string | null;
  notificationsToSend?: string | null;
};

// A real-length fallback id so DisplayNameRow's hint wraps at the same column
// width even before the parent loader resolves.
const PLACEHOLDER_SERVICE_ID = "srv-00000000000000000000";

const TOUCH_SELECT_MIN_HEIGHT = "max-lg:min-h-11 pointer-coarse:min-h-11";

const DEPLOY_COMMAND_COPY = {
  start: {
    label: "services.startCommandLabel",
    hint: "services.startCommandHint",
  },
  docker: {
    label: "services.dockerCommandLabel",
    hint: "services.dockerCommandHint",
  },
  image: {
    label: "services.dockerCommandLabel",
    hint: "services.imageCommandHint",
  },
} as const;

function autoDeployHintKey(pushDeliveryMethod: string | null | undefined) {
  switch (pushDeliveryMethod) {
    case "github_app":
      return "services.autoDeployViaGitHub" as const;
    case "manual_webhook":
      return "services.autoDeployViaWebhook" as const;
    case "unavailable":
      return "services.autoDeployUnavailable" as const;
    default:
      return "services.autoDeployDeliveryUnknown" as const;
  }
}

function autoDeployOptionKey(service: SettingsSkeletonService) {
  const value =
    service.autoDeployTrigger ?? (service.autoDeploy ? "commit" : "off");
  switch (value) {
    case "checksPass":
      return "services.autoDeployAfterChecks" as const;
    case "off":
      return "services.autoDeployOff" as const;
    default:
      return "services.autoDeployOnCommit" as const;
  }
}

const RUNTIME_LABEL_KEYS: Record<string, string> = Object.fromEntries(
  RUNTIME_DEFS.map((def) => [def.id, def.labelKey]),
);

function runtimeSelectLabelKey(service: SettingsSkeletonService): string {
  if (service.runtime && service.runtime in RUNTIME_LABEL_KEYS) {
    return RUNTIME_LABEL_KEYS[service.runtime];
  }
  return isDockerBuild(service)
    ? "services.createRuntimeDocker"
    : "services.runtimePlaceholder";
}

/**
 * Matches `<SelectTrigger size="sm" className="w-full sm:w-40">`: keeping the
 * invisible label and chevron gives the box the same flex `min-content` floor
 * as the ready trigger, so the note beside it wraps at the exact same width.
 */
function CompactSelectSkeleton({ label }: { label: string }) {
  return (
    <div
      className={cn(
        "relative flex h-8 w-full items-center justify-between gap-2 rounded-md border border-transparent px-3 py-2 text-sm whitespace-nowrap sm:w-40",
        TOUCH_TARGET_HEIGHT,
      )}
    >
      <span className="invisible line-clamp-1">{label}</span>
      <ChevronDown className="invisible size-4 shrink-0" />
      <SkeletonSpan />
    </div>
  );
}

function CardHeadingSkeleton({
  title,
  description,
  titleClassName,
}: {
  title: string;
  description: string;
  titleClassName?: string;
}) {
  return (
    <CardHeader>
      <CardTitle className={cn("relative w-fit", titleClassName)}>
        <ReservedText>{title}</ReservedText>
      </CardTitle>
      <CardDescription className="relative w-fit">
        <ReservedText>{description}</ReservedText>
      </CardDescription>
    </CardHeader>
  );
}

/**
 * Structural skeleton for `EditableFieldRow` (text input or wrapping select):
 * lays out the ready row's label, optional badge, translated hint, control box
 * (growing to 44 px below `lg` or on a coarse pointer), pencil/spacer slot,
 * and optional under-row description or disabled-reason line.
 */
function EditableFieldRowSkeleton({
  label,
  hint,
  optional = false,
  selectLabel,
  valuePrefix,
  disabled = false,
  underRowText,
}: {
  label: string;
  hint?: ReactNode;
  optional?: boolean;
  /** When set, draws the wrapping `SelectTrigger` variant instead of an Input. */
  selectLabel?: string;
  valuePrefix?: string;
  disabled?: boolean;
  underRowText?: ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-2" data-skeleton-row="editable-field">
      <div>
        <div className="flex items-center gap-2 text-sm font-medium">
          <span className="relative">
            <ReservedText>{label}</ReservedText>
          </span>
          {optional ? (
            <ReservedBadge variant="outline">
              {t("services.editRowOptional")}
            </ReservedBadge>
          ) : null}
        </div>
        {hint != null ? (
          <div className="relative mt-1 w-fit text-sm">
            <ReservedText>{hint}</ReservedText>
          </div>
        ) : null}
      </div>

      <div
        className={cn(
          "flex items-center gap-2",
          selectLabel !== undefined && "flex-wrap sm:flex-nowrap",
        )}
      >
        {selectLabel === undefined && valuePrefix ? (
          <code className="relative shrink-0 font-mono text-sm">
            <ReservedText>{valuePrefix}</ReservedText>
          </code>
        ) : null}

        {selectLabel !== undefined ? (
          <div
            className={cn(
              "relative flex min-h-8 min-w-0 flex-1 items-center justify-between gap-2 rounded-md border border-transparent px-3 py-2 text-left text-sm whitespace-normal",
              TOUCH_SELECT_MIN_HEIGHT,
            )}
          >
            <span className="invisible min-w-0 flex-1">{selectLabel}</span>
            <ChevronDown className="invisible size-4 shrink-0" />
            <SkeletonSpan />
          </div>
        ) : (
          <Skeleton className={cn("h-9 min-w-0 flex-1", TOUCH_TARGET_HEIGHT)} />
        )}

        {disabled ? (
          <span
            aria-hidden="true"
            data-touch-spacer=""
            className={cn("size-9 shrink-0", TOUCH_TARGET_SIZE)}
          />
        ) : (
          <Skeleton
            className={cn("size-9 shrink-0 rounded-md", TOUCH_TARGET_SIZE)}
          />
        )}
      </div>

      {underRowText != null ? (
        <p className="relative w-fit text-sm">
          <ReservedText>{underRowText}</ReservedText>
        </p>
      ) : null}
    </div>
  );
}

function GeneralCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const staticSite = isStaticSiteType(service.type);
  const cron = isCronType(service.type);
  const showDataCenter = Boolean(service.dataCenter);
  const showInstanceType = !staticSite && !cron;
  const showMaxShutdown = supportsMaxShutdownDelay(service);
  const hasDisk = Boolean(service.hasDisk);

  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.generalTitle")}
        description={t("services.settingsDescription")}
      />
      <CardContent>
        <div className="space-y-6">
          <EditableFieldRowSkeleton
            label={t("services.displayNameLabel")}
            hint={t("services.displayNameHint", {
              id: service.id || PLACEHOLDER_SERVICE_ID,
            })}
          />
          {showDataCenter ? (
            <EditableFieldRowSkeleton
              label={t("common.dataCenterLabel")}
              hint={t("services.dataCenterHint")}
              disabled
            />
          ) : null}
          {showInstanceType ? (
            <div className="space-y-4">
              <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
                <div className="min-w-0">
                  <div className="relative w-fit text-sm">
                    <ReservedText>
                      {t("services.settingsInstanceType")}
                    </ReservedText>
                  </div>
                  <div className="mt-1">
                    <Skeleton className="h-5 w-40" />
                  </div>
                </div>
                <span className="relative w-fit self-start text-sm font-medium sm:self-auto">
                  <ReservedText>{t("services.settingsUpdate")}</ReservedText>
                </span>
              </div>
              {service.plan === "free" ? <FreeUsageNoticeSkeleton /> : null}
            </div>
          ) : null}
          {showMaxShutdown ? (
            <EditableFieldRowSkeleton
              label={t("services.settingsMaxShutdownDelay")}
              hint={
                hasDisk ? (
                  <>
                    {t("services.maxShutdownDelayDiskReason")}{" "}
                    <span className="font-medium">
                      {t("services.maxShutdownDelayDiskLink")}
                    </span>
                  </>
                ) : (
                  t("services.settingsMaxShutdownDelayHint")
                )
              }
              disabled={hasDisk}
            />
          ) : null}
        </div>
      </CardContent>
    </Card>
  );
}

function SettingsSourceCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const image = isImageSettingsSource(service, service.type);
  const repo = Boolean(service.repo);
  const buildSource = Boolean(service.buildSourceId);
  const sourceValue = buildSource
    ? null
    : service.repo
      ? formatRepoLabel(service.repo)
      : service.imagePath || t("services.sourceMissing");

  return (
    <Card>
      <CardHeader>
        <div className="space-y-1.5">
          <CardTitle className="relative w-fit">
            <ReservedText>{t(settingsSourceTitleKey(image))}</ReservedText>
          </CardTitle>
          <CardDescription className="relative w-fit">
            <ReservedText>
              {settingsSourceDescription(image, service.type, t)}
            </ReservedText>
          </CardDescription>
        </div>
        <CardAction>
          <ReservedButton
            variant="outline"
            size="sm"
            className={TOUCH_TARGET_HEIGHT}
          >
            {t("services.sourceEdit")}
          </ReservedButton>
        </CardAction>
      </CardHeader>
      <CardContent>
        <dl
          className={cn("grid gap-4 text-sm", !image && "sm:grid-cols-2")}
          data-skeleton-region="source-fields"
        >
          <div className="space-y-1">
            <dt className="relative w-fit">
              <ReservedText>
                {t(
                  buildSource
                    ? "services.sourceBuildSourceLabel"
                    : "services.buildDeploySourceLabel",
                )}
              </ReservedText>
            </dt>
            <dd className="break-all font-mono font-medium">
              {service.buildSourceId ? (
                <div className="space-y-1">
                  <div className="flex flex-wrap items-center gap-1.5">
                    <Skeleton className="inline-block h-4 w-32 align-middle" />
                  </div>
                  <div className="text-muted-foreground flex items-center gap-1 text-xs font-normal">
                    <span className="relative break-all">
                      <ReservedText>{service.buildSourceId}</ReservedText>
                    </span>
                    <Skeleton className="size-8 shrink-0" />
                  </div>
                </div>
              ) : sourceValue ? (
                <span className="relative inline-block max-w-full">
                  <ReservedText>{sourceValue}</ReservedText>
                </span>
              ) : (
                <Skeleton className="h-5 w-4/5" />
              )}
            </dd>
          </div>
          {buildSource && (
            <div className="space-y-1">
              <dt className="relative w-fit">
                <ReservedText>
                  {t("services.sourceBuildSourceBuildsFrom")}
                </ReservedText>
              </dt>
              <dd className="break-all font-mono font-medium">
                <Skeleton className="inline-block h-4 w-32 align-middle" />
              </dd>
            </div>
          )}
          {repo ? (
            <div className="space-y-1">
              <dt className="relative w-fit">
                <ReservedText>
                  {t("services.buildDeployBranchLabel")}
                </ReservedText>
              </dt>
              <dd className="break-all font-mono font-medium">
                <span className="relative inline-block max-w-full">
                  <ReservedText>{service.branch || "main"}</ReservedText>
                </span>
              </dd>
            </div>
          ) : null}
          {image && (
            <div className="space-y-1">
              <dt className="relative w-fit">
                <ReservedText>
                  {t("services.sourceCredentialLabel")}
                </ReservedText>
              </dt>
              <dd className="min-w-0 font-medium">
                {service.registryCredentialId ? (
                  <Skeleton className="inline-block h-4 w-32 align-middle" />
                ) : (
                  <span className="relative inline-block max-w-full">
                    <ReservedText>
                      {t("services.sourceNoCredentials")}
                    </ReservedText>
                  </span>
                )}
              </dd>
            </div>
          )}
        </dl>
      </CardContent>
    </Card>
  );
}

function CronDeployCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t, i18n } = useTranslations();
  const operational = isCronCommandOperational(
    service.runtime,
    service.builder,
    service.repo,
  );
  const nativeRuntime = isNativeCronCommand(service.runtime, service.builder);
  const schedulePreview = service.schedule?.trim()
    ? (describeCronRun(service.schedule, i18n.language) ?? undefined)
    : undefined;
  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.deployTitle")}
        description={t("services.deployDescription")}
      />
      <CardContent className="space-y-6">
        <EditableFieldRowSkeleton
          label={t("services.deployScheduleLabel")}
          hint={t("services.cronScheduleHelp", {
            link: t("services.cronScheduleHelpLink"),
          })}
          underRowText={schedulePreview}
        />
        <EditableFieldRowSkeleton
          label={t(
            nativeRuntime
              ? "services.deployCommandLabel"
              : "services.dockerCommandLabel",
          )}
          hint={t(
            nativeRuntime
              ? "services.deployCommandNativeHint"
              : "services.deployCommandHint",
          )}
          valuePrefix={
            nativeRuntime ? commandPromptPrefix(service.rootDir) : undefined
          }
          optional={!operational}
        />
        {service.repo || service.buildSourceId ? (
          <AutoDeployRowSkeleton service={service} />
        ) : null}
      </CardContent>
    </Card>
  );
}

function DeployHookRowsSkeleton() {
  const { t } = useTranslations();
  return (
    <>
      <div className="flex items-center gap-2">
        <Skeleton className={cn("h-9 min-w-0 flex-1", TOUCH_TARGET_HEIGHT)} />
        <Skeleton
          className={cn("size-9 shrink-0 rounded-md", TOUCH_TARGET_SIZE)}
        />
        <Skeleton
          className={cn("size-8 shrink-0 rounded-md", TOUCH_TARGET_SIZE)}
        />
      </div>
      <p className="relative w-fit text-sm">
        <ReservedText>{t("services.deployHookSecretHint")}</ReservedText>
      </p>
      <ReservedButton variant="outline" className={TOUCH_TARGET_HEIGHT}>
        <RotateCw />
        {t("services.deployHookRegenerate")}
      </ReservedButton>
    </>
  );
}

function AutoDeployRowSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const buildSource = Boolean(service.buildSourceId);
  return (
    <EditableFieldRowSkeleton
      label={t("services.autoDeployLabel")}
      hint={t(
        buildSource
          ? "services.createBuildSourceAutoDeployHint"
          : autoDeployHintKey(service.pushDeliveryMethod),
      )}
      selectLabel={t(
        buildSource
          ? service.autoDeploy
            ? "services.autoDeployOn"
            : "services.autoDeployOff"
          : autoDeployOptionKey(service),
      )}
    />
  );
}

function DeployCardSkeleton({
  service,
  commandKind,
  rootDir = null,
  showPreDeployCommand,
  showCommand,
  showAutoDeploy,
}: {
  service: SettingsSkeletonService;
  commandKind: "start" | "docker" | "image";
  /** The repo-backed card's prompt; the image card passes none (w5/m51). */
  rootDir?: string | null;
  showPreDeployCommand: boolean;
  showCommand: boolean;
  showAutoDeploy: boolean;
}) {
  const { t } = useTranslations();
  const copy = DEPLOY_COMMAND_COPY[commandKind];
  const startCommand = commandKind === "start";
  const preDeployPaidOnly =
    service.plan === "free" && !service.preDeployCommand;
  // DeployCard's order: a Docker Command before Pre-Deploy, a Start Command
  // after it, as on Render (w1/m1125).
  const preDeployRow = showPreDeployCommand ? (
    <EditableFieldRowSkeleton
      label={t("services.preDeployLabel")}
      hint={t("services.preDeployHint")}
      valuePrefix={commandPromptPrefix(rootDir)}
      optional
      // Render's locked input: the lock sits inside the input's box.
      disabled={preDeployPaidOnly}
    />
  ) : null;
  const commandRow = showCommand ? (
    <EditableFieldRowSkeleton
      label={t(copy.label)}
      hint={t(copy.hint)}
      valuePrefix={startCommand ? commandPromptPrefix(rootDir) : undefined}
      optional={!startCommand}
    />
  ) : null;

  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.deploySectionTitle")}
        description={t("services.deploySectionDescription")}
      />
      <CardContent className="space-y-6">
        {startCommand ? preDeployRow : commandRow}
        {startCommand ? commandRow : preDeployRow}

        {showAutoDeploy ? <AutoDeployRowSkeleton service={service} /> : null}

        <div className="space-y-4">
          <div>
            <div className="relative w-fit text-sm font-medium">
              <ReservedText>{t("services.deployHookTitle")}</ReservedText>
            </div>
            <p className="relative mt-1 w-fit text-sm">
              <ReservedText>{t("services.deployHookDescription")}</ReservedText>
            </p>
          </div>
          <DeployHookRowsSkeleton />
        </div>
      </CardContent>
    </Card>
  );
}

/**
 * The Build card's Source and Branch rows (ServiceSourceRows): Render's Build
 * section opens with Source, its help, the repository and Edit (w3-routine/241).
 */
function SourceRowsSkeleton({ service }: { service: SettingsSkeletonService }) {
  const { t } = useTranslations();
  return (
    <>
      <div className="space-y-2" data-skeleton-row="source">
        <div>
          <div className="relative w-fit text-sm font-medium">
            <ReservedText>{t("services.buildDeploySourceLabel")}</ReservedText>
          </div>
          <div className="relative mt-1 w-fit text-sm">
            <ReservedText>
              {settingsSourceDescription(false, service.type, t)}
            </ReservedText>
          </div>
        </div>
        <div className="flex items-center gap-2">
          <span className="min-w-0 flex-1 break-all font-mono text-sm font-medium">
            <span className="relative inline-block max-w-full">
              <ReservedText>
                {service.repo ? formatRepoLabel(service.repo) : ""}
              </ReservedText>
            </span>
          </span>
          <ReservedButton
            variant="outline"
            size="sm"
            className={TOUCH_TARGET_HEIGHT}
          >
            {t("services.sourceEdit")}
          </ReservedButton>
        </div>
      </div>
      <div className="space-y-2" data-skeleton-row="branch">
        <div className="relative w-fit text-sm font-medium">
          <ReservedText>{t("services.buildDeployBranchLabel")}</ReservedText>
        </div>
        <div className="break-all font-mono text-sm font-medium">
          <span className="relative inline-block max-w-full">
            <ReservedText>{service.branch || "main"}</ReservedText>
          </span>
        </div>
      </div>
    </>
  );
}

/** The Build card's Runtime row (RuntimeRow). */
function RuntimeRowSkeleton({ service }: { service: SettingsSkeletonService }) {
  const { t } = useTranslations();
  return (
    <div className="space-y-4" data-skeleton-row="runtime">
      <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
        <div className="min-w-0">
          <div className="relative w-fit text-sm font-medium">
            <ReservedText>{t("services.runtimeLabel")}</ReservedText>
          </div>
          <div className="relative mt-1 w-fit text-sm">
            <ReservedText>{t("services.runtimeNote")}</ReservedText>
          </div>
        </div>
        <CompactSelectSkeleton
          label={t(runtimeSelectLabelKey(service) as Parameters<typeof t>[0])}
        />
      </div>
      <div className="flex flex-wrap items-center gap-2">
        <ReservedButton
          variant="default"
          size="sm"
          className={TOUCH_TARGET_HEIGHT}
        >
          {t("services.runtimeSave")}
        </ReservedButton>
      </div>
    </div>
  );
}

function BuildPathListSkeleton({
  title,
  hint,
  addLabel,
  rows,
}: {
  title: string;
  hint: string;
  addLabel: string;
  rows: number;
}) {
  return (
    <div className="space-y-2">
      <div className="relative w-fit text-sm font-medium">
        <ReservedText>{title}</ReservedText>
      </div>
      <div className="relative w-fit text-xs">
        <ReservedText>{hint}</ReservedText>
      </div>
      {Array.from({ length: rows }, (_, index) => (
        <div key={index} className="flex items-center gap-2">
          <Skeleton className={cn("h-9 min-w-0 flex-1", TOUCH_TARGET_HEIGHT)} />
          <Skeleton
            className={cn("size-9 shrink-0 rounded-md", TOUCH_TARGET_SIZE)}
          />
        </div>
      ))}
      <ReservedButton
        variant="outline"
        size="sm"
        className={TOUCH_TARGET_HEIGHT}
      >
        <Plus /> {addLabel}
      </ReservedButton>
    </div>
  );
}

function BuildFiltersSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-4">
      <div>
        <div className="flex items-center gap-2 text-sm">
          <span className="relative">
            <ReservedText>{t("services.buildFilterLabel")}</ReservedText>
          </span>
          <ReservedBadge variant="outline">
            {t("services.buildDeployRootDirOptional")}
          </ReservedBadge>
        </div>
        <div className="relative mt-1 w-fit text-sm">
          <ReservedText>{t("services.buildFilterHint")}</ReservedText>
        </div>
      </div>
      <BuildPathListSkeleton
        title={t("services.buildFilterIncludedTitle")}
        hint={t("services.buildFilterIncludedHint")}
        addLabel={t("services.buildFilterAddIncluded")}
        rows={service.buildFilter?.paths?.length ?? 0}
      />
      <BuildPathListSkeleton
        title={t("services.buildFilterIgnoredTitle")}
        hint={t("services.buildFilterIgnoredHint")}
        addLabel={t("services.buildFilterAddIgnored")}
        rows={service.buildFilter?.ignoredPaths?.length ?? 0}
      />
      <div className="flex justify-end gap-2">
        <ReservedButton variant="default" className={TOUCH_TARGET_HEIGHT}>
          {t("services.buildFilterSave")}
        </ReservedButton>
      </div>
    </div>
  );
}

/** The Build section's Registry Credential row (RegistryCredentialRow). */
function RegistryCredentialRowSkeleton() {
  const { t } = useTranslations();
  return (
    <div className="space-y-4" data-skeleton-row="registry-credential">
      <div className="space-y-2">
        <div className="relative w-fit text-sm leading-none font-medium">
          <ReservedText>
            {t("services.createRegistryCredentialLabel")}
          </ReservedText>
        </div>
        <Skeleton
          className={cn("h-9 w-full rounded-md", TOUCH_TARGET_HEIGHT)}
        />
        <p className="relative min-h-10 w-fit text-sm">
          <ReservedText>
            {t("services.registryCredentialEmpty")}{" "}
            {t("services.registryCredentialManage")}
          </ReservedText>
        </p>
      </div>
      <ReservedButton variant="default" className={TOUCH_TARGET_HEIGHT}>
        {t("services.registryCredentialSave")}
      </ReservedButton>
    </div>
  );
}

/** BuildSection: its rows in Render's order (w1/m1125). */
function BuildSectionSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const cron = isCronType(service.type);
  const staticSite = isStaticSiteType(service.type);
  const docker = isDockerBuild(service);
  const showBuildCommand = runsBuildCommand(service);
  const showDockerfile = !staticSite && docker;

  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.buildTitle")}
        description={t("services.buildDescription")}
      />
      <CardContent className="space-y-6">
        <SourceRowsSkeleton service={service} />
        {hasRuntimeRow(service) ? (
          <RuntimeRowSkeleton service={service} />
        ) : null}
        <EditableFieldRowSkeleton
          label={t("services.buildDeployRootDirLabel")}
          hint={t("services.buildDeployRootDirHint")}
          optional
        />
        {cron ? <BuildFiltersSkeleton service={service} /> : null}
        {hasRegistryCredentialRow(service) ? (
          <RegistryCredentialRowSkeleton />
        ) : null}
        {showBuildCommand ? (
          <EditableFieldRowSkeleton
            label={t("services.buildCommandLabel")}
            hint={t("services.buildCommandHint")}
            valuePrefix={commandPromptPrefix(service.rootDir)}
            optional={staticSite}
          />
        ) : null}
        {showDockerfile ? (
          <>
            <EditableFieldRowSkeleton
              label={t("services.dockerfilePathLabel")}
              hint={t("services.dockerfilePathHint")}
              optional
            />
            <EditableFieldRowSkeleton
              label={t("services.dockerContextLabel")}
              hint={t("services.dockerContextHint")}
              optional
            />
          </>
        ) : null}
        {cron ? null : <BuildFiltersSkeleton service={service} />}
      </CardContent>
    </Card>
  );
}

function StaticSiteCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const prefix = rootDirPrefix(service.rootDir);
  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.staticTitle")}
        description={t("services.staticDescription")}
      />
      <CardContent className="space-y-8">
        <EditableFieldRowSkeleton
          label={t("services.publishPathLabel")}
          hint={t("services.publishPathHint")}
          valuePrefix={prefix || undefined}
        />
        <div className="flex flex-wrap items-center gap-x-4 gap-y-1 text-sm">
          <span className="relative">
            <ReservedText>{t("services.staticEdgeRulesHint")}</ReservedText>
          </span>
          <span className="relative inline-flex items-center gap-1">
            <span className="invisible inline-flex items-center gap-1">
              <ArrowRightLeft className="size-3.5" />
              {t("services.navRedirects")}
            </span>
            <SkeletonSpan />
          </span>
          <span className="relative inline-flex items-center gap-1">
            <span className="invisible inline-flex items-center gap-1">
              <Tags className="size-3.5" />
              {t("services.navHeaders")}
            </span>
            <SkeletonSpan />
          </span>
        </div>
      </CardContent>
    </Card>
  );
}

function DomainsCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const enabled = (service.renderSubdomainPolicy ?? "enabled") === "enabled";

  return (
    <Card>
      <CardHeader>
        <div>
          <CardTitle className="relative w-fit">
            <ReservedText>{t("services.domainsTitle")}</ReservedText>
          </CardTitle>
          <CardDescription className="relative mt-1.5 w-fit">
            <ReservedText>{t("services.domainsDescription")}</ReservedText>
          </CardDescription>
        </div>
      </CardHeader>
      {/* Render shows a service with no domains its Add button alone
          (w4/m989), under where the list goes (w4/849), so the frame has no
          list above it and the subdomain row. */}
      <CardContent className="space-y-6">
        <div>
          <ReservedButton
            variant="outline"
            size="sm"
            className={TOUCH_TARGET_HEIGHT}
          >
            <Plus /> {t("services.domainAdd")}
          </ReservedButton>
        </div>
        <Separator />
        <div className="space-y-3">
          <div>
            <div className="relative w-fit text-sm font-medium">
              <ReservedText>
                {t("services.platformSubdomainTitle")}
              </ReservedText>
            </div>
            <p className="relative mt-1 w-fit text-sm">
              <ReservedText>
                {t("services.platformSubdomainDescription")}
              </ReservedText>
            </p>
          </div>
          <div className="flex items-center justify-between gap-4">
            <span className="relative text-sm break-all">
              <ReservedText>
                {/* PlatformSubdomainSection's line: an http(s) URL is an
                    inline-flex link with its external-link icon, which wraps
                    as one box, so a long URL takes the lines it takes there. */}
                {t(
                  enabled
                    ? "services.platformSubdomainReachable"
                    : "services.platformSubdomainNotReachable",
                  { url: "\u0000" },
                )
                  .split("\u0000")
                  .map((part, i) => (
                    <span key={i}>
                      {i > 0 &&
                        (safeHttpHref(service.url ?? null) ? (
                          <span className="inline-flex items-center gap-1 font-medium break-all">
                            {service.url}
                            <span className="size-3 shrink-0" />
                          </span>
                        ) : (
                          <span className="font-medium">
                            {service.url ??
                              t("services.platformSubdomainItsSubdomain")}
                          </span>
                        ))}
                      {part}
                    </span>
                  ))}
              </ReservedText>
            </span>
            <div className="flex shrink-0 items-center gap-2">
              <span className="relative text-sm leading-none font-medium">
                <ReservedText>
                  {t(
                    enabled
                      ? "services.platformSubdomainEnabled"
                      : "services.platformSubdomainDisabled",
                  )}
                </ReservedText>
              </span>
              <Skeleton className="h-5 w-9 shrink-0 rounded-full" />
            </div>
          </div>
          {enabled ? (
            <p className="relative w-fit text-sm">
              <ReservedText>
                {t("services.platformSubdomainNeedsCustomDomain")}
              </ReservedText>
            </p>
          ) : null}
        </div>
      </CardContent>
    </Card>
  );
}

/**
 * The Networking card (`ServiceNetworkingPanel`), structurally: its title and
 * description, the levels of rules that also apply (the workspace's and, in an
 * environment, the environment's, w4/m710), then the service's own rules as
 * the workspace's plan shows them (w1/m1125): from Scale the editor, a row per
 * rule and the add row; below Scale the clear-only view. Before the service is
 * known, its rules are Render's default for a new one, the allow-all rule.
 */
function ServiceNetworkingCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const plan = useKnownWorkspacePlan();
  const rules =
    toIPAllowListDrafts(service.ipAllowListEntries) ?? ALLOW_ALL_ENTRIES;
  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.networkingTitle")}
        description={t("services.networkingDescription")}
      />
      <CardContent className="space-y-2">
        <InboundIPLevelsSkeleton
          environment={Boolean(service.environmentId)}
          ownType={t(
            isStaticSiteType(service.type)
              ? "services.typeStatic"
              : "services.typeWeb",
          )}
        />
        {plan != null && !inboundIpRulesPlan(plan) ? (
          <ClearOnlyRulesSkeleton rules={rules} />
        ) : (
          <RulesEditorSkeleton rules={rules.length} />
        )}
      </CardContent>
    </Card>
  );
}

/**
 * `IPAllowListEditor` on Scale and up: the hint, a row per rule (or the
 * blocked line for none), and the add row with Add and Save. The inputs are
 * real disabled ones and the buttons reserved at their ready boxes, so they
 * take the touch height the ready ones do.
 */
function RulesEditorSkeleton({ rules }: { rules: number }) {
  const { t } = useTranslations();
  return (
    <section className="space-y-2" data-preview="ip-rules-editor">
      <p className="relative w-fit text-xs">
        <ReservedText>{t("services.networkingHint")}</ReservedText>
      </p>
      {rules === 0 ? (
        <span className="relative text-sm">
          <ReservedText>{t("services.networkingBlocked")}</ReservedText>
        </span>
      ) : (
        <div className="space-y-2" data-preview="ip-rule-rows">
          {Array.from({ length: rules }, (_, index) => (
            <RuleRowSkeleton key={index} touch />
          ))}
        </div>
      )}
      <div className="flex flex-wrap gap-2">
        <div className="relative w-full max-w-xs">
          <Input disabled placeholder="203.0.113.0/24" />
        </div>
        <Input
          disabled
          placeholder={t("services.networkingEntryDescription")}
          className="max-w-xs"
        />
        <ReservedButton variant="outline" size="sm" data-touch-spacer="">
          <Plus />
          {t("services.networkingAdd")}
        </ReservedButton>
        <ReservedButton variant="default" size="sm" data-touch-spacer="">
          {t("services.networkingSave")}
        </ReservedButton>
      </div>
    </section>
  );
}

/**
 * `IPAllowListEditor`'s clear-only view below Scale: the plan notice, then the
 * open line while the rules allow all, else what is still enforced (its rules,
 * or the blocked line) with the button that opens it again.
 */
function ClearOnlyRulesSkeleton({ rules }: { rules: IPAllowListEntryDraft[] }) {
  const { t } = useTranslations();
  const allowAll = (
    <ReservedButton variant="outline" size="sm" data-touch-spacer="">
      <Plus />
      {t("services.networkingClearAll")}
    </ReservedButton>
  );
  return (
    <section className="space-y-2" data-preview="ip-rules-clear-only">
      <p className="relative w-fit text-xs">
        <ReservedText>{t("services.networkingScalePlanOnly")}</ReservedText>
      </p>
      {isAllowAllRule(rules) ? (
        <span className="relative text-sm">
          <ReservedText>{t("services.networkingOpen")}</ReservedText>
        </span>
      ) : rules.length === 0 ? (
        <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
          <span className="relative text-sm">
            <ReservedText>{t("services.networkingBlocked")}</ReservedText>
          </span>
          {allowAll}
        </div>
      ) : (
        <>
          <ul className="space-y-1 font-mono text-sm">
            {rules.map((rule) => (
              <li key={rule.cidrBlock} className="relative w-fit">
                <ReservedText>
                  {rule.cidrBlock}
                  {rule.description ? (
                    <span className="font-sans"> · {rule.description}</span>
                  ) : null}
                </ReservedText>
              </li>
            ))}
          </ul>
          {allowAll}
        </>
      )}
    </section>
  );
}

function NotificationsCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const current = service.notificationsToSend || "default";
  const cron = isCronType(service.type);
  const levelKey =
    current in SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS
      ? SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS[
          current as keyof typeof SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS
        ]
      : null;
  const selectLabel = levelKey
    ? t(levelKey)
    : t("services.notificationsOptionDefault", {
        level: t(SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS.failure),
      });

  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.settingsNotificationsTitle")}
        description={t("services.settingsNotificationsDescription")}
      />
      <CardContent>
        <EditableFieldRowSkeleton
          label={t(
            cron
              ? "services.notificationsLabelCron"
              : "services.notificationsLabel",
          )}
          hint={t(
            cron
              ? "services.notificationsHintCron"
              : "services.notificationsHint",
          )}
          selectLabel={selectLabel}
        />
      </CardContent>
    </Card>
  );
}

function PortCardSkeleton({ service }: { service: SettingsSkeletonService }) {
  const { t } = useTranslations();
  const port = settingsPort(service);
  const imagePorts = service.imagePorts === true;
  const detected = !imagePorts && service.portDetected === true && port != null;
  const hint = imagePorts
    ? t("services.settingsPortImageHint")
    : detected
      ? t("services.settingsPortDetectedHint", {
          port: String(port),
          defaultPort: String(DEFAULT_SERVICE_PORT),
        })
      : t("services.settingsPortHint", {
          defaultPort: String(DEFAULT_SERVICE_PORT),
        });

  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.settingsPortTitle")}
        description={t("services.settingsPortDescription")}
      />
      <CardContent>
        <EditableFieldRowSkeleton
          label={t("services.settingsPort")}
          hint={hint}
        />
      </CardContent>
    </Card>
  );
}

function HealthChecksCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.settingsHealthChecksTitle")}
        description={t("services.settingsHealthChecksDescription")}
      />
      <CardContent>
        <EditableFieldRowSkeleton
          label={t("services.settingsHealthCheckPath")}
          hint={t("services.settingsHealthCheckPathHint")}
        />
      </CardContent>
    </Card>
  );
}

/**
 * `LogStreamSection`'s card: the heading with its Learn more link, the
 * Destination label and help, the box with the endpoint and token and its
 * menu button, and the line naming where the setting comes from. Before the
 * workspace's streams are read, they are drawn as a service with no stream of
 * its own and no default: "None" twice, "Using default" (w1/m1125).
 */
function LogStreamCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle className="relative w-fit">
          <ReservedText>{t("observability.serviceTitle")}</ReservedText>
        </CardTitle>
        <CardDescription className="relative w-fit">
          <ReservedText>
            {t("observability.serviceDescription")}{" "}
            {t("observability.learnMore")}
          </ReservedText>
        </CardDescription>
      </CardHeader>
      <CardContent>
        <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
          <div>
            <p className="relative w-fit text-sm font-medium">
              <ReservedText>
                {t("observability.serviceDestinationLabel")}
              </ReservedText>
            </p>
            <p className="relative w-fit text-sm">
              <ReservedText>
                {t("observability.serviceDestinationHelp")}
              </ReservedText>
            </p>
          </div>
          <div className="space-y-2">
            <div className="flex items-start justify-between gap-3 rounded-md border p-3">
              <div className="grid min-w-0 flex-1 gap-3 text-sm sm:grid-cols-2">
                <div className="min-w-0">
                  <p className="relative w-fit text-xs">
                    <ReservedText>
                      {t("observability.serviceEndpointLabel")}
                    </ReservedText>
                  </p>
                  <p className="relative w-fit font-mono">
                    <ReservedText>{t("observability.tokenNone")}</ReservedText>
                  </p>
                </div>
                <div>
                  <p className="relative w-fit text-xs">
                    <ReservedText>
                      {t("observability.fieldTokenShort")}
                    </ReservedText>
                  </p>
                  <p className="relative w-fit">
                    <ReservedText>{t("observability.tokenNone")}</ReservedText>
                  </p>
                </div>
              </div>
              <Skeleton className={cn("size-8 shrink-0", TOUCH_TARGET_SIZE)} />
            </div>
            <span className="relative text-sm">
              <ReservedText>
                {t("observability.serviceUsingDefault")}
              </ReservedText>
            </span>
          </div>
        </div>
      </CardContent>
    </Card>
  );
}

function EdgeCachingCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const {
    savedPaid,
    savedProfile,
    canPurge,
    gated,
    pendingStop,
    pendingActivate,
  } = edgeCachePlanState(service);

  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.edgeCachingTitle")}
        description={t("services.edgeCachingDescription")}
      />
      <CardContent className="space-y-4">
        <div className="space-y-2">
          <EditableFieldRowSkeleton
            label={t("services.edgeCachingFileTypesLabel")}
            hint={<EdgeCachingFileTypesHelp />}
            selectLabel={t(EDGE_CACHE_PROFILE_COPY[savedProfile].labelKey)}
            disabled={!savedPaid}
          />
          {pendingStop ? (
            <p className="relative w-fit text-sm">
              <ReservedText>
                {t("services.edgeCachingPendingStop")}
              </ReservedText>
            </p>
          ) : null}
          {pendingActivate ? (
            <p className="relative w-fit text-sm">
              <ReservedText>
                {t("services.edgeCachingPendingActivate")}
              </ReservedText>
            </p>
          ) : null}
        </div>
        {canPurge ? (
          <div
            data-skeleton-row="edge-cache-last-purged"
            className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2"
          >
            <div className="min-w-0 space-y-1">
              <div className="flex items-center gap-1 text-sm font-medium">
                <span className="relative">
                  <ReservedText>
                    {t("services.edgeCachingLastPurged")}
                  </ReservedText>
                </span>
                <span aria-hidden="true" className="size-5" />
              </div>
              <div className="flex min-h-5 items-center text-xs">
                <Skeleton className="h-4 w-32" />
              </div>
            </div>
            <ReservedButton
              variant="outline"
              size="sm"
              className={TOUCH_TARGET_HEIGHT}
            >
              <Eraser aria-hidden="true" />
              {t("services.edgeCachingPurgeAction")}
            </ReservedButton>
          </div>
        ) : null}
      </CardContent>
      {gated ? (
        <PaidOnlyFooterSkeleton message={t("services.edgeCachingPaidOnly")} />
      ) : null}
    </Card>
  );
}

function MaintenanceCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const enabled = service.maintenanceMode?.enabled ?? false;
  const eligible = service.plan !== "free";
  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.maintenanceModeTitle")}
        description={t("services.maintenanceModeDescription")}
      />
      <CardContent className="space-y-4">
        <div className="flex items-center justify-between gap-4">
          <div>
            <div className="relative w-fit text-sm font-medium">
              <ReservedText>
                {t(
                  enabled
                    ? "services.maintenanceModeEnabled"
                    : "services.maintenanceModeDisabled",
                )}
              </ReservedText>
            </div>
            <p className="relative mt-1 w-fit text-sm">
              <ReservedText>
                {t("services.maintenanceModeSwitchHint")}
              </ReservedText>
            </p>
          </div>
          <Skeleton className="h-5 w-9 shrink-0 rounded-full" />
        </div>
        <EditableFieldRowSkeleton
          label={t("services.maintenanceModeUriLabel")}
          hint={t("services.maintenanceModeUriHint")}
          disabled={!eligible}
        />
      </CardContent>
      {eligible ? null : (
        <PaidOnlyFooterSkeleton
          message={t("services.maintenanceModePaidOnly")}
        />
      )}
    </Card>
  );
}

/**
 * DeleteOrSuspendSection: the delete row, then the suspend (or resume) row,
 * each its description and button (w1/m1125).
 */
function DeleteOrSuspendCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const isSuspended = Boolean(service.suspended);
  const cron = isCronType(service.type);
  const hasUrl = publiclyRoutable(service.type);
  const suspendKey = isSuspended
    ? cron
      ? "services.resumeCardDescriptionCron"
      : service.crashLoopSuspended
        ? "services.resumeCardDescriptionCrashLoop"
        : "services.resumeCardDescription"
    : cron
      ? "services.suspendCronDescription"
      : hasUrl
        ? "services.suspendCardDescription"
        : "services.suspendCardDescriptionNoUrl";

  return (
    <Card className="border-destructive/50">
      <CardHeader>
        <CardTitle className="relative w-fit">
          <ReservedText>{t("services.deleteOrSuspendTitle")}</ReservedText>
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-6">
        <div className="space-y-3" data-skeleton-row="delete">
          <p className="relative w-fit text-sm">
            <ReservedText>
              {t(
                hasUrl
                  ? "services.dangerZoneDescription"
                  : "services.dangerZoneDescriptionNoUrl",
              )}
            </ReservedText>
          </p>
          <div>
            <ReservedButton
              variant="destructive"
              className={TOUCH_TARGET_HEIGHT}
            >
              {t("services.deleteButton")}
            </ReservedButton>
          </div>
        </div>
        <div className="space-y-3" data-skeleton-row="suspend">
          <p className="relative w-fit text-sm">
            <ReservedText>{t(suspendKey)}</ReservedText>
          </p>
          <div>
            <ReservedButton
              variant={isSuspended ? "default" : "outline"}
              className={TOUCH_TARGET_HEIGHT}
            >
              {t(
                isSuspended
                  ? "services.actionResume"
                  : "services.actionSuspend",
              )}
            </ReservedButton>
          </div>
        </div>
      </CardContent>
    </Card>
  );
}

/**
 * The structural skeleton of one service Settings section's card or cards
 * (w3/175): every card lays out its ready copy with `ReservedText` and its
 * ready controls with touch-responsive heights so pending equals ready at
 * every column width and pointer type, and in every locale.
 */
export function SettingsSectionSkeleton({
  section,
  service,
}: {
  section: ServiceSettingsSectionId;
  service: SettingsSkeletonService;
}) {
  const { type } = service;
  switch (section) {
    case "general":
      return <GeneralCardSkeleton service={service} />;
    case "compute":
      // A cron job's plan: the Compute page's section frame (w3/m554).
      return (
        <ComputePlanSectionSkeleton
          serviceType={type}
          currentPlan={service.plan}
        />
      );
    case "source":
      return <SettingsSourceCardSkeleton service={service} />;
    case "deploy":
      if (isCronType(type)) return <CronDeployCardSkeleton service={service} />;
      // A repo-backed service's Deploy (RepoDeployCard), or an image or
      // build-source service's; a static site runs no container (w1/m33).
      return service.repo ? (
        <DeployCardSkeleton
          service={service}
          commandKind={isDockerBuild(service) ? "docker" : "start"}
          rootDir={service.rootDir}
          showPreDeployCommand={!isStaticSiteType(type)}
          showCommand={!isStaticSiteType(type)}
          showAutoDeploy
        />
      ) : (
        <DeployCardSkeleton
          service={service}
          commandKind="image"
          showPreDeployCommand={!isStaticSiteType(type)}
          showCommand={!isStaticSiteType(type)}
          showAutoDeploy={Boolean(service.buildSourceId)}
        />
      );
    case "build":
      return <BuildSectionSkeleton service={service} />;
    case "static-site":
      return <StaticSiteCardSkeleton service={service} />;
    case "domains":
      return <DomainsCardSkeleton service={service} />;
    case "networking":
      return <ServiceNetworkingCardSkeleton service={service} />;
    case "notifications":
      return <NotificationsCardSkeleton service={service} />;
    case "port":
      return <PortCardSkeleton service={service} />;
    case "health-checks":
      return <HealthChecksCardSkeleton />;
    case "edge-caching":
      return <EdgeCachingCardSkeleton service={service} />;
    case "maintenance":
      return <MaintenanceCardSkeleton service={service} />;
    case "service-log-stream":
      return <LogStreamCardSkeleton />;
    case "delete-or-suspend":
      return <DeleteOrSuspendCardSkeleton service={service} />;
    default: {
      const unrendered: never = section;
      return unrendered;
    }
  }
}
