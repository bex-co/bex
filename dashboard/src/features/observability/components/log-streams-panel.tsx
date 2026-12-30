import { shownName } from "@/common/lib/utils/shown-name";
import {
  DATASTORE_LOG_STREAM_ANCHOR,
  LOG_STREAMS_DOCS,
} from "@/features/observability/lib/log-stream-anchors";
import { useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import {
  AlertTriangle,
  Database,
  KeyRound,
  MoreHorizontal,
  Plus,
  ShieldAlert,
} from "lucide-react";
import type { LucideIcon } from "lucide-react";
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
import { INLINE_LINK_CLASS } from "@/common/lib/inline-link";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  SERVICE_TYPE_ICON,
  SERVICE_TYPE_LABEL,
} from "@/features/services/lib/service-type";
import type { ServiceTypeKey } from "@/features/services/types";
import type { LogStreamResourceView } from "@/features/observability/types";
import type { en } from "@/i18n";
import { DefaultDestinationDialog } from "@/features/observability/components/default-destination-dialog";
import { useLogStreamActions } from "@/features/observability/hooks/use-log-stream-actions";
import { useLogStreams } from "@/features/observability/hooks/use-log-streams";

/** The delete prompt's phrase, as Render's Delete Log Stream asks for it. */
const DELETE_PHRASE = "sudo delete log stream";

/** Rows from which the Overrides list gets Render's search field. */
const SEARCH_FROM_ROWS = 5;

/** Render's Overrides pager: five rows a page, or 10 or 25, shown from ten rows. */
const OVERRIDE_PAGING = { sizes: [5, 10, 25], barFromRows: 10 } as const;

type Dialog = { kind: "default" } | { kind: "delete" };

/**
 * Integrations › Observability › Log Streams (w6/m1004; Render's page,
 * docs/render-artifacts/observability-page.md): the workspace's default
 * destination, and the services whose logs go elsewhere or nowhere. Reads and
 * writes bex-api's log stream settings (w6/m1002), so a change made through
 * REST shows here. Only an Admin writes; the token is never shown.
 */
export function LogStreamsPanel() {
  const { t } = useTranslations();
  const { defaultStream, overrides, loading, error } = useLogStreams({
    primed: true,
  });
  const actions = useLogStreamActions();
  const { canManage, loaded } = useCapabilities();
  const [dialog, setDialog] = useState<Dialog | null>(null);
  const [filter, setFilter] = useState("");

  const rows = overrides.filter((o) => {
    const q = filter.trim().toLowerCase();
    return (
      q === "" ||
      o.resource.name.toLowerCase().includes(q) ||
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
            className={INLINE_LINK_CLASS}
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

            {overrides.length > 0 ? (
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
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>{t("observability.colService")}</TableHead>
                        <TableHead>{t("observability.colEndpoint")}</TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {pageRows.map((o) => (
                        <TableRow key={o.resourceId}>
                          <TableCell className="max-w-40 truncate text-sm sm:max-w-80">
                            <OverrideResource resource={o.resource} />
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
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                  {bar ? <PaginationBar {...bar} /> : null}
                </div>
              </section>
            ) : null}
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
    </Card>
  );
}

/** Render's SERVER subtypes, as the service type keys bex draws and names them with. */
const SERVER_SUBTYPES: Readonly<Record<string, ServiceTypeKey>> = {
  web: "web",
  pserv: "private",
  worker: "worker",
  static: "static",
};

const RESOURCE_LINK_CLASS = "text-primary truncate hover:underline";

/**
 * An override's resource as the Overrides table shows it: its type's icon and
 * name, and a link to where its log stream is set (null for a type bex does
 * not know). A service's links to its Log Stream section, as Render's does; a
 * Postgres's or Key Value's to its own page, where Render's own link lands
 * too; a read replica's to its own Info.
 */
function resourceDisplay(
  r: LogStreamResourceView,
): { icon: LucideIcon; label: keyof typeof en; link: ReactNode } | null {
  switch (r.type) {
    case "SERVER":
    case "CRON_JOB": {
      // Render reads a SERVER with no subtype as a web service.
      const key: ServiceTypeKey =
        r.type === "CRON_JOB"
          ? "cron"
          : (SERVER_SUBTYPES[r.subtype ?? "web"] ?? "unknown");
      return {
        icon: SERVICE_TYPE_ICON[key],
        label: SERVICE_TYPE_LABEL[key],
        link: (
          <Link
            to="/services/$serviceId/settings"
            params={{ serviceId: r.id }}
            hash="service-log-stream"
            className={RESOURCE_LINK_CLASS}
          >
            {shownName(r.name, r.id)}
          </Link>
        ),
      };
    }
    case "POSTGRES":
      // A read replica's row opens the replica's own Info, where Render
      // draws its section (w6/m1158).
      return {
        icon: Database,
        label: "common.createTypePostgres",
        link: (
          <Link
            to="/databases/$databaseId/info"
            params={{ databaseId: r.id }}
            hash={DATASTORE_LOG_STREAM_ANCHOR}
            className={RESOURCE_LINK_CLASS}
          >
            {shownName(r.name, r.id)}
          </Link>
        ),
      };
    case "REDIS":
      return {
        icon: KeyRound,
        label: "keyvalue.resourceType",
        link: (
          <Link
            to="/keyvalue/$keyValueId/info"
            params={{ keyValueId: r.id }}
            hash={DATASTORE_LOG_STREAM_ANCHOR}
            className={RESOURCE_LINK_CLASS}
          >
            {shownName(r.name, r.id)}
          </Link>
        ),
      };
    default:
      return null;
  }
}

/** Render's Service cell: the resource's icon and name, linking to it. */
function OverrideResource({ resource }: { resource: LogStreamResourceView }) {
  const { t } = useTranslations();
  const shown = resourceDisplay(resource);
  if (!shown) return <span>{shownName(resource.name, resource.id)}</span>;
  const Icon = shown.icon;
  return (
    <span className="inline-flex max-w-full items-center gap-2">
      <Icon
        role="img"
        aria-label={t(shown.label)}
        className="text-muted-foreground size-4 shrink-0"
      />
      {shown.link}
    </span>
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
