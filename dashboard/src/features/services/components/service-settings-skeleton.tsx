import type { ReactNode } from "react";
import {
  ArrowRightLeft,
  ChevronDown,
  ExternalLink,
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
import { useTranslations } from "@/common/hooks/use-translations";
import { safeHttpHref } from "@/common/lib/external-url";
import {
  TOUCH_TARGET_HEIGHT,
  TOUCH_TARGET_SIZE,
} from "@/common/lib/touch-target";
import { cn } from "@/common/lib/utils/utils";
import { SERVICE_NOTIFICATION_LEVEL_LABEL_KEYS } from "@/features/notifications/lib/notification-levels";
import { ComputePlanSectionSkeleton } from "@/features/services/components/compute-plan-frames";
import { FreeUsageNoticeSkeleton } from "@/features/services/components/free-service-notices";
import {
  commandPromptPrefix,
  rootDirPrefix,
} from "@/features/services/lib/format";
import { edgeCachePlanState } from "@/features/services/lib/edge-cache-state";
import {
  autoSleepEligibleType,
  planSleeps,
} from "@/features/services/lib/idle-timeout";
import {
  DEFAULT_SERVICE_PORT,
  settingsPort,
} from "@/features/services/lib/port";
import { formatRepoLabel } from "@/features/services/lib/repo";
import {
  isCronCommandOperational,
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
  hasRuntimeRow,
  type ServiceSettingsSectionId,
  type SettingsSectionsService,
} from "@/features/services/lib/settings-sections";
import {
  isImageSettingsSource,
  settingsSourceDescription,
  settingsSourceTitleKey,
} from "@/features/services/lib/settings-source";

/** What a service's Settings skeleton reads from the parent route's service. */
export type SettingsSkeletonService = SettingsSectionsService & {
  id?: string;
  region?: string | null;
  /** Its environment, whose inbound IP rules its Networking card lists. */
  environmentId?: string | null;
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
  idleTTLSeconds?: number | null;
};

// A real-length fallback id so DisplayNameRow's hint wraps at the same column
// width even before the parent loader resolves.
const PLACEHOLDER_SERVICE_ID = "srv-00000000000000000000";

const TOUCH_SELECT_MIN_HEIGHT = "max-lg:min-h-11 pointer-coarse:min-h-11";

const EDGE_CACHE_OPTIONS = [
  {
    key: "no-cache",
    labelKey: "services.edgeCachingOptionNone",
    descKey: "services.edgeCachingOptionNoneDesc",
  },
  {
    key: "origin-controlled",
    labelKey: "services.edgeCachingOptionStatic",
    descKey: "services.edgeCachingOptionStaticDesc",
  },
  {
    key: "origin-controlled-all",
    labelKey: "services.edgeCachingOptionAll",
    descKey: "services.edgeCachingOptionAllDesc",
  },
] as const;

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

function idleTimeoutLabel(
  t: ReturnType<typeof useTranslations>["t"],
  seconds: number,
): string {
  if (seconds === 0) return t("services.idleTimeoutDefault");
  if (seconds % 3600 === 0) {
    return t("services.idleTimeoutHours", { hours: seconds / 3600 });
  }
  if (seconds % 60 === 0) {
    return t("services.idleTimeoutMinutes", { minutes: seconds / 60 });
  }
  return t("services.idleTimeoutSeconds", { seconds });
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
  const showRegion = Boolean(service.region) && !staticSite;
  const showInstanceType = !staticSite && !cron;
  const showIdleTimeout = autoSleepEligibleType(service.type);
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
          {showRegion ? (
            <EditableFieldRowSkeleton
              label={t("services.regionLabel")}
              hint={t("services.regionHint")}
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
          {showIdleTimeout ? (
            !planSleeps(service.plan ?? null) ? (
              <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
                <div>
                  <div className="relative w-fit text-sm">
                    <ReservedText>
                      {t("services.settingsIdleTimeout")}
                    </ReservedText>
                  </div>
                  <div className="relative mt-1 w-fit text-sm italic">
                    <ReservedText>
                      {t("services.settingsIdleTimeoutPaid")}
                    </ReservedText>
                  </div>
                </div>
              </div>
            ) : (
              <div className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between sm:gap-4">
                <div className="min-w-0">
                  <div className="relative w-fit text-sm">
                    <ReservedText>
                      {t("services.settingsIdleTimeout")}
                    </ReservedText>
                  </div>
                  <div className="relative mt-1 w-fit text-sm">
                    <ReservedText>
                      {t("services.settingsIdleTimeoutHint")}
                    </ReservedText>
                  </div>
                </div>
                <CompactSelectSkeleton
                  label={idleTimeoutLabel(t, service.idleTTLSeconds ?? 0)}
                />
              </div>
            )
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
  const { t } = useTranslations();
  const native = isCronCommandOperational(
    service.runtime,
    service.builder,
    service.repo,
  );
  const hasSchedule = Boolean(service.schedule?.trim());
  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.deployTitle")}
        description={t("services.deployDescription")}
      />
      <CardContent className="space-y-6">
        <EditableFieldRowSkeleton
          label={t("services.deployScheduleLabel")}
          hint={t("services.deployScheduleHint")}
          underRowText={
            hasSchedule
              ? t("services.deploySchedulePreview", {
                  description: "Every hour",
                })
              : undefined
          }
        />
        <EditableFieldRowSkeleton
          label={t("services.deployCommandLabel")}
          hint={t(
            native
              ? "services.deployCommandNativeHint"
              : "services.deployCommandHint",
          )}
          optional={!native}
        />
        {service.buildSourceId ? (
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
  showPreDeployCommand,
  showCommand,
  showAutoDeploy,
}: {
  service: SettingsSkeletonService;
  commandKind: "start" | "docker" | "image";
  showPreDeployCommand: boolean;
  showCommand: boolean;
  showAutoDeploy: boolean;
}) {
  const { t } = useTranslations();
  const copy = DEPLOY_COMMAND_COPY[commandKind];
  const startCommand = commandKind === "start";
  const preDeployPaidOnly =
    service.plan === "free" && !service.preDeployCommand;

  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.deploySectionTitle")}
        description={t("services.deploySectionDescription")}
      />
      <CardContent className="space-y-6">
        {showPreDeployCommand ? (
          <EditableFieldRowSkeleton
            label={t("services.preDeployLabel")}
            hint={t("services.preDeployHint")}
            valuePrefix={commandPromptPrefix(service.rootDir)}
            optional
            disabled={preDeployPaidOnly}
            underRowText={
              preDeployPaidOnly ? t("services.preDeployPaidOnly") : undefined
            }
          />
        ) : null}

        {showCommand ? (
          <EditableFieldRowSkeleton
            label={t(copy.label)}
            hint={t(copy.hint)}
            valuePrefix={
              startCommand ? commandPromptPrefix(service.rootDir) : undefined
            }
            optional={!startCommand}
          />
        ) : null}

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
  const includedRows = service.buildFilter?.paths?.length ?? 0;
  const ignoredRows = service.buildFilter?.ignoredPaths?.length ?? 0;

  return (
    <>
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
              rows={includedRows}
            />
            <BuildPathListSkeleton
              title={t("services.buildFilterIgnoredTitle")}
              hint={t("services.buildFilterIgnoredHint")}
              addLabel={t("services.buildFilterAddIgnored")}
              rows={ignoredRows}
            />
            <div className="flex justify-end gap-2">
              <ReservedButton variant="default" className={TOUCH_TARGET_HEIGHT}>
                {t("services.buildFilterSave")}
              </ReservedButton>
            </div>
          </div>
          {cron ? <AutoDeployRowSkeleton service={service} /> : null}
        </CardContent>
      </Card>

      {!cron ? (
        <DeployCardSkeleton
          service={service}
          commandKind={docker ? "docker" : "start"}
          showPreDeployCommand={!staticSite}
          showCommand={!staticSite}
          showAutoDeploy
        />
      ) : null}
    </>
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
  const safeUrl = safeHttpHref(service.url ?? null);

  return (
    <Card>
      <CardHeader className="max-sm:has-data-[slot=card-action]:grid-cols-1">
        <div>
          <CardTitle className="relative w-fit">
            <ReservedText>{t("services.domainsTitle")}</ReservedText>
          </CardTitle>
          <CardDescription className="relative mt-1.5 w-fit">
            <ReservedText>{t("services.domainsDescription")}</ReservedText>
          </CardDescription>
        </div>
        <CardAction className="max-sm:col-start-1 max-sm:row-span-1 max-sm:row-start-2 max-sm:mt-2 max-sm:justify-self-start">
          <ReservedButton
            variant="outline"
            size="sm"
            className={TOUCH_TARGET_HEIGHT}
          >
            <Plus /> {t("services.domainAdd")}
          </ReservedButton>
        </CardAction>
      </CardHeader>
      <CardContent className="space-y-6">
        <div className="flex flex-col items-center justify-center py-12 text-center">
          <Skeleton className="mb-3 size-8 rounded-full" />
          <p className="relative mb-1 w-fit font-medium">
            <ReservedText>{t("services.domainsEmptyTitle")}</ReservedText>
          </p>
          <p className="relative w-fit text-sm text-pretty max-md:text-base">
            <ReservedText>{t("services.domainsEmptyBody")}</ReservedText>
          </p>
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
            {enabled ? (
              safeUrl ? (
                <span className="relative inline-flex items-center gap-1 font-medium break-all">
                  <span className="invisible inline-flex items-center gap-1">
                    {service.url}
                    <ExternalLink className="size-3 shrink-0" />
                  </span>
                  <SkeletonSpan />
                </span>
              ) : service.url ? (
                <span className="relative text-sm break-all">
                  <ReservedText>{service.url}</ReservedText>
                </span>
              ) : (
                <span className="relative text-sm">
                  <ReservedText>
                    {t("services.platformSubdomainPending")}
                  </ReservedText>
                </span>
              )
            ) : (
              <span className="relative text-sm">
                <ReservedText>
                  {t("services.platformSubdomainDisabledNote")}
                </ReservedText>
              </span>
            )}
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
                {t("services.platformSubdomainNeedsVerifiedDomain")}
              </ReservedText>
            </p>
          ) : null}
        </div>
      </CardContent>
    </Card>
  );
}

/**
 * The Networking card (`ServiceNetworkingPanel`) for Render's default
 * allow-all rule below Scale, structurally: its title and description, the
 * levels of rules that also apply (the workspace's and, in an environment,
 * the environment's, w4/m710), then the clear-only hint and the open line.
 */
function ServiceNetworkingCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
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
        <section className="space-y-2">
          <p className="relative w-fit text-xs">
            <ReservedText>{t("services.networkingScalePlanOnly")}</ReservedText>
          </p>
          <span className="relative text-sm">
            <ReservedText>{t("services.networkingOpen")}</ReservedText>
          </span>
        </section>
      </CardContent>
    </Card>
  );
}

function RegistryCredentialCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.registryCredentialSettingsTitle")}
        description={t("services.registryCredentialSettingsDescription")}
      />
      <CardContent className="space-y-4">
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
      </CardContent>
    </Card>
  );
}

function NotificationsCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const current = service.notificationsToSend || "default";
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
          label={t("services.notificationsLabel")}
          hint={t("services.notificationsHint")}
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

function EdgeCachingCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const { savedPaid, isFree, pendingStop, pendingActivate } =
    edgeCachePlanState(service);

  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.edgeCachingTitle")}
        description={t("services.edgeCachingDescription")}
      />
      <CardContent className="space-y-4">
        <div className="space-y-2">
          <div className="relative w-fit text-sm font-medium">
            <ReservedText>
              {t("services.edgeCachingFileTypesLabel")}
            </ReservedText>
          </div>
          <div className="grid grid-cols-1 gap-2">
            {EDGE_CACHE_OPTIONS.map((option) => (
              <div
                key={option.key}
                className="border-border flex items-start gap-3 rounded-lg border p-3 text-left"
              >
                <Skeleton className="mt-0.5 size-4 shrink-0 rounded-full" />
                <span className="min-w-0 flex-1">
                  <span className="relative block w-fit text-sm font-medium">
                    <ReservedText>{t(option.labelKey)}</ReservedText>
                  </span>
                  <span className="relative block w-fit text-xs">
                    <ReservedText>{t(option.descKey)}</ReservedText>
                  </span>
                </span>
              </div>
            ))}
          </div>
          <p className="relative w-fit text-sm">
            <ReservedText>
              {isFree
                ? `${t("services.edgeCachingPaidOnly")} ${t("services.edgeCachingUpgradePlan")}`
                : pendingStop
                  ? t("services.edgeCachingPendingStop")
                  : !savedPaid
                    ? t("services.edgeCachingPaidOnly")
                    : t("services.edgeCachingPurgeOnDeploy")}
            </ReservedText>
          </p>
          {pendingActivate ? (
            <p className="relative w-fit text-sm">
              <ReservedText>
                {t("services.edgeCachingPendingActivate")}
              </ReservedText>
            </p>
          ) : null}
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <ReservedButton
            variant="default"
            size="sm"
            className={TOUCH_TARGET_HEIGHT}
          >
            {t("services.edgeCachingSave")}
          </ReservedButton>
          <ReservedButton
            variant="outline"
            size="sm"
            className={TOUCH_TARGET_HEIGHT}
          >
            {t("services.edgeCachingPurgeAction")}
          </ReservedButton>
        </div>
      </CardContent>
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
                {t(
                  eligible
                    ? "services.maintenanceModeSwitchHint"
                    : "services.maintenanceModePaidOnly",
                )}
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
    </Card>
  );
}

