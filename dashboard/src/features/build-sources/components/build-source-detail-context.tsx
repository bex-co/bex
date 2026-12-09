import { createContext, useContext } from "react";
import type { BuildSourceView } from "@/features/build-sources/types";

export interface BuildSourceDetailContextValue {
  buildSource: BuildSourceView;
  refetch: () => Promise<BuildSourceView | null>;
  /** Render's Manual Build → Build latest commit (w2/m862). */
  buildLatestCommit: () => void;
  buildingLatestCommit: boolean;
}

export const BuildSourceDetailContext =
  createContext<BuildSourceDetailContextValue | null>(null);

export function useBuildSourceDetailContext(): BuildSourceDetailContextValue {
  const ctx = useContext(BuildSourceDetailContext);
  if (!ctx) {
    throw new Error(
      "useBuildSourceDetailContext must be used inside BuildSourceLayout",
    );
  }
  return ctx;
}
