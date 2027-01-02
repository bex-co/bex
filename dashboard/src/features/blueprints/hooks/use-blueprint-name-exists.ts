import { useCallback, useEffect, useRef, useState } from "react";
import { useLazyQuery } from "@apollo/client/react";
import { BlueprintNameExistsDocument } from "@/graphql/definitions";

/** Debounce before firing `blueprintNameExists` while the user types a name. */
export const BLUEPRINT_NAME_CHECK_DEBOUNCE_MS = 200;

export interface UseBlueprintNameExistsOptions {
  /** Owning workspace id (`tea-…`), when known. */
  ownerId?: string | null;
  /** The name to check as it is typed, or null while there is none to. */
  draft: string | null;
  /** The Blueprint being renamed, which does not take its own name; left out
   *  while one is created. */
  blueprintId?: string;
  /** That Blueprint's saved name, never taken in any case. */
  currentName?: string;
  /** Monotonic counter bumped each time the row enters edit mode so re-opening
   *  Edit runs a fresh no-cache check rather than reusing a prior edit's answer. */
  session?: number;
}

export interface UseBlueprintNameExistsResult {
  /** True once the live check confirmed another approved Blueprint has this name. */
  taken: boolean;
  /** True while the check for the current draft is debouncing or in flight. */
  checking: boolean;
  /** The answer for a name that is about to be sent, without the debounce. */
  isTaken: (name: string) => Promise<boolean>;
}

/**
 * Checks whether another approved Blueprint in the workspace already has the
 * typed name via GraphQL `blueprintNameExists(name, ownerId, blueprintId)`
 * with `no-cache`, matching Render's live name check in Settings (w3/140) and
 * on New Blueprint (w3-routine/398).
 *
 * Empty drafts and the Blueprint's own name (ignoring case) skip the network.
 * While a candidate is debouncing or in flight, `checking` stays true so Save
 * is held until the check settles; a network failure fails open so the user
 * can still attempt Save and see the authoritative server refusal.
 *
 * One name is asked about once while it stays. Asked again after a create, the
 * answer would be the Blueprint that create made: a press repeated after a
 * failed one continues it, and a good one is still opening its page.
 */
export function useBlueprintNameExists({
  ownerId,
  draft,
  blueprintId,
  currentName = "",
  session = 0,
}: UseBlueprintNameExistsOptions): UseBlueprintNameExistsResult {
  const [run] = useLazyQuery(BlueprintNameExistsDocument, {
    fetchPolicy: "no-cache",
    notifyOnNetworkStatusChange: true,
  });
  const [settled, setSettled] = useState<{
    key: string;
    taken: boolean;
  } | null>(null);
  const asked = useRef<{ key: string; taken: Promise<boolean> } | null>(null);

  const scope = `${ownerId ?? ""}\0${session}\0`;
  const isTaken = useCallback(
    (name: string) => {
      const key = scope + name.toLowerCase();
      if (asked.current?.key === key) return asked.current.taken;
      const ask = async () => {
        try {
          const res = await run({
            variables: { name, ownerId: ownerId ?? undefined, blueprintId },
          });
          return !res.error && Boolean(res.data?.blueprintNameExists);
        } catch {
          return false;
        }
      };
      const question = { key, taken: ask() };
      asked.current = question;
      void question.taken.then((taken) => {
        // Another name was typed meanwhile.
        if (asked.current === question) setSettled({ key, taken });
      });
      return question.taken;
    },
    [blueprintId, ownerId, run, scope],
  );

  const trimmed = draft?.trim() ?? "";
  const candidate =
    trimmed.toLowerCase() === currentName.trim().toLowerCase() ? "" : trimmed;

  useEffect(() => {
    if (candidate === "") return;
    const timer = setTimeout(
      () => void isTaken(candidate),
      BLUEPRINT_NAME_CHECK_DEBOUNCE_MS,
    );
    return () => clearTimeout(timer);
  }, [candidate, isTaken]);

  const answer =
    candidate !== "" && settled?.key === scope + candidate.toLowerCase()
      ? settled
      : null;
  return {
    taken: answer?.taken ?? false,
    checking: candidate !== "" && answer === null,
    isTaken,
  };
}
