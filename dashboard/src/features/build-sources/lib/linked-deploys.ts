import type { en } from "@/i18n";
import type { BuildDeployRefView } from "@/features/build-sources/types";
import type { SortState } from "@/features/projects/lib/resource-sort";
import {
  compareNullable,
  compareText,
  parseTimestamp,
} from "@/features/projects/lib/resource-sort";

/** The sortable columns of a build's Linked Services, as on Render. */
export type LinkedDeploySortKey = "serviceName" | "deployedAt";

/** Render's first order: the newest deploy first. */
export const DEFAULT_LINKED_DEPLOY_SORT: SortState<LinkedDeploySortKey> = {
  key: "deployedAt",
  direction: "descending",
};

// Render's short trigger words by triggerDetails.type (its helpers chunk's
// label for a deploy, read 2026-12-09), which its Linked Services tab shows.
const TRIGGER_LABEL: Record<string, keyof typeof en> = {
  manual: "buildSources.linkedTriggerManual",
  new_commit: "buildSources.linkedTriggerAutoDeploy",
  api: "buildSources.linkedTriggerApi",
  deploy_key: "buildSources.linkedTriggerDeployHook",
  first_build: "buildSources.linkedTriggerFirstDeploy",
  rollback: "buildSources.linkedTriggerRollback",
  env_updated: "buildSources.linkedTriggerEnvUpdated",
  updated_property: "buildSources.linkedTriggerConfigUpdated",
  system: "buildSources.linkedTriggerMaintenance",
  iac: "buildSources.linkedTriggerBlueprint",
  resumed: "buildSources.linkedTriggerResumed",
};

/**
 * A linked deploy's Trigger, as Render words it: an API deploy names the
 * client that sent it ("API" when none was recorded), and a trigger Render
 * names nothing for ("other") is an em dash.
 */
export function linkedDeployTriggerLabel(
  deploy: Pick<BuildDeployRefView, "triggerType" | "triggerUserAgent">,
  t: (key: keyof typeof en) => string,
): string {
  if (deploy.triggerType === "api" && deploy.triggerUserAgent) {
    return deploy.triggerUserAgent;
  }
  const key = deploy.triggerType ? TRIGGER_LABEL[deploy.triggerType] : null;
  return key ? t(key) : "—";
}

/** A row of the table: the deploy with the words it is shown and searched by. */
export interface LinkedDeployRow extends BuildDeployRefView {
  name: string;
  trigger: string;
}

/** Rows whose service name or trigger holds the search, as Render's filter
 *  reads its serviceName and triggerLabel keys. */
export function filterLinkedDeploys(
  rows: LinkedDeployRow[],
  search: string,
): LinkedDeployRow[] {
  const needle = search.trim().toLowerCase();
  if (!needle) return rows;
  return rows.filter(
    (row) =>
      row.name.toLowerCase().includes(needle) ||
      row.trigger.toLowerCase().includes(needle),
  );
}

/** Rows in the column's order; a deploy with no time sorts last. */
export function sortLinkedDeploys(
  rows: LinkedDeployRow[],
  sort: SortState<LinkedDeploySortKey>,
): LinkedDeployRow[] {
  return [...rows].sort((a, b) =>
    sort.key === "serviceName"
      ? compareNullable(a.name, b.name, sort.direction, compareText)
      : compareNullable(
          parseTimestamp(a.createdAt),
          parseTimestamp(b.createdAt),
          sort.direction,
          (left, right) => left - right,
        ),
  );
}
