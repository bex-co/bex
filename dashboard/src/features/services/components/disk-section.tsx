import { ServiceTabDescription } from "@/features/services/components/service-tab-description";
import {
  CheckCircle2,
  HardDrive,
  Info,
  Loader2,
  Pencil,
  TriangleAlert,
} from "lucide-react";
import { useCallback, useRef, useState, type RefObject } from "react";

import { RefreshErrorNotice } from "@/common/components/refresh-error-notice";
import {
  Alert,
  AlertDescription,
  AlertTitle,
} from "@/common/components/ui/alert";
import { withSupport } from "@/common/lib/with-support";
import { Button } from "@/common/components/ui/button";
import {
  Card,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/common/components/ui/card";
import { Input } from "@/common/components/ui/input";
import { Label } from "@/common/components/ui/label";
import {
  PanelCenteredState,
  PanelCenteredStateSkeleton,
} from "@/common/components/panel-states";
import { Skeleton } from "@/common/components/ui/skeleton";
import { useCapabilities } from "@/features/capabilities/hooks/use-capabilities";
import { PermissionTooltip } from "@/features/capabilities/components/permission-tooltip";
import { useAdminOnlyActions } from "@/features/capabilities/hooks/use-admin-only-actions";
import {
  type DiskRestoreStatus,
  type DiskView,
  useDisk,
  useDiskMutations,
  useDiskSnapshotHealth,
  type DiskSnapshotFailureStage,
  useDiskSnapshots,
  type UseDiskSnapshotHealthResult,
} from "@/features/services/hooks/use-disks";
import { ConfirmDialog } from "@/common/components/confirm-dialog";
import { DiskRecentMetrics } from "@/features/services/components/disk-recent-metrics";
import { ActivityGate } from "@/features/capabilities/components/activity-gate";
import { useUnsavedChangesWarning } from "@/common/providers/unsaved-changes-context";
import { withNodes } from "@/common/lib/i18n-placeholder";
import { useFocusNext } from "@/common/hooks/use-focus-next";
import { useTranslations } from "@/common/hooks/use-translations";
import { LocalDateTime } from "@/common/components/local-time";
import { useLocalDateTime } from "@/common/hooks/use-local-date";
import {
  hasGraphQLErrorCode,
  mutationErrorMessage,
} from "@/common/lib/graphql-error";
import {
  DISK_DEFAULT_SIZE_GB,
  DISK_MAX_SIZE_GB,
  DISK_MIN_SIZE_GB,
  diskAttachIneligibleReason,
  diskGrowError,
  diskMountPathError,
  diskSizeError,
  opensDiskUpgradeDialog,
} from "@/features/services/lib/disk";
import {
  DiskSizeControl,
  DiskWarnings,
} from "@/features/services/components/disk-fields";
import { ServiceUpgradeDialog } from "@/features/services/components/service-upgrade-dialog";

/** Copy for each stage a failed nightly backup stops at (w6/m154). */
const DISK_SNAPSHOT_FAILURE_BODY = {
  read: "services.diskSnapshotsFailedReadBody",
  upload: "services.diskSnapshotsFailedUploadBody",
  config: "services.diskSnapshotsFailedConfigBody",
  other: "services.diskSnapshotsFailedOtherBody",
} as const satisfies Record<DiskSnapshotFailureStage, string>;

/** Mirrors apps.DiskSnapshotsNotConfiguredCode (lego/backend/internal/apps/disk_snapshots.go). */
const DISK_SNAPSHOTS_NOT_CONFIGURED = "DISK_SNAPSHOTS_NOT_CONFIGURED";

/**
 * The Disk tab (docs/ADR082-persistent-disks.md D6).
 *
 * Deliberately mirrors the Render page captured in
 * docs/render-artifacts/disks.md: an empty-state card quoting the rate, an
 * inline add form (mount path + size, no name field), the five-bullet warning
 * list, and 1/5/10/50/100 GB quick-select chips defaulting to 10. The one
 * divergence is the price — bex's own $0.175/GB-month rather than Render's
 * $0.25.
 */

/**
 * The phrase a tenant must type to run an irreversible disk action, in the same
 * `sudo <verb> <what>` shape the service-delete card uses
 * (features/services/lib/service-type.ts). The mount path identifies the disk:
 * it is what the tab shows, and a service has at most one disk, so there is
 * nothing else to confuse it with. ADR082 D6 requires this on restore — a
 * restore silently discards every byte written since the snapshot, and unlike
 * a delete there is no second signal (no vanished resource) that it happened.
 */
function diskSudoPhrase(verb: "restore" | "delete", disk: DiskView): string {
  return `sudo ${verb} disk ${disk.mountPath}`;
}

export function DiskSection({
  serviceId,
  plan,
  runningPlan = null,
  deployApplying = false,
  serviceType,
  numInstances = 1,
  autoscalingEnabled = false,
}: {
  serviceId: string;
  plan: string | null;
  runningPlan?: string | null;
  /** A deploy in flight already carries the saved plan (`deployAppliesSavedPlan`), so no other deploy is asked for. */
  deployApplying?: boolean;
  serviceType: string | null;
  numInstances?: number | null;
  autoscalingEnabled?: boolean;
}) {
  const { t } = useTranslations();
  // Render's Disk tab on Free is its upgrade dialog alone (w1/m693), before
  // any disk is read.
  const upgrade = opensDiskUpgradeDialog({
    type: serviceType,
    plan,
    runningPlan,
  });
  const { disk, loading, error, stale, refetch } = useDisk(serviceId, {
    skip: upgrade,
  });
  const mutations = useDiskMutations(serviceId, refetch);
  const capabilities = useCapabilities();
  const { canCreate } = capabilities;
  // Eligibility mirrors bex-api's validateDisk up front: long-running type,
  // paid running and saved compute plans (App.RunningTier), single instance,
  // and autoscaling off.
  const ineligibleKey = diskAttachIneligibleReason({
    serviceType,
    plan,
    runningPlan,
    deployApplying,
    numInstances,
    autoscalingEnabled,
  });
  const wrongType = ineligibleKey === "services.diskUnsupportedType";
  const eligible = ineligibleKey === null;
  const ineligibleReason = ineligibleKey ? t(ineligibleKey) : "";
  // Persistent disk actions follow the service's serverActions projection
  // (w35/m823): in a protected environment a Developer sees Add Disk, Delete
  // Disk, and Restore disabled with Render's "This action is limited to
  // admins." while Edit/Increase size stays open.
  // The rows also name a disk already attached, a restore in progress and
  // what keeps a disk off the service (w27/m1143), so each change of those
  // asks again.
  const health = useDiskSnapshotHealth(disk?.id ?? null);
  const diskActions = useAdminOnlyActions(
    "service",
    upgrade || wrongType ? null : serviceId,
    [disk?.id, health.restoring, numInstances, autoscalingEnabled].join(" "),
  );
  const addReason = eligible ? diskActions("add_disk") : undefined;
  const updateReason = diskActions("update_disk");
  const deleteReason = diskActions("delete_disk");
  const restoreReason = diskActions("restore_disk_snapshot");
  // Adding or deleting the disk replaces the card its button was on.
  const editRef = useRef<HTMLButtonElement>(null);
  const addRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();

  if (upgrade) {
    return (
      <div className="space-y-6">
        <ServiceTabDescription>
          {t("services.diskDescription")}
        </ServiceTabDescription>
        <ServiceUpgradeDialog serviceId={serviceId} feature="disk" />
      </div>
    );
  }

  // Render's Disk tab is FOUR cards in a fixed order — Recent Metrics, Disk
  // Configuration, Snapshots, Delete Disk (live capture 2026-08-24, the
  // with-disk state docs/render-artifacts/disks.md could not walk before a disk
  // existed). Metrics lead because "is it filling up?" is the question a tenant
  // opens this tab to answer; delete trails in its own card because it destroys
  // data and should not sit one mis-click from the size field.
  //
  // A diskless service collapses to the single add card: there is no usage to
  // chart, nothing to snapshot, and nothing to delete.
  // The tab's name is the detail layout's heading, so a diskless page leads
  // with its description, as Environment and Shell do, not a card that
  // repeated "Disk" under the "Disk" heading.
  if (loading && !disk) {
    return (
      <div className="space-y-6">
        <ServiceTabDescription>
          {t("services.diskDescription")}
        </ServiceTabDescription>
        <Card>
          <CardContent>
            <PanelCenteredStateSkeleton />
          </CardContent>
        </Card>
      </div>
    );
  }

  if (!disk) {
    return (
      <div className="space-y-6">
        <ServiceTabDescription>
          {t("services.diskDescription")}
        </ServiceTabDescription>
        <Card>
          <CardContent>
            {error && !stale ? (
              <PanelCenteredState
                icon={<HardDrive className="size-6" />}
                title={t("services.diskLoadErrorTitle")}
                body={mutationErrorMessage(error, t("common.loadErrorRetry"))}
              />
            ) : (
              <AddDiskForm
                addRef={addRef}
                eligible={eligible}
                ineligibleReason={ineligibleReason}
                canCreate={canCreate}
                addReason={addReason}
                busy={mutations.busy}
                addError={mutations.addError}
                clearAddError={mutations.clearAddError}
                onAdd={async (input) => {
                  const added = await mutations.addDisk(input);
                  if (added) focusNext(() => editRef.current);
                  return added;
                }}
              />
            )}
          </CardContent>
        </Card>
      </div>
    );
  }

  return (
    <div className="space-y-6">
      {stale ? <RefreshErrorNotice onRetry={refetch} /> : null}
      {
        <>
          {/* Render's Disk page Recent Metrics card (w37/018): one Disk Usage
              chart over the card's own 48 hours, with no range picker. Usage is
              a service metric, so it stays hidden for a role that may not view
              it (w9/m621). */}
          <ActivityGate fallback={null}>
            <DiskRecentMetrics
              key={serviceId}
              serviceId={serviceId}
              sizeGB={disk.sizeGB}
            />
          </ActivityGate>
          <Card>
            <CardHeader>
              <CardTitle>{t("services.diskConfigTitle")}</CardTitle>
              <CardDescription>
                {t("services.diskConfigDescription")}
              </CardDescription>
            </CardHeader>
            <CardContent>
              <AttachedDisk
                key={disk.id}
                editRef={editRef}
                disk={disk}
                mutations={mutations}
                canCreate={canCreate}
                updateReason={updateReason}
              />
            </CardContent>
          </Card>
          <SnapshotsCard
            disk={disk}
            mutations={mutations}
            canCreate={canCreate}
            health={health}
            restoreReason={restoreReason}
          />
          {canCreate ? (
            <DeleteDiskCard
              disk={disk}
              onDelete={async (id) => {
                const deleted = await mutations.deleteDisk(id);
                if (deleted) focusNext(() => addRef.current);
                return deleted;
              }}
              busy={mutations.busy}
              deleteReason={deleteReason}
            />
          ) : null}
        </>
      }
    </div>
  );
}

function AddDiskForm({
  addRef,
  eligible,
  ineligibleReason,
  canCreate,
  addReason,
  busy,
  addError,
  clearAddError,
  onAdd,
}: {
  addRef: RefObject<HTMLButtonElement | null>;
  eligible: boolean;
  /** Why the form is unavailable — shown in place of the invitation copy. */
  ineligibleReason: string;
  canCreate: boolean;
  addReason?: string;
  busy: boolean;
  addError: string | null;
  clearAddError: () => void;
  onAdd: (input: { mountPath: string; sizeGB: number }) => Promise<boolean>;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const [mountPath, setMountPath] = useState("");
  const [sizeGB, setSizeGB] = useState<number>(DISK_DEFAULT_SIZE_GB);
  const [invalid, setInvalid] = useState<string | null>(null);
  const mountPathRef = useRef<HTMLInputElement>(null);
  const focusNext = useFocusNext();
  // Checked as the size changes, as Render's form does: past 1 TB the field
  // sends the user to support before anything is sent.
  const sizeProblem = diskSizeError(sizeGB);

  if (!open || !eligible) {
    return (
      // The action sits in the empty state itself, a step under its copy,
      // not after the state's own bottom padding where it read as a
      // separate, orphaned control.
      <PanelCenteredState
        icon={<HardDrive className="size-6" />}
        title={t("services.diskEmptyTitle")}
        body={eligible ? t("services.diskEmptyBody") : ineligibleReason}
        action={
          canCreate ? (
            <PermissionTooltip reason={addReason}>
              <Button
                ref={addRef}
                onClick={() => {
                  if (addReason) return;
                  setOpen(true);
                  focusNext(() => mountPathRef.current);
                }}
                disabled={!eligible || busy || !!addReason}
              >
                {t("services.diskAddAction")}
              </Button>
            </PermissionTooltip>
          ) : undefined
        }
      />
    );
  }

  const submit = async () => {
    if (busy || addReason) return;
    const path = mountPath.trim();
    const problem = diskMountPathError(path);
    if (problem) {
      setInvalid(t(problem));
      return;
    }
    setInvalid(null);
    if (sizeProblem) {
      document.getElementById("disk-size")?.focus();
      return;
    }
    if (await onAdd({ mountPath: path, sizeGB })) {
      setOpen(false);
      setMountPath("");
      setSizeGB(DISK_DEFAULT_SIZE_GB);
    } else {
      // The reason stands under this field.
      focusNext(() => mountPathRef.current);
    }
  };

  return (
    // noValidate, as on the attached disk's form below.
    <form
      noValidate
      className="space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <DiskWarnings />
      <div className="space-y-2">
        <Label htmlFor="disk-mount-path">
          {t("services.diskMountPathLabel")}
        </Label>
        <p className="text-sm text-muted-foreground">
          {t("services.diskMountPathHint")}
        </p>
        <Input
          ref={mountPathRef}
          id="disk-mount-path"
          placeholder="/var/data"
          value={mountPath}
          onChange={(e) => {
            setMountPath(e.target.value);
            setInvalid(null);
            clearAddError();
          }}
          aria-invalid={invalid !== null || addError !== null}
          aria-describedby={
            invalid || addError ? "disk-mount-path-error" : undefined
          }
        />
        {invalid || addError ? (
          <p
            id="disk-mount-path-error"
            role="alert"
            className="text-sm text-destructive"
          >
            {invalid ?? addError}
          </p>
        ) : null}
      </div>
      <div className="space-y-2">
        <Label htmlFor="disk-size">{t("services.diskSizeLabel")}</Label>
        <p className="text-sm text-muted-foreground">
          {t("services.diskSizeHint")}
        </p>
        <DiskSizeControl
          id="disk-size"
          value={sizeGB}
          onChange={setSizeGB}
          invalid={sizeProblem !== null}
          describedBy={sizeProblem ? "disk-size-error" : undefined}
        />
        {sizeProblem ? (
          <p
            id="disk-size-error"
            role="alert"
            className="text-sm text-destructive"
          >
            {withSupport((values) =>
              t(sizeProblem, {
                ...values,
                min: String(DISK_MIN_SIZE_GB),
                max: String(DISK_MAX_SIZE_GB),
              }),
            )}
          </p>
        ) : null}
      </div>
      <div className="flex gap-2">
        <Button
          type="button"
          variant="outline"
          onClick={() => {
            setOpen(false);
            focusNext(() => addRef.current);
          }}
          disabled={busy}
        >
          {t("common.cancel")}
        </Button>
        <PermissionTooltip reason={addReason}>
          <Button type="submit" disabled={busy || !!addReason}>
            {t("services.diskAddAction")}
          </Button>
        </PermissionTooltip>
      </div>
    </form>
  );
}

function AttachedDisk({
  editRef,
  disk,
  mutations,
  canCreate,
  updateReason,
}: {
  editRef: RefObject<HTMLButtonElement | null>;
  disk: DiskView;
  mutations: ReturnType<typeof useDiskMutations>;
  canCreate: boolean;
  updateReason?: string;
}) {
  const { t } = useTranslations();
  // The field's text as typed, so a blank one is not a 0. Null until the user
  // edits the input, so out-of-band disk.sizeGB updates from polling stay live
  // while clean without clobbering an active draft (w35/m827).
  const [draftSize, setDraftSize] = useState<string | null>(null);
  // Render keeps both fields inert until you press Edit, so the size box is
  // never a live control you can nudge by accident on a page you opened to read.
  // Growing a volume is irreversible — you cannot shrink it back — so the extra
  // click is the point, not friction to design away.
  const [editing, setEditing] = useState(false);
  const sizeText = draftSize ?? String(disk.sizeGB);
  const isDirty = Number(sizeText) !== disk.sizeGB;
  // Render's Disk page stops a grow at 1 TB too, so a disk support raised
  // past it cannot be grown here at all.
  const sizeProblem = editing ? diskGrowError(sizeText, disk.sizeGB) : null;
  const canGrow = isDirty && !sizeProblem && !mutations.busy && !updateReason;

  const sizeInputRef = useRef<HTMLInputElement>(null);
  const sizeControl = useCallback(() => sizeInputRef.current, []);
  const growRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  useUnsavedChangesWarning(
    isDirty && !mutations.busy,
    t("services.diskSizeLabel"),
    sizeControl,
  );

  const stopEditing = () => {
    setDraftSize(null);
    setEditing(false);
    focusNext(() => editRef.current);
  };

  const grow = async () => {
    if (!canGrow) return;
    if (await mutations.growDisk(disk.id, Number(sizeText))) stopEditing();
    else focusNext(() => growRef.current);
  };

  return (
    // noValidate: the field names its own problem, in the user's language,
    // instead of the browser's bubble.
    <form
      noValidate
      className="space-y-6"
      onSubmit={(e) => {
        e.preventDefault();
        void grow();
      }}
    >
      <ConfigRow
        label={t("services.diskMountPathLabel")}
        help={t("services.diskMountPathHint")}
        htmlFor="disk-mount-path-value"
      >
        {/* Read-only, like Render's: the mount path is baked into the running
            pod's volume mount, so changing it is a detach and re-attach, not an
            edit. Rendering it as a disabled field rather than plain text says
            "this is a setting, and it is fixed" in one glance. */}
        <Input
          id="disk-mount-path-value"
          value={disk.mountPath}
          readOnly
          className="font-mono"
        />
      </ConfigRow>

      <ConfigRow
        label={t("services.diskSizeLabel")}
        help={t("services.diskSizeHint")}
        htmlFor="disk-grow"
      >
        <div className="flex items-center gap-2">
          <Input
            ref={sizeInputRef}
            id="disk-grow"
            type="number"
            // Grow-only: the control cannot even express a shrink, which the
            // API, the store, and the CRD would each refuse anyway.
            min={disk.sizeGB}
            max={DISK_MAX_SIZE_GB}
            disabled={!editing}
            // Not disabled while it saves: Enter leaves the keyboard here.
            readOnly={mutations.busy}
            value={sizeText}
            onChange={(e) => {
              const next = e.target.value;
              setDraftSize(next === String(disk.sizeGB) ? null : next);
            }}
            aria-invalid={sizeProblem !== null}
            aria-describedby={sizeProblem ? "disk-grow-error" : undefined}
          />
          <span className="shrink-0 text-sm text-muted-foreground">
            {t("services.diskSizeUnit")}
          </span>
        </div>
        {sizeProblem ? (
          <p
            id="disk-grow-error"
            role="alert"
            className="mt-2 text-sm text-destructive"
          >
            {withSupport((values) =>
              t(sizeProblem, { ...values, min: String(disk.sizeGB) }),
            )}
          </p>
        ) : null}
        {canCreate ? (
          <div className="mt-2 flex justify-end gap-2">
            {editing ? (
              <>
                <Button
                  type="button"
                  variant="ghost"
                  size="sm"
                  onClick={stopEditing}
                  disabled={mutations.busy}
                >
                  {t("common.cancel")}
                </Button>
                <PermissionTooltip reason={updateReason}>
                  <Button
                    ref={growRef}
                    type="submit"
                    size="sm"
                    disabled={!canGrow}
                  >
                    {t("services.diskGrowAction")}
                  </Button>
                </PermissionTooltip>
              </>
            ) : (
              <PermissionTooltip reason={updateReason}>
                <Button
                  ref={editRef}
                  type="button"
                  variant="ghost"
                  size="sm"
                  disabled={!!updateReason}
                  onClick={() => {
                    if (updateReason) return;
                    setEditing(true);
                    focusNext(() => sizeInputRef.current);
                  }}
                >
                  <Pencil className="size-3.5" />
                  {t("services.diskEditAction")}
                </Button>
              </PermissionTooltip>
            )}
          </div>
        ) : null}
      </ConfigRow>

      <p className="text-sm text-muted-foreground">
        {t("services.diskGrowHint")}
      </p>
    </form>
  );
}

/**
 * Render's settings row: the label and its explanation sit in a left column,
 * the control in a wider right one. Reading down the left column tells you what
 * the page can configure without your eye crossing into the values — which is
 * why Render uses it for settings and a plain dl for read-only facts.
 */
function ConfigRow({
  label,
  help,
  htmlFor,
  children,
}: {
  label: string;
  help: string;
  htmlFor: string;
  children: React.ReactNode;
}) {
  return (
    <div className="grid gap-2 sm:grid-cols-[minmax(0,18rem)_1fr] sm:gap-6">
      <div>
        <Label htmlFor={htmlFor} className="font-medium">
          {label}
        </Label>
        <p className="mt-1 text-sm text-muted-foreground">{help}</p>
      </div>
      <div>{children}</div>
    </div>
  );
}

/**
 * Render gives deletion its own card at the bottom of the page, with a sentence
 * saying what is lost, rather than an icon button in a header. Both the
 * distance and the explanation are deliberate: this button destroys a volume
 * and every byte on it.
 */
function DeleteDiskCard({
  disk,
  onDelete,
  busy,
  deleteReason,
}: {
  disk: DiskView;
  onDelete: (id: string) => Promise<boolean>;
  busy: boolean;
  deleteReason?: string;
}) {
  const { t } = useTranslations();
  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("services.diskDeleteCardTitle")}</CardTitle>
        <CardDescription>
          {t("services.diskDeleteCardDescription")}
        </CardDescription>
      </CardHeader>
      <CardContent>
        <DeleteDiskButton
          disk={disk}
          onDelete={onDelete}
          busy={busy}
          deleteReason={deleteReason}
        />
      </CardContent>
    </Card>
  );
}

