import { forgetStorageKeys } from "@/common/lib/forget-storage-keys";

/**
 * The name chosen for a workspace being created. It rides sessionStorage
 * across the payment step's redirect: the creation attempt stores only the
 * slug, and the name is applied with renameWorkspace once the workspace
 * exists.
 */
const PREFIX = "bex.workspaceCreation.displayName.";

export function rememberPendingDisplayName(attemptId: string, name: string) {
  try {
    window.sessionStorage.setItem(PREFIX + attemptId, name);
  } catch {
    // storage blocked: a resumed attempt falls back to its slug
  }
}

export function readPendingDisplayName(attemptId: string): string | null {
  try {
    return window.sessionStorage.getItem(PREFIX + attemptId);
  } catch {
    return null;
  }
}

export function forgetPendingDisplayName(attemptId: string) {
  try {
    window.sessionStorage.removeItem(PREFIX + attemptId);
  } catch {
    // nothing stored
  }
}

/** Forgets every attempt's name: the account that chose it signed out. */
export function forgetPendingDisplayNames(): void {
  forgetStorageKeys(() => window.sessionStorage, [PREFIX]);
}
