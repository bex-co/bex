/** The New Workspace page's search: `attempt`, the creation attempt a
 *  payment step's redirect resumes. */
export function parseNewWorkspaceSearch(search: Record<string, unknown>): {
  attempt?: string;
} {
  return {
    attempt: typeof search.attempt === "string" ? search.attempt : undefined,
  };
}
