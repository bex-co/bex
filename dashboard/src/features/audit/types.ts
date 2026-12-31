// bex-native projection of bex-api's audit-log surface (backend/internal/audit
// — w4/m10; docs/ADR006-bex-api.md § Audit log). `status` is the wire's "success" |
// "denied" (internal/audit/graphql.go's renderStatus), narrowed here so the UI
// never has to string-compare the raw value.

export interface AuditEvent {
  id: string;
  timestamp: string;
  actor: string;
  actorMethod: string;
  /** Render's actor.id: a person's usr- id (which a deleted user keeps), else
   *  the stored subject (w9/m450). "" on a refused row whose caller does not
   *  belong to the log: actorMethod alone says someone was signed in. */
  actorId: string;
  /** A person's current email (Render's actor.email); "" for an API key, the
   *  system and a deleted user. */
  actorEmail: string;
  /** The person has deleted their account (REST's actorDeleted, w9/099):
   *  the row names them by actorId as Render does, never the stored marker. */
  actorDeleted: boolean;
  /** Where the actor acted from (Render's source_ip / user_agent metadata);
   *  "" on a row no request of the actor caused. */
  sourceIp: string;
  userAgent: string;
  /** The service instance a shell session ran on (Render's metadata.instance,
   *  w9/m451); "" on every other row. */
  instance: string;
  action: string;
  status: "success" | "denied";
  resource: string;
  /** Target display name (backend migration 0038); "" on pre-0038 rows — the
   *  row falls back to the raw resource id. */
  targetName: string;
  /** A rename's label before and after; "" on every other row (w5/183). */
  displayNameFrom: string;
  displayNameTo: string;
  /** The hostname a custom-domain verb changed; "" on every other row. */
  domain: string;
  /** The env group a link or unlink changed; "" on every other row. */
  envGroupId: string;
  envGroupName: string;
  /** The variables an env var row created, changed or deleted, names only
   *  (w9/m449); empty on every other row. */
  envVarKeys: string[];
  /** The secret files an environment group's env var row names beside its
   *  variables (w9-routine/100); empty on every other row. */
  secretFileNames: string[];
  /** RelCan… the decision was made against; "" on pre-0088 and system rows. */
  relation: string;
  /** Verified OAuth client id; "" on session/machine/pre-0088 rows. */
  oauthClientId: string;
  /** Accepted API audience; "" when absent. */
  oauthAudience: string;
  /** Canonical capability scopes; empty when absent. */
  oauthScopes: string[];
  /** The scopes a GrantOAuthAccessEvent's member granted the client its
   *  resource names (w4/m454); empty on every other row. */
  oauthGrantScopes: string[];
}
