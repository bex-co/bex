import { Plus } from "lucide-react";
import {
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Skeleton, SkeletonSpan } from "@/common/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { EditableFieldRowPreview } from "@/features/services/components/editable-field-row-preview";
import {
  type SandboxGroupView,
  useLoadedSandboxGroup,
} from "@/features/sandbox-group-pages/lib/group-detail";
import { DetailRowsFrame } from "./drawer-frames";
import { SandboxGroupLimitRow } from "./group-limit-row";

/**
 * The pending frames of a sandbox group's pages (w1/m658), each the ready
 * page's structure at the same breakpoint: the toolbar, the summary, a table
 * at md and up and stacked rows below it. Rows reserve the ready rows' line
 * boxes (a name over its id, a status badge), and static copy is laid out
 * invisibly under a bar, so nothing moves when the data lands (t009 measured
 * the first frames 14 to 30 px short on production). Skeleton-only, so the
 * routes' pending components stay out of the pages' lazy chunks (w3/066).
 */

function TablePreview({
  region,
  columns,
  checkbox = false,
  menu = false,
  twoLine,
  rows = 5,
}: {
  region: string;
  /** The ready table's columns between its checkbox and menu columns. */
  columns: number;
  /** A leading select column, as the Sandboxes table has. */
  checkbox?: boolean;
  /** A trailing column of row menus, as the Sandboxes table has (w3/m749). */
  menu?: boolean;
  /** The first column shows a name over its id, as Sandboxes and Snapshots do. */
  twoLine: boolean;
  rows?: number;
}) {
  return (
    <div data-skeleton-region={region} aria-hidden="true">
      <div className="hidden overflow-hidden rounded-lg border md:block">
        <Table>
          <TableHeader>
            <TableRow>
              {checkbox ? (
                <TableHead className="w-10">
                  <Skeleton className="size-4 rounded-sm" />
                </TableHead>
              ) : null}
              {Array.from({ length: columns }).map((_, i) => (
                <TableHead key={i}>
                  <Skeleton className="h-3.5 w-16" />
                </TableHead>
              ))}
              {menu ? <TableHead className="w-12" /> : null}
            </TableRow>
          </TableHeader>
          <TableBody>
            {Array.from({ length: rows }).map((_, r) => (
              <TableRow key={r}>
                {checkbox ? (
                  <TableCell>
                    <Skeleton className="size-4 rounded-sm" />
                  </TableCell>
                ) : null}
                {Array.from({ length: columns }).map((_, c) => (
                  <TableCell key={c}>
                    {c === 0 ? (
                      <>
                        <div className="flex h-5 items-center">
                          <Skeleton className="h-3.5 w-36" />
                        </div>
                        {twoLine ? (
                          <div className="flex h-4 items-center">
                            <Skeleton className="h-3 w-44" />
                          </div>
                        ) : null}
                      </>
                    ) : c === 1 ? (
                      // The status badge's 22 px box.
                      <Skeleton className="h-[22px] w-16 rounded-md" />
                    ) : (
                      <div className="flex h-5 items-center">
                        <Skeleton className="h-3.5 w-20" />
                      </div>
                    )}
                  </TableCell>
                ))}
                {menu ? (
                  <TableCell>
                    <Skeleton className="size-8 rounded-md" />
                  </TableCell>
                ) : null}
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
      <div className="space-y-2 md:hidden">
        {Array.from({ length: Math.min(rows, 3) }).map((_, r) => (
          <div key={r} className="flex items-start gap-3 rounded-lg border p-3">
            {checkbox ? (
              <Skeleton className="mt-0.5 size-4 shrink-0 rounded-sm" />
            ) : null}
            <div className="min-w-0 flex-1 space-y-1">
              <div className="flex h-[22px] items-center justify-between gap-2">
                <Skeleton className="h-3.5 w-32" />
                <Skeleton className="h-[22px] w-16 rounded-md" />
              </div>
              <div className="flex h-4 items-center">
                <Skeleton className="h-3 w-44" />
              </div>
              {twoLine ? (
                <div className="flex h-4 items-center">
                  <Skeleton className="h-3 w-20" />
                </div>
              ) : null}
            </div>
            {menu ? (
              <Skeleton className="-mt-1 -mr-1 size-8 shrink-0 rounded-md" />
            ) : null}
          </div>
        ))}
      </div>
    </div>
  );
}

function ToolbarSkeleton({
  region,
  range = true,
  actions = false,
}: {
  region: string;
  range?: boolean;
  actions?: boolean;
}) {
  return (
    <div
      data-skeleton-region={region}
      aria-hidden="true"
      className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center"
    >
      <Skeleton className="h-8 w-full rounded-md sm:max-w-xs" />
      {range ? <Skeleton className="h-8 w-full rounded-md sm:w-40" /> : null}
      {actions ? (
        <div className="flex items-center gap-2 sm:ml-auto">
          <Skeleton className="h-8 w-40 rounded-md" />
          <Skeleton className="size-8 rounded-md" />
        </div>
      ) : null}
    </div>
  );
}

export function SandboxesListSkeleton() {
  return (
    <TablePreview region="sandboxes-table" checkbox menu columns={6} twoLine />
  );
}

/** RunSummary's cards and chart, its labels laid out invisibly. */
function RunSummaryFrame() {
  const { t } = useTranslations();
  const cards = [
    t("sandboxGroupPages.summaryTotal"),
    t("sandboxGroupPages.summaryErrored"),
    t("sandboxGroupPages.summaryRunning"),
  ];
  const legend = [
    t("sandboxGroupPages.runsSucceeded"),
    t("sandboxGroupPages.runsErrored"),
  ];
  return (
    <div
      data-skeleton-region="run-summary"
      aria-hidden="true"
      className="space-y-3"
    >
      <div className="grid grid-cols-3 gap-2 sm:gap-4">
        {cards.map((label) => (
          <Card key={label} className="gap-1 py-3">
            <CardHeader className="px-3 py-0 sm:px-4">
              <CardDescription className="truncate">
                <span className="relative">
                  <ReservedText>{label}</ReservedText>
                </span>
              </CardDescription>
              <CardTitle
                as="div"
                className="text-base font-semibold tabular-nums"
              >
                <span className="relative">
                  <ReservedText>—</ReservedText>
                </span>
              </CardTitle>
            </CardHeader>
          </Card>
        ))}
      </div>
      <div className="rounded-lg border p-3">
        <Skeleton className="h-[72px] w-full" />
        <div className="text-muted-foreground mt-2 flex gap-4 text-xs">
          {legend.map((label) => (
            <span
              key={label}
              className="relative inline-flex items-center gap-1"
            >
              <span className="inline-block size-2 rounded-sm" />
              <span className="invisible">{label}</span>
              <SkeletonSpan />
            </span>
          ))}
        </div>
      </div>
    </div>
  );
}

/** The Sandboxes page: toolbar, Total/Errored/Running, the chart, the list. */
export function SandboxesPageSkeleton() {
  return (
    <div className="space-y-6">
      <ToolbarSkeleton region="sandboxes-toolbar" actions />
      <RunSummaryFrame />
      <SandboxesListSkeleton />
    </div>
  );
}

export function SnapshotsListSkeleton() {
  return <TablePreview region="snapshots-table" columns={6} twoLine />;
}

export function SnapshotsPageSkeleton() {
  return (
    <div className="space-y-6">
      <ToolbarSkeleton region="snapshots-toolbar" />
      <SnapshotsListSkeleton />
    </div>
  );
}

export function ImagesListSkeleton() {
  return <TablePreview region="images-table" columns={5} twoLine={false} />;
}

export function ImagesPageSkeleton() {
  return (
    <div className="space-y-6">
      <ToolbarSkeleton region="images-toolbar" range={false} />
      <ImagesListSkeleton />
    </div>
  );
}

/**
 * Settings: General and Delete sandbox group, as Render's (its credentials
 * moved to their own page in w6/m865). The group, when known, sets what
 * differs between groups: Make default (a default group has none) and the
 * delete's help. The layout's provider holds it while the page's chunks
 * load, and the layout hands its cached read to its own frame (w1/230).
 */
export function SandboxGroupSettingsSkeleton({
  group: cached,
}: {
  group?: Pick<SandboxGroupView, "isDefault"> | null;
}) {
  const { t } = useTranslations();
  const group = useLoadedSandboxGroup() ?? cached;
  return (
    <div className="space-y-6" aria-hidden="true">
      <Card data-skeleton-region="group-general" className="gap-3 py-4">
        <CardHeader className="px-4">
          <CardTitle as="div" className="relative w-fit text-base">
            <ReservedText>{t("sandboxGroupPages.general")}</ReservedText>
          </CardTitle>
        </CardHeader>
        <CardContent className="px-4">
          {/* The name's edit-in-place row (w1/m760): its real label and
              help, so they wrap as the ready row's do. */}
          <div className="border-b pb-3">
            <EditableFieldRowPreview
              label={t("sandboxGroups.fieldName")}
              hint={t("sandboxGroupPages.nameHelp")}
            />
          </div>
          {/* The limit's read-only row (w1/229), itself with no value. */}
          <div className="border-b py-3">
            <SandboxGroupLimitRow />
          </div>
          <DetailRowsFrame
            rows={[
              { label: "common.dataCenterLabel" },
              // Its value carries Make default, a 32 px button, unless the
              // group is known to be the default already.
              {
                label: "sandboxGroups.fieldDefault",
                tall: !group?.isDefault,
              },
            ]}
          />
        </CardContent>
      </Card>
      <Card
        data-skeleton-region="danger-zone"
        className="border-destructive/40 gap-3 py-4"
      >
        <CardHeader className="px-4">
          <CardTitle as="div" className="relative w-fit text-base">
            <ReservedText>{t("sandboxGroupPages.deleteGroup")}</ReservedText>
          </CardTitle>
        </CardHeader>
        <CardContent className="space-y-3 px-4">
          <p className="text-muted-foreground relative text-sm">
            <ReservedText>
              {group?.isDefault
                ? t("sandboxGroupPages.deleteGroupDefault")
                : t("sandboxGroupPages.deleteGroupHelp")}
            </ReservedText>
          </p>
          <ReservedButton variant="destructive" size="sm">
            {t("sandboxGroupPages.deleteGroup")}
          </ReservedButton>
        </CardContent>
      </Card>
    </div>
  );
}

/**
 * Render's sentence under the Credentials page's heading (w6/m865); the
 * pending frame lays it out invisibly so it wraps where the page's will.
 */
export function CredentialsDescription({
  pending = false,
}: {
  pending?: boolean;
}) {
  const { t } = useTranslations();
  const text = t("sandboxGroups.credPageDescription");
  return (
    <p
      data-skeleton-region="credentials-description"
      className="text-muted-foreground relative text-sm"
    >
      {pending ? <ReservedText>{text}</ReservedText> : text}
    </p>
  );
}

/**
 * The Credentials page's Rules row while it loads: the heading, Manage
 * secrets and, for a caller who may add rules (or while that is not known
 * yet), Add rule.
 */
export function CredentialsToolbarFrame() {
  const { t } = useTranslations();
  const { canManage, loading } = useCapabilities();
  return (
    <div
      data-skeleton-region="credentials-toolbar"
      aria-hidden="true"
      className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3"
    >
      <h3 className="relative text-base font-semibold">
        <ReservedText>{t("sandboxGroups.credRules")}</ReservedText>
      </h3>
      <div className="flex flex-wrap items-center gap-2">
        <ReservedButton variant="outline" size="sm">
          {t("sandboxGroups.credManageSecrets")}
        </ReservedButton>
        {loading || canManage ? (
          <ReservedButton variant="default" size="sm">
            <Plus aria-hidden="true" />
            {t("sandboxGroups.credAddRule")}
          </ReservedButton>
        ) : null}
      </div>
    </div>
  );
}

/**
 * The rules list while it loads, in the shape the read will draw (w6/m865):
 * `rows` rules, the count the group's own read carries (`credentialCount`,
 * w1/230), each a provider tile, the id, the host over its methods and paths
 * and the row's menu; or, for a group with none, the empty card with its own
 * copy laid out invisibly.
 */
export function CredentialRulesSkeleton({ rows = 0 }: { rows?: number }) {
  const { t } = useTranslations();
  const { canManage, loading } = useCapabilities();
  if (rows === 0) {
    return (
      <div
        data-skeleton-region="credentials-list"
        aria-hidden="true"
        className="rounded-lg border py-10 text-center"
      >
        <p className="relative text-sm font-semibold">
          <ReservedText>{t("sandboxGroups.credEmptyTitle")}</ReservedText>
        </p>
        <p className="text-muted-foreground relative mt-1 text-xs">
          <ReservedText>
            {loading || canManage
              ? t("sandboxGroups.credEmptyAdmin")
              : t("sandboxGroups.credEmptyReadOnly")}
          </ReservedText>
        </p>
      </div>
    );
  }
  return (
    <ul
      data-skeleton-region="credentials-list"
      aria-hidden="true"
      className="divide-y rounded-lg border"
    >
      {Array.from({ length: rows }, (_, idx) => (
        <li key={idx} className="flex items-center gap-1 px-2 py-1">
          <div className="flex min-w-0 flex-1 items-center gap-3 px-2 py-2">
            <Skeleton className="size-8 shrink-0 rounded-md" />
            <span className="grid min-w-0 flex-1 items-center gap-x-4 gap-y-1 md:grid-cols-[minmax(0,2fr)_minmax(0,3fr)]">
              <span className="flex h-5 items-center">
                <Skeleton className="h-3.5 w-28 max-w-full" />
              </span>
              <span className="min-w-0">
                <span className="flex h-5 items-center">
                  <Skeleton className="h-3.5 w-36 max-w-full" />
                </span>
                <span className="flex h-4 items-center">
                  <Skeleton className="h-3 w-44 max-w-full" />
                </span>
              </span>
            </span>
          </div>
          <Skeleton className="size-8 shrink-0 rounded-md" />
        </li>
      ))}
    </ul>
  );
}

/**
 * The Credentials page (w6/m865): Render's sentence, the Rules row and the
 * rules the group's own read counts. The layout's provider holds the group
 * while the page's chunks load, and the layout hands its cached read to its
 * own frame (w1/230).
 */
export function SandboxGroupCredentialsPageSkeleton({
  group: cached,
}: {
  group?: Pick<SandboxGroupView, "credentialCount"> | null;
}) {
  const group = useLoadedSandboxGroup() ?? cached;
  return (
    <div className="space-y-4" aria-hidden="true">
      <CredentialsDescription pending />
      <CredentialsToolbarFrame />
      <CredentialRulesSkeleton rows={group?.credentialCount ?? 0} />
    </div>
  );
}
