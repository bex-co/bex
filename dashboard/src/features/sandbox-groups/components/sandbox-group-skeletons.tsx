import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import {
  CREATE_INPUT_CLASS,
  CreateFieldSkeleton,
  ProjectSelectsSkeleton,
} from "@/common/components/create-form";
import { History, Pencil, Plus, Trash2 } from "lucide-react";
import {
  ReservedBadge,
  ReservedButton,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { Badge } from "@/common/components/ui/badge";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Label } from "@/common/components/ui/label";
import { Skeleton } from "@/common/components/ui/skeleton";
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
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";

/**
 * Breakpoint-matched skeletons for `/sandbox-groups`,
 * `SandboxGroupCredentialsPanel`, and `CredentialVersionsDialog` (w2/m533 t005);
 * a group's own pages have theirs in
 * `features/sandbox-group-pages/components/group-page-skeletons.tsx` (w1/m658).
 * Kept in a skeleton-only module so route pending components stay out of the
 * lazy page chunks (w3/066).
 */

export function SandboxGroupsListContentSkeleton({
  rows = 3,
}: {
  rows?: number;
}) {
  return (
    <div
      data-skeleton-region="sandbox-groups-list"
      className="space-y-4"
      aria-hidden="true"
    >
      {/* Desktop table preview */}
      <div className="hidden overflow-hidden rounded-lg border md:block">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-[26%]">
                <Skeleton className="h-3.5 w-16" />
              </TableHead>
              <TableHead className="w-[24%]">
                <Skeleton className="h-3.5 w-10" />
              </TableHead>
              <TableHead className="w-[16%]">
                <Skeleton className="h-3.5 w-14" />
              </TableHead>
              <TableHead className="w-[18%]">
                <Skeleton className="h-3.5 w-24" />
              </TableHead>
              <TableHead className="w-[16%] text-right">
                <Skeleton className="ml-auto h-3.5 w-14" />
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {Array.from({ length: rows }).map((_, idx) => (
              <TableRow key={idx}>
                <TableCell className="py-3.5">
                  <div className="flex items-center gap-2">
                    <Skeleton className="h-4 w-32" />
                    {idx === 0 ? <Skeleton className="h-5 w-16 rounded-full" /> : null}
                  </div>
                </TableCell>
                <TableCell className="py-3.5">
                  <Skeleton className="h-4 w-40" />
                </TableCell>
                <TableCell className="py-3.5">
                  <Skeleton className="h-4 w-16" />
                </TableCell>
                <TableCell className="py-3.5">
                  <Skeleton className="h-4 w-12" />
                </TableCell>
                <TableCell className="py-3.5 text-right">
                  <Skeleton className="ml-auto h-8 w-24" />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>

      {/* Narrow-mobile stacked cards preview (< md, 390px) */}
      <div className="space-y-3 md:hidden">
        {Array.from({ length: rows }).map((_, idx) => (
          <Card key={idx} className="gap-3 py-4">
            <CardContent className="space-y-3 px-4">
              <div className="flex items-center justify-between gap-2">
                <Skeleton className="h-4 w-32" />
                <Skeleton className="h-5 w-16 rounded-full" />
              </div>
              <Skeleton className="h-3.5 w-44" />
              <div className="flex items-center justify-between gap-2 pt-1">
                <Skeleton className="h-3.5 w-28" />
                <Skeleton className="h-8 w-24" />
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}

export function SandboxGroupsListRouteSkeleton() {
  const { t } = useTranslations();
  return (
    <DashboardLayout>
      <PageFrame
        pending="sandbox-groups-list"
        header={
          <PageHeader
            title={t("sandboxGroups.pageTitle")}
            description={t("sandboxGroups.pageDescription")}
            actions={<Skeleton className="h-8 w-36 rounded-md" />}
          />
        }
      >
        <SandboxGroupsListContentSkeleton />
      </PageFrame>
    </DashboardLayout>
  );
}

/** The ready table's columns, as SandboxGroupCredentialsPanel heads them. */
const CREDENTIAL_COLUMNS = [
  ["sandboxGroups.credColId", "w-[18%]"],
  ["sandboxGroups.credColDomain", "w-[22%]"],
  ["sandboxGroups.credColInjection", "w-[20%]"],
  ["sandboxGroups.credColRouting", "w-[16%]"],
  ["sandboxGroups.credColEnabled", "w-[10%]"],
  ["sandboxGroups.credColActions", "w-[14%] text-right"],
] as const;

/**
 * The brokered credentials panel while its read is in flight (w2/m533 t005),
 * in the shape the read will draw: `rows` credentials, the count the group's
 * own read carries (`credentialCount`, w1/230), or the empty state when the
 * group has none or the count is not known (a new group always starts with
 * none). Each row reserves a credential's line boxes (an id over its version,
 * a domain, an injection) and, laid out invisibly, the badges of a
 * credential that routes every method and path, so it wraps where theirs do.
 * The controls are the caller's: Add Credential, the switch, Edit and Delete
 * show as the ready panel shows them, all of them while permissions load.
 */
export function SandboxGroupCredentialsPanelSkeleton({
  rows = 0,
}: {
  rows?: number;
}) {
  const { t } = useTranslations();
  const { canManage, canCreate, loading } = useCapabilities();
  const manage = loading || canManage;
  const editRouting = loading || canCreate || canManage;
  const enabled = editRouting ? (
    <Skeleton className="h-5 w-9 shrink-0 rounded-full" />
  ) : (
    <ReservedBadge variant="secondary">
      {t("sandboxGroups.credStatusEnabled")}
    </ReservedBadge>
  );
  const routing = (
    <div className="flex flex-wrap gap-1">
      <ReservedBadge variant="outline" className="text-[11px]">
        {t("sandboxGroups.credAllMethods")}
      </ReservedBadge>
      <ReservedBadge variant="outline" className="text-[11px]">
        {t("sandboxGroups.credAllPaths")}
      </ReservedBadge>
    </div>
  );
  const actions = [
    { icon: History, label: t("sandboxGroups.credVersionsButton") },
    ...(editRouting
      ? [{ icon: Pencil, label: t("sandboxGroups.credEditButton") }]
      : []),
    ...(manage
      ? [{ icon: Trash2, label: t("sandboxGroups.credDeleteButton") }]
      : []),
  ];
  return (
    <Card
      data-skeleton-region="credentials-panel"
      className="gap-4"
      aria-hidden="true"
    >
      {/* The ready header's own title and description, laid out invisibly
          so the description wraps as it will at this width (w1/m658 t009:
          one bar each left the header 18 px short at 1440 and 58 at 390). */}
      <CardHeader className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
        <div className="space-y-1">
          <CardTitle as="div" className="relative w-fit">
            <ReservedText>{t("sandboxGroups.credSectionTitle")}</ReservedText>
          </CardTitle>
          <CardDescription className="relative">
            <ReservedText>
              {t("sandboxGroups.credSectionDescription")}
            </ReservedText>
          </CardDescription>
        </div>
        {manage ? (
          <ReservedButton variant="default" size="sm">
            <Plus aria-hidden="true" />
            {t("sandboxGroups.credAddButton")}
          </ReservedButton>
        ) : null}
      </CardHeader>
      <CardContent className="space-y-4">
        {rows === 0 ? (
          <div
            data-skeleton-region="credentials-empty"
            className="flex flex-col items-center gap-2 rounded-lg border border-dashed py-10 text-center"
          >
            <Skeleton className="size-7 rounded-md" />
            <p className="relative text-sm font-medium">
              <ReservedText>{t("sandboxGroups.credEmptyTitle")}</ReservedText>
            </p>
            <p className="text-muted-foreground relative max-w-md text-xs">
              <ReservedText>
                {manage
                  ? t("sandboxGroups.credEmptyDescriptionAdmin")
                  : t("sandboxGroups.credEmptyDescriptionReadOnly")}
              </ReservedText>
            </p>
            {manage ? (
              <div className="mt-2 flex">
                <ReservedButton variant="outline" size="sm">
                  <Plus aria-hidden="true" />
                  {t("sandboxGroups.credAddButton")}
                </ReservedButton>
              </div>
            ) : null}
          </div>
        ) : (
          <>
            {/* Desktop table preview */}
            <div className="hidden overflow-hidden rounded-lg border md:block">
              <Table>
                <TableHeader>
                  <TableRow>
                    {CREDENTIAL_COLUMNS.map(([key, width]) => (
                      <TableHead key={key} className={width}>
                        <span className="relative">
                          <ReservedText>{t(key)}</ReservedText>
                        </span>
                      </TableHead>
                    ))}
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {Array.from({ length: rows }).map((_, idx) => (
                    <TableRow key={idx}>
                      <TableCell className="py-3.5 align-top">
                        <div className="space-y-0.5">
                          <div className="flex h-5 items-center">
                            <Skeleton className="h-3.5 w-28 max-w-full" />
                          </div>
                          <div className="flex h-4 items-center">
                            <Skeleton className="h-3 w-8" />
                          </div>
                        </div>
                      </TableCell>
                      <TableCell className="py-3.5 align-top">
                        <div className="flex h-4 items-center">
                          <Skeleton className="h-3 w-36 max-w-full" />
                        </div>
                      </TableCell>
                      <TableCell className="py-3.5 align-top">
                        <div className="flex h-4 items-center">
                          <Skeleton className="h-3 w-32 max-w-full" />
                        </div>
                      </TableCell>
                      <TableCell className="py-3.5 align-top">
                        {routing}
                      </TableCell>
                      <TableCell className="py-3.5 align-top">
                        {enabled}
                      </TableCell>
                      <TableCell className="py-3.5 text-right align-top">
                        <div className="flex justify-end gap-1">
                          {actions.map(({ label }) => (
                            <Skeleton
                              key={label}
                              className="size-8 rounded-md"
                            />
                          ))}
                        </div>
                      </TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>

            {/* Narrow-mobile stacked cards preview (< md, 390px) */}
            <div className="space-y-3 md:hidden">
              {Array.from({ length: rows }).map((_, idx) => (
                <div key={idx} className="space-y-3 rounded-lg border p-4">
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0 space-y-0.5">
                      <div className="flex h-5 items-center">
                        <Skeleton className="h-3.5 w-32 max-w-full" />
                      </div>
                      <div className="flex h-4 items-center">
                        <Skeleton className="h-3 w-40 max-w-full" />
                      </div>
                    </div>
                    {enabled}
                  </div>
                  <div className="space-y-1.5 text-xs">
                    <div className="flex h-4 items-center">
                      <Skeleton className="h-3 w-36 max-w-full" />
                    </div>
                    {routing}
                  </div>
                  <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-2.5">
                    <span className="text-muted-foreground relative text-xs">
                      <ReservedText>v1</ReservedText>
                    </span>
                    <div className="flex flex-wrap gap-1.5">
                      {actions.map(({ icon: Icon, label }) => (
                        <ReservedButton key={label} variant="outline" size="sm">
                          <Icon className="size-3.5" aria-hidden="true" />
                          {label}
                        </ReservedButton>
                      ))}
                    </div>
                  </div>
                </div>
              ))}
            </div>
          </>
        )}
      </CardContent>
    </Card>
  );
}

export function CredentialVersionsSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div
      data-skeleton-region="credential-versions-list"
      className="space-y-3"
      aria-hidden="true"
    >
      {Array.from({ length: rows }).map((_, idx) => (
        <div
          key={idx}
          className="flex flex-col gap-2 rounded-lg border p-3 sm:flex-row sm:items-center sm:justify-between"
        >
          <div className="space-y-1.5">
            <div className="flex items-center gap-2">
              <Skeleton className="h-5 w-10 rounded-full" />
              {idx === 0 ? (
                <Skeleton className="h-5 w-16 rounded-full" />
              ) : null}
            </div>
            <Skeleton className="h-3.5 w-44" />
            <Skeleton className="h-3 w-36" />
          </div>
          <Skeleton className="h-8 w-20 shrink-0 rounded-md" />
        </div>
      ))}
    </div>
  );
}

/**
 * Pending frame for Render's New Sandbox Group create page (`/sandbox-group/new`
 * and `/project/<id>/environment/<envId>/sandbox-group/new`, w3/156): the ready
 * page's header, two-column grid (form column + `lg`-only preview card), Name
 * input, Project/Environment selects, and Submit/Cancel buttons. Lives in this
 * skeleton-only module so the page chunk stays lazy (w3/066).
 */
export function NewSandboxGroupPageSkeleton() {
  const { t } = useTranslations();
  return (
    <DashboardLayout>
      <PageFrame
        width="wide"
        pending="sandbox-group-create"
        header={
          <PageHeader
            title={t("sandboxGroups.createTitle")}
            titleAddon={
              <Badge variant="secondary">{t("common.betaBadge")}</Badge>
            }
            description={t("sandboxGroups.createDescription")}
          />
        }
      >
        <div className="grid grid-cols-1 items-start gap-8 lg:grid-cols-[minmax(0,26rem)_minmax(0,1fr)]">
          <div className="@container space-y-6">
            <div className="space-y-2" data-skeleton-region="name">
              <Label className="relative w-fit">
                <ReservedText>{t("sandboxGroups.fieldName")}</ReservedText>
              </Label>
              <Skeleton
                className={cn(CREATE_INPUT_CLASS, "w-full rounded-md")}
              />
            </div>

            <div data-skeleton-region="project">
              <CreateFieldSkeleton
                label={t("environments.assignmentTitle")}
                optional
                description={t("sandboxGroups.projectAssignmentDescription")}
              >
                <ProjectSelectsSkeleton />
              </CreateFieldSkeleton>
            </div>

            <div
              className="flex flex-wrap items-center gap-3 pt-2"
              data-skeleton-region="actions"
            >
              <ReservedButton variant="default">
                {t("sandboxGroups.createSubmit")}
              </ReservedButton>
              <ReservedButton variant="outline">
                {t("sandboxGroups.createCancel")}
              </ReservedButton>
            </div>
          </div>

          <div
            data-skeleton-region="preview"
            className="hidden lg:block"
            aria-hidden="true"
          >
            <Card className="gap-0 overflow-hidden py-0">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b px-5 py-4">
                <div className="flex min-w-0 items-center gap-2">
                  <Skeleton className="h-6 w-36" />
                  <Skeleton className="h-5 w-14 rounded-full" />
                </div>
                <Skeleton className="h-4 w-28" />
              </div>

              <CardContent className="space-y-4 p-5">
                <div className="relative w-fit text-sm font-semibold">
                  <ReservedText>
                    {t("sandboxGroupPages.navSandboxes")}
                  </ReservedText>
                </div>

                <div className="grid grid-cols-3 gap-3">
                  {[
                    "sandboxGroupPages.summaryTotal",
                    "sandboxGroupPages.summaryErrored",
                    "sandboxGroupPages.summaryRunning",
                  ].map((labelKey) => (
                    <Card key={labelKey} className="gap-1 py-3">
                      <CardHeader className="px-3.5 py-0">
                        <CardDescription className="relative w-fit text-xs">
                          <ReservedText>{t(labelKey)}</ReservedText>
                        </CardDescription>
                        <CardTitle
                          as="div"
                          className="text-base font-semibold"
                        >
                          <Skeleton className="h-6 w-10" />
                        </CardTitle>
                      </CardHeader>
                    </Card>
                  ))}
                </div>

                <div className="overflow-hidden rounded-lg border">
                  <Table>
                    <TableHeader>
                      <TableRow>
                        <TableHead>
                          <Skeleton className="h-3.5 w-16" />
                        </TableHead>
                        <TableHead>
                          <Skeleton className="h-3.5 w-14" />
                        </TableHead>
                        <TableHead>
                          <Skeleton className="h-3.5 w-16" />
                        </TableHead>
                        <TableHead>
                          <Skeleton className="h-3.5 w-12" />
                        </TableHead>
                      </TableRow>
                    </TableHeader>
                    <TableBody>
                      {[0, 1, 2].map((idx) => (
                        <TableRow key={idx}>
                          <TableCell className="py-2.5">
                            <Skeleton className="h-4 w-24" />
                          </TableCell>
                          <TableCell className="py-2.5">
                            <Skeleton className="h-5 w-16 rounded-full" />
                          </TableCell>
                          <TableCell className="py-2.5">
                            <Skeleton className="h-4 w-12" />
                          </TableCell>
                          <TableCell className="py-2.5">
                            <Skeleton className="h-4 w-14" />
                          </TableCell>
                        </TableRow>
                      ))}
                    </TableBody>
                  </Table>
                </div>
              </CardContent>
            </Card>
          </div>
        </div>
      </PageFrame>
    </DashboardLayout>
  );
}
