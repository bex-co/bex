-- A refused row in a workspace's audit log names only who belongs to it
-- (docs/ADR072's by-id matrix, core.Base.withholdOutsider). This applies that
-- once to the rows stored before the rule: a person who was never in the
-- workspace loses caller, source_ip, user_agent and the oauth_* provenance. The
-- row keeps its verb, target, time and caller_method. It cannot be undone, so a
-- row in any doubt stays as it is.
--
-- Only a person's rows in the log of a workspace that exists are read: not an
-- API key's, an S3 key's, a sandbox's, a deleted account's marker or an
-- organization's log. The person was in the workspace, or may have been, when
--   * they are a member, made one of its API keys or own it from their sign-up;
--   * its log holds an allowed row of theirs, or a row of somebody else's about
--     them as a member (a role change, a removal);
--   * somebody joined and the log does not say who: an accepted invite with no
--     row, or an organization older than the log, whose people need no invite.
--
-- Running it again changes nothing. It takes row locks on the rows it changes
-- and no lock that stops a read or an insert.
WITH refused AS MATERIALIZED (
    SELECT e.id, e.workspace_id, e.caller
    FROM audit_events e
    JOIN tenants t ON t.id = e.workspace_id
    WHERE e.outcome = 'denied'
      AND e.caller <> '' AND e.caller NOT LIKE 'deleted:%'
      AND (e.caller_method IN ('session', 'ssh', 'shell', 'agent-attach', 'sandbox-exec')
           OR (e.caller_method = 'oauth2' AND e.oauth_client_id IS NOT NULL)) -- a key's row has no client
), outsider AS MATERIALIZED (
    SELECT p.workspace_id, p.caller
    FROM (SELECT DISTINCT workspace_id, caller FROM refused) p
    JOIN tenants t ON t.id = p.workspace_id
    WHERE t.owner_identity_id IS DISTINCT FROM p.caller
      AND NOT EXISTS (
          SELECT 1 FROM tenant_members m
          WHERE m.tenant_id = p.workspace_id AND p.caller IN (m.subject, m.created_by))
      AND NOT EXISTS (
          SELECT 1 FROM audit_events a
          WHERE a.workspace_id = p.workspace_id AND a.caller = p.caller AND a.outcome = 'allowed')
      AND NOT EXISTS (
          SELECT 1 FROM audit_events a
          WHERE a.workspace_id = p.workspace_id AND a.target = 'member:' || p.caller AND a.caller <> p.caller)
      AND NOT EXISTS (
          SELECT 1 FROM tenant_invites i
          WHERE i.tenant_id = p.workspace_id AND i.accepted_at IS NOT NULL
            AND NOT EXISTS (
                SELECT 1 FROM audit_events a
                WHERE a.workspace_id = i.tenant_id AND a.verb = 'members.AcceptInvite' AND a.target = 'invite:' || i.id))
      AND NOT EXISTS (
          SELECT 1 FROM organizations g
          WHERE g.id = t.organization_id AND g.created_at < (SELECT min(at) FROM audit_events))
)
UPDATE audit_events e
SET caller = '', source_ip = NULL, user_agent = NULL,
    oauth_client_id = NULL, oauth_audience = NULL, oauth_scopes = NULL,
    target = CASE WHEN e.target = 'member:' || e.caller THEN '' ELSE e.target END
FROM refused r
JOIN outsider o ON o.workspace_id = r.workspace_id AND o.caller = r.caller
WHERE e.id = r.id AND e.caller = r.caller;
