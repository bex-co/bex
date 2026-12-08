import { DashboardLayout } from "@/common/components/dashboard-layout";
import { PageFrame, PageHeader } from "@/common/components/page-frame";
import {
  CreateActionBarSkeleton,
  CreateAdvancedSkeleton,
  CreateFieldSkeleton,
  CreateForm,
} from "@/common/components/create-form";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Skeleton } from "@/common/components/ui/skeleton";
import {
  ReservedBadge,
  ReservedText,
} from "@/common/components/reserved-skeleton";
import { cn } from "@/common/lib/utils/utils";
import {
  ENV_CARD_DESCRIPTION_CLASS,
  ENV_CARD_HEADER_CLASS,
  EnvironmentCardsSkeleton,
} from "@/features/services/components/env-rows-skeleton";
import { useCachedEnvironmentFrame } from "@/features/services/hooks/use-cached-environment-frame";
import {
  SECRET_FILES_DESCRIPTION,
  SERVICE_TYPE_LABEL,
  deriveServiceType,
} from "@/features/services/lib/service-type";
import { SourcePickerFrame } from "@/features/services/components/source-picker-frame";
import type { SourceTab } from "@/features/services/components/service-source-picker";
import { regionLabel } from "@/common/lib/region-label";
import { useCachedLinkableServices } from "@/features/build-sources/hooks/use-cached-linkable-services";
import { EnvGroupsListSkeleton } from "@/features/services/components/env-groups-skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/common/components/ui/table";
import { useTranslations } from "@/common/hooks/use-translations";

/**
 * Breakpoint-matched skeletons for `/build-sources` and `/build-sources/new`
 * (w2/m613). Kept in a skeleton-only module so route pending components stay
 * out of the lazy page chunks (w3/066, `route-pending-chunk.test.ts`).
 */

export function BuildSourcesListContentSkeleton({
  rows = 3,
}: {
  rows?: number;
}) {
  return (
    <div className="space-y-4" aria-hidden="true">
      {/* Search + source-kind filter toolbar */}
      <div
        data-skeleton-region="filters"
        className="flex flex-col gap-3 sm:flex-row sm:items-center sm:justify-between"
      >
        <Skeleton className="h-11 w-full rounded-md sm:h-9 sm:max-w-md" />
        <div className="flex flex-wrap items-center gap-1.5">
          <Skeleton className="h-9 w-14 rounded-md" />
          <Skeleton className="h-9 w-14 rounded-md" />
          <Skeleton className="h-9 w-28 rounded-md" />
        </div>
      </div>

      <div data-skeleton-region="build-sources-list" className="space-y-4">
        {/* Desktop table preview (md+) */}
        <div className="hidden overflow-hidden rounded-lg border md:block">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead className="w-[22%]">
                  <Skeleton className="h-3.5 w-14" />
                </TableHead>
                <TableHead className="w-[28%]">
                  <Skeleton className="h-3.5 w-16" />
                </TableHead>
                <TableHead className="w-[13%]">
                  <Skeleton className="h-3.5 w-14" />
                </TableHead>
                <TableHead className="w-[13%]">
                  <Skeleton className="h-3.5 w-20" />
                </TableHead>
                <TableHead className="w-[12%]">
                  <Skeleton className="h-3.5 w-14" />
                </TableHead>
                <TableHead className="w-[12%] text-right">
                  <Skeleton className="ml-auto h-3.5 w-16" />
                </TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {Array.from({ length: rows }).map((_, idx) => (
                <TableRow key={idx}>
                  <TableCell className="py-3.5">
                    <div className="space-y-1.5">
                      <Skeleton className="h-4 w-32" />
                      <Skeleton className="h-3 w-36" />
                    </div>
                  </TableCell>
                  <TableCell className="py-3.5">
                    <div className="space-y-1.5">
                      <div className="flex items-center gap-1.5">
                        <Skeleton className="h-5 w-12 rounded-full" />
                        <Skeleton className="h-5 w-14 rounded-full" />
                      </div>
                      <Skeleton className="h-3.5 w-44" />
                    </div>
                  </TableCell>
                  <TableCell className="py-3.5">
                    <Skeleton className="h-4 w-20" />
                  </TableCell>
                  <TableCell className="py-3.5">
                    <Skeleton className="h-4 w-16" />
                  </TableCell>
                  <TableCell className="py-3.5">
                    <Skeleton className="h-5 w-20 rounded-full" />
                  </TableCell>
                  <TableCell className="py-3.5 text-right">
                    <Skeleton className="ml-auto h-4 w-20" />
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
                <div className="flex items-start justify-between gap-2">
                  <div className="min-w-0 space-y-1">
                    <Skeleton className="h-4 w-36" />
                    <Skeleton className="h-3 w-40" />
                  </div>
                  <Skeleton className="h-5 w-14 shrink-0 rounded-full" />
                </div>
                <Skeleton className="h-3.5 w-48" />
                <div className="flex flex-wrap items-center justify-between gap-2 border-t pt-2.5">
                  <Skeleton className="h-3.5 w-32" />
                  <Skeleton className="h-3.5 w-20" />
                </div>
              </CardContent>
            </Card>
          ))}
        </div>
      </div>
    </div>
  );
}