function DeployHookCardSkeleton() {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeadingSkeleton
        title={t("services.deployHookTitle")}
        description={t("services.deployHookDescription")}
      />
      <CardContent className="space-y-4">
        <DeployHookRowsSkeleton />
      </CardContent>
    </Card>
  );
}

function SuspendCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  const isSuspended = Boolean(service.suspended);
  const cron = isCronType(service.type);
  const hasUrl = publiclyRoutable(service.type);
  const descriptionKey = isSuspended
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
    <Card>
      <CardHeadingSkeleton
        title={t(
          isSuspended
            ? "services.resumeCardTitle"
            : "services.suspendCardTitle",
        )}
        description={t(descriptionKey)}
      />
      <CardContent>
        <ReservedButton
          variant={isSuspended ? "default" : "outline"}
          className={TOUCH_TARGET_HEIGHT}
        >
          {t(isSuspended ? "services.actionResume" : "services.actionSuspend")}
        </ReservedButton>
      </CardContent>
    </Card>
  );
}

function DangerZoneCardSkeleton({
  service,
}: {
  service: SettingsSkeletonService;
}) {
  const { t } = useTranslations();
  return (
    <Card className="border-destructive/50">
      <CardHeadingSkeleton
        title={t("services.dangerZoneTitle")}
        description={t(
          publiclyRoutable(service.type)
            ? "services.dangerZoneDescription"
            : "services.dangerZoneDescriptionNoUrl",
        )}
      />
      <CardContent>
        <ReservedButton variant="destructive" className={TOUCH_TARGET_HEIGHT}>
          {t("services.deleteButton")}
        </ReservedButton>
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
      return isCronType(type) ? (
        <CronDeployCardSkeleton service={service} />
      ) : (
        <DeployCardSkeleton
          service={service}
          commandKind="image"
          showPreDeployCommand
          showCommand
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
    case "registry-credential":
      return <RegistryCredentialCardSkeleton />;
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
    case "deploy-hook":
      return <DeployHookCardSkeleton />;
    case "suspend":
      return <SuspendCardSkeleton service={service} />;
    case "danger-zone":
      return <DangerZoneCardSkeleton service={service} />;
    default: {
      const unrendered: never = section;
      return unrendered;
    }
  }
}
