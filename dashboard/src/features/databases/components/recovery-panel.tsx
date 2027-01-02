import { useState, type ReactNode } from "react";
import { Loader2, DatabaseBackup, Download } from "lucide-react";
import { useNavigate } from "@tanstack/react-router";
import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
} from "@/common/components/ui/card";
import { Button } from "@/common/components/ui/button";
import { Badge } from "@/common/components/ui/badge";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogForm,
  DialogHeader,
  DialogTitle,
} from "@/common/components/ui/dialog";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import { useNow } from "@/common/hooks/use-now";
import { useTranslations } from "@/common/hooks/use-translations";
import { RelativeAge } from "@/common/components/relative-time";
import { LocalDateTime } from "@/common/components/local-time";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useDatabaseStorage } from "@/features/databases/hooks/use-database-storage";
import {
  useRecovery,
  type BackupItem,
  type ExportItem,
  type RecoveryRetention,
} from "@/features/databases/hooks/use-recovery";
import type { DatabaseStatusKey } from "@/features/databases/types";
import { workspacePlanNameKey } from "@/features/workspaces/types";
import { RecoveryContentSkeleton } from "@/features/databases/components/recovery-panel-skeleton";
import {
  CustomizeRecovery,
  type CustomRecoveryChoice,
} from "@/features/databases/components/customize-recovery";
import {
  CHOICE_RADIO_CLASS,
  ChoiceOptionRow,
} from "@/features/environments/components/environment-settings-layout";

/** Render's Copy Existing Settings answers (w6/m732). */
const COPY_SETTINGS_OPTIONS = [
  {
    id: "restore-copy-settings-yes",
    copy: true,
    titleKey: "databases.recoveryCopySettingsYes",
    hintKey: "databases.recoveryCopySettingsYesHint",
  },
  {
    id: "restore-copy-settings-no",
    copy: false,
    titleKey: "databases.recoveryCopySettingsNo",
    hintKey: "databases.recoveryCopySettingsNoHint",
  },
] as const;
import {
  hasRestorableTime,
  restoreBounds,
  restoreTarget,
} from "@/features/databases/lib/restore-time";
import { exportExceedsStorageLimit } from "@/features/databases/lib/storage";
import { BACKUP_STORE_UNAVAILABLE_REASON } from "@/features/databases/lib/labels";

/**
 * The database detail's Recovery section (Render's Recovery tab): the PITR
 * window + backup list, an on-demand export trigger, and a restore-to-new-
 * instance flow. When the plan has no backups the panel renders a disabled
 * state rather than hiding — recovery is unavailable, not broken. When the
 * plan has backups but their storage failed, it says so instead of naming the
 * plan.
 */