export function BuildSourcesListRouteSkeleton() {
  const { t } = useTranslations();
  return (
    <DashboardLayout>
      <PageFrame
        pending="build-sources-list"
        header={
          <PageHeader
            title={t("buildSources.pageTitle")}
            description={t("buildSources.pageDescription")}
            actions={<Skeleton className="h-9 w-36 rounded-md" />}
          />
        }
      >
        <BuildSourcesListContentSkeleton />
      </PageFrame>
    </DashboardLayout>
  );
}

/** The New Build Source form's tabs: no Build Source tab of its own. */
const CREATE_BUILD_SOURCE_TABS: readonly SourceTab[] = [
  "github",
  "git",
  "image",
];

/**
 * New Build Source before it can draw its form: while the route loads, and
 * on a direct load until the workspace's capabilities are read, which the
 * server never has (w1/247). Each row lays the form's own label and sentence
 * out inkless, so it wraps where the form's does in every language and at
 * every width, and the source picker draws what the cached Git connection
 * says, as the service and Blueprint frames do (w1/189).
 */
export function CreateBuildSourceRouteSkeleton() {
  const { t } = useTranslations();
  return (
    <DashboardLayout>
      <PageFrame
        width="standard"
        pending="build-source-create"
        header={
          <PageHeader
            leading={<Skeleton className="size-9 rounded-md" />}
            title={t("buildSources.createTitle")}
            description={t("buildSources.createDescription")}
          />
        }
        footer={
          <CreateActionBarSkeleton
            submitLabel={t("buildSources.createSubmit")}
            cancelLabel={t("common.cancel")}
            blocked={t("buildSources.createBlockedSource")}
          />
        }
      >
        <CreateForm>
          <div data-skeleton-region="source-picker">
            <CreateFieldSkeleton
              label={t("buildSources.fieldSource")}
              description={t("buildSources.fieldSourceDescription")}
              required
            >
              <SourcePickerFrame tabs={CREATE_BUILD_SOURCE_TABS} />
            </CreateFieldSkeleton>
          </div>

          <div data-skeleton-region="details" className="space-y-8">
            <CreateFieldSkeleton
              label={t("buildSources.fieldName")}
              description={t("buildSources.fieldNameDescription")}
              required
            />
            <CreateFieldSkeleton
              label={t("buildSources.fieldProject")}
              description={t("buildSources.fieldProjectDescription")}
              optional
            />
          </div>

          <div data-skeleton-region="build-settings" className="space-y-8">
            <CreateFieldSkeleton
              label={t("buildSources.fieldRuntime")}
              description={t("buildSources.fieldRuntimeDescription")}
            />
            <CreateFieldSkeleton
              label={t("buildSources.fieldBranch")}
              description={t("buildSources.fieldBranchDescription")}
              optional
            />
            <CreateFieldSkeleton
              label={t("buildSources.fieldRegion")}
              description={t("buildSources.fieldRegionDescription")}
              optional
            />
            <CreateFieldSkeleton
              label={t("services.createFieldBuildCommand")}
              description={t("services.createFieldBuildCommandDescription")}
              optional
            />
            <CreateFieldSkeleton
              label={t("services.createFieldRootDir")}
              description={t("services.createFieldRootDirHint")}
              optional
            />
            <CreateAdvancedSkeleton />
          </div>

          <div data-skeleton-region="link-services">
            <LinkServicesCardSkeleton />
          </div>
        </CreateForm>
      </PageFrame>
    </DashboardLayout>
  );
}

