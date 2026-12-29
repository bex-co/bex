import AsyncStorage from "@react-native-async-storage/async-storage";
import {
  createContext,
  useCallback,
  useContext,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ReactNode,
} from "react";
import type { ApolloClient } from "@apollo/client";
import { CombinedGraphQLErrors } from "@apollo/client/errors";
import { useApolloClient } from "@apollo/client/react";
import {
  MobileWorkspaceAccessDocument,
  MobileWorkspacesDocument,
} from "@/generated-graphql";
import {
  dataBoundary,
  initializeWorkspaceBoundary,
  resetWorkspaceBoundary,
} from "@/common/apollo/data-boundary";
import { useAuth } from "@/features/auth/auth-provider";
import { useNetworkState } from "@/common/apollo/network-state";
import { useAskAgain } from "@/common/hooks/use-recovery";
import {
  chooseWorkspace,
  isWorkspaceId,
  normalizeWorkspaces,
  workspaceSelectionKey,
  type MobileWorkspace,
  type WorkspaceAccess,
} from "./workspace-selection";

type WorkspaceContextValue = {
  status: "loading" | "ready" | "choose" | "empty" | "error";
  workspaces: MobileWorkspace[];
  selected: MobileWorkspace | null;
  /**
   * The workspace that was open and is no longer in the list, until another is
   * chosen. Why it is gone is not known: a removal and a deletion look alike.
   */
  lost: MobileWorkspace | null;
  switching: boolean;
  offline: boolean;
  switchWorkspace: (workspaceId: string) => Promise<void>;
  refreshMembership: () => Promise<MobileWorkspace | null>;
  /**
   * The access read with the last membership check, handed out once and only
   * for the workspace and data boundary it was asked in.
   */
  takeAccess: (workspaceId: string) => WorkspaceAccess | null;
  retry: () => Promise<void>;
};

/** Reads the workspaces, and the caller's access to `expected` with them. */
async function readMembership(client: ApolloClient, expected: string | null) {
  if (!isWorkspaceId(expected)) {
    const { data } = await client.query({
      query: MobileWorkspacesDocument,
      fetchPolicy: "no-cache",
    });
    return { rows: data, access: null };
  }
  const generation = dataBoundary.getGeneration();
  const askedAt = Date.now();
  const { data, error } = await client.query({
    query: MobileWorkspaceAccessDocument,
    variables: { ownerId: expected },
    fetchPolicy: "no-cache",
    errorPolicy: "all",
  });
  // Only the access may be missing. A partial list would read as a lost
  // membership.
  if (
    error &&
    !(
      CombinedGraphQLErrors.is(error) &&
      error.errors.every((item) => item.path?.[0] === "viewerCapabilities")
    )
  ) {
    throw error;
  }
  const access: WorkspaceAccess = {
    workspaceId: expected,
    capabilities: data?.viewerCapabilities ?? null,
    askedAt,
    receivedAt: Date.now(),
    generation,
  };
  return { rows: data, access };
}

const WorkspaceContext = createContext<WorkspaceContextValue | null>(null);

const mountedRefreshes = new Set<() => Promise<void>>();

/**
 * After a join: every mounted app keeps a list of its own, also the one behind
 * the invite screen. An app that mounts later reads the list itself.
 */
export async function refreshMountedWorkspaces(): Promise<void> {
  await Promise.all([...mountedRefreshes].map((refresh) => refresh()));
}

const mountedSwitches = new Set<(workspaceId: string) => Promise<void>>();

/**
 * Selects a workspace from outside the app, as the invite screen does: in every
 * mounted app that lists it, and for one that mounts later, which reads the
 * stored choice.
 */
export async function selectWorkspace(
  sessionId: string,
  workspaceId: string,
): Promise<void> {
  await AsyncStorage.setItem(
    workspaceSelectionKey(sessionId),
    workspaceId,
  ).catch(() => undefined);
  await Promise.all([...mountedSwitches].map((change) => change(workspaceId)));
}

