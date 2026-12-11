import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { RadioDot } from "@/common/components/radio-dot";
import {
  Card,
  CardHeader,
  CardTitle,
  CardDescription,
  CardContent,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { useNow } from "@/common/hooks/use-now";
import { isViewerEmail, useViewerEmail } from "@/common/hooks/use-viewer-email";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatMediumDateTime, formatTimeAgo } from "@/common/lib/format";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilityGate } from "@/features/capabilities/hooks/use-capability-gate";
import { useCardRadioGroup } from "@/common/hooks/use-card-radio-group";
import { cn } from "@/common/lib/utils/utils";
import {
  EDGE_CACHE_RENDER_EVENT_TYPES,
  type EdgeCacheEventView,
  useEdgeCache,
  useEdgeCacheEvents,
} from "@/features/services/hooks/use-edge-cache";
import {
  CACHE_PROFILES,
  type CacheProfile,
  edgeCachePlanState,
  needsEnableConfirmation,
} from "@/features/services/lib/edge-cache-state";

const PROFILE_OPTIONS: Record<
  CacheProfile,
  { labelKey: string; descKey: string }
> = {
  "no-cache": {
    labelKey: "services.edgeCachingOptionNone",
    descKey: "services.edgeCachingOptionNoneDesc",
  },
  "origin-controlled": {
    labelKey: "services.edgeCachingOptionStatic",
    descKey: "services.edgeCachingOptionStaticDesc",
  },
  "origin-controlled-all": {
    labelKey: "services.edgeCachingOptionAll",
    descKey: "services.edgeCachingOptionAllDesc",
  },
};

const EVENT_LABEL_KEY: Record<string, string> = {
  edge_cache_enabled: "services.eventsTypeEdgeCacheEnabled",
  edge_cache_disabled: "services.eventsTypeEdgeCacheDisabled",
  edge_cache_purged: "services.eventsTypeEdgeCachePurged",
};

const MAX_RECENT_EVENTS = 3;

