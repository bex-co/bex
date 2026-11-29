import { useEffect, useState } from "react";
import { useLazyQuery } from "@apollo/client/react";
import { BlueprintNameExistsDocument } from "@/graphql/definitions";

/** Debounce before firing `blueprintNameExists` while the user types a name. */
export const BLUEPRINT_NAME_CHECK_DEBOUNCE_MS = 200;

export interface UseBlueprintNameExistsOptions {
  /** Blueprint id whose own name is excepted from the uniqueness check. */
  blueprintId: string;
  /** Owning workspace id (`tea-…`), when known. */
  ownerId?: string | null;
  /** The Blueprint's current saved name (its own name in any case is never taken). */
  currentName: string;
  /** The live draft while editing, or null when the row is not being edited. */
  draft: string | null;
  /** Monotonic counter bumped each time the row enters edit mode so re-opening
   *  Edit runs a fresh no-cache check rather than reusing a prior edit's answer. */
  session: number;
}

export interface UseBlueprintNameExistsResult {
  /** True once the live check confirmed another approved Blueprint has this name. */
  taken: boolean;
  /** True while the check for the current draft is debouncing or in flight. */
  checking: boolean;
}

interface SettledCheck {
  key: string;
  session: number;
  taken: boolean;
}

/**
 * Checks whether another approved Blueprint in the workspace already has the
 * typed name via GraphQL `blueprintNameExists(name, ownerId, blueprintId)`
 * with `no-cache`, matching Render's live Settings name check (w3/140).
 *
 * Empty drafts and the Blueprint's own name (ignoring case) skip the network.
 * While a candidate is debouncing or in flight, `checking` stays true so Save
 * is held until the check settles; a network failure fails open so the user
 * can still attempt Save and see the authoritative server refusal.
 */
export function useBlueprintNameExists({
  blueprintId,
  ownerId,
  currentName,
  draft,
  session,
}: UseBlueprintNameExistsOptions): UseBlueprintNameExistsResult {
  const [run] = useLazyQuery(BlueprintNameExistsDocument, {
    fetchPolicy: "no-cache",
    notifyOnNetworkStatusChange: true,
  });
  const [settled, setSettled] = useState<SettledCheck | null>(null);

  const trimmed = draft?.trim() ?? "";
  const candidate =
    draft !== null &&
    trimmed !== "" &&
    trimmed.toLowerCase() !== currentName.trim().toLowerCase()
      ? trimmed
      : null;
  const candidateKey = candidate ? candidate.toLowerCase() : null;

  useEffect(() => {
    if (candidate === null || candidateKey === null) return;
    let cancelled = false;
    const timer = setTimeout(() => {
      void (async () => {
        try {
          const res = await run({
            variables: {
              name: candidate,
              ownerId: ownerId ?? undefined,
              blueprintId,
            },
          });
          if (cancelled) return;
          setSettled({
            key: candidateKey,
            session,
            taken: !res.error && Boolean(res.data?.blueprintNameExists),
          });
        } catch {
          if (cancelled) return;
          setSettled({ key: candidateKey, session, taken: false });
        }
      })();
    }, BLUEPRINT_NAME_CHECK_DEBOUNCE_MS);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [blueprintId, candidate, candidateKey, ownerId, run, session]);

  if (candidateKey === null) {
    return { taken: false, checking: false };
  }
  if (settled?.key === candidateKey && settled.session === session) {
    return { taken: settled.taken, checking: false };
  }
  return { taken: false, checking: true };
}