export function RecoveryPanel({
  id,
  status,
  databaseName,
  backupsEnabled,
  statusReasonCode,
  initialRestoreOpen = false,
  onRestoreClose,
}: {
  id: string;
  /**
   * The database's display status. An export dumps the running database, so
   * Render offers one only while it is available (w3-routine/307). A restore
   * reads the backups and does not wait for it.
   */
  status: DatabaseStatusKey;
  /**
   * The instance's primary database. A logical export dumps this database
   * only, which the panel says now that a user can create more databases in
   * the instance (w8/m155, w8/258).
   */
  databaseName?: string | null;
  /**
   * Whether the database has backups (its detail read), so the first load's
   * skeleton takes the shape the panel resolves to.
   */
  backupsEnabled?: boolean | null;
  /**
   * The database's statusReasonCode. A paid plan whose backup storage could
   * not be set up has no backups either, but its plan is not why (w6/305).
   */
  statusReasonCode?: string | null;
  /**
   * Open the restore-to-new-instance dialog on arrival (Render's
   * `/d/<id>/recovery/new/database`, w3/148), once the database's recovery
   * window is established.
   */
  initialRestoreOpen?: boolean;
  /** Called when the restore dialog closes, so a URL-owned `?restore=true`
   *  clears itself. */
  onRestoreClose?: () => void;
}) {
  const { t } = useTranslations();
  const navigate = useNavigate();
  const {
    info,
    exports,
    exportInProgress,
    loading,
    error,
    stale,
    exporting,
    recovering,
    createExport,
    downloadExport,
    downloadingExportId,
    recover,
  } = useRecovery(id);
  const storageUsage = useDatabaseStorage(id);
  const createExportBlock = createExportBlockKey({
    tooLarge: exportExceedsStorageLimit(storageUsage),
    status,
    inProgress: exportInProgress,
  });
  const [restoreOpen, setRestoreOpen] = useState(initialRestoreOpen);
  const [prevInitialRestoreOpen, setPrevInitialRestoreOpen] =
    useState(initialRestoreOpen);
  if (initialRestoreOpen !== prevInitialRestoreOpen) {
    setPrevInitialRestoreOpen(initialRestoreOpen);
    if (initialRestoreOpen) setRestoreOpen(true);
  }
  const [newName, setNewName] = useState("");
  const [targetTime, setTargetTime] = useState("");
  // Render's Copy Existing Settings (w6/m732): Yes restores with the source's
  // plan and environment, No opens Customize Recovery.
  const [copySettings, setCopySettings] = useState(true);
  const [customizing, setCustomizing] = useState(false);
  // Sampled when the dialog opens: the picker's upper bound is ten minutes
  // before that moment (w7/m453). Seeded on mount so a URL-opened restore
  // dialog (`/d/<id>/recovery/new/database`) already has a valid upper bound.
  const [openedAtMs, setOpenedAtMs] = useState(() => Date.now());
  const bounds = restoreBounds(info.earliestRecoveryTime, openedAtMs);
  const target = restoreTarget(targetTime, bounds);
  const timeZone = Intl.DateTimeFormat().resolvedOptions().timeZone;
  const recoveryWindowEstablished = Boolean(
    info.earliestRecoveryTime && info.latestRecoveryTime,
  );
  // On a running clock, not the dialog's sample, so a page left open through
  // the first ten minutes names the range once it exists (w3-routine/275).
  const now = useNow();
  const rangeOpen =
    recoveryWindowEstablished &&
    hasRestorableTime(restoreBounds(info.earliestRecoveryTime, now));
  const canRestore = recoveryWindowEstablished && (!error || stale);
  const retention = retentionHint(info.retention, t);

  function handleRestoreOpenChange(next: boolean) {
    setRestoreOpen(next);
    setCustomizing(false);
    if (next) {
      setOpenedAtMs(Date.now());
    } else {
      onRestoreClose?.();
    }
  }

  async function handleRestore(choice?: CustomRecoveryChoice) {
    if (!canRestore) return;
    // datetime-local yields the viewer's wall time; send the instant it
    // denotes, not the same digits labelled UTC (w21/020).
    if (!target.ok) return;
    const recoveredDatabaseId = await recover({
      name: newName,
      targetTime: target.iso,
      ...choice,
    });
    if (recoveredDatabaseId) {
      setRestoreOpen(false);
      setCustomizing(false);
      setCopySettings(true);
      setNewName("");
      setTargetTime("");
      void navigate({
        to: "/databases/$databaseId",
        params: { databaseId: recoveredDatabaseId },
      });
    }
  }

  return (
    <Card>
      <CardHeader>
        <CardDescription>{t("databases.recoveryDescription")}</CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {stale ? <RefreshErrorNotice /> : null}
        {loading && !info.enabled && !error ? (
          <RecoveryContentSkeleton
            backupsEnabled={backupsEnabled !== false}
            exportScope={databaseName ?? null}
          />
        ) : error && !stale ? (
          <p className="text-sm text-destructive" role="alert">
            {t("databases.recoveryUnavailable")}
          </p>
        ) : !info.enabled ? (
          <p className="text-sm text-muted-foreground">
            {t(
              statusReasonCode === BACKUP_STORE_UNAVAILABLE_REASON
                ? "databases.recoveryStoreUnavailable"
                : "databases.recoveryDisabled",
            )}
          </p>
        ) : (
          <>
            <dl className="xl:w-1/2">
              {/* The exact start, not a relative age: the user picks a
                  point-in-time against it. The end is a sentence, because
                  latestRecoveryTime is the last base backup's end, which a
                  restore reaches past (w3-routine/263). */}
              <Field
                label={t("databases.recoveryEarliest")}
                value={
                  <LocalDateTime
                    value={info.earliestRecoveryTime}
                    fallback={t("databases.recoveryWindowNotEstablished")}
                  />
                }
              />
            </dl>
            {rangeOpen ? (
              <p className="text-sm text-muted-foreground">
                {t("databases.recoveryWindowRange")}
              </p>
            ) : null}
            {retention ? (
              <p className="text-sm text-muted-foreground">{retention}</p>
            ) : null}

            <div className="flex flex-wrap gap-2">
              <Button
                onClick={() => handleRestoreOpenChange(true)}
                disabled={!canRestore}
                title={
                  canRestore
                    ? undefined
                    : t("databases.recoveryRestoreUnavailable")
                }
              >
                <DatabaseBackup />
                {t("databases.recoveryRestore")}
              </Button>
              <PermissionTooltip
                reason={createExportBlock ? t(createExportBlock) : undefined}
              >
                <Button
                  variant="outline"
                  onClick={() => void createExport()}
                  disabled={exporting || createExportBlock !== null}
                >
                  {exporting ? (
                    <Loader2 className="animate-spin" />
                  ) : (
                    <Download />
                  )}
                  {t("databases.recoveryCreateExport")}
                </Button>
              </PermissionTooltip>
            </div>
            {!recoveryWindowEstablished ? (
              <p className="text-sm text-muted-foreground">
                {t("databases.recoveryRestoreUnavailable")}
              </p>
            ) : null}

            <BackupList
              title={t("databases.recoveryBackups")}
              items={info.backups}
              emptyText={t("databases.recoveryNoBackups")}
            />
            {databaseName ? (
              <p className="text-sm text-muted-foreground">
                {t("databases.recoveryExportScope", { database: databaseName })}
              </p>
            ) : null}
            <ExportList
              title={t("databases.recoveryExports")}
              items={exports}
              emptyText={t("databases.recoveryNoExports")}
              downloadingId={downloadingExportId}
              onDownload={downloadExport}
            />
          </>
        )}
      </CardContent>

      <Dialog
        open={restoreOpen && canRestore}
        onOpenChange={handleRestoreOpenChange}
      >
        <DialogContent className={customizing ? "sm:max-w-2xl" : undefined}>
          {customizing ? (
            <CustomizeRecovery
              databaseId={id}
              recoveryPlans={info.recoveryPlans}
              recovering={recovering}
              onBack={() => setCustomizing(false)}
              onStart={(choice) => void handleRestore(choice)}
            />
          ) : (
            <>
              <DialogHeader>
                <DialogTitle>{t("databases.recoveryRestoreTitle")}</DialogTitle>
                <DialogDescription>
                  {t("databases.recoveryRestoreBody")}
                </DialogDescription>
              </DialogHeader>
              <DialogForm
                onSubmit={() =>
                  copySettings ? void handleRestore() : setCustomizing(true)
                }
              >
                <div className="space-y-3">
                  <div className="space-y-1">
                    <Label htmlFor="restore-name">
                      {t("databases.recoveryRestoreName")}
                    </Label>
                    <Input
                      id="restore-name"
                      value={newName}
                      onChange={(e) => setNewName(e.target.value)}
                      placeholder="my-db-restored"
                      autoComplete="off"
                    />
                  </div>
                  <div className="space-y-1">
                    <Label htmlFor="restore-time">
                      {t("databases.recoveryRestoreTime")}
                    </Label>
                    <Input
                      id="restore-time"
                      type="datetime-local"
                      value={targetTime}
                      min={bounds.min}
                      max={bounds.max}
                      onChange={(e) => setTargetTime(e.target.value)}
                      aria-invalid={!target.ok}
                      aria-describedby={
                        target.ok
                          ? "restore-time-hint"
                          : "restore-time-hint restore-time-error"
                      }
                    />
                    <p
                      id="restore-time-hint"
                      className="text-xs text-muted-foreground"
                    >
                      {t("databases.recoveryRestoreTimeHint")}{" "}
                      {t("databases.recoveryRestoreTimeZone", {
                        zone: timeZone,
                      })}
                    </p>
                    {!target.ok ? (
                      <p
                        id="restore-time-error"
                        role="alert"
                        className="text-xs text-destructive"
                      >
                        {t("databases.recoveryRestoreTimeOutOfWindow")}
                      </p>
                    ) : null}
                  </div>
                  <fieldset className="space-y-2">
                    <legend className="text-sm font-medium">
                      {t("databases.recoveryCopySettings")}
                    </legend>
                    <div className="grid gap-2 sm:grid-cols-2">
                      {COPY_SETTINGS_OPTIONS.map((option) => (
                        <ChoiceOptionRow
                          key={option.id}
                          htmlFor={option.id}
                          selected={copySettings === option.copy}
                          radio={
                            <input
                              id={option.id}
                              type="radio"
                              name="restore-copy-settings"
                              checked={copySettings === option.copy}
                              onChange={() => setCopySettings(option.copy)}
                              className={`${CHOICE_RADIO_CLASS} accent-primary cursor-pointer`}
                            />
                          }
                          title={t(option.titleKey)}
                          hint={t(option.hintKey)}
                        />
                      ))}
                    </div>
                    <p className="text-xs text-muted-foreground">
                      {t("databases.recoveryAllowListCopied")}
                    </p>
                  </fieldset>
                </div>
                <DialogFooter>
                  <Button
                    type="button"
                    variant="outline"
                    onClick={() => handleRestoreOpenChange(false)}
                  >
                    {t("databases.deleteCancel")}
                  </Button>
                  <Button
                    type="submit"
                    disabled={newName === "" || recovering || !target.ok}
                  >
                    {recovering ? <Loader2 className="animate-spin" /> : null}
                    {t(
                      copySettings
                        ? "databases.recoveryRestoreConfirm"
                        : "databases.recoveryCustomize",
                    )}
                  </Button>
                </DialogFooter>
              </DialogForm>
            </>
          )}
        </DialogContent>
      </Dialog>
    </Card>
  );
}

