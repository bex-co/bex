import { useEffect, useRef } from "react";
import { Loader2 } from "lucide-react";
import { useTranslations } from "@/common/hooks/use-translations";
import { Button } from "@/common/components/ui/button";
import { ResourceLoadError } from "@/common/components/resource-load-error";
import { BlueprintSyncCardsSkeleton } from "@/common/components/route-skeletons";
import { BlueprintSyncCard } from "@/features/blueprints/components/blueprint-sync-card";
import { useBlueprintSyncs } from "@/features/blueprints/hooks/use-blueprint-syncs";
import { useBlueprintDetail } from "@/features/blueprints/lib/blueprint-detail";

/**
 * A Blueprint's Syncs page, Render's `/blueprint/<id>/syncs` (w3/m678, w3/m719,
 * docs/render-artifacts/blueprint-pages.md § Syncs): its sync cards, newest
 * first, each opening its sync's page, a plan waiting for approval among
 * them; "No syncs yet." when there are none; scrolls on for older syncs via
 * an IntersectionObserver sentinel (250 px rootMargin matching Render's `mP`),
 * with a keyboard-accessible Load more fallback and error retry.
 */
export function BlueprintSyncsPage() {
  const { t } = useTranslations();
  const { blueprint, linkId } = useBlueprintDetail();
  const {
    syncs,
    loading,
    loadingMore,
    loadMoreError,
    error,
    hasMore,
    loadMore,
  } = useBlueprintSyncs(blueprint.id, blueprint.ownerId);
  const sentinelRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => {
    if (
      !hasMore ||
      loadingMore ||
      loadMoreError ||
      typeof IntersectionObserver === "undefined"
    ) {
      return;
    }
    const el = sentinelRef.current;
    if (!el) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          loadMore();
        }
      },
      { rootMargin: "250px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, [hasMore, loadingMore, loadMoreError, loadMore]);

  if (syncs.length === 0) {
    // The syncs read is not awaited by the route's title loader, so a fresh
    // visit has a real in-flight window: the list's own shape, never the
    // empty copy (w6/043).
    if (loading) return <BlueprintSyncCardsSkeleton />;
    return error ? (
      <ResourceLoadError />
    ) : (
      <p className="text-sm text-muted-foreground">
        {t("blueprints.syncHistoryEmpty")}
      </p>
    );
  }
  return (
    <div className="space-y-4">
      <ul className="space-y-3" aria-label={t("blueprints.navSyncs")}>
        {syncs.map((sync) => (
          <li key={sync.id}>
            <BlueprintSyncCard
              sync={sync}
              repo={blueprint.repo}
              blueprintId={linkId}
            />
          </li>
        ))}
      </ul>
      {hasMore ? (
        <div
          ref={sentinelRef}
          data-testid="blueprint-syncs-sentinel"
          className="flex justify-center py-1"
        >
          {loadingMore ? (
            <div
              role="status"
              className="flex items-center gap-2 text-sm text-muted-foreground"
            >
              <Loader2 aria-hidden="true" className="size-4 animate-spin" />
              <span>{t("blueprints.syncsLoadingMore")}</span>
            </div>
          ) : (
            <Button variant="outline" size="sm" onClick={loadMore}>
              {t("blueprints.syncsLoadMore")}
            </Button>
          )}
        </div>
      ) : null}
    </div>
  );
}
