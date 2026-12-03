import { useCallback, useMemo, useState, type FormEvent } from "react";
import { useApolloClient, useQuery } from "@apollo/client/react";
import { CircleAlert, Info, Loader2 } from "lucide-react";
import { toast } from "sonner";
import { Alert, AlertDescription } from "@/common/components/ui/alert";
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
import { DEPLOY_REFETCH_QUERIES } from "@/common/lib/fetch-policy";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { cn } from "@/common/lib/utils/utils";
import type { en } from "@/i18n";
import {
  LinkedServiceRunningBuildDocument,
  LinkedServicesDocument,
  type LinkedServicesQuery,
} from "@/graphql/definitions";
import {
  useRebuildAndDeploy,
  type DeployAttempt,
  type RebuildAndDeployState,
} from "@/features/build-sources/hooks/use-rebuild-and-deploy";
import {
  buildsBehind,
  defaultSelectedIds,
  isDeployable,
  isStarted,
  linkedServiceRows,
  linkedSourceBuilds,
  notStartedCount,
  type DeployBlockedReason,
  type DeployResult,
  type DeployResults,
  type LinkedServiceRow,
  type LinkedSourceBuild,
  type NotStartedReason,
} from "@/features/build-sources/lib/linked-services";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { ServiceStatusBadge } from "@/features/services/components/service-status-badge";
import {
  SERVICE_TYPE_ICON,
  SERVICE_TYPE_LABEL,
  deriveServiceType,
  isCronType,
} from "@/features/services/lib/service-type";

export interface RebuildAndDeployDialogProps {
  open: boolean;
  buildSourceId: string;
  /** The source's name, shown before the dialog's own read answers. */
  buildSourceName: string;
  /** The workspace the source and its services belong to. */
  ownerId: string | null;
  /** The service whose page opened the dialog: listed first and selected. */
  currentServiceId: string;
  /** The dialog closed, with every service's result from its attempts. */
  onClose: (results: DeployResults) => void;
}

/**
 * Render's "Rebuild and deploy" dialog (w3/177), which a failed build's deploy
 * page opens: the Build Source's linked services, to choose which ones the
 * rebuilt commit deploys to. The page's own service and every one with
 * Auto-Deploy on start selected; a suspended service cannot be chosen, with
 * the reason on its checkbox. Each row then says whether its deploy started.
 * A run in which every deploy starts closes the dialog with one toast; one in
 * which a deploy does not start keeps it open, so the rest can be read and
 * tried again. It cannot be closed while a run is in flight.
 */
export function RebuildAndDeployDialog({
  open,
  buildSourceId,
  buildSourceName,
  ownerId,
  currentServiceId,
  onClose,
}: RebuildAndDeployDialogProps) {
  const client = useApolloClient();
  // The page's own deploy started: its header, history and events are stale.
  const afterAttempt = useCallback(
    async ({ results }: DeployAttempt) => {
      if (isStarted(results[currentServiceId])) {
        await client.refetchQueries({ include: DEPLOY_REFETCH_QUERIES });
      }
    },
    [client, currentServiceId],
  );
  const deployState = useRebuildAndDeploy(buildSourceId, afterAttempt);

  // Each opening starts with no results.
  const [wasOpen, setWasOpen] = useState(open);
  if (open !== wasOpen) {
    setWasOpen(open);
    if (open) deployState.reset();
  }

  const dismiss = () => {
    if (!deployState.running) onClose(deployState.results);
  };

  return (
    <Dialog
      open={open}
      onOpenChange={(next) => {
        if (!next) dismiss();
      }}
    >
      <DialogContent
        // One column no wider than the modal, so the table scrolls inside it.
        className="grid-cols-[minmax(0,1fr)] sm:max-w-4xl"
      >
        <LinkedServicesContent
          buildSourceId={buildSourceId}
          buildSourceName={buildSourceName}
          ownerId={ownerId}
          currentServiceId={currentServiceId}
          deployState={deployState}
          onDismiss={dismiss}
          onFinished={onClose}
        />
      </DialogContent>
    </Dialog>
  );
}

interface ContentProps {
  buildSourceId: string;
  buildSourceName: string;
  ownerId: string | null;
  currentServiceId: string;
  deployState: RebuildAndDeployState;
  /** Cancel or Close: ignored while a run is in flight. */
  onDismiss: () => void;
  /** Every deploy started. */
  onFinished: (results: DeployResults) => void;
}

