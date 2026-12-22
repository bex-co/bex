const inviteTokenPattern = /^[0-9a-f]{32}$/;

/** Accept only the current server-minted 128-bit lowercase hex capability. */
export function parseInviteToken(value: unknown): string | null {
  return typeof value === "string" && inviteTokenPattern.test(value)
    ? value
    : null;
}

/** A workspace invite's link carries `invite=<token>`, an organization's
 * `org-invite=<token>`. One is never redeemed as the other. */
export type InviteKind = "workspace" | "organization";

export type PendingInvite = { kind: InviteKind; token: string };

export type StoredInvite = PendingInvite & {
  version: 2;
  subject: string | null;
};

function asRecord(value: unknown): Record<string, unknown> | null {
  return value && typeof value === "object" && !Array.isArray(value)
    ? (value as Record<string, unknown>)
    : null;
}

export function parsePendingInvite(value: unknown): PendingInvite | null {
  const record = asRecord(value);
  const token = parseInviteToken(record?.token);
  const kind = record?.kind;
  return token && (kind === "workspace" || kind === "organization")
    ? { kind, token }
    : null;
}

/** Accept an unbound invite or one exact, bounded identity subject. */
export function isValidInviteSubject(value: unknown): value is string | null {
  return (
    value === null ||
    (typeof value === "string" &&
      value.length > 0 &&
      value.length <= 256 &&
      !/[\u0000-\u001f\u007f]/.test(value))
  );
}

/** Version 1 envelopes predate organization invites, so they name a workspace. */
export function parseStoredInvite(value: unknown): StoredInvite | null {
  const record = asRecord(value);
  if (!record) return null;
  const keys = Object.keys(record).sort().join(",");
  const envelope =
    record.version === 1 && keys === "subject,token,version"
      ? { ...record, kind: "workspace" }
      : record.version === 2 && keys === "kind,subject,token,version"
        ? record
        : null;
  const invite = parsePendingInvite(envelope);
  const subject = record.subject;
  if (!invite || !isValidInviteSubject(subject)) return null;
  return { version: 2, ...invite, subject };
}
