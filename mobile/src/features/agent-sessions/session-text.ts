import { tokenLabel, type Translate } from "@/common/vocabulary";
import { en } from "@/translations/en";

/** What a session is called: its title, or its id without one. */
export function sessionName(session: {
  id: string;
  title: string | null;
}): string {
  return session.title?.trim() || session.id;
}

const FAILURES: Record<string, string> = en.agentSessions.detail.failureReasons;

/** Why a session's turn failed: this app's words for a code that has them,
 * else the sentence that the server recorded, in English. */
export function sessionFailure(
  t: Translate,
  session: { failureReason: string | null; failureReasonCode: string | null },
): string | null {
  const code = session.failureReasonCode ?? "";
  return Object.hasOwn(FAILURES, code)
    ? t(`agentSessions.detail.failureReasons.${code}`)
    : session.failureReason;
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