function LinkedServicesContent(props: ContentProps) {
  const { t } = useTranslations();
  const { buildSourceId, buildSourceName, ownerId, onDismiss } = props;
  const { data, loading, error, refetch } = useQuery(LinkedServicesDocument, {
    variables: { id: buildSourceId, ownerId: ownerId ?? undefined },
    // The rows decide what may deploy, so they are read fresh at each opening.
    fetchPolicy: "network-only",
    errorPolicy: "all",
  });
  const [retrying, setRetrying] = useState(false);

  if (data?.buildSource?.id) {
    return <LinkedServicesForm {...props} data={data} />;
  }

  async function retry() {
    setRetrying(true);
    try {
      await refetch();
    } catch {
      // The alert below still says it could not load.
    } finally {
      setRetrying(false);
    }
  }

  return (
    <div className="grid min-w-0 gap-4">
      <RebuildHeader name={buildSourceName} />
      {loading ? (
        <LinkedServicesSkeleton />
      ) : (
        <Alert variant="destructive">
          <CircleAlert aria-hidden />
          <AlertDescription>
            <p>
              {t(
                error
                  ? "buildSources.linkedServicesLoadError"
                  : "buildSources.linkedServicesGone",
              )}
            </p>
            {error ? (
              <Button
                type="button"
                variant="outline"
                size="sm"
                className="mt-2"
                disabled={retrying}
                onClick={() => void retry()}
              >
                {t("common.tryAgain")}
              </Button>
            ) : null}
          </AlertDescription>
        </Alert>
      )}
      <DialogFooter>
        <Button type="button" variant="outline" onClick={onDismiss}>
          {t("common.close")}
        </Button>
      </DialogFooter>
    </div>
  );
}

function RebuildHeader({ name }: { name: string }) {
  const { t } = useTranslations();
  return (
    <DialogHeader>
      <DialogTitle>{t("buildSources.rebuildAndDeploy")}</DialogTitle>
      <DialogDescription>
        {withNodes(
          {
            name: (
              <strong className="font-medium break-words text-foreground">
                {name}
              </strong>
            ),
          },
          (values) => t("buildSources.rebuildDialogDescription", values),
        )}
      </DialogDescription>
    </DialogHeader>
  );
}

// The Status, Build and Auto-Deploy columns keep their widths whatever a row
// holds, so a result landing in Status moves nothing. The name takes the rest:
// its cell's `max-w-0` lets a long name truncate there. A phone has room for
// the choice and its result alone, so Build and Auto-Deploy show from `sm` up,
// where the table's minimum width keeps room for the name.
const TABLE_CLASS = "sm:min-w-[46rem]";
const NAME_COLUMN = "max-w-0";
const STATUS_COLUMN = "w-32 sm:w-40";
const BUILD_COLUMN = "hidden w-56 sm:table-cell";
const AUTO_DEPLOY_COLUMN = "hidden w-36 sm:table-cell";

function LinkedServicesHead() {
  const { t } = useTranslations();
  return (
    <TableHeader>
      <TableRow className="hover:bg-transparent">
        {/* The checkboxes' column: each one names its own service. */}
        <TableCell className="w-8" />
        <TableHead>{t("buildSources.colName")}</TableHead>
        <TableHead className={STATUS_COLUMN}>
          {t("buildSources.colStatus")}
        </TableHead>
        <TableHead className={BUILD_COLUMN}>
          {t("buildSources.linkedColumnBuild")}
        </TableHead>
        <TableHead className={AUTO_DEPLOY_COLUMN}>
          {t("services.autoDeployLabel")}
        </TableHead>
      </TableRow>
    </TableHeader>
  );
}

