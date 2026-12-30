import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { AlertTriangle, MoreHorizontal, Plus, ShieldAlert } from "lucide-react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { PanelCenteredState } from "@/common/components/panel-states";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { useTranslations } from "@/common/hooks/use-translations";
import { isForbiddenError } from "@/common/lib/graphql-error";
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { MetricsStreamDialog } from "@/features/observability/components/metrics-stream-dialog";
import { useLogStreams } from "@/features/observability/hooks/use-log-streams";
import { useMetricsStreamActions } from "@/features/observability/hooks/use-metrics-stream-actions";
import { useMetricsStream } from "@/features/observability/hooks/use-metrics-stream";
import {
  METRICS_STREAMS_DOCS,
  providerSpec,
} from "@/features/observability/lib/metrics-providers";

/** The delete prompt's phrase, as Render's Delete Metrics Stream asks for it. */
const DELETE_PHRASE = "sudo delete metrics stream";

type Dialog = "add" | "edit" | "delete";

/**
 * Integrations › Observability › Metrics Stream (w6/m1004; Render's page,
 * docs/render-artifacts/observability-page.md): the workspace's one OpenTelemetry
 * destination, for Pro and higher and Admins only. Reads and writes bex-api's
 * metrics stream (w6/m1003). The token is never shown.
 */
export function MetricsStreamPanel() {
  const { t } = useTranslations();
  const { stream, loading, error } = useMetricsStream();
  // The metrics stream and a service's "Don't forward" log override open at the
  // same plan (Pro), so the log stream eligibility says which side of it the
  // workspace is on.
  const { eligibility, loading: planLoading } = useLogStreams({ primed: true });
  const actions = useMetricsStreamActions();
  const { canManage, loaded } = useCapabilities();
  const [dialog, setDialog] = useState<Dialog | null>(null);

  const spec = stream ? providerSpec(stream.provider) : undefined;
  const hobby = !planLoading && !eligibility.canDrop;
  const writable = loaded && canManage && !hobby;
  const adminReason =
    loaded && !canManage ? t("observability.adminOnly") : undefined;
  const forbidden = isForbiddenError(error);
  const failed = error && stream === null;

  return (
    <Card id="metrics-stream" className={SECTION_NAVIGATION_TARGET_CLASS}>
      <CardHeader>
        <CardTitle>{t("observability.metricsTitle")}</CardTitle>
        <CardDescription>
          {t("observability.metricsDescription")}{" "}
          <a
            href={METRICS_STREAMS_DOCS}
            target="_blank"
            rel="noreferrer"
            className={INLINE_LINK_CLASS}
          >
            {t("observability.learnMore")}
          </a>
        </CardDescription>
      </CardHeader>
      <CardContent>
        {failed && !hobby ? (
          <PanelCenteredState
            icon={forbidden ? <ShieldAlert /> : <AlertTriangle />}
            title={t(
              forbidden
                ? "observability.forbiddenTitle"
                : "observability.errorTitle",
            )}
            body={t(
              forbidden
                ? "observability.forbiddenBody"
                : "observability.errorBody",
            )}
          />
        ) : (
          <section
            aria-labelledby="metrics-destination-label"
            className="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]"
          >
            <div>
              <h3
                id="metrics-destination-label"
                className="text-sm font-medium"
              >
                {t("observability.metricsDestinationLabel")}
              </h3>
              <p className="text-muted-foreground text-sm">
                {t("observability.metricsDestinationHelp")}
              </p>
            </div>
            <div>
              {loading && stream === null && !hobby ? (
                <div className="bg-muted h-16 animate-pulse rounded-md" />
              ) : stream ? (
                <div className="flex items-start justify-between gap-3 rounded-md border p-3">
                  <dl className="min-w-0 flex-1 space-y-2 text-sm">
                    <dt className="font-medium" data-testid="metrics-provider">
                      {spec?.name ?? stream.provider}
                    </dt>
                    <dd>
                      <span className="text-muted-foreground block text-xs">
                        {t("observability.metricsEndpoint")}
                      </span>
                      <span
                        className="font-mono break-all"
                        data-testid="metrics-endpoint"
                      >
                        {stream.url}
                      </span>
                    </dd>
                  </dl>
                  <PermissionTooltip reason={adminReason}>
                    <DropdownMenu>
                      <DropdownMenuTrigger asChild>
                        <Button
                          variant="ghost"
                          size="icon-sm"
                          disabled={!writable}
                          aria-label={t("observability.metricsManage")}
                        >
                          <MoreHorizontal />
                        </Button>
                      </DropdownMenuTrigger>
                      <DropdownMenuContent align="end">
                        <DropdownMenuItem onSelect={() => setDialog("edit")}>
                          {t("observability.metricsEdit")}
                        </DropdownMenuItem>
                        <DropdownMenuItem
                          variant="destructive"
                          onSelect={() => setDialog("delete")}
                        >
                          {t("observability.metricsDelete")}
                        </DropdownMenuItem>
                      </DropdownMenuContent>
                    </DropdownMenu>
                  </PermissionTooltip>
                </div>
              ) : (
                <PermissionTooltip reason={adminReason}>
                  <Button
                    variant="outline"
                    size="sm"
                    disabled={!writable}
                    onClick={() => setDialog("add")}
                  >
                    <Plus /> {t("observability.metricsAdd")}
                  </Button>
                </PermissionTooltip>
              )}
            </div>
          </section>
        )}
        {hobby ? (
          <p
            className="text-muted-foreground mt-6 border-t pt-4 text-sm"
            role="status"
          >
            {t("observability.metricsNeedPro")}{" "}
            <Link to="/billing" className={INLINE_LINK_CLASS}>
              {t("observability.metricsUpgrade")}
            </Link>
          </p>
        ) : null}
      </CardContent>

      {dialog === "add" || dialog === "edit" ? (
        <MetricsStreamDialog
          current={dialog === "edit" ? stream : null}
          busy={actions.busy}
          onSave={(w) => (dialog === "edit" ? actions.edit(w) : actions.add(w))}
          onClose={() => setDialog(null)}
        />
      ) : null}
      {dialog === "delete" ? (
        <ConfirmDialog
          open
          onOpenChange={(open) => !open && setDialog(null)}
          title={t("observability.metricsDeleteTitle")}
          description={t("observability.metricsDeleteBody", {
            provider: spec?.name ?? stream?.provider ?? "",
          })}
          phrase={DELETE_PHRASE}
          confirmLabel={t("observability.metricsDeleteConfirm")}
          pending={actions.busy}
          onConfirm={() => void actions.remove()}
        />
      ) : null}
    </Card>
  );
}
