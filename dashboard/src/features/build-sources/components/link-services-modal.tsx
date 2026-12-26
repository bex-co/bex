import { useMemo, useState } from "react";
import { useQuery } from "@apollo/client/react";
import {
  AlertTriangle,
  CircleAlert,
  Link2,
  Loader2,
  Search,
  Shield,
  X,
} from "lucide-react";
import { toast } from "sonner";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { Badge } from "@/common/components/ui/badge";
import { Button } from "@/common/components/ui/button";
import { Checkbox } from "@/common/components/ui/checkbox";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Input } from "@/common/components/ui/input";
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
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import {
  SERVICE_TYPE_ICON,
  SERVICE_TYPE_LABEL,
  deriveServiceType,
} from "@/features/services/lib/service-type";
import { useLinkServicesToBuildSource } from "@/features/build-sources/hooks/use-link-services";
import {
  INELIGIBLE_REASON_KEY,
  MAX_BUILD_SOURCE_LINKED_SERVICES,
  classifyLinkableServices,
  extractLinkableQueryInputs,
  protectedEnvironmentNamesFor,
  summarizeLinkServices,
  visibleLinkableRows,
  type BatchLinkSummary,
  type ClassifiedService,
} from "@/features/build-sources/lib/linkable-services";
import type { BuildSourceView } from "@/features/build-sources/types";
import { LinkableServicesDocument } from "@/graphql/definitions";
import { failureTitle } from "@/common/lib/graphql-error";

function formatEnvironmentLabel(
  row: ClassifiedService,
  buildSourceProjectId: string | null,
): string | null {
  if (!row.environmentName) return null;
  if (buildSourceProjectId && row.projectId === buildSourceProjectId) {
    return row.environmentName;
  }
  return row.projectName
    ? `${row.projectName} / ${row.environmentName}`
    : row.environmentName;
}

export interface LinkServicesModalProps {
  open: boolean;
  buildSource: BuildSourceView;
  onOpenChange: (open: boolean) => void;
  /** Called after at least one service links so parent caches refresh. */
  onLinked: () => Promise<void>;
}

/**
 * Render's Build Source "Link services" modal (`w3-routine/200`, `w36/m838`):
 * searchable multi-select table (`Service`, `Environment`, `Auto-deploy`) with
 * per-service eligibility classification, Protected Environment warning banner,
 * 150-linked-services cap budget, footer auto-deploy count, and submission
 * as one link-services-to-build-source call (w2/m914).
 */
