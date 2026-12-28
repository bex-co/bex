import { Link } from "@tanstack/react-router";
import { OctagonAlert, TriangleAlert } from "lucide-react";
import { withSupport } from "@/common/lib/with-support";
import { useTranslations } from "@/common/hooks/use-translations";
import {
  PLACEHOLDER_SENTINEL,
  aroundPlaceholder,
  withNodes,
} from "@/common/lib/i18n-placeholder";
import { useDatabaseInstanceTypes } from "@/features/databases/hooks/use-database-instance-types";
import { useDatabaseStorage } from "@/features/databases/hooks/use-database-storage";
import {
  STORAGE_FULL_REASON,
  STORAGE_FULL_UNAVAILABLE_REASON,
} from "@/features/databases/lib/labels";
import { isSuspended } from "@/features/databases/lib/status";
import {
  almostFullAction,
  storageAlmostFull,
} from "@/features/databases/lib/storage";
import type { DatabaseDetailView } from "@/features/databases/types";

const LINK_CLASS = "font-medium underline underline-offset-2";

/**
 * Render's almost-full warning (w3/m656,
 * docs/render-artifacts/postgres-dashboard.md § Almost-full warning), at the
 * top of a database's Info, Plan and Recovery pages. It shows only once the
 * usage is read and Render's rule holds, so no pending frame draws it.
 */
export function DatabaseStorageAlert({
  database,
}: {
  database: DatabaseDetailView;
}) {
  const usage = useDatabaseStorage(database.id);
  if (!storageAlmostFull(usage)) return null;
  return <StorageAlmostFull database={database} />;
}

function StorageAlmostFull({ database }: { database: DatabaseDetailView }) {
  const { t } = useTranslations();
  // Render's words for a plan whose storage is fixed.
  const action = useStorageAction(
    database,
    "databases.storageAlmostFullUpgrade",
  );
  if (!action) return null;
  const [before, after] = aroundPlaceholder(
    t("databases.storageAlmostFull", { action: PLACEHOLDER_SENTINEL }),
  );
  return (
    <div
      role="alert"
      className="flex items-start gap-3 rounded-lg border border-amber-500/40 bg-amber-500/10 px-4 py-3 text-sm"
    >
      <TriangleAlert
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-amber-600 dark:text-amber-400"
      />
      <p>
        {before}
        {action}
        {after}
      </p>
    </div>
  );
}

/**
 * The way to more storage, Render's three endings: a link to the Plan page's
 * Storage control (`/plan#storage`), to a fixed plan's picker (`/plan`), or
 * the support sentence. Null until the catalog is read, since the ending
 * depends on the plan.
 */
function useStorageAction(
  database: DatabaseDetailView,
  upgradeKey:
    "databases.storageAlmostFullUpgrade" | "databases.storageFullUpgrade",
) {
  const { t } = useTranslations();
  const { instanceTypes, loading } = useDatabaseInstanceTypes();
  if (loading && instanceTypes.length === 0) return null;
  const action = almostFullAction(
    database,
    instanceTypes.find((it) => it.id === database.plan),
  );
  if (action === "support") {
    return withSupport((values) =>
      t("databases.storageAlmostFullSupport", values),
    );
  }
  return (
    <Link
      to="/databases/$databaseId/plan"
      params={{ databaseId: database.id }}
      hash={action === "increaseStorage" ? "storage" : undefined}
      className={LINK_CLASS}
    >
      {t(
        action === "increaseStorage"
          ? "databases.storageAlmostFullIncrease"
          : upgradeKey,
      )}
    </Link>
  );
}

/**
 * Why a database bex suspended because its storage was full is suspended
 * (w6/m730), at the top of its Info page: Render's "Running out of storage"
 * steps, Resume Database (the danger zone's button at the bottom of the page)
 * and then more storage, within the window before it is suspended again. A
 * resumed database that is still down for want of space reads the second
 * step alone (t005): it stays down until its storage grows. A Free database
 * reads both halves of that step, since a plan change adds no storage.
 */
export function DatabaseStorageFullNotice({
  database,
}: {
  database: DatabaseDetailView;
}) {
  const suspended = isSuspended(database);
  if (suspended && database.statusReasonCode === STORAGE_FULL_REASON) {
    return <StorageFull database={database} down={false} />;
  }
  if (
    !suspended &&
    database.statusReasonCode === STORAGE_FULL_UNAVAILABLE_REASON
  ) {
    return <StorageFull database={database} down />;
  }
  return null;
}

function StorageFull({
  database,
  down,
}: {
  database: DatabaseDetailView;
  down: boolean;
}) {
  const { t } = useTranslations();
  const action = useStorageAction(database, "databases.storageFullUpgrade");
  if (!action) return null;
  const body = down
    ? withNodes({ action }, (values) =>
        t("databases.storageFullUnavailable", values),
      )
    : withNodes(
        {
          resume: (
            <a href="#danger-zone" className={LINK_CLASS}>
              {t("databases.dangerResume")}
            </a>
          ),
          action,
        },
        (values) => t("databases.storageFullSuspended", values),
      );
  return (
    <div
      role="alert"
      className="flex items-start gap-3 rounded-lg border border-destructive/40 bg-destructive/10 px-4 py-3 text-sm"
    >
      <OctagonAlert
        aria-hidden="true"
        className="mt-0.5 size-4 shrink-0 text-destructive"
      />
      <div className="space-y-1">
        <p className="font-medium">
          {t(
            down
              ? "databases.storageFullUnavailableTitle"
              : "databases.storageFullTitle",
          )}
        </p>
        <p>{body}</p>
      </div>
    </div>
  );
}