/**
 * Why no export can be created now, or null when one can. What the user can
 * change least comes first, so nobody resumes a database to learn that it is
 * too large.
 */
function createExportBlockKey({
  tooLarge,
  status,
  inProgress,
}: {
  tooLarge: boolean;
  status: DatabaseStatusKey;
  inProgress: boolean;
}) {
  if (tooLarge) return "databases.recoveryExportTooLarge";
  if (status === "suspended") return "databases.recoveryExportSuspended";
  if (status !== "available") return "databases.recoveryExportNotAvailable";
  if (inProgress) return "databases.recoveryExportInProgress";
  return null;
}

function ExportList({
  title,
  items,
  emptyText,
  downloadingId,
  onDownload,
}: {
  title: string;
  items: ExportItem[];
  emptyText: string;
  downloadingId: string | null;
  onDownload: (item: ExportItem) => Promise<void>;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-2">
      <h4 className="text-sm font-medium">{title}</h4>
      {items.length === 0 ? (
        <p className="text-sm text-muted-foreground">{emptyText}</p>
      ) : (
        <ul className="space-y-1">
          {items.map((item) => {
            const disabledReason = exportDisabledReason(item, t);
            return (
              <li
                key={item.id}
                className="space-y-2 rounded-md border px-3 py-2"
              >
                <div className="flex flex-wrap items-center justify-between gap-3">
                  <div className="min-w-0">
                    <code className="block truncate font-mono text-xs">
                      {item.filename ?? item.id}
                    </code>
                    <RelativeAge
                      value={item.createdAt}
                      className="text-xs text-muted-foreground"
                    />
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge variant="outline">
                      {exportStatusLabel(item.status, t)}
                    </Badge>
                    {item.status === "available" ? (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled={downloadingId === item.id}
                        onClick={() => void onDownload(item)}
                      >
                        {downloadingId === item.id ? (
                          <Loader2 className="animate-spin" />
                        ) : (
                          <Download />
                        )}
                        {t("databases.recoveryDownloadExport")}
                      </Button>
                    ) : (
                      <Button
                        size="sm"
                        variant="outline"
                        disabled
                        title={disabledReason}
                      >
                        <Download />
                        {t("databases.recoveryDownloadExport")}
                      </Button>
                    )}
                  </div>
                </div>
                {item.failureReason ? (
                  <p className="text-xs text-destructive">
                    {t("databases.recoveryExportFailure", {
                      reason: item.failureReason,
                    })}
                  </p>
                ) : disabledReason && item.status !== "available" ? (
                  <p className="text-xs text-muted-foreground">
                    {disabledReason}
                  </p>
                ) : null}
              </li>
            );
          })}
        </ul>
      )}
    </div>
  );
}

