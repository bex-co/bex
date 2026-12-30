import { Link } from "@tanstack/react-router";
import { Info, X } from "lucide-react";
import { Button } from "@/common/components/ui/button";
import { ReservedText } from "@/common/components/reserved-skeleton";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";
import { createLocalSetting } from "@/features/logs/lib/local-setting";

/**
 * Whether this browser dismissed the metrics stream banner, kept as Render
 * keeps its `render-otel-banner-dismissed`: one value for every Metrics
 * page, which Render's sign-out keeps too.
 */
const dismissal = createLocalSetting<"true" | "">(
  "bex-otel-banner-dismissed",
  "",
  (raw) => (raw === "true" ? "true" : ""),
);

/** Visit Integrations: the Observability page's Metrics Stream section. */
function IntegrationsLink({ className }: { className?: string }) {
  const { t } = useTranslations();
  return (
    <Link to="/observability" hash="metrics-stream" className={className}>
      {t("metrics.streamPromptAction")}
    </Link>
  );
}

const BANNER_CLASS =
  "flex items-center gap-3 rounded-lg border px-4 py-2 text-sm";

/**
 * Render's banner above a service's, a cron job's, a Postgres's and a Key
 * Value's metrics (its dashboard bundle's `index-*.js`, read 2026-12-14;
 * w6/m1100): "Want to stream your metrics to another observability tool?"
 * with Visit Integrations. It shows on every plan and whether or not a
 * stream is set, and once dismissed it stays dismissed on every Metrics page.
 */
export function MetricsStreamBanner() {
  const { t } = useTranslations();
  if (dismissal.useValue() === "true") return null;
  return (
    <div
      role="status"
      className={cn(BANNER_CLASS, "border-sky-500/40 bg-sky-500/10")}
    >
      <Info
        aria-hidden="true"
        className="size-4 shrink-0 text-sky-600 dark:text-sky-400"
      />
      <p className="flex min-w-0 flex-1 flex-wrap gap-x-3 gap-y-1">
        <span>{t("metrics.streamPrompt")}</span>
        <IntegrationsLink className="font-medium underline underline-offset-2" />
      </p>
      <Button
        type="button"
        size="icon"
        variant="ghost"
        className="-my-1 -mr-2 size-8 shrink-0"
        aria-label={t("metrics.streamPromptDismiss")}
        onClick={() => dismissal.write("true")}
      >
        <X aria-hidden="true" />
      </Button>
    </div>
  );
}

/** The banner's place in a Metrics page's pending frame: its box with its
 *  words laid out unseen, so the charts do not move when the page replaces
 *  the frame. None once the banner is dismissed. */
export function MetricsStreamBannerSkeleton() {
  const { t } = useTranslations();
  if (dismissal.useValue() === "true") return null;
  return (
    <Skeleton className={cn(BANNER_CLASS, "border-transparent")}>
      <span className="size-4 shrink-0" />
      <span className="invisible flex min-w-0 flex-1 flex-wrap gap-x-3 gap-y-1">
        <span>{t("metrics.streamPrompt")}</span>
        <span className="font-medium">{t("metrics.streamPromptAction")}</span>
      </span>
      <span className="-my-1 -mr-2 size-8 shrink-0" />
    </Skeleton>
  );
}

/** Render's centred line under the same pages' metrics, with the banner's
 *  words, which no dismissal hides. */
export function MetricsStreamFooter() {
  const { t } = useTranslations();
  return (
    <p className="text-center text-sm text-muted-foreground">
      {t("metrics.streamPrompt")}{" "}
      <IntegrationsLink className={INLINE_LINK_CLASS} />
    </p>
  );
}

/** The footer's place in a Metrics page's pending frame. */
export function MetricsStreamFooterSkeleton() {
  const { t } = useTranslations();
  return (
    <p className="relative mx-auto w-fit max-w-full text-center text-sm">
      <ReservedText>
        {t("metrics.streamPrompt")} {t("metrics.streamPromptAction")}
      </ReservedText>
    </p>
  );
}
