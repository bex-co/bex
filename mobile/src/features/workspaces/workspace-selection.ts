import type {
  MobileViewerCapabilitiesQuery,
  MobileWorkspacesQuery,
} from "@/generated-graphql";

export type MobileWorkspace = {
  id: string;
  name: string;
  plan: string | null;
  role: string | null;
};

/** What the server said about the caller's access when it listed workspaces. */
export type WorkspaceAccess = {
  workspaceId: string;
  /** Null: the server could not answer. That is not a denial. */
  capabilities: MobileViewerCapabilitiesQuery["viewerCapabilities"];
  askedAt: number;
  receivedAt: number;
  /** The data boundary the question was asked in. */
  generation: number;
};

const workspaceIdPattern = /^tea-[a-z0-9]+$/;

export function isWorkspaceId(id: string | null): id is string {
  return id !== null && workspaceIdPattern.test(id);
}

export function normalizeWorkspaces(
  rows: MobileWorkspacesQuery["workspaces"],
): MobileWorkspace[] {
  return (rows ?? []).flatMap((row) => {
    if (!row?.id || !isWorkspaceId(row.id)) return [];
    return [
      {
        id: row.id,
        name: row.name?.trim() || row.id,
        plan: row.plan ?? null,
        role: row.role ?? null,
      },
    ];
  });
}

export function chooseWorkspace(
  workspaces: MobileWorkspace[],
  persistedId: string | null,
): MobileWorkspace | null {
  return (
    workspaces.find((workspace) => workspace.id === persistedId) ??
    workspaces[0] ??
    null
  );
}

export const workspaceSelectionPrefix = "bex.mobile.workspace.";

export function workspaceSelectionKey(sessionId: string): string {
  return `${workspaceSelectionPrefix}${sessionId}`;
}
