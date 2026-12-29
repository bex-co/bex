import type { ReactNode } from "react";
import { ArrowRight, type LucideIcon } from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { CopyTooltipButton } from "@/common/components/copy-tooltip-button";
import { DatastoreHeaderActionsSkeleton } from "@/common/components/datastore-connect-menu";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { DATASTORE_UPGRADE_LINK_BASE_CLASS } from "@/common/lib/datastore-plan";
import { cn } from "@/common/lib/utils/utils";

/**
 * The pending placeholder for the Free-plan "Upgrade your instance" link, used
 * when a cached Free datastore is pending (e.g. navigating from the list or
 * adopting its workspace).
 */
function DatastoreUpgradeLinkSkeleton() {
  const { t } = useTranslations();
  return (
    <span className="relative inline-flex shrink-0">
      <span className={cn(DATASTORE_UPGRADE_LINK_BASE_CLASS, "invisible")}>
        {t("common.datastoreUpgradeInstance")}
        <ArrowRight className="size-3.5 shrink-0" aria-hidden="true" />
      </span>
      <SkeletonSpan />
    </span>
  );
}

export interface DatastoreHeaderProps {
  /** Resource icon (Database for Postgres, KeyRound for Key Value). */
  icon: LucideIcon;
  /** Type label drawn in small caps in the eyebrow ("PostgreSQL", "Key Value"). */
  typeLabel: string;
  /** Immutable resource id (`dpg-…` or `red-…`), always known from the URL. */
  id: string;
  /** Ready resource name; null or undefined renders the pending frame. */
  name?: string | null;
  /** Cached name while pending so warm navigations reserve the exact width. */
  cachedName?: string | null;
  /** Whether the cached resource is on a Free plan while pending. */
  cachedFree?: boolean;
  /** Ready plan badge (and Free-plan Upgrade link) beside the name. */
  plan?: ReactNode;
  /** Ready header actions (View docs and Connect). */
  actions?: ReactNode;
  /** Toast text when copying the Service ID fails. */
  copyErrorText: string;
}

/**
 * Render's shared datastore header for Postgres and Key Value (w3/m675,
 * w3/133): small-caps type eyebrow, one row with the name, plan badge (plus
 * "Upgrade your instance" on Free) and View docs / Connect actions, then the
 * Service ID row with its copy button — and no status badge (status lives in
 * Info's Details card). While `name` is absent, renders the matching pending
 * frame reserving all three rows at both 1440 and 390.
 */
export function DatastoreHeader({
  icon: Icon,
  typeLabel,
  id,
  name,
  cachedName,
  cachedFree = false,
  plan,
  actions,
  copyErrorText,
}: DatastoreHeaderProps) {
  const { t } = useTranslations();
  const pending = name == null;

  return (
    <div
      data-skeleton-region={pending ? "resource-header" : undefined}
      className="border-b px-4 py-3 sm:px-6"
    >
      <div className="space-y-1.5">
        {pending ? (
          <div
            data-skeleton-region="resource-eyebrow"
            aria-hidden="true"
            className="flex min-w-0 items-center gap-1.5 text-xs font-medium tracking-wide uppercase"
          >
            <Skeleton className="size-3.5 shrink-0 rounded-sm" />
            <span className="relative shrink-0">
              <ReservedText>{typeLabel}</ReservedText>
            </span>
          </div>
        ) : (
          <div className="text-muted-foreground flex min-w-0 items-center gap-1.5 text-xs font-medium tracking-wide uppercase">
            <Icon className="size-3.5 shrink-0" aria-hidden="true" />
            <span className="shrink-0">{typeLabel}</span>
          </div>
        )}

        <div className="flex flex-wrap items-center justify-between gap-3">
          {pending ? (
            <div
              data-skeleton-region="resource-title"
              aria-hidden="true"
              className="flex min-w-0 max-w-full flex-wrap items-center gap-2"
            >
              {/* The h1's text-xl line box is 28px (w4/m209); the plan badge
                  is 22px. */}
              {cachedName ? (
                <span className="relative min-w-0 truncate text-xl font-semibold">
                  <ReservedText>{cachedName}</ReservedText>
                </span>
              ) : (
                <Skeleton className="h-7 w-48 max-w-full" />
              )}
              <Skeleton className="h-[22px] w-14 rounded-full" />
              {cachedFree ? <DatastoreUpgradeLinkSkeleton /> : null}
            </div>
          ) : (
            <div className="flex min-w-0 max-w-full flex-wrap items-center gap-2">
              <h1 className="truncate text-xl font-semibold">
                {shownName(name, id)}
              </h1>
              {plan}
            </div>
          )}

          {pending ? <DatastoreHeaderActionsSkeleton /> : actions}
        </div>

        {pending ? (
          <div
            data-skeleton-region="resource-service-id"
            aria-hidden="true"
            className="flex min-w-0 items-center gap-1.5 text-sm"
          >
            <span className="relative shrink-0">
              <ReservedText>{t("common.datastoreServiceId")}</ReservedText>
            </span>
            <span className="relative min-w-0 truncate font-mono text-xs">
              <ReservedText>{id}</ReservedText>
            </span>
            <Skeleton className="size-8 shrink-0 rounded-md" />
          </div>
        ) : (
          <div className="text-muted-foreground flex min-w-0 items-center gap-1.5 text-sm">
            <span className="shrink-0">{t("common.datastoreServiceId")}</span>
            <span className="text-foreground min-w-0 truncate font-mono text-xs">
              {id}
            </span>
            <CopyTooltipButton
              value={id}
              label={t("common.datastoreCopyServiceId")}
              layout="standalone"
              side="bottom"
              errorText={copyErrorText}
            />
          </div>
        )}
      </div>
    </div>
  );
}