function DeleteDiskButton({
  disk,
  onDelete,
  busy,
  deleteReason,
}: {
  disk: DiskView;
  onDelete: (id: string) => Promise<boolean>;
  busy: boolean;
  deleteReason?: string;
}) {
  const { t } = useTranslations();
  const [open, setOpen] = useState(false);
  const phrase = diskSudoPhrase("delete", disk);
  const deleteRef = useRef<HTMLButtonElement>(null);
  const focusNext = useFocusNext();
  const confirmDelete = async () => {
    if (!(await onDelete(disk.id))) focusNext(() => deleteRef.current);
  };
  return (
    <>
      <PermissionTooltip reason={deleteReason}>
        <Button
          ref={deleteRef}
          variant="destructive"
          size="sm"
          onClick={() => {
            if (!deleteReason) setOpen(true);
          }}
          disabled={busy || !!deleteReason}
        >
          {t("services.diskDeleteAction")}
        </Button>
      </PermissionTooltip>
      <ConfirmDialog
        open={open}
        onOpenChange={setOpen}
        title={t("services.diskDeleteTitle")}
        description={t("services.diskDeleteWarning")}
        phrase={phrase}
        confirmLabel={t("services.diskDeleteConfirm")}
        onConfirm={() => void confirmDelete()}
        pending={busy}
      />
    </>
  );
}

