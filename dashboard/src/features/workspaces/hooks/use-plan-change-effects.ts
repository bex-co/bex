import { useQuery } from "@apollo/client/react";
import { WorkspacePlanChangeEffectsDocument } from "@/graphql/definitions";
import { refusedBlockers } from "@/features/workspaces/hooks/use-change-workspace-plan";
import type { PlanChangeBlocker } from "@/features/workspaces/hooks/use-plan-change-blockers";

/** One effect moving a workspace to a lower plan applies (bex-api's
 *  workspacePlanChangeEffects, w3/165). */
export interface PlanChangeEffect {
  kind: string;
  /** Affected resource names (databases, services, webhooks), empty for
   *  workspace-wide effects. */
  items: string[];
  /** Current plan value when numeric (days, builds, webhook cap, domains). */
  from: number | null;
  /** Target plan value when numeric. */
  to: number | null;
}

export interface UsePlanChangeEffectsResult {
  effects: PlanChangeEffect[];
  /** True until the effects for the asked downgrade are known. */
  loading: boolean;
  /** True when the read failed so the confirmation can degrade cleanly. */
  failed: boolean;
  /** Why the caller cannot make this change, when bex-api refused the read for
   *  that: an organization's plan is its Owners' to change. */
  blockers: PlanChangeBlocker[];
}

/**
 * What moving the workspace to `plan` changes for it, read from bex-api so the
 * downgrade confirmation lists every effect bex actually applies rather than
 * guessing in the dashboard (w3/165). Skipped (`plan` null) when the change is
 * not a downgrade or the caller cannot manage the workspace.
 */
export function usePlanChangeEffects(
  workspaceId: string | undefined,
  plan: string | null,
): UsePlanChangeEffectsResult {
  const skip = !workspaceId || plan === null;
  const { data, loading, error } = useQuery(
    WorkspacePlanChangeEffectsDocument,
    {
      variables: { id: workspaceId ?? "", plan: plan ?? "" },
      skip,
      fetchPolicy: "network-only",
      errorPolicy: "all",
    },
  );
  return {
    effects: skip ? [] : (data?.workspacePlanChangeEffects ?? []),
    loading: !skip && loading,
    failed: !skip && Boolean(error) && !data?.workspacePlanChangeEffects,
    blockers: skip ? [] : (refusedBlockers(error) ?? []),
  };
}
