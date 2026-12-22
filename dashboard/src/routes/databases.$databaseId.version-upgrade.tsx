import { createFileRoute } from "@tanstack/react-router";
import { DatabaseVersionUpgradeSkeleton } from "@/common/components/route-skeletons";
import { databasePageHead } from "@/features/databases/lib/database-page-head";
import { DatabaseVersionUpgradePage } from "@/features/databases/pages/database-version-upgrade-page";
import { replicaLandsOnInfo } from "@/features/databases/lib/database-pages";

/**
 * A Postgres database's guided version-upgrade page, Render's
 * `/d/<id>/version-upgrade` (w3/m676). Like Render's, it has no sidebar
 * entry: Info's version row and the Info banners open it. A read replica is
 * upgraded with its primary, so its id lands on its Info (w6/m1158).
 */
export const Route = createFileRoute("/databases/$databaseId/version-upgrade")({
  beforeLoad: replicaLandsOnInfo,
  head: databasePageHead("databases.versionUpgradeHeading"),
  component: DatabaseVersionUpgradePage,
  pendingComponent: DatabaseVersionUpgradeSkeleton,
});
