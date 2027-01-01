import { WORKSPACE_PLAN_IDS } from "@/features/workspaces/types";

/**
 * The plan facts bex-api's `workspacePlans` catalog answers (derived there
 * from the tables that enforce them: `store.LimitsFor`, `core` plan gates,
 * the pricing sheet), shaped as the confirmation's comparison card reads
 * them. A null limit is unlimited. The dashboard keeps no copy of these
 * numbers: it renders what the API answered, like the downgrade effects.
 */
export interface WorkspacePlanFacts {
  id: string;
  maxMembers: number | null;
  includedCustomDomains: number | null;
  logRetentionDays: number | null;
  keptBuilds: number | null;
  environmentsPerProject: number | null;
  requestLogs: boolean | null;
  auditLogs: boolean | null;
  organization: boolean | null;
  customDomainPriceUsd: string | null;
  /** A workspace that moves to the plan now is charged its monthly fee from
   *  that moment (w4/m689). */
  feeCharged: boolean | null;
}

/**
 * The plan facts the confirmation's comparison card (w3/m708) sets side by
 * side, as Render's PlanComparisonCard does under "New plan summary".
 */
interface PlanFacts {
  /** One seat, or unlimited. */
  justForMe: boolean;
  /** Included custom domains; null when all are included. */
  includedDomains: number | null;
  /** Two environments per project, or unlimited projects and environments. */
  twoEnvironments: boolean;
  retentionDays: number;
  /** HTTP request logs and response time metrics (Pro and higher). */
  requestLogs: boolean;
  keptBuilds: number;
  /** Workspace audit logs (Pro and higher). */
  auditLogs: boolean;
  /** An organization: more workspaces, extra roles, inbound IP rules. */
  organization: boolean;
}

/** A plan's facts, read from the API catalog entry for it. */
function planFacts(facts: WorkspacePlanFacts): PlanFacts {
  return {
    justForMe: facts.maxMembers === 1,
    includedDomains: facts.includedCustomDomains,
    twoEnvironments: facts.environmentsPerProject === 2,
    retentionDays: facts.logRetentionDays ?? 0,
    requestLogs: facts.requestLogs ?? false,
    keptBuilds: facts.keptBuilds ?? 0,
    auditLogs: facts.auditLogs ?? false,
    organization: facts.organization ?? false,
  };
}

/** One side of a highlight: a translation key, its values, and whether the
 *  plan lacks the feature (drawn crossed out, as Render draws it). */
export interface PlanHighlight {
  key: string;
  values?: Record<string, string | number>;
  missing?: boolean;
}

export interface PlanComparisonRow {
  id: keyof PlanFacts;
  current: PlanHighlight;
  next: PlanHighlight;
}

function highlight(
  id: keyof PlanFacts,
  facts: PlanFacts,
  price: string,
): PlanHighlight {
  switch (id) {
    case "justForMe":
      return {
        key: facts.justForMe
          ? "workspaces.planHighlightJustForMe"
          : "workspaces.planHighlightUnlimitedMembers",
      };
    case "includedDomains":
      return facts.includedDomains === null
        ? { key: "workspaces.planHighlightUnlimitedDomains" }
        : {
            key: "workspaces.planHighlightIncludedDomains",
            values: {
              included: facts.includedDomains,
              price,
            },
          };
    case "twoEnvironments":
      return {
        key: facts.twoEnvironments
          ? "workspaces.planHighlightTwoEnvironments"
          : "workspaces.planHighlightUnlimitedEnvironments",
      };
    case "retentionDays":
      return {
        key: "workspaces.planHighlightRetention",
        values: { days: facts.retentionDays },
      };
    case "requestLogs":
      return {
        key: facts.requestLogs
          ? "workspaces.planHighlightRequestLogs"
          : "workspaces.planHighlightBasicLogs",
      };
    case "keptBuilds":
      return {
        key: "workspaces.planHighlightKeptBuilds",
        values: { builds: facts.keptBuilds },
      };
    case "auditLogs":
      return {
        key: "workspaces.planHighlightAuditLogs",
        missing: !facts.auditLogs,
      };
    case "organization":
      return {
        key: "workspaces.planHighlightOrganization",
        missing: !facts.organization,
      };
  }
}

const ROW_ORDER: readonly (keyof PlanFacts)[] = [
  "justForMe",
  "includedDomains",
  "twoEnvironments",
  "retentionDays",
  "requestLogs",
  "keptBuilds",
  "auditLogs",
  "organization",
];

/**
 * The highlights that differ between two plans, current beside new, in the
 * order Render lists them: people, domains, projects, the log window, logs and
 * metrics, then what the higher plan adds. A plan outside the catalog, or
 * one the catalog has not answered yet, has no row to compare.
 */
export function planComparisonRows(
  current: string,
  next: string,
  catalog: ReadonlyMap<string, WorkspacePlanFacts>,
): PlanComparisonRow[] {
  if (!(WORKSPACE_PLAN_IDS as readonly string[]).includes(current)) return [];
  const fromFacts = catalog.get(current);
  const toFacts = catalog.get(next);
  if (!fromFacts || !toFacts) return [];
  const from = planFacts(fromFacts);
  const to = planFacts(toFacts);
  const price = toFacts.customDomainPriceUsd
    ? `$${toFacts.customDomainPriceUsd}`
    : "";
  return ROW_ORDER.filter((id) => from[id] !== to[id]).map((id) => ({
    id,
    current: highlight(id, from, price),
    next: highlight(id, to, price),
  }));
}
