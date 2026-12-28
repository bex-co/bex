import { tokenLabel, type Translate } from "@/common/vocabulary";

/** What a session is called: its title, or its id without one. */
export function sessionName(session: {
  id: string;
  title: string | null;
}): string {
  return session.title?.trim() || session.id;
}

/** "#689 · Merged": the number alone until the server has read the state. */
export function pullRequestText(
  t: Translate,
  session: { prNumber: number | null; prState: string | null },
): string | null {
  if (!session.prNumber) return null;
  const number = `#${session.prNumber}`;
  return session.prState
    ? `${number} · ${tokenLabel(t, "prState", session.prState)}`
    : number;
}
