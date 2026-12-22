import { Navigate } from "@tanstack/react-router";
import { DatabaseVersionUpgrade } from "@/features/databases/components/database-version-upgrade";
import { useDatabaseDetail } from "@/features/databases/lib/database-detail";
import { versionUpgradeEligible } from "@/features/databases/lib/version-upgrade";

/**
 * A Postgres database's guided version-upgrade page, Render's
 * `/d/<id>/version-upgrade` (w3/m676), which Info's version row opens. Render
 * offers it on a paid primary only and draws nothing for any other database;
 * bex sends a free database's link on to Info, where its version is.
 *
 * A read replica's id draws the layout with nothing under its header, as
 * Render's VersionUpgrade draws nothing for a replica (w6/m1160): no versions,
 * no steps, and so no read and no write. A replica is upgraded with its
 * primary.
 */
export function DatabaseVersionUpgradePage() {
  const { database } = useDatabaseDetail();
  if (database.primaryPostgresId) return null;
  if (!versionUpgradeEligible(database)) {
    return (
      <Navigate
        to="/databases/$databaseId"
        params={{ databaseId: database.id }}
        replace
      />
    );
  }
  return <DatabaseVersionUpgrade database={database} />;
}
