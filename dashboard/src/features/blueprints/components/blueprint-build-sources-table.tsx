import { useState } from "react";
import { Link } from "@tanstack/react-router";
import {
  Ban,
  CheckCircle2,
  ChevronDown,
  ChevronRight,
  Clock,
  FolderKanban,
  FolderMinus,
  Loader2,
  Package,
  Unlink,
  XCircle,
} from "lucide-react";
import { RelativeAge } from "@/common/components/relative-time";
import { Badge } from "@/common/components/ui/badge";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";
import { cn } from "@/common/lib/utils/utils";
import { formatRepoLabel } from "@/features/services/lib/repo";
import {
  buildStatusLabelKey,
  buildStatusVariant,
  isActiveBuildStatus,
} from "@/features/build-sources/lib/build-status";
import type {
  BuildSourceLatestBuildView,
  BuildSourceView,
} from "@/features/build-sources/types";
import type { BuildSourceGroup } from "@/features/blueprints/lib/build-source-groups";

/**
 * A Blueprint's build sources in Render's Build Sources table (w3/m680, w3/142):
 * Build Source Name (linked to its page and marked Unlinked while no service
 * builds from it), Latest build (the latest build's status icon and id linking
 * its page), Source, and Updated (that build's creation time), grouped under
 * collapsible project rows.
 */
export function BlueprintBuildSourcesTable({
  groups,
}: {
  groups: readonly BuildSourceGroup[];
}) {
  const { t } = useTranslations();
  const [collapsed, setCollapsed] = useState<ReadonlySet<string>>(
    () => new Set(),
  );
  const toggleGroup = (key: string) => {
    setCollapsed((prev) => {
      const next = new Set(prev);
      if (next.has(key)) next.delete(key);
      else next.add(key);
      return next;
    });
  };
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("blueprints.colBuildSourceName")}</TableHead>
          <TableHead>{t("blueprints.colBuildSourceLatestBuild")}</TableHead>
          <TableHead className="hidden md:table-cell">
            {t("buildSources.colSource")}
          </TableHead>
          <TableHead className="hidden sm:table-cell">
            {t("buildSources.colUpdated")}
          </TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {groups.map((group) => {
          const key = group.project?.id ?? "";
          return (
            <BuildSourceGroupRows
              key={key}
              group={group}
              expanded={!collapsed.has(key)}
              onToggle={() => toggleGroup(key)}
            />
          );
        })}
      </TableBody>
    </Table>
  );
}

function BuildSourceGroupRows({
  group,
  expanded,
  onToggle,
}: {
  group: BuildSourceGroup;
  expanded: boolean;
  onToggle: () => void;
}) {
  const { t } = useTranslations();
  const GroupIcon = group.project ? FolderKanban : FolderMinus;
  const Chevron = expanded ? ChevronDown : ChevronRight;
  return (
    <>
      <TableRow className="hover:bg-transparent">
        <TableCell colSpan={4}>
          <button
            type="button"
            aria-expanded={expanded}
            onClick={onToggle}
            className="flex h-5 w-full items-center gap-2 text-left font-medium hover:text-foreground focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-ring"
          >
            <Chevron
              aria-hidden="true"
              className="size-4 shrink-0 text-muted-foreground"
            />
            <GroupIcon
              aria-hidden="true"
              className="size-4 shrink-0 text-muted-foreground"
            />
            <span className="truncate">
              {group.project?.name ?? t("blueprints.buildSourcesUngrouped")}
            </span>
          </button>
        </TableCell>
      </TableRow>
      {expanded
        ? group.sources.map((source) => (
            <TableRow key={source.id}>
              <TableCell className="pl-8">
                {/* min-h-[22px]: the Unlinked badge's height, so every row is as
                    tall as its pending frame's. */}
                <span className="flex min-h-[22px] min-w-0 items-center gap-2">
                  <Package
                    aria-hidden="true"
                    className="size-4 shrink-0 text-muted-foreground"
                  />
                  <Link
                    to="/build-sources/$buildSourceId"
                    params={{ buildSourceId: source.id }}
                    className="max-w-32 truncate font-medium hover:underline sm:max-w-56"
                  >
                    {source.name}
                  </Link>
                  {source.serviceLinks.length === 0 ? (
                    <Badge variant="outline" className="shrink-0 gap-1">
                      <Unlink aria-hidden="true" />
                      {t("blueprints.buildSourceUnlinked")}
                    </Badge>
                  ) : null}
                </span>
              </TableCell>
              <TableCell>
                <LatestBuildCell
                  buildSourceId={source.id}
                  latestBuild={source.latestBuild}
                />
              </TableCell>
              <TableCell className="hidden text-muted-foreground md:table-cell">
                <BuildSourceOrigin source={source} />
              </TableCell>
              <TableCell className="hidden tabular-nums text-muted-foreground sm:table-cell">
                <RelativeAge
                  value={source.latestBuild?.createdAt ?? null}
                  fallback="—"
                />
              </TableCell>
            </TableRow>
          ))
        : null}
    </>
  );
}

