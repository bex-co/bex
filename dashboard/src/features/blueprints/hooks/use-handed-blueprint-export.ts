import { useMemo } from "react";
import { useOwnHistoryState } from "@/common/hooks/use-own-history-state";
import {
  readBlueprintExport,
  type BlueprintExport,
} from "@/features/blueprints/lib/blueprint-export";

/**
 * The export Generate Blueprint handed `/blueprint/generate` (w3/m681), null
 * when none was handed over, or `undefined` while that is not yet known.
 */
export function useHandedBlueprintExport(): BlueprintExport | null | undefined {
  const state = useOwnHistoryState("/blueprint/generate");
  // The history entry's own object, so the export keeps its identity across
  // unrelated router updates.
  const raw = state?.blueprintExport;
  const handed = useMemo(
    () => readBlueprintExport({ blueprintExport: raw }),
    [raw],
  );
  return state && handed;
}