type Translate = ReturnType<typeof useTranslations>["t"];

/**
 * How far back the workspace plan may restore, from bex-api's `retention`
 * (w7/m453): "Hobby workspaces can restore to any point in the past 3 days.
 * Pro keeps 7 days." The upgrade half is dropped on the longest window, and
 * the whole line where no plan applies.
 */
function retentionHint(
  retention: RecoveryRetention | null,
  t: Translate,
): string | null {
  if (!retention) return null;
  const planName = (plan: string) => {
    const key = workspacePlanNameKey(plan);
    return key ? t(key) : plan;
  };
  const kept = t("databases.recoveryRetentionWindow", {
    count: retention.days,
    plan: planName(retention.plan),
  });
  return retention.upgradePlan && retention.upgradeDays
    ? `${kept} ${t("databases.recoveryRetentionUpgrade", {
        count: retention.upgradeDays,
        plan: planName(retention.upgradePlan),
      })}`
    : kept;
}

function backupStatusLabel(status: string, t: Translate): string {
  switch (status) {
    case "pending":
      return t("databases.recoveryBackupStatusPending");
    case "running":
      return t("databases.recoveryBackupStatusRunning");
    case "completed":
      return t("databases.recoveryBackupStatusCompleted");
    case "failed":
      return t("databases.recoveryBackupStatusFailed");
    default:
      return status;
  }
}

