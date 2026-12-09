import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import {
  CREATE_INPUT_CLASS,
  CreateFieldSkeleton,
  ProjectSelectsSkeleton,
} from "@/common/components/create-form";
import {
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

/**
 * Breakpoint-matched skeletons for `/sandbox-groups` (w2/m533 t005) and a
 * credential's version history (w6/m865); a group's own pages have theirs in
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
                    {idx === 0 ? (
                      <Skeleton className="h-5 w-16 rounded-full" />
                    ) : null}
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

/**
 * A credential's version history while it loads (w6/m865): the Versions
 * heading and its sentence, then versions as the sheet draws them, a
 * "Version N" line with its Restore button over its time and fingerprint.
 */
export function CredentialVersionsSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div
      data-skeleton-region="credential-versions-list"
      className="space-y-3"
      aria-hidden="true"
    >
      <Skeleton className="h-5 w-20" />
      <Skeleton className="h-4 w-full" />
      {Array.from({ length: rows }, (_, idx) => (
        <div key={idx} className="space-y-2 border-t pt-4">
          <div className="flex items-center justify-between gap-4">
            <Skeleton className="h-5 w-24" />
            <Skeleton className="h-8 w-32 shrink-0 rounded-md" />
          </div>
          <Skeleton className="h-4 w-44" />
          <Skeleton className="h-4 w-full" />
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
