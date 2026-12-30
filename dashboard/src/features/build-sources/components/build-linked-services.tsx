import { useMemo, useRef, useState, type ReactNode } from "react";
import { Link } from "@tanstack/react-router";
import { SearchX, Server } from "lucide-react";
import { shownName } from "@/common/lib/utils/shown-name";
import { InstantTooltip } from "@/common/components/instant-tooltip";
import { PanelCenteredState } from "@/common/components/panel-states";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import {
  Table,
  TableBody,
  TableCell,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useNow } from "@/common/hooks/use-now";
import { useTranslations } from "@/common/hooks/use-translations";
import { formatTimeAgo } from "@/common/lib/format";
import { SortableTableHead } from "@/features/projects/components/sortable-table-head";
import {
  nextSortState,
  type SortState,
} from "@/features/projects/lib/resource-sort";
import {
  SERVICE_TYPE_ICON,
  deriveServiceType,
} from "@/features/services/lib/service-type";
import {
  DEFAULT_LINKED_DEPLOY_SORT,
  filterLinkedDeploys,
  linkedDeployTriggerLabel,
  sortLinkedDeploys,
  type LinkedDeployRow,
  type LinkedDeploySortKey,
} from "@/features/build-sources/lib/linked-deploys";
import type { BuildDeployRefView } from "@/features/build-sources/types";

/**
 * Render's Linked Services tab in a Build Source build's drawer (w2/091, its
 * ArtifactDrawer chunk): every deploy that ships the build, the newest first,
 * with its service, what triggered it and when, and a search over the
 * services and triggers. The service links to its page; Render's rows link
 * nowhere else. bex's build is a page with sections, so the tab is a section.
 * `children` follows the table: the services a trigger skipped.
 */
export function BuildLinkedServices({
  deploys,
  serviceNames,
  children,
}: {
  deploys: BuildDeployRefView[];
  /** Names for a deploy whose read carried none (an older server's). */
  serviceNames: ReadonlyMap<string, string>;
  children?: ReactNode;
}) {
  const { t } = useTranslations();
  const rows = useMemo(
    () =>
      deploys.map((deploy) => ({
        ...deploy,
        name: shownName(
          deploy.serviceName ?? serviceNames.get(deploy.serviceId),
          deploy.serviceId,
        ),
        trigger: linkedDeployTriggerLabel(deploy, t),
      })),
    [deploys, serviceNames, t],
  );

  return (
    <Card data-region="build-linked-services" className="gap-3 py-4">
      <CardHeader className="px-4 py-0">
        <CardTitle as="h3" className="text-sm font-medium">
          {t("buildSources.linkedTitle")}
        </CardTitle>
      </CardHeader>
      <CardContent className="space-y-3 px-4">
        {rows.length > 0 ? (
          <LinkedDeploysTable rows={rows} />
        ) : (
          <PanelCenteredState
            icon={<Server aria-hidden="true" />}
            title={t("buildSources.linkedEmptyTitle")}
            body={t("buildSources.linkedEmptyBody")}
          />
        )}
        {children}
      </CardContent>
    </Card>
  );
}

const COLUMNS: {
  key: "serviceName" | "trigger" | "deployedAt";
  label:
    | "buildSources.linkedColService"
    | "buildSources.linkedColTrigger"
    | "buildSources.linkedColDeployed";
  sortKey?: LinkedDeploySortKey;
  width?: string;
}[] = [
  {
    key: "serviceName",
    label: "buildSources.linkedColService",
    sortKey: "serviceName",
  },
  {
    key: "trigger",
    label: "buildSources.linkedColTrigger",
    width: "w-28 sm:w-40",
  },
  {
    key: "deployedAt",
    label: "buildSources.linkedColDeployed",
    sortKey: "deployedAt",
    width: "w-28 sm:w-32",
  },
];

function LinkedDeploysTable({ rows }: { rows: LinkedDeployRow[] }) {
  const { t, i18n } = useTranslations();
  const now = useNow();
  const justNow = t("common.justNow");
  const [search, setSearch] = useState("");
  const box = useRef<HTMLInputElement>(null);
  const [sort, setSort] = useState<SortState<LinkedDeploySortKey>>(
    DEFAULT_LINKED_DEPLOY_SORT,
  );
  const shown = useMemo(
    () => sortLinkedDeploys(filterLinkedDeploys(rows, search), sort),
    [rows, search, sort],
  );

  return (
    <div className="flex flex-col gap-4">
      <Input
        ref={box}
        type="search"
        aria-label={t("buildSources.linkedSearchPlaceholder")}
        placeholder={t("buildSources.linkedSearchPlaceholder")}
        value={search}
        onChange={(event) => setSearch(event.target.value)}
        autoComplete="off"
        spellCheck={false}
      />
      {shown.length > 0 ? (
        <Table className="table-fixed">
          <colgroup>
            {COLUMNS.map(({ key, width }) => (
              <col key={key} className={width} />
            ))}
          </colgroup>
          <TableHeader>
            <TableRow>
              {COLUMNS.map(({ key, label, sortKey }) => (
                <SortableTableHead
                  key={key}
                  label={t(label)}
                  sortDirection={
                    sortKey && sort.key === sortKey ? sort.direction : null
                  }
                  onSort={
                    sortKey
                      ? () =>
                          setSort((current) => nextSortState(current, sortKey))
                      : undefined
                  }
                  className="whitespace-nowrap"
                />
              ))}
            </TableRow>
          </TableHeader>
          <TableBody>
            {shown.map((row) => {
              const Icon =
                SERVICE_TYPE_ICON[deriveServiceType(row.serviceType ?? "")];
              const ago = formatTimeAgo(row.createdAt, {
                now,
                language: i18n.language,
                justNow,
              });
              return (
                <TableRow key={row.deployId}>
                  <TableCell className="py-3">
                    <span className="flex min-w-0 items-center gap-2">
                      <Icon
                        aria-hidden="true"
                        className="text-muted-foreground size-4 shrink-0"
                      />
                      <Link
                        to="/services/$serviceId"
                        params={{ serviceId: row.serviceId }}
                        className="truncate font-medium hover:underline"
                        title={row.name}
                      >
                        {row.name}
                      </Link>
                    </span>
                  </TableCell>
                  <TableCell className="text-muted-foreground py-3">
                    <span className="block truncate" title={row.trigger}>
                      {row.trigger}
                    </span>
                  </TableCell>
                  <TableCell className="text-muted-foreground py-3 whitespace-nowrap">
                    {row.createdAt && ago ? (
                      <InstantTooltip
                        value={row.createdAt}
                        className="no-underline hover:underline"
                      >
                        {ago}
                      </InstantTooltip>
                    ) : (
                      "—"
                    )}
                  </TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      ) : (
        <PanelCenteredState
          icon={<SearchX aria-hidden="true" />}
          title={t("services.cronRunsNoMatchTitle")}
          body={t("services.cronRunsNoMatchBody")}
          action={
            <Button
              type="button"
              variant="outline"
              size="sm"
              onClick={() => {
                setSearch("");
                box.current?.focus();
              }}
            >
              {t("services.cronRunsResetSearch")}
            </Button>
          }
        />
      )}
    </div>
  );
}
