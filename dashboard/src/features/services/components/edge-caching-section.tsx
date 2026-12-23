import { useState } from "react";
import { Eraser, Info } from "lucide-react";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/common/components/ui/tooltip";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { EmailText } from "@/common/components/email-address";
import { useNow } from "@/common/hooks/use-now";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatMediumDateTime, formatTimeAgo } from "@/common/lib/format";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { UserAvatar } from "@/features/avatars/components/avatar";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { EditableFieldRow } from "@/features/services/components/editable-field-row";
import { EdgeCachingFileTypesHelp } from "@/features/services/components/edge-caching-copy";
import {
  PaidOnlyCardContent,
  PaidOnlyFooter,
} from "@/features/services/components/paid-only-section";
import {
  useEdgeCache,
  useEdgeCacheLastPurge,
} from "@/features/services/hooks/use-edge-cache";
import {
  CACHE_PROFILES,
  EDGE_CACHE_PROFILE_COPY,
  type LastPurge,
  edgeCachePlanState,
  opensEnableDialog,
} from "@/features/services/lib/edge-cache-state";

/** "Last purged" with Render's tooltip. */
function LastPurgedLabel() {
  const { t } = useTranslations();
  const help = t("services.edgeCachingLastPurgedHelp");
  return (
    <div className="flex items-center gap-1 text-sm font-medium">
      {t("services.edgeCachingLastPurged")}
      <Tooltip>
        {/* Drawn 20px so the label's line keeps its height on a phone; the
            12px around it make the 44px touch target the region asks for. */}
        <TooltipTrigger
          type="button"
          aria-label={help}
          data-touch-exempt=""
          className="text-muted-foreground focus-visible:outline-ring relative flex size-5 items-center justify-center rounded-sm after:absolute after:-inset-3 after:content-[''] focus-visible:outline-2 focus-visible:outline-offset-2"
        >
          <Info aria-hidden="true" className="size-3.5" />
        </TooltipTrigger>
        <TooltipContent side="top" className="max-w-64 text-center">
          {help}
        </TooltipContent>
      </Tooltip>
    </div>
  );
}

/**
 * Render's Last purged value: the time of the newest purge or deploy, with
 * the member who purged it by hand, or "Never" when there is none or caching
 * was turned on since.
 */
function LastPurgedValue({
  lastPurge,
  loading,
}: {
  lastPurge: LastPurge;
  loading: boolean;
}) {
  const { t, i18n } = useTranslations();
  const now = useNow();
  if (loading) {
    return <Skeleton className="h-4 w-32" data-testid="last-purged-loading" />;
  }
  if (!lastPurge) {
    return <>{t("services.edgeCachingLastPurgedNever")}</>;
  }
  const time = (
    <time
      dateTime={lastPurge.timestamp}
      title={formatMediumDateTime(lastPurge.timestamp, i18n.language)}
      suppressHydrationWarning
    >
      {formatTimeAgo(lastPurge.timestamp, {
        now,
        language: i18n.language,
        justNow: t("common.justNow"),
      })}
    </time>
  );
  const { by } = lastPurge;
  if (!by) return time;
  return (
    <span className="inline-flex max-w-full min-w-0 flex-wrap items-center gap-x-1">
      {withNodes(
        {
          time,
          member: (
            <span className="inline-flex min-w-0 items-center gap-1">
              <UserAvatar
                email={by.email}
                imageURL={by.avatarURL}
                size="small"
              />
              <EmailText title={by.email} className="text-foreground truncate">
                {by.email}
              </EmailText>
            </span>
          ),
        },
        (values) => t("services.edgeCachingLastPurgedBy", values),
      )}
    </span>
  );
}

export interface EdgeCachingSectionProps {
  serviceId: string;
  /** Saved compute plan (`spec.tier`); Render offers edge caching only on paid web-service plans. */
  plan?: string | null;
  /** Running compute plan (`App.RunningTier`), distinct during a save-only compute-plan change. */
  runningPlan?: string | null;
  /** Active edge-cache profile on the running plan; null/empty reads as "no-cache". */
  cacheProfile: string | null | undefined;
  /** Saved edge-cache profile judged on saved `plan` (what takes effect on the next deploy). */
  savedCacheProfile?: string | null | undefined;
  /** A deploy in flight already carries the saved plan (`undeployedChangesApplying`), so no other deploy is asked for. */
  deployApplying?: boolean;
}

/**
 * Settings section for Render's Edge Caching (w1/m1127): Render's
 * description, the Cacheable File Types field with its help and options, and,
 * while the service caches, "Last purged" beside Purge cache. Choosing a
 * caching option while the field reads None opens Render's "Enable edge
 * caching?", and Purge cache opens Render's "Purge edge cache?". On a Free
 * plan it is Render's paid-only section: the rows dimmed and inert under
 * "Edge Caching is only available for paid instances." and Upgrade (w1/m1126).
 * web_service only; the Settings page gates rendering by type.
 */
