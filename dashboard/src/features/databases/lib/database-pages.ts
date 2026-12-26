import { useLayoutEffect } from "react";
import { useLocation, useNavigate } from "@tanstack/react-router";
import {
  databasePageRoute,
  type DatabasePagePath,
} from "@/features/databases/components/database-nav";
import { splatParts } from "@/common/lib/render-alias";
import { readReplicaPrimaryId } from "@/features/databases/lib/read-replicas";
import { DATASTORE_LOG_STREAM_ANCHOR } from "@/features/observability/lib/log-stream-anchors";
import {
  metricsPeriodSearch,
  type RangePresetID,
} from "@/features/metrics/lib/range";

/**
 * Anchors for an Info card that bex's Info page gives another id, mirroring
 * `KEY_VALUE_HASH_ALIASES` for `#compute`. Render ids each card after its
 * title (its `Block`), so `#general` and `#connections` are bex's `#metadata`
 * and `#connection`, and `#credentials`, the credentials card's id while
 * Render titles it Credentials, is bex's `#credential-rotation` (w6/m1096).
 * Render's `urls` chunk links `/d/<id>#delete-database` (bex's delete action
 * lives in `#danger-zone`, w3/147). The Access control card that held the
 * credentials and the IP allow list until w6/m1096 left `#access-control`
 * behind, which lands on its first successor.
 */
export const DATABASE_HASH_ALIASES: Readonly<Record<string, string>> = {
  general: "metadata",
  connections: "connection",
  credentials: "credential-rotation",
  "access-control": "credential-rotation",
  "delete-database": "danger-zone",
};

/**
 * The old single page's section anchors whose cards left Info when it split
 * into Render's pages (w3/m641), and Render's `#storage` (w3/m656), with the
 * page each card lives on now. The
 * other anchors (`#metadata`, `#connection`, `#credential-rotation`,
 * `#networking`, `#sql-console`, `#danger-zone`, and the aliases above) name
 * cards still on Info.
 */
const MOVED_ANCHORS: Readonly<Record<string, DatabasePagePath>> = {
  "high-availability": "/plan",
  plan: "/plan",
  // Render's anchor for the storage control, on Plan (w3/m656).
  storage: "/plan",
  metrics: "/metrics",
  insights: "/metrics",
  apps: "/apps",
  recovery: "/recovery",
};

/** The page an old Overview anchor's card moved to, or null if it is Info's. */
export function movedAnchorPage(hash: string): DatabasePagePath | null {
  const id = hash.replace(/^#/, "");
  return Object.hasOwn(MOVED_ANCHORS, id) ? MOVED_ANCHORS[id] : null;
}

/** Where a sub-path of `/databases/<id>/` with no page of its own lands. */
export interface DatabaseSubpathLanding {
  /** The page; null is the bare URL, Info. */
  page: DatabasePagePath | null;
  /** The section to scroll to, unless the link carries a hash of its own. */
  hash?: string;
  /** Search keys the landing sets over the link's own query. */
  search?: { range: RangePresetID } | { restore: true };
}

/**
 * Render's sub-paths that bex has no page for, sent where their control is
 * (docs/render-artifacts/postgres-dashboard.md): `/upgrade` replaces itself
 * with `/plan` on Render too; `/high-availability-upgrade`, which a primary's
 * Render also sends to `/plan`, lands on Plan's High Availability card;
 * `/metrics/<period>` is Render's other Metrics route, on the window its
 * period table maps the period to (w3/m707); `/recovery/new/database` opens
 * the Recovery page's restore-to-new-instance dialog (w3/148). Anything else
 * lands on Info, as Render's `*` route shows Info. `/version-upgrade` is a
 * page of its own since w3/m676.
 */
export function databaseSubpathLanding(
  splat: string | undefined,
): DatabaseSubpathLanding {
  const parts = splatParts(splat);
  const [first, second, third] = parts;
  switch (first) {
    case "upgrade":
      return { page: "/plan" };
    case "high-availability-upgrade":
      return { page: "/plan", hash: "high-availability" };
    case "metrics":
      return { page: "/metrics", search: metricsPeriodSearch(second) };
    case "recovery":
      return parts.length === 3 && second === "new" && third === "database"
        ? { page: "/recovery", search: { restore: true } }
        : { page: null };
    default:
      return { page: null };
  }
}

/**
 * The read replica whose Log Stream section an old anchor on its Postgres's
 * Info names, `#service-log-stream-<replica id>` (w2/m1102), or null. The
 * section is on the replica's own Info since w6/m1158.
 */
export function movedReplicaLogStream(
  hash: string,
  databaseId: string,
): string | null {
  const prefix = `${DATASTORE_LOG_STREAM_ANCHOR}-`;
  const id = hash.replace(/^#/, "");
  if (!id.startsWith(prefix)) return null;
  const replicaId = id.slice(prefix.length);
  return readReplicaPrimaryId(replicaId) === databaseId ? replicaId : null;
}

/**
 * On a full load the router does not run beforeLoad again on the client, and
 * a hash never reaches the server, so the bare URL's redirect for an old
 * anchor cannot fire there. The Info page runs this instead: before the
 * browser paints the hydrated page, a moved card's anchor goes on to its page,
 * the hash kept, and a read replica's old Log Stream anchor on its Postgres's
 * Info goes on to the replica's own Info at `#service-log-stream` (w6/m1158).
 */
export function useMovedAnchorRedirect(databaseId: string) {
  const navigate = useNavigate();
  const hash = useLocation({ select: (location) => location.hash });
  const page = movedAnchorPage(hash);
  const replicaId = movedReplicaLogStream(hash, databaseId);
  useLayoutEffect(() => {
    if (replicaId) {
      void navigate({
        to: "/databases/$databaseId/info",
        params: { databaseId: replicaId },
        hash: DATASTORE_LOG_STREAM_ANCHOR,
        replace: true,
      });
      return;
    }
    if (!page) return;
    void navigate({
      to: databasePageRoute(page),
      params: { databaseId },
      hash,
      replace: true,
    });
  }, [page, replicaId, hash, databaseId, navigate]);
}