export function WorkspaceProvider({ children }: { children: ReactNode }) {
  const { state: auth } = useAuth();
  const network = useNetworkState();
  const client = useApolloClient();
  const sessionId = auth.status === "signedIn" ? auth.session.sessionId : null;
  const [workspaces, setWorkspaces] = useState<MobileWorkspace[]>([]);
  const [selected, setSelected] = useState<MobileWorkspace | null>(null);
  const [lost, setLost] = useState<MobileWorkspace | null>(null);
  const [status, setStatus] =
    useState<WorkspaceContextValue["status"]>("loading");
  const [switching, setSwitching] = useState(false);
  const selectedRef = useRef<MobileWorkspace | null>(null);
  const revision = useRef(0);
  const selectionRequired = useRef(false);
  const flight = useRef<Promise<MobileWorkspace | null> | null>(null);
  const access = useRef<WorkspaceAccess | null>(null);

  const refreshMembership = useCallback((): Promise<MobileWorkspace | null> => {
    if (flight.current) return flight.current;
    if (!sessionId) return Promise.resolve(null);
    const version = revision.current;
    const current = () => version === revision.current;
    const run = async () => {
      try {
        const key = workspaceSelectionKey(sessionId);
        const persisted =
          selectedRef.current?.id ??
          (await AsyncStorage.getItem(key).catch(() => null));
        if (!current()) return null;
        const read = await readMembership(client, persisted);
        if (!current()) return null;
        if (!read.rows) throw new Error("workspace check unavailable");
        const available = normalizeWorkspaces(read.rows.workspaces);
        const removed =
          selectedRef.current !== null &&
          !available.some(
            (workspace) => workspace.id === selectedRef.current?.id,
          );
        if (removed) selectionRequired.current = true;
        const next = selectionRequired.current
          ? null
          : chooseWorkspace(available, persisted);
        if (removed) {
          setLost(selectedRef.current);
          selectedRef.current = null;
          setSelected(null);
          setSwitching(true);
          await dataBoundary.reset(next?.id ?? null);
          if (!current()) return null;
        } else if (next) {
          initializeWorkspaceBoundary(next.id);
        }
        selectedRef.current = next;
        access.current = read.access;
        setWorkspaces(available);
        // The person may be let in again before they choose.
        setLost((gone) =>
          available.some((workspace) => workspace.id === gone?.id)
            ? null
            : gone,
        );
        setSelected(next);
        setStatus(next ? "ready" : available.length ? "choose" : "empty");
        setSwitching(false);
        if (next && next.id !== persisted)
          await AsyncStorage.setItem(key, next.id).catch(() => undefined);
        else if (!next && persisted)
          await AsyncStorage.removeItem(key).catch(() => undefined);
        return next;
      } catch (error) {
        if (!current()) return null;
        // A failed re-check is not a lost membership: the workspace stays
        // selected, and CapabilitiesProvider stops all work in it.
        if (selectedRef.current === null) setStatus("error");
        setSwitching(false);
        throw error;
      }
    };
    const pending = run();
    flight.current = pending;
    void pending.then(
      () => {
        if (flight.current === pending) flight.current = null;
      },
      () => {
        if (flight.current === pending) flight.current = null;
      },
    );
    return pending;
  }, [client, sessionId]);

  useEffect(() => {
    void refreshMembership().catch(() => undefined);
    return () => {
      revision.current += 1;
      flight.current = null;
    };
  }, [refreshMembership]);
  // Once a workspace is open, CapabilitiesProvider asks, for the access too.
  useAskAgain(status === "error", async () => {
    if (!selectedRef.current) await refreshMembership();
  });

  useEffect(() => {
    const refresh = async () => {
      let version: number;
      do {
        // A read that began before the join may not have the workspace.
        await flight.current?.catch(() => undefined);
        if (!mountedRefreshes.has(refresh)) return;
        version = revision.current;
        await refreshMembership();
        // A workspace switch drops the read it overtakes.
      } while (version !== revision.current);
    };
    mountedRefreshes.add(refresh);
    return () => void mountedRefreshes.delete(refresh);
  }, [refreshMembership]);

  const takeAccess = useCallback((workspaceId: string) => {
    const taken = access.current;
    access.current = null;
    return taken?.workspaceId === workspaceId &&
      taken.generation === dataBoundary.getGeneration()
      ? taken
      : null;
  }, []);

  const switchWorkspace = useCallback(
    async (workspaceId: string) => {
      if (!sessionId || selectedRef.current?.id === workspaceId) return;
      const next = workspaces.find((workspace) => workspace.id === workspaceId);
      if (!next) return;
      const version = ++revision.current;
      flight.current = null;
      // Before the reset: a read that starts during it is for this workspace.
      selectedRef.current = next;
      selectionRequired.current = false;
      setSwitching(true);
      try {
        await resetWorkspaceBoundary(next.id);
        if (version !== revision.current) return;
        setSelected(next);
        setLost(null);
        setStatus("ready");
        await AsyncStorage.setItem(
          workspaceSelectionKey(sessionId),
          next.id,
        ).catch(() => undefined);
      } finally {
        if (version === revision.current) setSwitching(false);
      }
    },
    [sessionId, workspaces],
  );

  useEffect(() => {
    mountedSwitches.add(switchWorkspace);
    return () => void mountedSwitches.delete(switchWorkspace);
  }, [switchWorkspace]);

  const retry = useCallback(async () => {
    // As at launch: on a silent network the answer takes its whole time limit.
    setStatus((shown) => (shown === "error" ? "loading" : shown));
    await refreshMembership();
  }, [refreshMembership]);
  const value = useMemo(
    () => ({
      status,
      workspaces,
      selected,
      lost,
      switching,
      offline: network === "offline",
      switchWorkspace,
      refreshMembership,
      takeAccess,
      retry,
    }),
    [
      lost,
      network,
      retry,
      selected,
      status,
      switchWorkspace,
      refreshMembership,
      takeAccess,
      switching,
      workspaces,
    ],
  );
  return (
    <WorkspaceContext.Provider value={value}>
      {children}
    </WorkspaceContext.Provider>
  );
}

export function useWorkspace(): WorkspaceContextValue {
  const value = useContext(WorkspaceContext);
  if (!value)
    throw new Error("useWorkspace must be used inside WorkspaceProvider");
  return value;
}
