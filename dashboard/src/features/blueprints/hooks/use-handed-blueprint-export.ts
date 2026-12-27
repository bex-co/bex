import { useMemo } from "react";
import { useAccountId } from "@/common/hooks/use-account-id";
import { useOwnHistoryState } from "@/common/hooks/use-own-history-state";
import {
  readBlueprintExport,
  type BlueprintExport,
} from "@/features/blueprints/lib/blueprint-export";

/**
 * The export Generate Blueprint handed `/blueprint/generate` (w3/m681), null
 * when none was handed to this account, or `undefined` while that is not yet
 * known, as when the session check has not said who is signed in.
 */
export function useHandedBlueprintExport(): BlueprintExport | null | undefined {
  const account = useAccountId();
  const state = useOwnHistoryState("/blueprint/generate");
  // The history entry's own object, so the export keeps its identity across
  // unrelated router updates.
  const raw = state?.blueprintExport;
  const handed = useMemo(
    () => readBlueprintExport({ blueprintExport: raw }, account),
    [raw, account],
  );
  return state && account !== null ? handed : undefined;
}
