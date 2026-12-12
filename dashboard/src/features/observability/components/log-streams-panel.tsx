import { useMemo, useState } from "react";
import { Link } from "@tanstack/react-router";
import { AlertTriangle, MoreHorizontal, Plus, ShieldAlert } from "lucide-react";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from "@/common/components/ui/dropdown-menu";
import { Input } from "@/common/components/ui/input";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { PaginationBar } from "@/common/components/pagination-bar";
import { PanelCenteredState } from "@/common/components/panel-states";
import { SECTION_NAVIGATION_TARGET_CLASS } from "@/common/components/section-navigation";
import { usePagination } from "@/common/hooks/use-pagination";
import { useTranslations } from "@/common/hooks/use-translations";
import { isForbiddenError } from "@/common/lib/graphql-error";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { useServices } from "@/features/services/hooks/use-services";
import {
  DefaultDestinationDialog,
  LOG_STREAMS_DOCS,
} from "@/features/observability/components/default-destination-dialog";
import {
  OverrideDialog,
  type OverrideTarget,
} from "@/features/observability/components/override-dialog";
import { useLogStreamActions } from "@/features/observability/hooks/use-log-stream-actions";
import { useLogStreams } from "@/features/observability/hooks/use-log-streams";
import type { LogStreamOverrideView } from "@/features/observability/types";

/** The delete prompt's phrase, as Render's Delete Log Stream asks for it. */
const DELETE_PHRASE = "sudo delete log stream";

/** Rows from which the Overrides list gets Render's search field. */
const SEARCH_FROM_ROWS = 5;

/** Render's Overrides pager: five rows a page, or 10 or 25, shown from ten rows. */
const OVERRIDE_PAGING = { sizes: [5, 10, 25], barFromRows: 10 } as const;

type Dialog =
  | { kind: "default" }
  | { kind: "delete" }
  | { kind: "override"; override?: LogStreamOverrideView }
  | { kind: "reset"; override: LogStreamOverrideView };

/**
 * Integrations › Observability › Log Streams (w6/m1004; Render's page,
 * docs/render-artifacts/observability-page.md): the workspace's default
 * destination, and the services whose logs go elsewhere or nowhere. Reads and
 * writes bex-api's log stream settings (w6/m1002), so a change made through
 * REST shows here. Only an Admin writes; the token is never shown.
 */
