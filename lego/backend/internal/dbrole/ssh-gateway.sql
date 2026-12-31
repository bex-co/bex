-- Least-privilege control-plane grants for the ssh-gateway Postgres role
-- (w7/m56, docs/ADR035-ssh.md §116). This is the SINGLE SOURCE of the gateway's
-- database privilege surface: bex-api (Role.GrantMissing) and
-- scripts/ops/control-plane-db-role.sh apply it in production and
-- ssh_gateway_test.go applies the identical text in CI, so the shipped
-- boundary and the tested boundary cannot drift.
--
-- The role must already exist (the script/test create it and set its password).
-- __ROLE__ is substituted with the concrete role name by the caller. Every grant
-- below maps to a method the gateway actually calls — nothing more is granted, so
-- a stolen gateway credential cannot read api-key/OAuth, billing, usage,
-- registry-credential, git-connection, sandbox-key, or app/domain rows: those
-- tables are simply never granted (a fresh role has no table access by default).

-- Referencing public.* tables requires schema USAGE.
GRANT USAGE ON SCHEMA public TO __ROLE__;

-- The schema's version, one row that golang-migrate keeps and no tenant's data: a
-- new gateway is not Ready before its release's migrations (store.CheckMigrated).
GRANT SELECT ON schema_migrations TO __ROLE__;

-- Authenticate the SSH caller and resolve their workspace + membership. These are
-- READ-ONLY and are what the SSH authorization path (apps.ResolveSSHSession ->
-- AuthorizeApp -> the workspace resolver) needs; the gateway cannot write them.
GRANT SELECT ON ssh_keys TO __ROLE__;
GRANT SELECT ON tenants TO __ROLE__;
GRANT SELECT ON tenant_members TO __ROLE__;

-- Whether OpenFGA is still owed a member's role (core.Base.QueuedRole): whose,
-- and nothing else of the queue. The role itself is the membership's, above.
GRANT SELECT (tenant_id, subject) ON membership_role_reconciliations TO __ROLE__;

-- Its OWN session-audit rows: StartSSHSession INSERTs, EndSSHSession UPDATEs
-- (whose WHERE also needs SELECT on this one table).
GRANT SELECT, INSERT, UPDATE ON ssh_sessions TO __ROLE__;

-- The cross-replica exec-ticket single-use claim: ClaimShellNonce DELETEs expired
-- rows (WHERE needs SELECT) and INSERTs the claimed nonce.
GRANT SELECT, INSERT, DELETE ON shell_ticket_nonces TO __ROLE__;

-- The authorization audit trail (core.Base.Audit -> PGStore.Record). Append-only:
-- INSERT alone, no read of others' audit history.
GRANT INSERT ON audit_events TO __ROLE__;

-- The agent-session conversation transcript (ADR047 D9, w3/m43): the attach
-- listener replays stored parts (AgentSessionTranscriptReplay + AgentSessionTranscript-
-- MaxSeq, SELECT) and tees live parts (AppendAgentSessionTranscript, INSERT ...
-- ON CONFLICT DO NOTHING). No UPDATE/DELETE — retention pruning is bex-api's, not
-- the gateway's, so a stolen gateway credential can neither rewrite nor purge a
-- transcript.
GRANT SELECT, INSERT ON agent_session_transcripts TO __ROLE__;
-- The full tool outputs a clipped transcript item points at (w10/m18): the tee
-- stores them in the same append (INSERT ... ON CONFLICT DO NOTHING; the
-- per-session byte cap reads the session's rows, SELECT). Never UPDATE/DELETE.
GRANT SELECT, INSERT ON agent_session_tool_outputs TO __ROLE__;
GRANT SELECT ON agent_session_turns TO __ROLE__;

-- The agent-session row (ADR054 D7): the "Open in Zed" SSH resolver reads the
-- session by its ags-<id> username (GetAgentSession) to derive the sandbox pod
-- (<sandbox_id>-0) and namespace (<workspace_id>-sandbox) after authorizing
-- can_view_sensitive. READ-ONLY — the gateway never writes lifecycle; bex-api
-- alone advances phase/sandbox_id, so a stolen gateway credential can read a
-- session row but cannot mutate, cancel, or fabricate one.
GRANT SELECT ON agent_sessions TO __ROLE__;
