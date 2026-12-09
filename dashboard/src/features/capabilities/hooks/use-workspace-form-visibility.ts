import { useState } from "react";

/** Keeps an open form mounted during a recheck of the same access scope.
 * Callers still need current permission before performing any write.
 */
export function useWorkspaceFormVisibility({
  workspaceId,
  generation,
  loaded,
  allowed,
}: {
  workspaceId: string | null;
  generation: number;
  loaded: boolean;
  allowed: boolean;
}): boolean {
  const [grant, setGrant] = useState<{
    workspaceId: string;
    generation: number;
  } | null>(null);
  const sameScope =
    grant?.workspaceId === workspaceId && grant?.generation === generation;
  if (allowed && workspaceId !== null && !sameScope) {
    setGrant({ workspaceId, generation });
  } else if (grant && (!sameScope || (loaded && !allowed))) {
    setGrant(null);
  }
  return workspaceId !== null && (allowed || (sameScope && !loaded));
}
