import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate } from "@tanstack/react-router";
import { WorkspaceContext } from "./context";
import { useWorkspaces } from "@/features/workspaces/hooks/use-workspaces";
import {
  clearPersistedWorkspaceId,
  persistWorkspaceId,
  persistWorkspaceShape,
  workspaceShape,
  type WorkspaceShape,
} from "@/features/workspaces/lib/selection";
import { bumpAccessGeneration } from "@/features/capabilities/lib/access-generation";

/**
 * Scopes every dashboard page (services, databases, env vars, metrics) to one
 * workspace (w6/m3): reads the caller's workspace list once, restores the
 * server-selected cookie, and falls back to the first workspace when there is
 * no stored selection or the stored one no longer exists (e.g. it was just
 * deleted). A successful empty membership clears the selection and routes to
 * `/new/workspace` without treating transport errors as removal (w6/m144).
 * Mounted once in RootProvider so every authenticated page shares one selection.
 */
export function WorkspaceProvider({
  children,
  initialWorkspaceId = null,
  initialWorkspaceShape = null,
  onWorkspaceChange,
}: {
  children: React.ReactNode;
  initialWorkspaceId?: string | null;
  initialWorkspaceShape?: WorkspaceShape | null;
  onWorkspaceChange?: () => void;
}) {
  const { workspaces, loading, error, ready, verified, refetch } =
    useWorkspaces();
  const navigate = useNavigate();
  // User/cookie preference. Effective selection is derived below so membership
  // changes never need setState-in-effect (w6/m144).
  const [preferredId, setPreferredId] = useState<string | null>(
    initialWorkspaceId,
  );
  // The preference as of the latest write, ahead of the re-render that
  // carries it: a child's effect (a resource page adopting its own workspace,
  // w6/091) runs before this provider's effect in the same commit, so the
  // fallback below must not see the stale render's null and overwrite the
  // cookie with the first workspace (w4/640).
  const preferredRef = useRef<string | null>(initialWorkspaceId);
  const handledEmptyRef = useRef(false);
  const handledFallbackRef = useRef<string | null>(null);

  const selectedId = useMemo(() => {
    // Public pages (login, sign-up, the verification wall) sit under this
    // provider, and the selection cookie outlives the session: without a
    // session bex-api serves there is no current workspace, so no
    // always-mounted consumer (capability polling) fetches with a stale id
    // (w6/078, w6/079). Loading keeps the cookie's choice.
    if (!verified) return null;
    if (!ready) return preferredId;
    if (workspaces.length === 0) return null;
    if (preferredId && workspaces.some((w) => w.id === preferredId)) {
      return preferredId;
    }
    return workspaces[0].id;
  }, [verified, ready, workspaces, preferredId]);

  // Persist + navigate as external side effects of a confirmed membership
  // transition. Does not call setState — selectedId is already derived.
  useEffect(() => {
    if (!ready) return;

    if (workspaces.length === 0) {
      handledFallbackRef.current = null;
      if (!handledEmptyRef.current) {
        handledEmptyRef.current = true;
        clearPersistedWorkspaceId();
        bumpAccessGeneration();
        onWorkspaceChange?.();
        void navigate({
          to: "/new/workspace",
          search: { attempt: undefined },
          replace: true,
        });
      }
      return;
    }

    handledEmptyRef.current = false;
    const preferred = preferredRef.current;
    const preferredExists =
      preferred !== null && workspaces.some((w) => w.id === preferred);
    if (!preferredExists) {
      const fallback = workspaces[0].id;
      if (handledFallbackRef.current !== fallback) {
        handledFallbackRef.current = fallback;
        persistWorkspaceId(fallback);
        bumpAccessGeneration();
        onWorkspaceChange?.();
      }
    } else {
      handledFallbackRef.current = null;
    }
  }, [ready, workspaces, preferredId, navigate, onWorkspaceChange]);

  const setCurrentWorkspaceId = useCallback(
    (id: string) => {
      preferredRef.current = id;
      setPreferredId(id);
      persistWorkspaceId(id);
      bumpAccessGeneration();
      onWorkspaceChange?.();
    },
    [onWorkspaceChange],
  );

  const currentWorkspace = useMemo(
    () => workspaces.find((w) => w.id === selectedId) ?? null,
    [workspaces, selectedId],
  );

  // The selected workspace's shape, stored beside the selection so the next
  // direct load's pending frames draw its sections before the list arrives
  // (w3/073).
  useEffect(() => {
    if (!ready || !currentWorkspace) return;
    persistWorkspaceShape(
      currentWorkspace.id,
      workspaceShape(currentWorkspace, workspaces),
    );
  }, [ready, currentWorkspace, workspaces]);

  const persistedWorkspaceShape =
    selectedId !== null && selectedId === initialWorkspaceId
      ? initialWorkspaceShape
      : null;

  const value = useMemo(
    () => ({
      workspaces,
      currentWorkspace,
      currentWorkspaceId: selectedId,
      persistedWorkspaceShape,
      setCurrentWorkspaceId,
      loading,
      error,
      refetch,
    }),
    [
      workspaces,
      currentWorkspace,
      selectedId,
      persistedWorkspaceShape,
      setCurrentWorkspaceId,
      loading,
      error,
      refetch,
    ],
  );

  return (
    <WorkspaceContext.Provider value={value}>
      {children}
    </WorkspaceContext.Provider>
  );
}

/* eslint-disable-next-line react-refresh/only-export-components */
export { useWorkspace } from "./hooks";