function LatestBuildCell({
  buildSourceId,
  latestBuild,
}: {
  buildSourceId: string;
  latestBuild: BuildSourceLatestBuildView | null;
}) {
  const { t } = useTranslations();
  if (!latestBuild) {
    return (
      <span className="inline-flex min-h-[22px] items-center text-muted-foreground">
        —
      </span>
    );
  }
  const statusLabel = t(
    buildStatusLabelKey(latestBuild.status) as Parameters<typeof t>[0],
  );
  return (
    <Link
      to="/build-sources/$buildSourceId/builds/$buildId"
      params={{ buildSourceId, buildId: latestBuild.id }}
      title={statusLabel}
      className="inline-flex min-h-[22px] max-w-44 items-center gap-1.5 font-mono text-xs hover:underline sm:max-w-none"
    >
      <BuildStatusIcon status={latestBuild.status} />
      <span className="sr-only">{statusLabel}</span>
      <span className="truncate">{latestBuild.id}</span>
    </Link>
  );
}

function BuildStatusIcon({ status }: { status: string }) {
  if (status === "created" || status === "queued") {
    return (
      <Clock
        aria-hidden="true"
        className="size-4 shrink-0 text-muted-foreground"
      />
    );
  }
  if (isActiveBuildStatus(status)) {
    return (
      <Loader2
        aria-hidden="true"
        className="size-4 shrink-0 animate-spin text-muted-foreground motion-reduce:animate-none"
      />
    );
  }
  const variant = buildStatusVariant(status);
  if (variant === "success") {
    return (
      <CheckCircle2
        aria-hidden="true"
        className="size-4 shrink-0 text-emerald-600 dark:text-emerald-400"
      />
    );
  }
  if (variant === "destructive") {
    return (
      <XCircle
        aria-hidden="true"
        className="size-4 shrink-0 text-destructive"
      />
    );
  }
  if (status === "canceled") {
    return (
      <Ban
        aria-hidden="true"
        className="size-4 shrink-0 text-muted-foreground"
      />
    );
  }
  return (
    <Clock
      aria-hidden="true"
      className="size-4 shrink-0 text-muted-foreground"
    />
  );
}

const ORIGIN_CLASS = "block max-w-40 truncate sm:max-w-md";

/** Where a build source builds from: its repository and branch, or its image. */
function BuildSourceOrigin({ source }: { source: BuildSourceView }) {
  if (source.git) {
    return (
      <span className={ORIGIN_CLASS} title={source.git.repoUrl}>
        {formatRepoLabel(source.git.repoUrl)}
        {source.git.branch ? ` · ${source.git.branch}` : ""}
      </span>
    );
  }
  return (
    <span
      className={cn(ORIGIN_CLASS, "font-mono text-xs")}
      title={source.image?.imageUrl}
    >
      {source.image?.imageUrl ?? "—"}
    </span>
  );
}