export function EdgeCachingSection({
  serviceId,
  plan,
  runningPlan,
  cacheProfile,
  savedCacheProfile,
  deployApplying = false,
}: EdgeCachingSectionProps) {
  const { t } = useTranslations();
  const {
    setCacheProfile,
    purgeCache,
    saving,
    saveFailed,
    clearSaveFailed,
    purging,
  } = useEdgeCache();
  // The cache profile is a setting; purging the cache is an operation a
  // Contributor keeps (can_operate).
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const { denied: operateDenied, reason: operateReason } =
    useCapabilityGate("canOperate");
  const {
    savedPaid,
    savedProfile,
    canPurge,
    gated,
    pendingActivate,
    pendingStop,
  } = edgeCachePlanState({
    plan,
    runningPlan,
    cacheProfile,
    savedCacheProfile,
  });
  const {
    lastPurge,
    loading: lastPurgeLoading,
    refresh: refreshLastPurge,
  } = useEdgeCacheLastPurge(serviceId, canPurge);
  const [confirmPurge, setConfirmPurge] = useState(false);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("services.edgeCachingTitle")}</CardTitle>
        <CardDescription>
          {t("services.edgeCachingDescription")}
        </CardDescription>
      </CardHeader>
      <PaidOnlyCardContent gated={gated} className="space-y-4">
        <div className="space-y-2">
          <EditableFieldRow
            label={t("services.edgeCachingFileTypesLabel")}
            hint={<EdgeCachingFileTypesHelp />}
            value={savedProfile}
            editLabel={t("services.edgeCachingFileTypesEdit")}
            options={CACHE_PROFILES.map((profile) => ({
              value: profile,
              label: t(EDGE_CACHE_PROFILE_COPY[profile].labelKey),
              description: t(EDGE_CACHE_PROFILE_COPY[profile].descKey),
            }))}
            busy={saving}
            // The paid-only footer and the pending-stop line explain a Free
            // plan's locked field; a role that cannot change settings reads
            // its own reason.
            disabled={!savedPaid || createDenied}
            disabledReason={savedPaid ? createReason : undefined}
            confirmDraft={{
              opens: opensEnableDialog,
              title: t("services.edgeCachingEnableConfirmTitle"),
              body: (
                <span className="block space-y-2">
                  <span className="block">
                    {t("services.edgeCachingEnableConfirmHeaders")}
                  </span>
                  <span className="block">
                    {t("services.edgeCachingEnableConfirmRedeploy")}
                  </span>
                </span>
              ),
              note: (
                <div className="text-muted-foreground text-sm">
                  <p className="text-foreground font-medium">
                    {t("services.edgeCachingEnableConfirmNoteTitle")}
                  </p>
                  <p>{t("services.edgeCachingEnableConfirmNoteLead")}</p>
                  <ul className="mt-2 list-disc space-y-1 pl-5">
                    <li>{t("services.edgeCachingEnableConfirmNoteAbsent")}</li>
                    <li>{t("services.edgeCachingEnableConfirmNoteLogged")}</li>
                    <li>{t("services.edgeCachingEnableConfirmNoteLower")}</li>
                  </ul>
                </div>
              ),
              confirmLabel: t("services.edgeCachingEnableConfirmAction"),
            }}
            saveError={saveFailed ? t("services.edgeCachingSaveError") : null}
            onDraftChange={(draft) => {
              if (draft === null) clearSaveFailed();
            }}
            onSave={async (profile) => {
              const ok = await setCacheProfile(serviceId, profile);
              if (ok) refreshLastPurge();
              return ok;
            }}
          />
          {pendingStop ? (
            <p className="text-muted-foreground text-sm">
              {t(
                deployApplying
                  ? "services.edgeCachingApplyingStop"
                  : "services.edgeCachingPendingStop",
              )}
            </p>
          ) : null}
          {pendingActivate ? (
            <p className="text-muted-foreground text-sm">
              {t(
                deployApplying
                  ? "services.edgeCachingApplyingActivate"
                  : "services.edgeCachingPendingActivate",
              )}
            </p>
          ) : null}
        </div>

        {canPurge ? (
          <div
            data-slot="edge-cache-last-purged"
            className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2"
          >
            <div className="min-w-0 space-y-1">
              <LastPurgedLabel />
              {/* As tall as the member's avatar in every state, so the row
                  never moves when its value arrives. */}
              <div className="text-muted-foreground flex min-h-5 items-center text-xs">
                <LastPurgedValue
                  lastPurge={lastPurge}
                  loading={lastPurgeLoading}
                />
              </div>
            </div>
            <PermissionTooltip reason={operateReason}>
              <Button
                size="sm"
                variant="outline"
                disabled={purging || operateDenied}
                onClick={() => setConfirmPurge(true)}
              >
                <Eraser aria-hidden="true" />
                {t("services.edgeCachingPurgeAction")}
              </Button>
            </PermissionTooltip>
          </div>
        ) : null}
      </PaidOnlyCardContent>
      {gated ? (
        <PaidOnlyFooter
          serviceId={serviceId}
          message={t("services.edgeCachingPaidOnly")}
        />
      ) : null}

      <ConfirmDialog
        open={confirmPurge}
        onOpenChange={setConfirmPurge}
        destructive={false}
        title={t("services.edgeCachingPurgeConfirmTitle")}
        description={t("services.edgeCachingPurgeConfirmBody")}
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={t("services.edgeCachingPurgeConfirmAction")}
        pending={purging}
        onConfirm={() => {
          setConfirmPurge(false);
          void purgeCache(serviceId).then((ok) => {
            if (ok) refreshLastPurge();
          });
        }}
      />
    </Card>
  );
}
