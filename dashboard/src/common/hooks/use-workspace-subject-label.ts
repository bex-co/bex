import { useMemo } from "react";
import {
  useWorkspaceRoster,
  type RosterMember,
} from "@/common/hooks/use-workspace-roster";

/**
 * What a subject reads while the member list is still loading (w4/602): a
 * short placeholder, never the raw id it may resolve away from.
 */
export const SUBJECT_LABEL_PENDING = "…";

/** A stored subject as a row names it: the label, and the member behind it. */
export interface WorkspaceSubject {
  /** The member's email (or id), SUBJECT_LABEL_PENDING while the roster
   *  loads, else the raw subject. */
  label: string;
  /** The current member it names, with their email and uploaded avatar; null
   *  while the roster loads and for a subject it does not resolve (a removed
   *  member's id), which draws no avatar and asks Gravatar nothing (w1/m756). */
  member: RosterMember | null;
  /** True while the roster that may resolve it is still loading. */
  pending: boolean;
}

// Apollo shares an immutable member array across the rows. Index it once
// per result and release it along with the old workspace or roster.
const rosterIndexes = new WeakMap<
  readonly (RosterMember | null)[],
  Map<string, RosterMember>
>();

function membersById(members: readonly (RosterMember | null)[]) {
  let index = rosterIndexes.get(members);
  if (!index) {
    index = new Map();
    for (const member of members) {
      if (member?.userId && !index.has(member.userId))
        index.set(member.userId, member);
    }
    rosterIndexes.set(members, index);
  }
  return index;
}

/**
 * Resolve a stored identity subject (audit actor, API-key createdBy, webhook
 * createdBy, deploy triggeredByUser) through the authorized workspace roster.
 * A `known` label the caller already holds (an event's own user email) wins
 * from first paint. Until the roster settles an unresolved subject reads
 * SUBJECT_LABEL_PENDING; once it settles without a match it falls back to the
 * raw subject, a removed member's id (w4/069, w21/014).
 */
export function useWorkspaceSubject(
  subject: string,
  known?: string | null,
): WorkspaceSubject {
  const { members, loading } = useWorkspaceRoster(!subject || !!known);

  return useMemo(() => {
    if (known) return { label: known, member: null, pending: false };
    const member = membersById(members).get(subject) ?? null;
    const label = member?.email || member?.userId;
    if (label) return { label, member, pending: false };
    return loading
      ? { label: SUBJECT_LABEL_PENDING, member: null, pending: true }
      : { label: subject, member: null, pending: false };
  }, [members, loading, subject, known]);
}

/** useWorkspaceSubject's label alone. */
export function useWorkspaceSubjectLabel(
  subject: string,
  known?: string | null,
): string {
  return useWorkspaceSubject(subject, known).label;
}