/**
 * The Link Services card, pending: its title and sentence in this language,
 * then the workspace's linkable services when an earlier read left them in
 * the cache (the route's loader reads them), each row with its own name and
 * badges, or the sentence the form draws without them.
 */
function LinkServicesCardSkeleton() {
  const { t } = useTranslations();
  const services = useCachedLinkableServices() ?? [];
  return (
    <div className="space-y-4 rounded-lg border p-4 sm:p-6">
      <div className="space-y-1">
        <p className="relative w-fit max-w-full text-base font-semibold">
          <ReservedText>{t("buildSources.linkServicesTitle")}</ReservedText>
        </p>
        <p className="relative max-w-prose text-sm">
          <ReservedText>
            {t("buildSources.linkServicesDescription")}
          </ReservedText>
        </p>
      </div>
      {services.length === 0 ? (
        <p className="relative w-fit max-w-full text-sm">
          <ReservedText>{t("buildSources.linkServicesEmpty")}</ReservedText>
        </p>
      ) : (
        <div className="space-y-2">
          {services.map((service) => (
            <div
              key={service.id}
              className="flex items-center gap-3 rounded-md border px-3 py-2.5"
            >
              <Skeleton className="size-4 shrink-0 rounded-[4px]" />
              <span className="flex min-w-0 flex-1 flex-wrap items-center justify-between gap-2 text-sm leading-none">
                <span className="relative truncate font-medium">
                  <ReservedText>{service.name}</ReservedText>
                </span>
                <span className="flex shrink-0 items-center gap-1.5">
                  <ReservedBadge variant="outline">
                    {t(SERVICE_TYPE_LABEL[deriveServiceType(service.type)])}
                  </ReservedBadge>
                  {service.region ? (
                    <ReservedBadge variant="secondary">
                      {regionLabel(service.region, t)}
                    </ReservedBadge>
                  ) : null}
                </span>
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

export function BuildSourceBuildsTabSkeleton({ rows = 3 }: { rows?: number }) {
  return (
    <div data-skeleton-region="builds-list" className="space-y-4" aria-hidden="true">
      {/* Desktop builds table (md+) */}
      <div className="hidden overflow-hidden rounded-lg border md:block">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead className="w-[24%]">
                <Skeleton className="h-3.5 w-16" />
              </TableHead>
              <TableHead className="w-[16%]">
                <Skeleton className="h-3.5 w-14" />
              </TableHead>
              <TableHead className="w-[24%]">
                <Skeleton className="h-3.5 w-24" />
              </TableHead>
              <TableHead className="w-[12%]">
                <Skeleton className="h-3.5 w-16" />
              </TableHead>
              <TableHead className="w-[12%]">
                <Skeleton className="h-3.5 w-14" />
              </TableHead>
              <TableHead className="w-[12%] text-right">
                <Skeleton className="ml-auto h-3.5 w-16" />
              </TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {Array.from({ length: rows }).map((_, idx) => (
              <TableRow key={idx}>
                <TableCell className="py-3.5">
                  <Skeleton className="h-4 w-36" />
                </TableCell>
                <TableCell className="py-3.5">
                  <Skeleton className="h-5 w-20 rounded-full" />
                </TableCell>
                <TableCell className="py-3.5">
                  <Skeleton className="h-4 w-32" />
                </TableCell>
                <TableCell className="py-3.5">
                  <Skeleton className="h-4 w-12" />
                </TableCell>
                <TableCell className="py-3.5">
                  <Skeleton className="h-5 w-16 rounded-full" />
                </TableCell>
                <TableCell className="py-3.5 text-right">
                  <Skeleton className="ml-auto h-4 w-20" />
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>

      {/* Narrow-mobile stacked cards (< md, 390px) */}
      <div className="space-y-3 md:hidden">
        {Array.from({ length: rows }).map((_, idx) => (
          <Card key={idx} className="gap-2 py-4">
            <CardContent className="space-y-2.5 px-4">
              <div className="flex items-center justify-between gap-2">
                <Skeleton className="h-4 w-36" />
                <Skeleton className="h-5 w-20 rounded-full" />
              </div>
              <Skeleton className="h-3.5 w-44" />
              <div className="flex items-center justify-between gap-2 border-t pt-2">
                <Skeleton className="h-3.5 w-24" />
                <Skeleton className="h-3.5 w-20" />
              </div>
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}

export function BuildSourceDetailRouteSkeleton() {
  return (
    <DashboardLayout>
      <PageFrame
        pending="build-source-detail"
        header={
          <div className="space-y-4" aria-hidden="true">
            <div className="flex flex-col gap-3 sm:flex-row sm:items-start sm:justify-between">
              <div className="flex min-w-0 items-start gap-2.5">
                <Skeleton className="mt-0.5 size-8 shrink-0 rounded-md" />
                <div className="min-w-0 space-y-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <Skeleton className="h-7 w-44" />
                    <Skeleton className="h-5 w-14 rounded-full" />
                    <Skeleton className="h-5 w-16 rounded-full" />
                  </div>
                  <div className="flex flex-wrap items-center gap-3">
                    <Skeleton className="h-3.5 w-48" />
                    <Skeleton className="h-3.5 w-36" />
                  </div>
                </div>
              </div>
              <Skeleton className="h-9 w-32 shrink-0 rounded-md" />
            </div>

            <div
              data-skeleton-region="detail-tabs"
              className="flex gap-5 border-b pb-2.5"
            >
              <Skeleton className="h-4 w-14" />
              <Skeleton className="h-4 w-20" />
              <Skeleton className="h-4 w-24" />
              <Skeleton className="h-4 w-16" />
            </div>
          </div>
        }
      >
        <BuildSourceBuildsTabSkeleton />
      </PageFrame>
    </DashboardLayout>
  );
}

export function BuildDetailRouteSkeleton() {
  return (
    <div className="space-y-6" aria-hidden="true">
      <div data-skeleton-region="build-header" className="space-y-4">
        <Skeleton className="h-4 w-28" />
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div className="space-y-1.5">
            <Skeleton className="h-6 w-52" />
            <Skeleton className="h-4 w-36" />
          </div>
          <Skeleton className="h-6 w-24 rounded-full" />
        </div>
        <div className="grid grid-cols-1 gap-3 rounded-lg border p-4 sm:grid-cols-2 lg:grid-cols-4">
          {[0, 1, 2, 3].map((idx) => (
            <div key={idx} className="space-y-1.5">
              <Skeleton className="h-3 w-16" />
              <Skeleton className="h-4 w-28" />
            </div>
          ))}
        </div>
      </div>

      <div
        data-skeleton-region="build-fanout"
        className="space-y-3 rounded-lg border p-4"
      >
        <Skeleton className="h-5 w-36" />
        <Skeleton className="h-10 w-full rounded-md" />
      </div>

      <div data-skeleton-region="build-logs" className="space-y-3">
        <div className="flex items-center gap-2">
          <Skeleton className="h-9 flex-1 rounded-md" />
          <Skeleton className="size-9 rounded-md" />
          <Skeleton className="size-9 rounded-md" />
        </div>
        <div className="space-y-2 rounded-lg border p-4">
          <Skeleton className="h-4 w-3/4" />
          <Skeleton className="h-4 w-5/6" />
          <Skeleton className="h-4 w-2/3" />
          <Skeleton className="h-4 w-4/5" />
          <Skeleton className="h-4 w-1/2" />
        </div>
      </div>
    </div>
  );
}

export function BuildSourceServicesTabSkeleton({
  rows = 2,
}: {
  rows?: number;
}) {
  return (
    <div
      data-skeleton-region="linked-services"
      className="space-y-4"
      aria-hidden="true"
    >
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="space-y-1.5">
          <Skeleton className="h-5 w-36" />
          <Skeleton className="h-4 w-64 max-w-full" />
        </div>
        <Skeleton className="h-9 w-40 rounded-md" />
      </div>
      <div className="space-y-3">
        {Array.from({ length: rows }).map((_, idx) => (
          <Card key={idx} className="py-4">
            <CardContent className="flex flex-wrap items-center justify-between gap-3 px-4">
              <div className="space-y-1.5">
                <Skeleton className="h-4 w-36" />
                <div className="flex items-center gap-2">
                  <Skeleton className="h-5 w-20 rounded-full" />
                  <Skeleton className="h-5 w-16 rounded-full" />
                </div>
              </div>
              <Skeleton className="h-8 w-28 rounded-md" />
            </CardContent>
          </Card>
        ))}
      </div>
    </div>
  );
}

export function BuildSourceEnvironmentTabSkeleton() {
  const { t } = useTranslations();
  const counts = useCachedEnvironmentFrame("buildSourceId");
  return (
    <div
      data-skeleton-region="build-environment"
      className="space-y-6"
      aria-hidden="true"
    >
      {/* The note on when a change applies, laid out in this language. */}
      <p className="text-muted-foreground relative w-fit text-sm">
        <ReservedText>{t("buildSources.envSaveNote")}</ReservedText>
      </p>
      {/* The editor's Variables and Secret Files cards, as a service's
          frame draws them: the build source's own rows when an earlier
          visit left them in the cache (w1/211). */}
      <div className="space-y-6">
        <EnvironmentCardsSkeleton
          counts={counts}
          headingLevel="h2"
          envDescription={t("buildSources.envVarsDescription")}
          secretFilesDescription={t(
            SECRET_FILES_DESCRIPTION["build-time-only"],
          )}
        />
      </div>
      {/* The Build-time Environment Group card: its header's copy laid out
          in this language, then the lists the card draws while its groups
          load (w1/210). */}
      <Card>
        <CardHeader className={ENV_CARD_HEADER_CLASS}>
          <div>
            <CardTitle className="relative w-fit max-w-full">
              <ReservedText>{t("buildSources.fieldEnvGroups")}</ReservedText>
            </CardTitle>
            <CardDescription
              className={cn(ENV_CARD_DESCRIPTION_CLASS, "relative w-fit")}
            >
              <ReservedText>
                {t("buildSources.envGroupsPanelDescription")}
              </ReservedText>
            </CardDescription>
          </div>
        </CardHeader>
        <CardContent>
          <EnvGroupsListSkeleton rows="buildSource" />
        </CardContent>
      </Card>
    </div>
  );
}

export function BuildSourceSettingsTabSkeleton() {
  return (
    <div
      data-skeleton-region="build-settings"
      className="space-y-6"
      aria-hidden="true"
    >
      <Card className="py-5">
        <CardContent className="space-y-4 px-5">
          <Skeleton className="h-5 w-40" />
          <div className="grid grid-cols-1 gap-4 sm:grid-cols-3">
            {[0, 1, 2].map((idx) => (
              <div key={idx} className="space-y-1.5">
                <Skeleton className="h-3.5 w-20" />
                <Skeleton className="h-4 w-32" />
              </div>
            ))}
          </div>
        </CardContent>
      </Card>
      <Card className="py-5">
        <CardContent className="space-y-5 px-5">
          <Skeleton className="h-5 w-44" />
          <div className="space-y-4">
            <Skeleton className="h-10 w-full rounded-md" />
            <Skeleton className="h-10 w-full rounded-md" />
            <Skeleton className="h-10 w-full rounded-md" />
          </div>
          <Skeleton className="h-9 w-32 rounded-md" />
        </CardContent>
      </Card>
      <Card className="py-5">
        <CardContent className="space-y-3 px-5">
          <Skeleton className="h-5 w-36" />
          <Skeleton className="h-4 w-72 max-w-full" />
          <Skeleton className="h-9 w-40 rounded-md" />
        </CardContent>
      </Card>
    </div>
  );
}
