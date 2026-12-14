import { refusalSentence } from "@/common/lib/graphql-error";
import type { InviteEmailError } from "@/graphql/definitions";

/** One address an invite request did not invite. */
export type InviteEmailFailure = Pick<
  InviteEmailError,
  "email" | "error" | "code"
>;

/** bex-api's answer to an invite of several emails, workspace or org. */
export interface InviteBatchAnswer {
  /** The addresses invited. */
  success: readonly string[];
  errors: readonly InviteEmailFailure[];
}

/** An address that already holds an outstanding invite: Render's dialog
 *  counts it as sent (resend is how that invite is renewed). */
export const INVITE_ALREADY_PENDING = "INVITE_ALREADY_PENDING";
/** A failure bex-api answered without its cause (core.CodeInternal). */
const INTERNAL = "INTERNAL";

/**
 * What one Send did, by Render's own rule over its answer:
 * - `sent`: every address was invited or already had an invite; the dialog
 *   says so and closes.
 * - `partial`: some were invited and some refused; the dialog stays open,
 *   the list refreshes, and `failed` names every address not invited.
 * - `refused`: nothing went out. `failures` are the refusals other than a
 *   pending invite; `pending` says whether any address had one.
 */
export type InviteOutcome =
  | { kind: "sent" }
  | { kind: "partial"; failed: string[] }
  | { kind: "refused"; failures: InviteEmailFailure[]; pending: boolean };

export function inviteOutcome(answer: InviteBatchAnswer): InviteOutcome {
  const failures = answer.errors.filter(
    ({ code }) => code !== INVITE_ALREADY_PENDING,
  );
  if (failures.length === 0) return { kind: "sent" };
  if (answer.success.length > 0) {
    return { kind: "partial", failed: answer.errors.map(({ email }) => email) };
  }
  return {
    kind: "refused",
    failures,
    pending: failures.length < answer.errors.length,
  };
}

/**
 * The server's sentence for each refused address, naming the address when the
 * sentence does not ("invalid email address"); none for a failure with no
 * public reason, which leaves the caller its generic copy.
 */
export function failureSentences(
  failures: readonly InviteEmailFailure[],
): string[] {
  return failures.flatMap(({ email, error, code }) => {
    if (code === INTERNAL) return [];
    const sentence = refusalSentence(error);
    if (!sentence) return [];
    return sentence.toLowerCase().includes(email.toLowerCase())
      ? [sentence]
      : [`${email}: ${sentence}`];
  });
}

/** What a Send resolves to: `sent` closes the dialog; `partial` keeps it open
 *  with the list refreshed; `failed` sent nothing. */
export type InviteResult = "sent" | "partial" | "failed";

/** Why the last Send did not close the dialog, and where the dialog shows it. */
export type InviteProblem =
  /** Under the address field: Render's "already part of the workspace". */
  | { at: "field"; message: string }
  /** The "An error occurred." alert, one line per sentence. */
  | { at: "alert"; lines: string[] }
  /** The plan wall with its upgrade CTA (a workspace's seats or roles). */
  | { at: "plan"; message: string };

/** One dialog's own sentences for reading an answer. */
export interface InviteSentences {
  /** The code of an address already in the workspace or org. */
  alreadyMemberCode: string;
  alreadyMembers: string;
  /** Organizations only: Render names addresses already invited there. */
  alreadyInvited?: string;
  partial: (emails: string) => string;
  /** Render's apology when nothing better can be said. */
  failed: string;
}

/**
 * Reads an invite answer into the Send's result and the problem the dialog
 * keeps open with (null once everything went out). Nothing sent names
 * members first, then (organizations) pending invites, then the server's
 * sentences, then the apology.
 */
export function readInviteAnswer(
  answer: InviteBatchAnswer | null | undefined,
  sentences: InviteSentences,
): { result: InviteResult; problem: InviteProblem | null } {
  if (!answer) {
    return {
      result: "failed",
      problem: { at: "alert", lines: [sentences.failed] },
    };
  }
  const outcome = inviteOutcome(answer);
  if (outcome.kind === "sent") return { result: "sent", problem: null };
  if (outcome.kind === "partial") {
    return {
      result: "partial",
      problem: {
        at: "alert",
        lines: [sentences.partial(outcome.failed.join(", "))],
      },
    };
  }
  if (
    outcome.failures.some(({ code }) => code === sentences.alreadyMemberCode)
  ) {
    return {
      result: "failed",
      problem: { at: "field", message: sentences.alreadyMembers },
    };
  }
  if (outcome.pending && sentences.alreadyInvited) {
    return {
      result: "failed",
      problem: { at: "field", message: sentences.alreadyInvited },
    };
  }
  const lines = failureSentences(outcome.failures);
  return {
    result: "failed",
    problem: {
      at: "alert",
      lines: lines.length > 0 ? lines : [sentences.failed],
    },
  };
}
