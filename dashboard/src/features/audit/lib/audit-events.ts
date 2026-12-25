import type { AuditLogsQuery } from "@/graphql/definitions";
import type { AuditEvent } from "@/features/audit/types";

/** The first page, and each Load more page, of the audit table. */
export const AUDIT_PAGE_SIZE = 20;

type RawEvent = NonNullable<AuditLogsQuery["auditLogs"]>[number];

/** The wire's audit events as the UI's, dropping id-less entries. */
export function toAuditEvents(
  raw: AuditLogsQuery["auditLogs"] | undefined,
): AuditEvent[] {
  return (raw ?? [])
    .filter((e): e is NonNullable<RawEvent> & { id: string } => !!e?.id)
    .map((e) => ({
      id: e.id,
      timestamp: e.timestamp ?? "",
      actor: e.actor ?? "",
      actorMethod: e.actorMethod ?? "",
      actorId: e.actorId ?? "",
      actorEmail: e.actorEmail ?? "",
      actorDeleted: e.actorDeleted === true,
      sourceIp: e.sourceIp ?? "",
      userAgent: e.userAgent ?? "",
      instance: e.instance ?? "",
      action: e.action ?? "",
      status: e.status === "denied" ? "denied" : "success",
      resource: e.resource ?? "",
      targetName: e.targetName ?? "",
      displayNameFrom: e.displayNameFrom ?? "",
      displayNameTo: e.displayNameTo ?? "",
      domain: e.domain ?? "",
      envGroupId: e.envGroupId ?? "",
      envGroupName: e.envGroupName ?? "",
      envVarKeys: names(e.envVarKeys),
      secretFileNames: names(e.secretFileNames),
      relation: e.relation ?? "",
      oauthClientId: e.oauthClientId ?? "",
      oauthAudience: e.oauthAudience ?? "",
      oauthScopes: names(e.oauthScopes),
      oauthGrantScopes: names(e.oauthGrantScopes),
    }));
}

/** A wire list of names without its null and empty entries. */
function names(raw: (string | null)[] | null | undefined): string[] {
  return (raw ?? []).filter(
    (name): name is string => typeof name === "string" && name !== "",
  );
}