export function LinkServicesModal({
  open,
  buildSource,
  onOpenChange,
  onLinked,
}: LinkServicesModalProps) {
  const { t } = useTranslations();
  const capabilities = useCapabilities();
  const linkServices = useLinkServicesToBuildSource();

  const [search, setSearch] = useState("");
  const [selectedIds, setSelectedIds] = useState<Set<string>>(() => new Set());
  const [submitting, setSubmitting] = useState(false);
  const [lastSummary, setLastSummary] = useState<BatchLinkSummary | null>(null);
  const [retrying, setRetrying] = useState(false);

  // Reset transient modal state each time it opens.
  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) {
      setSearch("");
      setSelectedIds(new Set());
      setLastSummary(null);
    }
  }

  const { data, loading, error, refetch } = useQuery(LinkableServicesDocument, {
    variables: { ownerId: buildSource.ownerId },
    skip: !open || !buildSource.ownerId,
    fetchPolicy: "network-only",
    errorPolicy: "all",
  });

  const classification = useMemo(() => {
    const inputs = extractLinkableQueryInputs(data);
    return classifyLinkableServices(
      buildSource,
      inputs.services,
      inputs.environmentsById,
      {
        canCreate: capabilities.canCreate,
        canManage: capabilities.canManage,
      },
      inputs.projectsById,
    );
  }, [buildSource, data, capabilities.canCreate, capabilities.canManage]);

  const isSearching = search.trim() !== "";
  const visibleRows = useMemo(
    () => visibleLinkableRows(classification, search),
    [classification, search],
  );
  const visibleEligibleRows = useMemo(
    () => visibleRows.filter((row) => row.eligible),
    [visibleRows],
  );

  const eligibleById = useMemo(
    () => new Map(classification.eligible.map((svc) => [svc.id, svc])),
    [classification.eligible],
  );

  // Keep only currently eligible selected services.
  const selectedServices = useMemo(() => {
    const list: ClassifiedService[] = [];
    for (const id of selectedIds) {
      const svc = eligibleById.get(id);
      if (svc) list.push(svc);
    }
    return list;
  }, [selectedIds, eligibleById]);

  const remainingCapacity = classification.remainingCapacity;
  const capacityReached =
    remainingCapacity <= 0 || selectedServices.length >= remainingCapacity;

  const protectedEnvNames = useMemo(
    () => protectedEnvironmentNamesFor(selectedServices),
    [selectedServices],
  );

  const deployingNowCount = useMemo(
    () =>
      selectedServices.filter((svc) => svc.autoDeploy && !svc.suspended).length,
    [selectedServices],
  );

  const visibleSelectedCount = visibleEligibleRows.filter((row) =>
    selectedIds.has(row.id),
  ).length;
  const allVisibleSelected =
    visibleEligibleRows.length > 0 &&
    (visibleSelectedCount === visibleEligibleRows.length ||
      (capacityReached && visibleSelectedCount > 0));
  const someVisibleSelected = visibleSelectedCount > 0 && !allVisibleSelected;

  const capTooltip = t("buildSources.linkCapReachedTooltip", {
    max: MAX_BUILD_SOURCE_LINKED_SERVICES,
  });

  function toggleRow(id: string, checked: boolean) {
    setLastSummary(null);
    setSelectedIds((prev) => {
      const next = new Set(prev);
      if (checked) {
        if (next.size >= remainingCapacity) return prev;
        next.add(id);
      } else {
        next.delete(id);
      }
      return next;
    });
  }

  function toggleSelectAllVisible() {
    setLastSummary(null);
    if (allVisibleSelected) {
      setSelectedIds((prev) => {
        const next = new Set(prev);
        for (const row of visibleEligibleRows) {
          next.delete(row.id);
        }
        return next;
      });
      return;
    }
    setSelectedIds((prev) => {
      const next = new Set(prev);
      for (const row of visibleEligibleRows) {
        if (next.size >= remainingCapacity) break;
        next.add(row.id);
      }
      return next;
    });
  }

  function formatBreakdown(summary: BatchLinkSummary): string | undefined {
    const parts: string[] = [];
    const pushCount = (count: number, key: string) => {
      if (count > 0) {
        parts.push(t(key, { count }));
      }
    };
    pushCount(summary.deployingCount, "buildSources.linkBatchDeploying");
    pushCount(
      summary.autoDeployOffCount,
      "buildSources.linkBatchAutoDeployOff",
    );
    pushCount(summary.suspendedCount, "buildSources.linkBatchSuspended");
    return parts.length > 0 ? parts.join(" · ") : undefined;
  }

  async function handleSubmit() {
    if (submitting || selectedServices.length === 0) return;
    setSubmitting(true);
    setLastSummary(null);
    try {
      const outcome = await linkServices(
        buildSource.id,
        selectedServices.map((svc) => svc.id),
      );
      const summary = summarizeLinkServices(
        selectedServices,
        outcome.entries,
        outcome.error === null
          ? null
          : outcome.error || t("services.sourceUpdateError"),
      );

      if (summary.linkedCount > 0) {
        await onLinked();
      }

      const linkedTitle = t("buildSources.linkBatchLinked", {
        count: summary.linkedCount,
      });
      const breakdown = formatBreakdown(summary);

      if (summary.failed.length === 0) {
        toast.success(
          linkedTitle,
          breakdown ? { description: breakdown } : undefined,
        );
        onOpenChange(false);
        return;
      }

      // Partial or full failure: keep the modal open with failed services
      // selected so the user can inspect each error and retry cleanly.
      setLastSummary(summary);
      setSelectedIds(new Set(summary.failed.map((item) => item.serviceId)));
      if (summary.linkedCount > 0) {
        toast.warning(
          linkedTitle,
          breakdown ? { description: breakdown } : undefined,
        );
        await refetch().catch(() => undefined);
      }
    } finally {
      setSubmitting(false);
    }
  }

  async function handleRetryLoad() {
    setRetrying(true);
    try {
      await refetch();
    } catch {
      // Destructive alert remains visible.
    } finally {
      setRetrying(false);
    }
  }

  const ineligibleSummaryText = useMemo(() => {
    if (classification.ineligibleCounts.length === 0) return "";
    return classification.ineligibleCounts
      .map(
        ({ reason, count }) => `${t(INELIGIBLE_REASON_KEY[reason])} (${count})`,
      )
      .join(", ");
  }, [classification.ineligibleCounts, t]);

  const showLoadError = Boolean(error) && !data?.services;

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!submitting) onOpenChange(next);
      }}
    >
      <DialogContent className="grid-cols-[minmax(0,1fr)] sm:max-w-3xl">
        <DialogHeader>
          <DialogTitle>{t("buildSources.linkServicesModalTitle")}</DialogTitle>
          <DialogDescription>
            {t("buildSources.linkServicesModalDescription", {
              name: buildSource.name,
            })}
          </DialogDescription>
        </DialogHeader>

        <div className="min-w-0 space-y-4">
          {showLoadError ? (
            <Alert variant="destructive">
              <CircleAlert className="size-4" aria-hidden="true" />
              <AlertDescription className="space-y-2">
                <p>{t("buildSources.linkServicesLoadError")}</p>
                <Button
                  type="button"
                  size="sm"
                  variant="outline"
                  disabled={retrying}
                  onClick={() => void handleRetryLoad()}
                >
                  {t("common.tryAgain")}
                </Button>
              </AlertDescription>
            </Alert>
          ) : loading && !data ? (
            <div className="space-y-3" data-testid="link-services-loading">
              <Skeleton className="h-9 w-full" />
              <Skeleton className="h-36 w-full" />
            </div>
          ) : (
            <>
              <div className="relative">
                <Search
                  className="text-muted-foreground pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2"
                  aria-hidden="true"
                />
                <Input
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder={t("buildSources.linkServicesSearchPlaceholder")}
                  aria-label={t("buildSources.linkServicesSearchPlaceholder")}
                  className="pr-8 pl-9"
                  disabled={submitting}
                />
                {search ? (
                  <button
                    type="button"
                    aria-label={t("buildSources.linkServicesClearSearch")}
                    onClick={() => setSearch("")}
                    className="text-muted-foreground hover:text-foreground absolute top-1/2 right-2.5 -translate-y-1/2 rounded p-0.5"
                    disabled={submitting}
                  >
                    <X className="size-3.5" aria-hidden="true" />
                  </button>
                ) : null}
              </div>

              <div className="max-h-72 overflow-y-auto rounded-md border">
                <Table className="min-w-[560px] table-fixed">
                  <TableHeader>
                    <TableRow className="hover:bg-transparent">
                      <TableHead className="w-10">
                        <Checkbox
                          checked={
                            allVisibleSelected
                              ? true
                              : someVisibleSelected
                                ? "indeterminate"
                                : false
                          }
                          disabled={
                            submitting ||
                            visibleEligibleRows.length === 0 ||
                            remainingCapacity === 0
                          }
                          aria-label={t("buildSources.linkTableSelectAll")}
                          onCheckedChange={() => toggleSelectAllVisible()}
                        />
                      </TableHead>
                      <TableHead>
                        {t("buildSources.linkTableService")}
                      </TableHead>
                      <TableHead className="w-[28%]">
                        {t("buildSources.linkTableEnvironment")}
                      </TableHead>
                      <TableHead className="w-28">
                        {t("buildSources.linkTableAutoDeploy")}
                      </TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {visibleRows.length === 0 ? (
                      <TableRow className="hover:bg-transparent">
                        <TableCell
                          colSpan={4}
                          className="text-muted-foreground py-8 text-center text-sm"
                        >
                          {t(
                            isSearching
                              ? "buildSources.linkServicesNoSearchResults"
                              : "buildSources.linkServicesNoEligible",
                          )}
                        </TableCell>
                      </TableRow>
                    ) : (
                      visibleRows.map((row) => {
                        const checked = selectedIds.has(row.id);
                        const typeKey = deriveServiceType(row.type);
                        const TypeIcon = SERVICE_TYPE_ICON[typeKey];
                        const disabledForCap =
                          row.eligible && !checked && capacityReached;
                        const rowDisabled =
                          submitting || !row.eligible || disabledForCap;
                        const disabledReason = !row.eligible
                          ? t(INELIGIBLE_REASON_KEY[row.ineligibleReason!])
                          : disabledForCap
                            ? capTooltip
                            : undefined;

                        const envLabel = formatEnvironmentLabel(
                          row,
                          buildSource.projectId,
                        );

                        return (
                          <TableRow
                            key={row.id}
                            data-service-id={row.id}
                            data-eligible={row.eligible ? "true" : "false"}
                            className={cn(
                              !row.eligible &&
                                "text-muted-foreground bg-muted/20 hover:bg-muted/20",
                            )}
                          >
                            <TableCell className="align-middle">
                              <PermissionTooltip reason={disabledReason}>
                                <Checkbox
                                  checked={checked}
                                  disabled={rowDisabled}
                                  aria-label={t(
                                    "buildSources.linkTableSelectService",
                                    { name: row.name },
                                  )}
                                  onCheckedChange={(val) =>
                                    toggleRow(row.id, val === true)
                                  }
                                />
                              </PermissionTooltip>
                            </TableCell>
                            <TableCell>
                              <div className="min-w-0 space-y-0.5">
                                <div className="flex min-w-0 flex-wrap items-center gap-x-1.5 gap-y-1">
                                  <span className="flex max-w-full min-w-0 items-center gap-1.5">
                                    <TypeIcon
                                      className="text-muted-foreground size-3.5 shrink-0"
                                      aria-hidden="true"
                                    />
                                    <span
                                      className="truncate font-medium"
                                      title={row.name}
                                    >
                                      {row.name}
                                    </span>
                                  </span>
                                  <Badge
                                    variant="outline"
                                    className="shrink-0 text-[11px] font-normal"
                                  >
                                    {t(SERVICE_TYPE_LABEL[typeKey])}
                                  </Badge>
                                  {row.suspended ? (
                                    <Badge
                                      variant="destructive"
                                      className="shrink-0 text-[11px]"
                                    >
                                      {t("buildSources.skippedReasonSuspended")}
                                    </Badge>
                                  ) : null}
                                </div>
                                {!row.eligible && disabledReason ? (
                                  <p
                                    className="text-muted-foreground text-xs"
                                    data-testid={`ineligible-reason-${row.id}`}
                                  >
                                    {disabledReason}
                                  </p>
                                ) : null}
                              </div>
                            </TableCell>
                            <TableCell className="text-sm">
                              {envLabel ? (
                                <div
                                  className="flex min-w-0 items-center gap-1"
                                  title={envLabel}
                                >
                                  {row.isProtectedEnvironment ? (
                                    <Shield
                                      className="size-3.5 shrink-0 text-amber-600 dark:text-amber-400"
                                      aria-hidden="true"
                                    />
                                  ) : null}
                                  <span className="truncate">{envLabel}</span>
                                </div>
                              ) : (
                                <span className="text-muted-foreground">—</span>
                              )}
                            </TableCell>
                            <TableCell>
                              <Badge
                                variant={
                                  row.autoDeploy ? "success" : "secondary"
                                }
                              >
                                {t(
                                  row.autoDeploy
                                    ? "buildSources.linkTableAutoDeployOn"
                                    : "buildSources.linkTableAutoDeployOff",
                                )}
                              </Badge>
                            </TableCell>
                          </TableRow>
                        );
                      })
                    )}
                  </TableBody>
                </Table>
              </div>

              {!isSearching && ineligibleSummaryText ? (
                <p
                  className="text-muted-foreground text-xs leading-relaxed"
                  data-testid="ineligible-summary"
                >
                  {t("buildSources.linkNotSeeingService", {
                    summary: ineligibleSummaryText,
                  })}
                </p>
              ) : null}

              {protectedEnvNames.length > 0 ? (
                <Alert
                  data-testid="protected-env-warning"
                  className="border-amber-500/40 bg-amber-500/10 text-amber-950 dark:text-amber-100 [&>svg]:text-amber-600 dark:[&>svg]:text-amber-400"
                >
                  <AlertTriangle className="size-4" aria-hidden="true" />
                  <AlertDescription className="text-amber-950/90 dark:text-amber-100/90">
                    {t("buildSources.linkProtectedEnvWarning", {
                      environments: protectedEnvNames.join(", "),
                    })}
                  </AlertDescription>
                </Alert>
              ) : null}

              {lastSummary && lastSummary.failed.length > 0 ? (
                <Alert variant="destructive" data-testid="link-batch-failures">
                  <AlertTriangle className="size-4" aria-hidden="true" />
                  <AlertTitle>
                    {failureTitle(
                      t("buildSources.linkBatchFailedTitle", {
                        count: lastSummary.failed.length,
                      }),
                      lastSummary.failed[0].error ?? "",
                    )}
                  </AlertTitle>
                  <AlertDescription className="space-y-1">
                    <ul className="list-disc space-y-0.5 pl-4 text-xs">
                      {lastSummary.failed.map((item) => (
                        <li key={item.serviceId}>
                          <span className="font-medium">
                            {item.serviceName}
                          </span>
                          {item.error ? `: ${item.error}` : ""}
                        </li>
                      ))}
                    </ul>
                  </AlertDescription>
                </Alert>
              ) : null}
            </>
          )}
        </div>

        <DialogFooter className="flex-col gap-3 sm:flex-row sm:items-center sm:justify-between">
          <div
            className="text-muted-foreground text-xs"
            data-testid="link-footer-deploy-status"
          >
            {selectedServices.length > 0
              ? deployingNowCount > 0
                ? t("buildSources.linkFooterDeploy", {
                    count: deployingNowCount,
                  })
                : t("buildSources.linkFooterDeployNone")
              : null}
          </div>
          <div className="flex items-center justify-end gap-2">
            <Button
              type="button"
              variant="outline"
              disabled={submitting}
              onClick={() => onOpenChange(false)}
            >
              {t("common.cancel")}
            </Button>
            <Button
              type="button"
              disabled={submitting || selectedServices.length === 0}
              onClick={() => void handleSubmit()}
            >
              {submitting ? (
                <Loader2 className="size-4 animate-spin" aria-hidden="true" />
              ) : (
                <Link2 className="size-4" aria-hidden="true" />
              )}
              {selectedServices.length === 0
                ? t("buildSources.linkServices")
                : t("buildSources.linkServicesSubmit", {
                    count: selectedServices.length,
                  })}
            </Button>
          </div>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
