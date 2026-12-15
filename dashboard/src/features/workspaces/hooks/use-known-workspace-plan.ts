import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * The selected workspace's plan as the shell already knows it: the workspace
 * list's, or before the list loads the shape persisted beside the selection
 * cookie (w3/073); null while neither is known. A pending frame reads it to
 * draw the variant of a plan-dependent card the page will draw (w1/m1125).
 */
export function useKnownWorkspacePlan(): string | null {
  const {
    currentWorkspace,
    persistedWorkspaceShape = null,
    workspaces,
  } = useWorkspace();
  if (currentWorkspace) return currentWorkspace.plan || null;
  return workspaces.length === 0 ? persistedWorkspaceShape?.plan || null : null;
}