function SnapshotsCard({
  disk,
  mutations,
  canCreate,
  health,
  restoreReason,
}: {
  disk: DiskView;
  mutations: ReturnType<typeof useDiskMutations>;
  canCreate: boolean;
  health: UseDiskSnapshotHealthResult;
  restoreReason?: string;
}) {
  const { t } = useTranslations();
  const { snapshots, loading, error, stale } = useDiskSnapshots(disk.id);
  // Snapshots that should exist but don't (w6/m152) and active/latest restore
  // lifecycle status (w35/m826).
  const { warning, restore, refetch: refetchHealth } = health;
  const dueBy = useLocalDateTime(
    warning?.state === "overdue" ? warning.dueBy : null,
  );
  // Branch on the server's code, never on its prose: the message can be
  // sanitized in transit, and "not configured" must stay distinguishable from a
  // real outage no matter what words survive.
  const notConfigured = hasGraphQLErrorCode(
    error,
    DISK_SNAPSHOTS_NOT_CONFIGURED,
  );
  const [pending, setPending] = useState<string | null>(null);
  const withBoldDataLoss = (bodyKey: string, clauseKey: string) =>
    withNodes(
      {
        dataLoss: (
          <strong className="font-semibold text-foreground">
            {t(clauseKey)}
          </strong>
        ),
      },
      (values) => t(bodyKey, values),
    );

  return (
    <Card>
      <CardHeader>
        <CardTitle>{t("services.diskSnapshotsTitle")}</CardTitle>
        <CardDescription>
          {withBoldDataLoss(
            "services.diskSnapshotsDescription",
            "services.diskSnapshotsDataLossWarning",
          )}
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {/* Render's 24-hour automatic snapshot cadence info banner
            (docs/render-artifacts/disks.md:30, w35/m827). */}
        <Alert role="note">
          <Info aria-hidden="true" />
          <AlertDescription className="text-foreground">
            {t("services.diskSnapshotsCadenceNotice")}
          </AlertDescription>
        </Alert>
        {/* Render's own warning, and the most important thing on this page. */}
        <p className="rounded-md border border-amber-500/40 bg-amber-500/5 p-3 text-sm text-muted-foreground">
          {t("services.diskRestoreDatabaseWarning")}
        </p>
        {restore ? <RestoreStatusAlert restore={restore} /> : null}
        {warning ? (
          <Alert variant="destructive">
            <TriangleAlert />
            {warning.state === "failing" ? (
              <>
                <AlertTitle>
                  {t("services.diskSnapshotsFailedTitle")}
                </AlertTitle>
                <AlertDescription>
                  {withSupport(
                    (values) =>
                      t(DISK_SNAPSHOT_FAILURE_BODY[warning.stage], values),
                    { sentence: warning.stage === "config" },
                  )}
                </AlertDescription>
              </>
            ) : warning.state === "unavailable" ? (
              <>
                <AlertTitle>
                  {t("services.diskSnapshotsNotRunningTitle")}
                </AlertTitle>
                <AlertDescription>
                  {withSupport(
                    (values) =>
                      t("services.diskSnapshotsNotRunningBody", values),
                    { sentence: true },
                  )}
                </AlertDescription>
              </>
            ) : (
              <>
                <AlertTitle>
                  {t("services.diskSnapshotsOverdueTitle")}
                </AlertTitle>
                <AlertDescription>
                  {withSupport((values) =>
                    t("services.diskSnapshotsOverdueBody", {
                      ...values,
                      dueBy: dueBy ?? "",
                    }),
                  )}
                </AlertDescription>
              </>
            )}
          </Alert>
        ) : null}
        {loading && snapshots.length === 0 ? (
          // The likeliest answer is the empty state, so its own box (invisible,
          // same copy, same width) holds the height and bars sit over its
          // icon, title and body: no snapshot rows are invented, and the
          // Delete-disk card below does not move on arrival (w4/447).
          <div
            role="status"
            aria-label={t("common.loading")}
            className="relative"
            data-snapshots-loading
          >
            <div aria-hidden="true" className="invisible">
              <PanelCenteredState
                icon={<HardDrive className="size-6" />}
                title={t("services.diskSnapshotsEmptyTitle")}
                body={t("services.diskSnapshotsEmptyBody")}
              />
            </div>
            <div
              aria-hidden="true"
              className="absolute inset-0 flex flex-col items-center justify-center gap-2"
            >
              <Skeleton className="size-8 rounded-full" />
              <Skeleton className="h-5 w-40" />
              <Skeleton className="h-4 w-64 max-w-full" />
            </div>
          </div>
        ) : notConfigured ? (
          // Not a failure: this deployment never wired an object store for disk
          // snapshots (ADR082 D5). Say so plainly and name whose job it is —
          // rendering the raw server message here is what put "internal error"
          // in front of tenants whose services were perfectly healthy.
          <PanelCenteredState
            icon={<HardDrive className="size-6" />}
            title={t("services.diskSnapshotsNotConfiguredTitle")}
            body={t("services.diskSnapshotsNotConfiguredBody")}
          />
        ) : error && !stale ? (
          <PanelCenteredState
            icon={<HardDrive className="size-6" />}
            title={t("services.diskSnapshotsUnavailableTitle")}
            body={mutationErrorMessage(error, t("common.loadErrorRetry"))}
          />
        ) : snapshots.length === 0 ? (
          warning ? null : (
            <PanelCenteredState
              icon={<HardDrive className="size-6" />}
              title={t("services.diskSnapshotsEmptyTitle")}
              body={t("services.diskSnapshotsEmptyBody")}
            />
          )
        ) : (
          <ul className="divide-y">
            {snapshots.map((snapshot) => (
              <li
                key={snapshot.snapshotKey}
                className="flex items-center justify-between gap-4 py-3"
              >
                <LocalDateTime
                  value={snapshot.createdAt}
                  className="text-sm"
                  as="span"
                />
                {canCreate ? (
                  <PermissionTooltip reason={restoreReason}>
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={() => {
                        if (!restoreReason) setPending(snapshot.snapshotKey);
                      }}
                      disabled={mutations.busy || !!restoreReason}
                    >
                      {t("services.diskRestoreAction")}
                    </Button>
                  </PermissionTooltip>
                ) : null}
              </li>
            ))}
          </ul>
        )}
      </CardContent>
      <ConfirmDialog
        open={pending !== null}
        onOpenChange={(next) => !next && setPending(null)}
        title={t("services.diskRestoreTitle")}
        description={withBoldDataLoss(
          "services.diskRestoreWarning",
          "services.diskRestoreDataLossClause",
        )}
        phrase={diskSudoPhrase("restore", disk)}
        confirmLabel={t("services.diskRestoreConfirm")}
        onConfirm={() => {
          const target = pending;
          setPending(null);
          if (!target) return;
          void mutations.restoreSnapshot(disk.id, target).then((ok) => {
            if (ok) void refetchHealth();
          });
        }}
      />
    </Card>
  );
}