function RecentEdgeCacheActivity({
  serviceId,
  events,
}: {
  serviceId: string;
  events: EdgeCacheEventView[];
}) {
  const { t, i18n } = useTranslations();
  const now = useNow();
  const viewerEmail = useViewerEmail();
  return (
    <div className="space-y-2 border-t pt-3">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <span className="text-muted-foreground text-xs font-medium">
          {t("services.edgeCachingRecentActivity")}
        </span>
        <Link
          to="/services/$serviceId/events"
          params={{ serviceId }}
          search={{ et: EDGE_CACHE_RENDER_EVENT_TYPES }}
          className="text-primary text-xs font-medium underline-offset-4 hover:underline"
        >
          {t("services.edgeCachingViewAllEvents")}
        </Link>
      </div>
      <ul className="space-y-1.5">
        {events.map((event) => {
          const labelKey = EVENT_LABEL_KEY[event.type];
          const label = labelKey ? t(labelKey) : event.type;
          const validDate = !Number.isNaN(Date.parse(event.timestamp));
          return (
            <li
              key={event.id}
              className="flex flex-wrap items-baseline justify-between gap-x-3 gap-y-0.5 text-xs"
            >
              <span className="min-w-0">
                <span className="font-medium">{label}</span>
                {event.actorEmail ? (
                  <span className="text-muted-foreground">
                    {" "}
                    {isViewerEmail(event.actorEmail, viewerEmail)
                      ? t("services.edgeCachingActivityByYou")
                      : t("services.edgeCachingActivityBy", {
                          actor: event.actorEmail,
                        })}
                  </span>
                ) : null}
              </span>
              {validDate ? (
                <time
                  dateTime={event.timestamp}
                  title={formatMediumDateTime(event.timestamp, i18n.language)}
                  suppressHydrationWarning
                  className="text-muted-foreground shrink-0 tabular-nums"
                >
                  {formatTimeAgo(event.timestamp, {
                    now,
                    language: i18n.language,
                    justNow: t("common.justNow"),
                  })}
                </time>
              ) : null}
            </li>
          );
        })}
      </ul>
    </div>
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
}

/**
 * Settings section for Render's Edge Caching: which responses the edge caches
 * (none, common static files, or every eligible response), saved explicitly
 * with Render's enable/widen confirmation dialog, plus a confirmed purge while
 * the running plan is actively caching and a compact recent-activity strip.
 * web_service only; the Settings page gates rendering by type.
 */
export function EdgeCachingSection({
  serviceId,
  plan,
  runningPlan,
  cacheProfile,
  savedCacheProfile,
}: EdgeCachingSectionProps) {
  const { t } = useTranslations();
  const { setCacheProfile, purgeCache, saving, purging } = useEdgeCache();
  const { events: recentEvents, refresh: refreshEvents } =
    useEdgeCacheEvents(serviceId);
  // The cache profile is a setting; purging the cache is an operation a
  // Contributor keeps (can_operate).
  const { denied: createDenied, reason: createReason } =
    useCapabilityGate("canCreate");
  const { denied: operateDenied, reason: operateReason } =
    useCapabilityGate("canOperate");

  const {
    savedPaid,
    savedProfile: saved,
    canPurge,
    isFree,
    pendingActivate,
    pendingStop,
  } = edgeCachePlanState({
    plan,
    runningPlan,
    cacheProfile,
    savedCacheProfile,
  });
  // null follows the saved profile, so a save (or a refetch) re-syncs it.
  const [draft, setDraft] = useState<CacheProfile | null>(null);
  const selected = draft ?? saved;
  const dirty = selected !== saved;
  const [confirmEnable, setConfirmEnable] = useState(false);
  const [confirmPurge, setConfirmPurge] = useState(false);

  const locked = !savedPaid || saving || createDenied;
  const radio = useCardRadioGroup(CACHE_PROFILES, selected, setDraft, locked);

  const commitSave = async () => {
    if (await setCacheProfile(serviceId, selected)) {
      setDraft(null);
      refreshEvents();
    }
  };

  const handleSaveClick = () => {
    if (needsEnableConfirmation(saved, selected)) {
      setConfirmEnable(true);
      return;
    }
    void commitSave();
  };

  const enableConfirmTitle =
    saved === "origin-controlled" && selected === "origin-controlled-all"
      ? t("services.edgeCachingWidenConfirmTitle")
      : t("services.edgeCachingEnableConfirmTitle");
  const enableConfirmBody =
    selected === "origin-controlled-all"
      ? t("services.edgeCachingEnableAllConfirmBody")
      : t("services.edgeCachingEnableStaticConfirmBody");

  const visibleEvents = recentEvents.slice(0, MAX_RECENT_EVENTS);

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("services.edgeCachingTitle")}</CardTitle>
        <CardDescription>
          {t("services.edgeCachingDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        <div className="space-y-2">
          <div id="edge-caching-file-types" className="text-sm font-medium">
            {t("services.edgeCachingFileTypesLabel")}
          </div>
          <div
            role="radiogroup"
            aria-labelledby="edge-caching-file-types"
            aria-disabled={!savedPaid || undefined}
            className="grid grid-cols-1 gap-2"
          >
            {CACHE_PROFILES.map((profile) => {
              const option = PROFILE_OPTIONS[profile];
              const checked = profile === selected;
              return (
                <button
                  key={profile}
                  {...radio(profile)}
                  type="button"
                  role="radio"
                  aria-checked={checked}
                  disabled={locked}
                  onClick={() => setDraft(profile)}
                  className={cn(
                    "flex items-start gap-3 rounded-lg border p-3 text-left transition-colors disabled:cursor-not-allowed disabled:opacity-60",
                    checked
                      ? "border-primary ring-1 ring-primary"
                      : "border-border enabled:hover:border-muted-foreground/50",
                  )}
                >
                  <RadioDot checked={checked} className="mt-0.5" />
                  <span>
                    <span className="block text-sm font-medium">
                      {t(option.labelKey)}
                    </span>
                    <span className="text-muted-foreground block text-xs">
                      {t(option.descKey)}
                    </span>
                  </span>
                </button>
              );
            })}
          </div>
          {isFree ? (
            <p className="text-muted-foreground text-sm">
              {t("services.edgeCachingPaidOnly")}{" "}
              <Link
                to="/services/$serviceId/compute"
                params={{ serviceId }}
                className="text-primary font-medium underline-offset-4 hover:underline"
              >
                {t("services.edgeCachingUpgradePlan")}
              </Link>
            </p>
          ) : pendingStop ? (
            <p className="text-muted-foreground text-sm">
              {t("services.edgeCachingPendingStop")}
            </p>
          ) : !savedPaid ? (
            <p className="text-muted-foreground text-sm">
              {t("services.edgeCachingPaidOnly")}
            </p>
          ) : (
            <p className="text-muted-foreground text-sm">
              {t("services.edgeCachingPurgeOnDeploy")}
            </p>
          )}
          {pendingActivate ? (
            <p className="text-muted-foreground text-sm">
              {t("services.edgeCachingPendingActivate")}
            </p>
          ) : null}
          {/* The plan line already explains a free service's locked picker. */}
          {savedPaid && createReason ? (
            <p className="text-muted-foreground text-sm">{createReason}</p>
          ) : null}
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <PermissionTooltip reason={savedPaid ? createReason : undefined}>
            <Button
              size="sm"
              disabled={!savedPaid || !dirty || saving || createDenied}
              onClick={handleSaveClick}
            >
              {saving
                ? t("services.edgeCachingSaving")
                : t("services.edgeCachingSave")}
            </Button>
          </PermissionTooltip>
          <PermissionTooltip reason={canPurge ? operateReason : undefined}>
            <Button
              size="sm"
              variant="outline"
              disabled={!canPurge || purging || operateDenied}
              onClick={() => setConfirmPurge(true)}
            >
              {t("services.edgeCachingPurgeAction")}
            </Button>
          </PermissionTooltip>
        </div>

        {visibleEvents.length > 0 ? (
          <RecentEdgeCacheActivity
            serviceId={serviceId}
            events={visibleEvents}
          />
        ) : null}
      </CardContent>

      <ConfirmDialog
        open={confirmEnable}
        onOpenChange={setConfirmEnable}
        destructive={false}
        title={enableConfirmTitle}
        description={enableConfirmBody}
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={t("services.edgeCachingEnableConfirmAction")}
        pending={saving}
        onConfirm={() => {
          setConfirmEnable(false);
          void commitSave();
        }}
      />

      <ConfirmDialog
        open={confirmPurge}
        onOpenChange={setConfirmPurge}
        title={t("services.edgeCachingPurgeConfirmTitle")}
        description={t("services.edgeCachingPurgeConfirmBody")}
        cancelLabel={t("services.confirmCancel")}
        confirmLabel={t("services.edgeCachingPurgeAction")}
        pending={purging}
        onConfirm={() => {
          setConfirmPurge(false);
          void purgeCache(serviceId).then((ok) => {
            if (ok) refreshEvents();
          });
        }}
      />
    </Card>
  );
}
