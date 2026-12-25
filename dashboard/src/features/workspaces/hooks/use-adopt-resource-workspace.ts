import { useEffect, useRef } from "react";
import { useWorkspace } from "@/features/workspaces/context/hooks";

/**
 * Make a resource's owning workspace the selection when its detail page opens
 * (w6/091). Capabilities and resource-action projections are asked about the
 * *selected* workspace, so a service opened from another workspace — a direct
 * link, search, a notification — showed its member's allowed actions as denied
 * until they used the switcher.
 *
 * Membership-checked against the switcher's list, as `/w/$` does: a
 * non-member's selection never changes (their page fails closed as before).
 * Adopts at most once per resource, so a selection made while the page is still
 * mounted is never undone. The switcher makes none: it leaves the page first,
 * and `/w/<id>` selects on arrival.
 */
export function useAdoptResourceWorkspace(
  resourceId: string,
  ownerId: string | null | undefined,
): boolean {
  const { workspaces, loading, currentWorkspaceId, setCurrentWorkspaceId } =
    useWorkspace();
  const adoptedFor = useRef<string | null>(null);

  useEffect(() => {
    if (!ownerId || loading || adoptedFor.current === resourceId) return;
    if (!workspaces.some((w) => w.id === ownerId)) return;
    adoptedFor.current = resourceId;
    if (ownerId !== currentWorkspaceId) setCurrentWorkspaceId(ownerId);
  }, [
    resourceId,
    ownerId,
    loading,
    workspaces,
    currentWorkspaceId,
    setCurrentWorkspaceId,
  ]);
  // Pending while a member's resource from another workspace is not yet the
  // selection, so role-gated UI never renders for the wrong workspace first.
  // The switcher leaves the page before it selects, so this never strands one.
  return (
    !!ownerId &&
    ownerId !== currentWorkspaceId &&
    (loading || workspaces.some((w) => w.id === ownerId))
  );
}