function RestoreStatusAlert({ restore }: { restore: DiskRestoreStatus }) {
  const { t } = useTranslations();
  const completedAt = useLocalDateTime(
    restore.state === "succeeded" ? restore.completedAt : null,
  );
  const icon =
    restore.state === "failed" ? (
      <TriangleAlert />
    ) : restore.state === "succeeded" ? (
      <CheckCircle2 />
    ) : (
      <Loader2 className="animate-spin" />
    );
  const title =
    restore.state === "pending"
      ? t("services.diskRestorePendingTitle")
      : restore.state === "running"
        ? t("services.diskRestoreRunningTitle")
        : restore.state === "failed"
          ? t("services.diskRestoreFailedTitle")
          : t("services.diskRestoreSucceededTitle");
  const body =
    restore.state === "pending" || restore.state === "running"
      ? t("services.diskRestoreActiveBody")
      : restore.state === "failed"
        ? t(
            restore.reason === "DiskRestoreRefused"
              ? "services.diskRestoreRefusedBody"
              : "services.diskRestoreFailedBody",
          )
        : completedAt
          ? t("services.diskRestoreSucceededBody", { completedAt })
          : t("services.diskRestoreSucceededBodyNoTime");

  return (
    <Alert
      variant={restore.state === "failed" ? "destructive" : "default"}
      data-disk-restore-state={restore.state}
    >
      {icon}
      <AlertTitle>{title}</AlertTitle>
      <AlertDescription>{body}</AlertDescription>
    </Alert>
  );
}