function exportStatusLabel(status: string, t: Translate): string {
  switch (status) {
    case "created":
      return t("databases.recoveryExportStatusCreated");
    case "running":
      return t("databases.recoveryExportStatusRunning");
    case "available":
      return t("databases.recoveryExportStatusAvailable");
    case "failed":
      return t("databases.recoveryExportStatusFailed");
    case "expiring":
      return t("databases.recoveryExportStatusExpiring");
    case "expired":
      return t("databases.recoveryExportStatusExpired");
    default:
      return status;
  }
}

function exportDisabledReason(item: ExportItem, t: Translate): string {
  if (item.failureReason) {
    return t("databases.recoveryExportFailure", {
      reason: item.failureReason,
    });
  }
  switch (item.status) {
    case "created":
    case "running":
      return t("databases.recoveryExportPreparing");
    case "expiring":
    case "expired":
      return t("databases.recoveryExportExpired");
    default:
      return t("databases.recoveryExportUnavailable");
  }
}

function Field({ label, value }: { label: string; value: ReactNode }) {
  return (
    <div className="flex justify-between gap-4 border-b pb-2">
      <dt className="text-sm text-muted-foreground">{label}</dt>
      <dd className="text-right text-sm font-medium">{value}</dd>
    </div>
  );
}

function BackupList({
  title,
  items,
  emptyText,
}: {
  title: string;
  items: BackupItem[];
  emptyText: string;
}) {
  const { t } = useTranslations();
  return (
    <div className="space-y-2">
      <h4 className="text-sm font-medium">{title}</h4>
      {items.length === 0 ? (
        <p className="text-sm text-muted-foreground">{emptyText}</p>
      ) : (
        <ul className="space-y-1">
          {items.map((b) => (
            <li
              key={b.id}
              className="flex items-center justify-between gap-3 rounded-md border px-3 py-2"
            >
              <code className="truncate font-mono text-xs">{b.id}</code>
              {/* The id gives way, so a phone keeps the age on one line
                  instead of one character per line (w3/121). */}
              <div className="flex shrink-0 items-center gap-2">
                <RelativeAge
                  value={b.createdAt}
                  className="text-xs text-muted-foreground"
                />
                <Badge variant="outline">
                  {backupStatusLabel(b.status, t)}
                </Badge>
              </div>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