export function LogStreamsPanel() {
  const { t } = useTranslations();
  const { defaultStream, overrides, eligibility, loading, error } =
    useLogStreams();
  const actions = useLogStreamActions();
  const { canManage, loaded } = useCapabilities();
  const { services } = useServices({ poll: false });
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const [filter, setFilter] = useState("");

  const targets: OverrideTarget[] = useMemo(
    () =>
      services
        .filter((s) => s.type !== "static_site")
        .map((s) => ({ id: s.id, name: s.name })),
    [services],
  );
  const nameOf = (id: string) => services.find((s) => s.id === id)?.name ?? id;
  const rows = overrides.filter((o) => {
    const q = filter.trim().toLowerCase();
    return (
      q === "" ||
      nameOf(o.resourceId).toLowerCase().includes(q) ||
      o.endpoint.toLowerCase().includes(q)
    );
  });

  const { pageRows, resetPageIndex, bar } = usePagination(
    rows,
    OVERRIDE_PAGING,
  );

  const adminReason =
    loaded && !canManage ? t("observability.adminOnly") : undefined;
  const writable = loaded && canManage;
  const hasDefault = defaultStream.endpoint !== "";
  const overridable = eligibility.canDrop || eligibility.canRedirect;
  const forbidden = isForbiddenError(error);
  const failed = error && !hasDefault && overrides.length === 0;

  return (
    <Card id="log-streams" className={SECTION_NAVIGATION_TARGET_CLASS}>
      <CardHeader>
        <CardTitle>{t("observability.title")}</CardTitle>
        <CardDescription>
          {t("observability.description")}{" "}
          <a
            href={LOG_STREAMS_DOCS}
            target="_blank"
            rel="noreferrer"
            className="text-primary hover:underline"
          >
            {t("observability.learnMore")}
          </a>
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-8">
        {failed ? (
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
          <>
            <section
              aria-labelledby="log-default-label"
              className="grid gap-3 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]"
            >
              <div>
                <h3 id="log-default-label" className="text-sm font-medium">
                  {t("observability.defaultLabel")}
                </h3>
                <p className="text-muted-foreground text-sm">
                  {t("observability.defaultHelp")}
                </p>
              </div>
              <div>
                {loading && !hasDefault ? (
                  <div className="bg-muted h-16 animate-pulse rounded-md" />
                ) : hasDefault ? (
                  <DefaultCard
                    endpoint={defaultStream.endpoint}
                    hasToken={defaultStream.hasToken}
                    menu={
                      <PermissionTooltip reason={adminReason}>
                        <DropdownMenu>
                          <DropdownMenuTrigger asChild>
                            <Button
                              variant="ghost"
                              size="icon-sm"
                              disabled={!writable}
                              aria-label={t("observability.manage")}
                            >
                              <MoreHorizontal />
                            </Button>
                          </DropdownMenuTrigger>
                          <DropdownMenuContent align="end">
                            <DropdownMenuItem
                              onSelect={() => setDialog({ kind: "default" })}
                            >
                              {t("observability.edit")}
                            </DropdownMenuItem>
                            <DropdownMenuItem
                              variant="destructive"
                              onSelect={() => setDialog({ kind: "delete" })}
                            >
                              {t("observability.delete")}
                            </DropdownMenuItem>
                          </DropdownMenuContent>
                        </DropdownMenu>
                      </PermissionTooltip>
                    }
                  />
                ) : (
                  <PermissionTooltip reason={adminReason}>
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={!writable}
                      onClick={() => setDialog({ kind: "default" })}
                    >
                      <Plus /> {t("observability.setDefault")}
                    </Button>
                  </PermissionTooltip>
                )}
              </div>
            </section>

            <section
              aria-labelledby="log-overrides-label"
              className="grid gap-3 border-t pt-8 md:grid-cols-[minmax(0,1fr)_minmax(0,2fr)]"
            >
              <div>
                <h3 id="log-overrides-label" className="text-sm font-medium">
                  {t("observability.overridesLabel")}
                </h3>
                <p className="text-muted-foreground text-sm">
                  {t("observability.overridesHelp")}
                </p>
              </div>
              <div className="space-y-4">
                {loaded && !overridable && !loading ? (
                  <p className="text-muted-foreground text-sm" role="status">
                    {t("observability.overridesNeedPro")}
                  </p>
                ) : (
                  <PermissionTooltip reason={adminReason}>
                    <Button
                      variant="outline"
                      size="sm"
                      disabled={!writable || !overridable}
                      onClick={() => setDialog({ kind: "override" })}
                    >
                      <Plus /> {t("observability.addOverride")}
                    </Button>
                  </PermissionTooltip>
                )}
                {overrides.length >= SEARCH_FROM_ROWS ? (
                  <Input
                    type="search"
                    value={filter}
                    onChange={(e) => {
                      setFilter(e.target.value);
                      resetPageIndex();
                    }}
                    placeholder={t("observability.searchOverrides")}
                    aria-label={t("observability.searchOverrides")}
                    className="max-w-64"
                  />
                ) : null}
                {overrides.length === 0 ? (
                  <p className="text-muted-foreground text-sm">
                    {t("observability.overridesEmpty")}
                  </p>
                ) : (
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t("observability.colService")}</TableHead>
                        <TableHead>{t("observability.colEndpoint")}</TableHead>
                        <TableHead className="w-12">
                          <span className="sr-only">
                            {t("observability.colActions")}
                          </span>
                        </TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {pageRows.map((o) => (
                        <TableRow key={o.resourceId}>
                          <TableCell className="truncate text-sm">
                            <Link
                              to="/services/$serviceId/settings"
                              params={{ serviceId: o.resourceId }}
                              hash="service-log-stream"
                              className="text-primary hover:underline"
                            >
                              {nameOf(o.resourceId)}
                            </Link>
                          </TableCell>
                          <TableCell className="text-sm">
                            {o.setting === "drop" ? (
                              <Badge variant="secondary">
                                {t("observability.excluded")}
                              </Badge>
                            ) : (
                              <span className="font-mono break-all">
                                {o.endpoint}
                              </span>
                            )}
                          </TableCell>
                          <TableCell className="text-right">
                            <PermissionTooltip reason={adminReason}>
                              <DropdownMenu>
                                <DropdownMenuTrigger asChild>
                                  <Button
                                    variant="ghost"
                                    size="icon-sm"
                                    disabled={!writable}
                                    aria-label={t("observability.rowActions", {
                                      name: nameOf(o.resourceId),
                                    })}
                                  >
                                    <MoreHorizontal />
                                  </Button>
                                </DropdownMenuTrigger>
                                <DropdownMenuContent align="end">
                                  <DropdownMenuItem
                                    onSelect={() =>
                                      setDialog({
                                        kind: "override",
                                        override: o,
                                      })
                                    }
                                  >
                                    {t("observability.editOverride")}
                                  </DropdownMenuItem>
                                  <DropdownMenuItem
                                    onSelect={() =>
                                      setDialog({ kind: "reset", override: o })
                                    }
                                  >
                                    {t("observability.resetToDefault")}
                                  </DropdownMenuItem>
                                </DropdownMenuContent>
                              </DropdownMenu>
                            </PermissionTooltip>
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                )}
                {bar ? <PaginationBar {...bar} /> : null}
              </div>
            </section>
          </>
        )}
      </CardContent>

      {dialog?.kind === "default" ? (
        <DefaultDestinationDialog
          current={defaultStream}
          busy={actions.busy}
          onSave={(w) => actions.saveDefault(w, defaultStream.preview)}
          onClose={() => setDialog(null)}
        />
      ) : null}
      {dialog?.kind === "delete" ? (
        <ConfirmDialog
          open
          onOpenChange={(open) => !open && setDialog(null)}
          title={t("observability.deleteTitle")}
          description={t("observability.deleteBody", {
            endpoint: defaultStream.endpoint,
          })}
          phrase={DELETE_PHRASE}
          confirmLabel={t("observability.deleteConfirm")}
          pending={actions.busy}
          onConfirm={() => void actions.removeDefault()}
        />
      ) : null}
      {dialog?.kind === "override" ? (
        <OverrideDialog
          existing={dialog.override}
          target={
            dialog.override
              ? {
                  id: dialog.override.resourceId,
                  name: nameOf(dialog.override.resourceId),
                }
              : undefined
          }
          targets={targets.filter(
            (s) => !overrides.some((o) => o.resourceId === s.id),
          )}
          eligibility={eligibility}
          busy={actions.busy}
          onSave={actions.saveOverride}
          onClose={() => setDialog(null)}
        />
      ) : null}
      {dialog?.kind === "reset" ? (
        <ConfirmDialog
          open
          onOpenChange={(open) => !open && setDialog(null)}
          title={t("observability.resetTitle")}
          description={t(
            hasDefault
              ? "observability.resetBody"
              : "observability.resetBodyNoDefault",
            {
              name: nameOf(dialog.override.resourceId),
              endpoint: defaultStream.endpoint,
            },
          )}
          confirmLabel={t("observability.resetConfirm")}
          destructive={false}
          pending={actions.busy}
          onConfirm={() =>
            void actions.resetOverride(dialog.override.resourceId)
          }
        />
      ) : null}
    </Card>
  );
}

function DefaultCard({
  endpoint,
  hasToken,
  menu,
}: {
  endpoint: string;
  hasToken: boolean;
  menu: React.ReactNode;
}) {
  const { t } = useTranslations();
  return (
    <div className="flex items-start justify-between gap-3 rounded-md border p-3">
      <dl className="grid min-w-0 flex-1 gap-3 text-sm sm:grid-cols-2">
        <div className="min-w-0">
          <dt className="text-muted-foreground text-xs">
            {t("observability.colEndpoint")}
          </dt>
          <dd className="font-mono break-all" data-testid="logstream-endpoint">
            {endpoint}
          </dd>
        </div>
        <div>
          <dt className="text-muted-foreground text-xs">
            {t("observability.fieldTokenShort")}
          </dt>
          <dd data-testid="logstream-token">
            {hasToken ? "••••••" : t("observability.tokenNone")}
          </dd>
        </div>
      </dl>
      {menu}
    </div>
  );
}
