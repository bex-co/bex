import {
  forgetAccountRecords,
  readAccountRecord,
  writeAccountRecord,
} from "@/common/lib/account-records";

/**
 * The name chosen for a workspace being created. It rides sessionStorage
 * across the payment step's redirect: the creation attempt stores only the
 * slug, and the name is applied with renameWorkspace once the workspace
 * exists. It is handed back only to the account that chose it
 * (account-records.ts); with storage blocked, a resumed attempt falls back to
 * its slug.
 */
const PREFIX = "bex.workspaceCreation.displayName.";

export function rememberPendingDisplayName(
  attemptId: string,
  account: string | null,
  name: string,
) {
  writeAccountRecord(PREFIX + attemptId, account, name);
}

export function readPendingDisplayName(
  attemptId: string,
  account: string | null,
): string | null {
  const name = readAccountRecord(PREFIX + attemptId, account);
  return typeof name === "string" ? name : null;
}

export function forgetPendingDisplayName(attemptId: string) {
  try {
    window.sessionStorage.removeItem(PREFIX + attemptId);
  } catch {
    // nothing stored
  }
}

/** Forget every attempt's name, but for those the account `keep` chose. */
export function forgetPendingDisplayNames(keep?: string): void {
  forgetAccountRecords(PREFIX, keep);
}
