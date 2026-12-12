import type { ProjectView } from "@/features/projects/hooks/use-projects";

/** How many services, databases and key value stores the project holds. */
export function projectResourceCount(
  project: Pick<ProjectView, "serviceIds" | "databaseIds" | "keyValueIds">,
): number {
  return (
    project.serviceIds.length +
    project.databaseIds.length +
    project.keyValueIds.length
  );
}
