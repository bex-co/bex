import { forgetStorageKeys } from "@/common/lib/forget-storage-keys";

/**
 * What a person typed in this tab, kept in `sessionStorage` with the account
 * (Kratos identity id) that typed it, and handed back to that account only
 * (docs/ADR012-auth.md § 8c-2). The check is made on every read, not only when
 * the tab adopts an account: on a full page load a component reads its record
 * before the root route has adopted one.
 */
interface AccountRecord {
  account: string;
  value: unknown;
}

function parseRecord(raw: string): AccountRecord | null {
  try {
    const parsed: unknown = JSON.parse(raw);
    if (typeof parsed !== "object" || parsed === null) return null;
    const { account, value } = parsed as Record<string, unknown>;
    return typeof account === "string" ? { account, value } : null;
  } catch {
    return null;
  }
}

/** Keep `value` under `key` for `account`; with no account, keep nothing. */
export function writeAccountRecord(
  key: string,
  account: string | null,
  value: unknown,
): void {
  if (typeof window === "undefined" || account === null) return;
  try {
    const record: AccountRecord = { account, value };
    window.sessionStorage.setItem(key, JSON.stringify(record));
  } catch {
    // Storage full or blocked (private mode, quota): losing the safety net is
    // acceptable, and the page itself is unaffected.
  }
}

/**
 * The value `account` kept under `key`, or null. A record of another account,
 * or one that names none, is deleted. With no account known the record is
 * neither read nor deleted.
 */
export function readAccountRecord(
  key: string,
  account: string | null,
): unknown {
  if (typeof window === "undefined" || account === null) return null;
  try {
    const raw = window.sessionStorage.getItem(key);
    if (raw === null) return null;
    const record = parseRecord(raw);
    if (record?.account === account) return record.value;
    window.sessionStorage.removeItem(key);
  } catch {
    // Storage blocked: nothing was kept.
  }
  return null;
}

/** Forget this tab's records under `prefix`, but for those `keep` typed. */
export function forgetAccountRecords(prefix: string, keep?: string): void {
  forgetStorageKeys(
    () => window.sessionStorage,
    [prefix],
    keep === undefined
      ? undefined
      : (raw) => parseRecord(raw)?.account === keep,
  );
}
