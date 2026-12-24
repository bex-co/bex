import { useCallback } from "react";
import { useAccountId } from "@/common/hooks/use-account-id";
import {
  forgetAccountRecords,
  readAccountRecord,
  writeAccountRecord,
} from "@/common/lib/account-records";

/**
 * Survive-the-redirect draft persistence for unsaved form work (w3/m80 t005).
 *
 * When a session expires mid-edit, the Apollo auth link hard-navigates to login
 * (auth-redirect.ts) and the editing component unmounts — its React state, and
 * with it the user's in-progress edits, would be gone. WCAG 2.2.5 requires that
 * re-authentication not cost the user their work, so a caller mirrors its
 * working value into `sessionStorage` on every change; after sign-in returns to
 * the same page, `consumeRestored()` hands it back.
 *
 * `sessionStorage` (not `localStorage`) is deliberate: per-tab, cleared when the
 * tab closes, never synced or sent to a server. A short TTL bounds how long a
 * draft lingers, and the caller clears it on a successful save. Only user-typed
 * working values ever reach here — never a secret fetched from the API purely to
 * display it: the Environment editor strips a value it loaded only to show it
 * before storing its draft (w1/207).
 *
 * A draft names the account that typed it and is restored to that account
 * alone, whoever signs in to this tab next (account-records.ts).
 */
const PREFIX = "bex:reauth-draft:";
const DEFAULT_TTL_MS = 60 * 60 * 1000; // 1h

/** Forget this tab's unsaved drafts, but for those the account `keep` typed. */
export function forgetReauthDrafts(keep?: string): void {
  forgetAccountRecords(PREFIX, keep);
}

interface StoredDraft<T> {
  at: number;
  value: T;
}

export interface ReauthDraft<T> {
  /** Persist the current working value. Call on every change. */
  save: (value: T) => void;
  /** Drop the persisted draft. Call on a successful save or explicit discard. */
  clear: () => void;
  /**
   * Read and DELETE the persisted draft, or null if none survived within the
   * TTL. Call once from a mount effect (client-only) so the restore doesn't
   * diverge from the SSR render — reading in a render initializer would hydrate
   * an edit state the server never produced.
   */
  consumeRestored: () => T | null;
}

export function useReauthDraft<T>(
  key: string,
  ttlMs: number = DEFAULT_TTL_MS,
): ReauthDraft<T> {
  const storageKey = PREFIX + key;
  const account = useAccountId();

  const save = useCallback(
    (value: T) => {
      const draft: StoredDraft<T> = { at: Date.now(), value };
      writeAccountRecord(storageKey, account, draft);
    },
    [storageKey, account],
  );

  const clear = useCallback(() => {
    if (typeof window === "undefined") return;
    try {
      window.sessionStorage.removeItem(storageKey);
    } catch {
      // ignore
    }
  }, [storageKey]);

  const consumeRestored = useCallback((): T | null => {
    const draft = readAccountRecord(
      storageKey,
      account,
    ) as StoredDraft<T> | null;
    if (!draft) return null;
    clear();
    return typeof draft.at === "number" && Date.now() - draft.at <= ttlMs
      ? draft.value
      : null;
  }, [storageKey, account, ttlMs, clear]);

  return { save, clear, consumeRestored };
}
