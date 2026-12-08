import { useState } from "react";
import { useProjectRegions } from "./use-project-regions";

/**
 * The region a project's view reads, as Render's view keeps it: the one the
 * picker last named for this project while the project still has it, else
 * the project's first region (the one holding the most resources). It lives
 * with the page, not in the URL, so a reload opens the first region again, as
 * Render's does.
 */
export function useProjectViewRegion(projectId: string): {
  regions: string[];
  region: string | undefined;
  setRegion: (region: string) => void;
  loading: boolean;
  /** The project's regions could not be read. */
  failed: boolean;
} {
  const { regions, loading, failed } = useProjectRegions(projectId);
  const [picked, setPicked] = useState<{
    projectId: string;
    region: string;
  } | null>(null);
  const region =
    picked?.projectId === projectId && regions.includes(picked.region)
      ? picked.region
      : regions[0];
  return {
    regions,
    region,
    setRegion: (next) => setPicked({ projectId, region: next }),
    loading,
    failed,
  };
}
