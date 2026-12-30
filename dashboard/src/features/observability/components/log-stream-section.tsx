import { useState } from "react";
import { Link } from "@tanstack/react-router";
import { MoreHorizontal } from "lucide-react";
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
import { useTranslations } from "@/common/hooks/use-translations";
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { LOG_STREAMS_DOCS } from "@/features/observability/lib/log-stream-anchors";
import { OverrideDialog } from "@/features/observability/components/override-dialog";
import { useLogStreamActions } from "@/features/observability/hooks/use-log-stream-actions";
import type { UseLogStreamsResult } from "@/features/observability/hooks/use-log-streams";

const TOKEN_BULLETS = "••••••";

/**
 * A resource's Log Stream section (`#service-log-stream`), where Render edits
 * its log stream override (w6/267; Render's page, docs/render-artifacts/
 * observability-page.md): the destination its logs go to now, and the menu
 * that overrides or resets it. Render draws one component, word for word, in a
 * service's Settings and on a Postgres's and a Key Value's Info (w2/m1102
 * t001), so one serves a service, a Postgres, a read replica and a Key Value.
 * The page shows the section only to a workspace whose plan allows an override
 * (Pro and Scale), so a Hobby workspace has none.
 *
 * `inheritFrom` is a read replica's Postgres: a replica with no override of
 * its own follows its Postgres's, then the workspace default (ADR129 D8c).
 */
export function LogStreamSection({
  resourceId,
  resourceName,
  inheritFrom,
  streams,
}: {
  resourceId: string;
  resourceName: string;
  inheritFrom?: string;
  streams: UseLogStreamsResult;
}) {
  const { t } = useTranslations();
  const { defaultStream, overrides, eligibility } = streams;
  const actions = useLogStreamActions();
  const { canManage, loaded } = useCapabilities();
  const [dialog, setDialog] = useState<"override" | "reset" | null>(null);

  const own = overrides.find((o) => o.resourceId === resourceId);
  // A replica's Postgres's override, which the replica follows while it has
  // none of its own, so a reset falls back to it before the workspace default.
  const parent = inheritFrom
    ? overrides.find((o) => o.resourceId === inheritFrom)
    : undefined;
  const inherited = own ? undefined : parent;
  const override = own ?? inherited;
  const hasDefault = defaultStream.endpoint !== "";
  // Where a reset sends the logs; none when the fallback forwards none.
  const fallback = parent
    ? parent.setting === "drop"
      ? undefined
      : parent
    : hasDefault
      ? defaultStream
      : undefined;
  const resetKey = parent
    ? fallback
      ? "observability.resetBodyPostgres"
      : "observability.resetBodyPostgresDrop"
    : fallback
      ? "observability.resetBody"
      : "observability.resetBodyNoDefault";
  const dropped = override?.setting === "drop";
  const endpoint = override
    ? dropped
      ? t("observability.serviceNoneExclude")
      : override.endpoint
    : hasDefault
      ? defaultStream.endpoint
      : t("observability.tokenNone");
  const hasToken = override ? override.hasToken : defaultStream.hasToken;
  const stateKey = inherited
    ? "observability.serviceSetByPostgres"
    : override
      ? "observability.serviceOverrides"
      : hasDefault
        ? "observability.serviceSetByDefault"
        : "observability.serviceUsingDefault";
  const writable = loaded && canManage;
  const adminReason =
    loaded && !canManage ? t("observability.adminOnly") : undefined;

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("observability.serviceTitle")}</CardTitle>
        <CardDescription>
          {t("observability.serviceDescription")}{" "}
          <a
            href={LOG_STREAMS_DOCS}
            target="_blank"
            rel="noreferrer"
            className={INLINE_LINK_CLASS}
          >
            {t("observability.learnMore")}
          </a>
        </CardDescription>
      </CardHeader>
      <CardContent>
        <div className="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]">
          <div>
            <h3 className="text-sm font-medium">
              {t("observability.serviceDestinationLabel")}
            </h3>
            <p className="text-muted-foreground text-sm">
              {t("observability.serviceDestinationHelp")}
            </p>
          </div>
          <div className="space-y-2">
            <div className="flex items-start justify-between gap-3 rounded-md border p-3">
              <dl className="grid min-w-0 flex-1 gap-3 text-sm sm:grid-cols-2">
                <div className="min-w-0">
                  <dt className="text-muted-foreground text-xs">
                    {t("observability.serviceEndpointLabel")}
                  </dt>
                  <dd
                    className="font-mono break-all"
                    data-testid="service-logstream-endpoint"
                  >
                    {endpoint}
                  </dd>
                </div>
                {dropped ? null : (
                  <div>
                    <dt className="text-muted-foreground text-xs">
                      {t("observability.fieldTokenShort")}
                    </dt>
                    <dd data-testid="service-logstream-token">
                      {hasToken ? TOKEN_BULLETS : t("observability.tokenNone")}
                    </dd>
                  </div>
                )}
              </dl>
              <PermissionTooltip reason={adminReason}>
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="ghost"
                      size="icon-sm"
                      disabled={!writable}
                      aria-label={t("observability.serviceMenu")}
                    >
                      <MoreHorizontal />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end">
                    <DropdownMenuItem onSelect={() => setDialog("override")}>
                      {t("observability.serviceOverride")}
                    </DropdownMenuItem>
                    <DropdownMenuItem
                      disabled={!own}
                      onSelect={() => setDialog("reset")}
                    >
                      {t("observability.resetToDefault")}
                    </DropdownMenuItem>
                  </DropdownMenuContent>
                </DropdownMenu>
              </PermissionTooltip>
            </div>
            <Link
              to="/observability"
              hash="log-streams"
              className="text-primary text-sm hover:underline"
            >
              {t(stateKey)}
            </Link>
          </div>
        </div>
      </CardContent>

      {dialog === "override" ? (
        <OverrideDialog
          existing={own}
          target={{ id: resourceId, name: resourceName }}
          targets={[]}
          eligibility={eligibility}
          busy={actions.busy}
          onSave={actions.saveOverride}
          onClose={() => setDialog(null)}
        />
      ) : null}
      {dialog === "reset" ? (
        <ConfirmDialog
          open
          onOpenChange={(open) => !open && setDialog(null)}
          title={t("observability.resetTitle")}
          description={
            <>
              {t(resetKey, {
                name: resourceName,
                endpoint: fallback?.endpoint ?? "",
              })}
              {fallback ? (
                <span className="mt-2 block">
                  {t("observability.fieldTokenShort")}:{" "}
                  {fallback.hasToken
                    ? TOKEN_BULLETS
                    : t("observability.tokenNone")}
                </span>
              ) : null}
            </>
          }
          confirmLabel={t("observability.resetConfirm")}
          destructive={false}
          pending={actions.busy}
          onConfirm={() => void actions.resetOverride(resourceId)}
        />
      ) : null}
    </Card>
  );
}