function LinkedServicesSkeleton() {
  const { t } = useTranslations();
  return (
    <Table
      className={TABLE_CLASS}
      aria-label={t("buildSources.linkedServicesLoading")}
      aria-busy
    >
      <LinkedServicesHead />
      <TableBody>
        {Array.from({ length: 3 }, (_, i) => (
          <TableRow key={i} className="h-11 hover:bg-transparent">
            <TableCell>
              <Skeleton className="size-4" />
            </TableCell>
            <TableCell className={NAME_COLUMN}>
              <Skeleton className="h-4 w-40 max-w-full" />
            </TableCell>
            <TableCell className={STATUS_COLUMN}>
              <Skeleton className="h-5 w-20" />
            </TableCell>
            <TableCell className={BUILD_COLUMN}>
              <Skeleton className="h-4 w-44 max-w-full" />
            </TableCell>
            <TableCell className={AUTO_DEPLOY_COLUMN}>
              <Skeleton className="h-4 w-20" />
            </TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function LinkedServicesForm({
  data,
  buildSourceName,
  currentServiceId,
  deployState: { start, results, buildError, running },
  onDismiss,
  onFinished,
}: ContentProps & { data: LinkedServicesQuery }) {
  const { t } = useTranslations();
  const rows = useMemo(
    () => linkedServiceRows(data, currentServiceId),
    [data, currentServiceId],
  );
  const builds = useMemo(() => linkedSourceBuilds(data), [data]);
  const [selectedIds, setSelectedIds] = useState(() =>
    defaultSelectedIds(rows, currentServiceId),
  );
  // A selection counts only while a build can still deploy to it: the rows are
  // read again after a deploy that did not start.
  const chosen = useMemo(() => {
    const deployable = new Set(rows.filter(isDeployable).map((row) => row.id));
    return new Set(selectedIds.filter((id) => deployable.has(id)));
  }, [rows, selectedIds]);
  const pending = rows
    .filter((row) => chosen.has(row.id) && !isStarted(results[row.id]))
    .map((row) => row.id);
  const failed = notStartedCount(results);

  async function submit(event: FormEvent) {
    event.preventDefault();
    if (running || pending.length === 0) return;
    const attempt = await start(pending);
    if (!attempt || attempt.error !== null) return;
    if (notStartedCount(attempt.results) > 0) return;
    const all = { ...results, ...attempt.results };
    toast.success(
      t("buildSources.rebuildStarted", {
        count: Object.values(all).filter(isStarted).length,
      }),
    );
    onFinished(all);
  }

  function toggle(id: string, checked: boolean) {
    setSelectedIds((previous) =>
      checked
        ? [...previous.filter((item) => item !== id), id]
        : previous.filter((item) => item !== id),
    );
  }

  const attempted = Object.keys(results).length > 0;
  return (
    <form
      onSubmit={(event) => void submit(event)}
      className="grid min-w-0 gap-4"
    >
      <RebuildHeader name={data.buildSource?.name ?? buildSourceName} />
      {!running && buildError !== null ? (
        <Alert variant="destructive">
          <CircleAlert aria-hidden />
          <AlertDescription>
            {buildError || t("buildSources.rebuildBuildError")}
          </AlertDescription>
        </Alert>
      ) : !running && failed > 0 ? (
        <Alert variant="destructive">
          <CircleAlert aria-hidden />
          <AlertDescription>
            {t("buildSources.rebuildNotStarted", { count: failed })}
          </AlertDescription>
        </Alert>
      ) : null}
      <Table
        className={TABLE_CLASS}
        aria-label={t("buildSources.servicesTabTitle")}
      >
        <LinkedServicesHead />
        <TableBody>
          {rows.map((row) => (
            <LinkedServiceTableRow
              key={row.id}
              row={row}
              current={row.id === currentServiceId}
              builds={builds}
              result={results[row.id]}
              checked={chosen.has(row.id) || isStarted(results[row.id])}
              disabled={running}
              onToggle={toggle}
            />
          ))}
        </TableBody>
      </Table>
      <DialogFooter>
        <Button
          type="button"
          variant="outline"
          disabled={running}
          onClick={onDismiss}
        >
          {t(attempted ? "common.close" : "common.cancel")}
        </Button>
        <Button type="submit" disabled={running || pending.length === 0}>
          {running ? <Loader2 className="animate-spin" aria-hidden /> : null}
          {running
            ? t("buildSources.rebuildSubmitting")
            : pending.length === 0
              ? t("buildSources.rebuildSubmitNone")
              : t("buildSources.rebuildSubmit", { count: pending.length })}
        </Button>
      </DialogFooter>
    </form>
  );
}

const BLOCKED_REASON: Record<
  DeployBlockedReason,
  { service: keyof typeof en; cronJob: keyof typeof en }
> = {
  resume: {
    service: "buildSources.deployBlockedResumeService",
    cronJob: "buildSources.deployBlockedResumeCronJob",
  },
  byPlatform: {
    service: "buildSources.deployBlockedByPlatformService",
    cronJob: "buildSources.deployBlockedByPlatformCronJob",
  },
  suspended: {
    service: "buildSources.deployBlockedSuspendedService",
    cronJob: "buildSources.deployBlockedSuspendedCronJob",
  },
};

const AUTO_DEPLOY_LABEL: Record<string, keyof typeof en> = {
  commit: "services.autoDeployOnCommit",
  checksPass: "services.autoDeployAfterChecks",
  off: "services.autoDeployOff",
};

function LinkedServiceTableRow({
  row,
  current,
  builds,
  result,
  checked,
  disabled,
  onToggle,
}: {
  row: LinkedServiceRow;
  current: boolean;
  builds: readonly LinkedSourceBuild[];
  result: DeployResult | undefined;
  checked: boolean;
  /** A run is in flight: no row can be changed. */
  disabled: boolean;
  onToggle: (id: string, checked: boolean) => void;
}) {
  const { t } = useTranslations();
  const typeKey = deriveServiceType(row.type);
  const TypeIcon = SERVICE_TYPE_ICON[typeKey];
  const blocked = row.deployBlockedReason
    ? t(
        BLOCKED_REASON[row.deployBlockedReason][
          isCronType(row.type) ? "cronJob" : "service"
        ],
      )
    : undefined;
  const autoDeployKey = row.autoDeployTrigger
    ? AUTO_DEPLOY_LABEL[row.autoDeployTrigger]
    : undefined;
  return (
    <TableRow className="h-11 hover:bg-transparent">
      <TableCell>
        <PermissionTooltip reason={blocked}>
          <Checkbox
            aria-label={t("buildSources.linkedSelectService", {
              name: row.name,
            })}
            checked={checked}
            // A started deploy stays ticked: it cannot be taken back here.
            disabled={disabled || !isDeployable(row) || isStarted(result)}
            onCheckedChange={(value) => onToggle(row.id, value === true)}
          />
        </PermissionTooltip>
      </TableCell>
      <TableCell className={NAME_COLUMN}>
        {/* The badge drops under the name where the two do not fit. */}
        <span className="flex min-w-0 flex-wrap items-center gap-x-2 gap-y-1">
          <span className="flex max-w-full min-w-0 items-center gap-2">
            <TypeIcon
              className="size-4 shrink-0 text-muted-foreground"
              aria-hidden
            />
            <span className="sr-only">{t(SERVICE_TYPE_LABEL[typeKey])}</span>
            <span className="truncate">{row.name}</span>
          </span>
          {current ? (
            <Badge variant="secondary">
              {t("buildSources.linkedThisService")}
            </Badge>
          ) : null}
        </span>
      </TableCell>
      <TableCell className={STATUS_COLUMN}>
        {result ? (
          <DeployResultBadge result={result} />
        ) : row.known ? (
          <ServiceStatusBadge service={row} />
        ) : (
          "—"
        )}
      </TableCell>
      <TableCell className={BUILD_COLUMN}>
        <RunningBuild serviceId={row.id} builds={builds} />
      </TableCell>
      <TableCell
        className={cn(
          AUTO_DEPLOY_COLUMN,
          !row.isAutoDeployOn && "text-muted-foreground",
        )}
      >
        {autoDeployKey ? t(autoDeployKey) : "—"}
      </TableCell>
    </TableRow>
  );
}

const NOT_STARTED_REASON: Record<NotStartedReason, keyof typeof en> = {
  suspended: "buildSources.deployNotStartedSuspended",
  deploysShutOff: "buildSources.deployNotStartedShutOff",
  unknown: "buildSources.deployNotStartedUnknown",
};

function DeployResultBadge({ result }: { result: DeployResult }) {
  const { t } = useTranslations();
  switch (result.status) {
    case "starting":
      return (
        <Badge variant="secondary">
          <Loader2 className="animate-spin" aria-hidden />
          {t("buildSources.deployResultStarting")}
        </Badge>
      );
    case "started":
      return (
        <Badge variant="success">{t("buildSources.deployResultStarted")}</Badge>
      );
    case "notStarted":
      return (
        <PermissionTooltip
          reason={result.message || t(NOT_STARTED_REASON[result.reason])}
        >
          <Badge variant="destructive">
            <Info aria-hidden />
            {t("buildSources.deployResultNotStarted")}
          </Badge>
        </PermissionTooltip>
      );
  }
}

/**
 * The build a linked service runs, its live deploy's, and how many of the
 * source's builds it is behind.
 */
function RunningBuild({
  serviceId,
  builds,
}: {
  serviceId: string;
  builds: readonly LinkedSourceBuild[];
}) {
  const { t } = useTranslations();
  const { data, loading } = useQuery(LinkedServiceRunningBuildDocument, {
    variables: { serviceId },
    fetchPolicy: "cache-and-network",
    errorPolicy: "all",
  });
  if (loading && data === undefined) {
    return <Skeleton className="h-4 w-44 max-w-full" />;
  }
  const buildId =
    data?.deploys?.find((deploy) => !!deploy?.id)?.buildId || null;
  if (!buildId) return "—";
  const behind = buildsBehind(buildId, builds);
  return (
    <span className="flex min-w-0 items-center gap-2">
      <span className="truncate font-mono text-xs">{buildId}</span>
      {behind > 0 ? (
        <Badge variant="outline">
          {t("buildSources.linkedBuildsBehind", { count: behind })}
        </Badge>
      ) : null}
    </span>
  );
}
