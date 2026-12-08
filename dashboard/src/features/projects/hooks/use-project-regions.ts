import { useQuery } from "@apollo/client/react";
import { ProjectRegionsDocument } from "@/graphql/definitions";

const NO_REGIONS: string[] = [];

/**
 * The Region picker of a project's observability views (w8/427): bex-api's
 * `projectRegions`, the regions the project's resources are in, the one
 * holding the most first. Render's dashboard counts the same list from its
 * project query (its bundle's project-metrics-config, read 2026-12-02).
 * Empty for a project with no resources, and while the read fails
 * (`failed`): a view then reads with no region, which bex-api answers for a
 * project in one region and refuses as `multiple_regions` for one in
 * several.
 */
export function useProjectRegions(
  projectId: string,
  { skip = false }: { skip?: boolean } = {},
): {
  regions: string[];
  loading: boolean;
  failed: boolean;
} {
  // The view routes' loaders read it afresh on entry (warmProjectView), so a
  // resource created or moved since the last visit counts.
  const { data, loading, error } = useQuery(ProjectRegionsDocument, {
    variables: { projectId },
    errorPolicy: "all",
    skip,
  });
  return {
    regions: data?.projectRegions ?? NO_REGIONS,
    loading: loading && !data,
    failed: error != null && !data,
  };
}
