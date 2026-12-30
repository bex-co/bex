/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package audit

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// rest.go mounts Render's owner-scoped audit-logs path
// (GET /owners/{ownerId}/audit-logs, docs/ADR018/identity-workspaces-account.md
// "Audit logs" row) —
// NOT a bex-own /v1/audit-events noun (t003's explicit instruction). The wire
// shape below matches Render's published `auditLog` schema, captured from the
// public OpenAPI 2026-07-15 (w4/m26 — the schema was unresolvable from public
// docs when this surface was built; docs/render-artifacts/audit-logs-api.md
// records the capture): required id/timestamp/event/status/actor/metadata,
// actor an object {type, email?, id?}, metadata a string map, and status the
// closed success|error enum.
//
// renderAuditLog renders one Event in that vocabulary. resource is a bex
// extra (the OpenFGA object authorized against) Render has no equivalent
// field for; extra fields are tolerated by Render's open object schema.
type renderAuditLog struct {
	ID        string            `json:"id"`
	Timestamp string            `json:"timestamp"`
	Event     string            `json:"event"`
	Status    string            `json:"status"` // "success" | "error" (Render's closed enum)
	Actor     renderAuditActor  `json:"actor"`
	Metadata  map[string]string `json:"metadata"`           // always present, string values (Render's additionalProperties: string)
	Resource  string            `json:"resource,omitempty"` // bex extra
	// ActorDeleted is a bex extra beside Render's actor (w9/099): true when
	// the person who acted has since deleted their account, so the dashboard's
	// export writes Render's `Deleted User ID#<id>`. Render's actor schema
	// has no such flag, so actor itself stays Render's {type, id}.
	ActorDeleted bool `json:"actorDeleted,omitempty"`
}

// renderAuditActor is Render's actor object. type is the closed
// user|rest_api|system enum (actorType); id is a person's usr- id (w5/m277) and
// otherwise bex's caller subject; email is a person's current email (w9/m450).
// A person is a user actor or a person's own OAuth token (bex login, w9/130),
// which stays rest_api. The row stores only the subject
// (redaction-by-structure): the email is resolved when the log is read
// (resolveActors), so a deleted user's rows answer the id alone, and an API
// key or the system has none.
type renderAuditActor struct {
	Type  string `json:"type"`
	ID    string `json:"id,omitempty"`
	Email string `json:"email,omitempty"`
}

// actorType maps bex's stored caller method onto Render's closed actor.type
// enum: a Kratos browser session is a human "user", and so is an SSH gateway
// identity, whose subject is the person the key or ticket belongs to (a shell
// row, w9/m451); an oauth2 bearer (API key or OAuth client) is "rest_api";
// bex's own system rows — and an unattributed caller (e.g. a denied
// unauthenticated request), which has no better bucket in Render's
// vocabulary — are "system".
func actorType(method string) string {
	switch method {
	case core.MethodSession, core.MethodSSH, core.MethodShell, core.MethodAgentAttach, core.MethodSandboxExec:
		return "user"
	case core.MethodOAuth2, core.MethodS3Key:
		return "rest_api"
	default:
		return "system"
	}
}

// renderStatus maps bex's binary allow/deny outcome onto Render's closed
// success|error enum: a denial is an action that did not succeed. The
// distinction Render's enum cannot carry is preserved in metadata
// ("outcome": "denied") — nothing accepted is dropped. GraphQL (bex's own
// dialect, not a Render surface) keeps the richer "denied" value directly.
func renderStatus(e Event) string {
	if denied(e) {
		return "error"
	}
	return "success"
}

// renderMetadata builds Render's required string-map metadata: the audited
// target keyed by its kind (Render's own example is {"service": "srv-…"}; an
// object's is {"bucket": …, "key": …}),
// the maintenance-mode `to` flag, and the denied marker renderStatus's enum
// mapping would otherwise lose. Always non-nil so the field serializes as {}
// rather than null (the schema requires it).
func renderMetadata(e Event) map[string]string {
	md := map[string]string{}
	targetNameKey := "targetName"
	if kind, name, ok := core.SplitTarget(e.Target); ok {
		md[kind] = name
		switch kind {
		case "object":
			// An object's target names its bucket and its key (w21/094): two
			// keys, as the neighbouring kinds name theirs, not one "bucket/key"
			// string a reader must cut. The key is already escaped and bounded
			// (core.ObjectTarget).
			if bucket, key, isObject := core.SplitObjectTarget(name); isObject {
				delete(md, kind)
				md["bucket"], md["key"] = bucket, key
			}
		case core.EnvGroupTargetKind:
			// Render's key and form for an environment group (captured
			// 2026-12-24, w9-routine/100), beside bex's envGroup.
			md["environment_group"] = name
			if e.TargetName != "" {
				md["environment_group"] = name + " (" + e.TargetName + ")"
			}
		case core.OAuthClientTargetKind, core.OAuthGrantTargetKind:
			// An OAuth access grant or revocation names its client as bex's
			// client_id (w4/m454; Render's keys for these events were never
			// captured), and the client's name, or for the operator's
			// revocation the member whose grant it was.
			delete(md, kind)
			md["client_id"] = name
			targetNameKey = "client_name"
			if kind == core.OAuthGrantTargetKind {
				targetNameKey = "subject"
			}
		case core.OAuthAllClientsTargetKind:
			targetNameKey = "subject"
		}
	}
	// Target display name (generic across all target kinds).
	if e.TargetName != "" {
		md[targetNameKey] = e.TargetName
	}
	// The scopes a GrantOAuthAccessEvent's member granted (w4/m454).
	if len(e.OAuthGrantScopes) > 0 {
		md["scopes"] = strings.Join(e.OAuthGrantScopes, " ")
	}
	if e.MaintenanceModeTo != nil {
		md["to"] = strconv.FormatBool(*e.MaintenanceModeTo)
	}
	// What a workspace's two-factor requirement was set to (w22/m402).
	if e.TwoFactorRequiredTo != nil {
		md["to"] = strconv.FormatBool(*e.TwoFactorRequiredTo)
	}
	// What a workspace's Google-login requirement was set to (w7/m465).
	if e.GoogleLoginRequiredTo != nil {
		md["to"] = strconv.FormatBool(*e.GoogleLoginRequiredTo)
	}
	// The allowed login methods an org's Owner changed (w1/m792): Render's
	// names joined by commas, "" for any method.
	if e.LoginMethodsFrom != nil && e.LoginMethodsTo != nil {
		md["from"], md["to"] = *e.LoginMethodsFrom, *e.LoginMethodsTo
	}
	// The invited/changed role pair (w1/m33).
	if e.RoleFrom != nil {
		md["roleFrom"] = *e.RoleFrom
	}
	if e.RoleTo != nil {
		md["roleTo"] = *e.RoleTo
	}
	// How many machine credentials a membership removal revoked (w2/m163). A
	// removal disposes of the departing member's API keys in that workspace,
	// which can break automation — so the number is part of the record. Emitted
	// even when zero: "revoked none" is a finding, not an absence.
	if e.RevokedKeyCount != nil {
		md["revokedKeyCount"] = strconv.FormatInt(int64(*e.RevokedKeyCount), 10)
	}
	// The OpenFGA relation is bex's authorization term, not a Render field:
	// it stays only where it explains a refusal (w4/m321 t011).
	if e.Relation != "" && denied(e) {
		md["relation"] = e.Relation
	}
	if e.OAuthClientID != "" {
		md["oauthClientId"] = e.OAuthClientID
	}
	if e.OAuthAudience != "" {
		md["oauthAudience"] = e.OAuthAudience
	}
	if len(e.OAuthScopes) > 0 {
		md["oauthScopes"] = strings.Join(e.OAuthScopes, " ")
	}
	// What a rename, a custom-domain verb or an env-group link changed
	// (w5/183), in the keys the service's events use for the same facts. A
	// rename's from and to are Render's own (captured 2026-12-24,
	// w9-routine/100); Render's keys for the others were never captured.
	for key, value := range map[string]string{
		"from": e.DisplayNameFrom, "to": e.DisplayNameTo, "domain": e.Domain,
		"envGroupId": e.EnvGroupID, "envGroupName": e.EnvGroupName,
		"repoFrom": e.RepoFrom, "repoTo": e.RepoTo,
		"overlappingDeployPolicy": e.OverlappingDeployPolicy,
	} {
		if value != "" {
			md[key] = value
		}
	}
	// The variables an env var row created, changed or deleted (w9/m449):
	// names only, comma-separated, and beside them Render's own key, which
	// names secret files too (w9-routine/100).
	if len(e.EnvVarKeys) > 0 {
		md["envVarKeys"] = strings.Join(e.EnvVarKeys, ",")
	}
	if named := renderEnvVarNames(e); named != "" {
		md["environment_variable"] = named
	}
	if denied(e) {
		md["outcome"] = "denied"
	}
	// Where the actor acted from, in Render's own keys (w9/m450): present only
	// on a row the actor's own request caused, until the sweep clears it at
	// Service.RetentionDays (ADR086).
	if e.SourceIP != "" {
		md["source_ip"] = e.SourceIP
	}
	if e.UserAgent != "" {
		md["user_agent"] = e.UserAgent
	}
	// The instance a shell session ran on (w9/m451), Render's key.
	if e.InstanceID != "" {
		md["instance"] = e.InstanceID
	}
	return md
}

// renderEnvVarNames is Render's metadata.environment_variable, as its log
// spells it (captured 2026-12-24, w9-routine/100): "Environment Variable (KEY)"
// for each variable the row names and "Secret File (name)" for each file.
func renderEnvVarNames(e Event) string {
	named := make([]string, 0, len(e.EnvVarKeys)+len(e.SecretFileNames))
	for _, key := range e.EnvVarKeys {
		named = append(named, "Environment Variable ("+key+")")
	}
	for _, name := range e.SecretFileNames {
		named = append(named, "Secret File ("+name+")")
	}
	return strings.Join(named, ", ")
}

func toRenderAuditLog(e Event) renderAuditLog {
	return renderAuditLog{
		ID:           e.ID,
		Timestamp:    e.At.UTC().Format(time.RFC3339),
		Event:        renderEvent(e.Verb),
		Status:       renderStatus(e),
		Actor:        renderAuditActor{Type: actorType(e.CallerMethod), ID: e.actorID(), Email: e.ActorEmail},
		Metadata:     renderMetadata(e),
		Resource:     e.Resource,
		ActorDeleted: e.actorDeleted(),
	}
}

// auditLogWithCursor is Render's list-item envelope — the response is an
// array of {cursor, auditLog}, both required (auditLogWithCursor in the
// captured OpenAPI; the same {object, cursor} pattern deploys/env-vars use).
// The event id is a stable, opaque cursor.
type auditLogWithCursor struct {
	AuditLog renderAuditLog `json:"auditLog"`
	Cursor   string         `json:"cursor"`
}

// person reports whether e's actor is a person by its method alone (Render's
// "user" actor).
func (e Event) person() bool { return e.Caller != "" && actorType(e.CallerMethod) == "user" }

// token reports whether e's actor is an OAuth bearer: a person's own token
// (bex login), whose subject is the person, or an API key, whose subject is
// its client id. resolveActors tells them apart (w9/130).
func (e Event) token() bool { return e.Caller != "" && e.CallerMethod == core.MethodOAuth2 }

// actorDeleted reports whether e's person has deleted their account since:
// account deletion rewrote the row's subject to its marker. It rewrites only
// a person's subject, so a token row's marker is its person's.
func (e Event) actorDeleted() bool {
	return (e.person() || e.token()) && store.DeletedSubject(e.Caller)
}

// actorID is Render's actor.id: the usr- id resolveActors found for a person,
// else the stored subject.
func (e Event) actorID() string { return cmp.Or(e.ActorID, e.Caller) }

// toAuditLogList renders a page whose actors resolveActors resolved.
func toAuditLogList(events []Event) []auditLogWithCursor {
	out := make([]auditLogWithCursor, 0, len(events))
	for _, e := range events {
		out = append(out, auditLogWithCursor{AuditLog: toRenderAuditLog(e), Cursor: e.ID})
	}
	return out
}

// resolveActors fills a page's ActorID and ActorEmail (Render's actor.id and
// actor.email) for both adapters, in one read of each: a person answers the
// usr- id the members list and GET /v1/users show for them (w5/m277) and the
// email of their identity today (w9/m450). Every other actor keeps its subject
// and has no email. A failed or partial email read leaves the missing emails
// empty and never fails the log: the id still says who acted.
//
// A scoped API key without View workspace members (core.KeyWorkspaceMembers),
// the permission that lists the workspace's people and their emails, reads no
// email here either — the same rule as a deploy's trigger user or a
// credential's creator (w1/m756): the log still reads, with ids resolving
// and emails left empty. The identity read itself runs whatever the key may
// see, because it is also what proves a token's subject a person (w37/m948).
//
// A user actor is a person by its method. A token's subject is a person's only
// when it has a user id and is an identity (the email read found it) or a
// deleted person's marker (w9/130): a user id alone is not proof, as the
// members list minted them for API keys until keys stopped being members
// (w5/m103), and a token's row whose identity could not be read keeps its
// subject. An API key's client id, with no user id, is never read as an
// identity.
func (s *Service) resolveActors(ctx context.Context, events []Event) error {
	if err := s.resolveMemberTargets(ctx, events); err != nil {
		return err
	}
	people := map[string]bool{} // each subject once: true when a user actor names it
	var subjects []string
	for _, e := range events {
		if !e.person() && !e.token() {
			continue
		}
		if _, seen := people[e.Caller]; !seen {
			subjects = append(subjects, e.Caller)
		}
		people[e.Caller] = people[e.Caller] || e.person()
	}
	if len(subjects) == 0 {
		return nil
	}
	userIDs, err := core.PublicUserIDs(ctx, s.UserIDs, subjects)
	if err != nil {
		return err
	}
	identities := slices.DeleteFunc(subjects, func(subject string) bool {
		_, hasID := userIDs[subject]
		return !people[subject] && !hasID
	})
	var emails map[string]string
	showEmails := false
	if s.Emails != nil && len(identities) > 0 {
		emails, _ = s.Emails.LookupEmails(ctx, identities)
		granted, err := s.KeyGrantAllows(ctx, core.KeyWorkspaceMembers)
		showEmails = err == nil && granted
	}
	for i := range events {
		e := &events[i]
		id, hasID := userIDs[e.Caller]
		_, identity := emails[e.Caller]
		personToken := e.token() && hasID && (identity || store.DeletedSubject(e.Caller))
		if !e.person() && !personToken {
			continue
		}
		if hasID {
			e.ActorID = id
		}
		if showEmails {
			e.ActorEmail = emails[e.Caller]
		}
	}
	return nil
}

// memberTargetPrefix is core.MemberTarget's kind, which every row naming a
// workspace member as its target carries (role change, removal, leaving,
// two-factor reminder, organization membership).
const memberTargetPrefix = "member:"

// resolveMemberTargets rewrites each row's "member:<subject>" target to the
// member's usr- id (w9/157), the id the members list shows and Render's audit
// log names a person by, so a response never carries the identity subject
// (ADR020). One read for the page, through core.ActorIDs: a person, or a
// deleted person's marker, reads as their usr- id; a subject with no user id
// reads empty, which drops the target rather than serve a UUID. With no
// user-id lookup wired the target stays as stored. Resource and the row's
// other fields never carry the subject.
func (s *Service) resolveMemberTargets(ctx context.Context, events []Event) error {
	var subjects []string
	for _, e := range events {
		if subject, ok := strings.CutPrefix(e.Target, memberTargetPrefix); ok {
			subjects = append(subjects, subject)
		}
	}
	if len(subjects) == 0 || s.UserIDs == nil {
		return nil
	}
	shown, err := core.ActorIDs(ctx, nil, s.UserIDs, subjects)
	if err != nil {
		return err
	}
	for i := range events {
		e := &events[i]
		if subject, ok := strings.CutPrefix(e.Target, memberTargetPrefix); ok {
			if id := shown[subject]; id != "" {
				e.Target = memberTargetPrefix + id
			} else {
				e.Target = ""
			}
		}
	}
	return nil
}

// filterFromQuery translates Render's startTime/endTime/direction/cursor/
// limit query params into Filter, over the one shared translator (FilterOf)
// the GraphQL fragment also uses. direction is honored (w4/013) and read in
// Service.List; the time bounds are validated in FilterOf.
//
// A read of Render's events takes Render's window at now: a bound left out is
// filled in, the start renderLookback back and the end with now, and the
// whole is judged (checkRenderWindow, w6/451), firstDay being the log's first
// day (Service.firstDay, w6/475). An end that was not sent stays out of the
// filter, as nothing is later than now. includeBexEvents=true, a read Render
// does not have, keeps its bounds as sent (Filter.RenderEventsOnly).
//
// limit keeps the tolerant Atoi reading: this list clamps rather than rejects
// (see Filter.Limit), so an unparseable one falls through to the store's real
// default page, and an explicit zero is no row (Filter.Empty). Contrast deploys
// and jobs, whose stores read <=0 as absent and answer with the MAX page —
// which is why they reject a negative one instead.
//
// includeBexEvents is bex's one addition (w22/m903): the list answers only
// Render's events unless it is true, and a value other than true or false is
// a named 400.
func filterFromQuery(q url.Values, now, firstDay time.Time) (Filter, error) {
	limit := 0
	if v := q.Get("limit"); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			limit = n
		}
	}
	f, err := FilterOf(core.QueryArg(q, "startTime"), core.QueryArg(q, "endTime"), q.Get("direction"), q.Get("cursor"), limit)
	if err != nil {
		return Filter{}, err
	}
	f.Empty = core.IsZeroLimit(q.Get("limit"))
	includeBex, err := core.IncludeBexEvents(q)
	if err != nil {
		return Filter{}, err
	}
	f.RenderEventsOnly = !includeBex
	if includeBex {
		return f, nil
	}
	now = now.UTC()
	if !q.Has("startTime") {
		f.Since = now.Add(-renderLookback)
	}
	until := now
	if q.Has("endTime") {
		until = f.Until
	}
	return f, checkRenderWindow(f.Since, until, now, firstDay)
}

// RegisterREST mounts GET /v1/owners/{ownerId}/audit-logs. Store unconfigured
// => the Service returns core.ErrAuditUnavailable => 503; non-admin caller =>
// 403 (core.ErrForbidden) — both via the shared core.WriteErr mapper.
//
// It also mounts Render's GET /v1/organizations/{orgId}/audit-logs (w7/m464,
// ADR115 D7): the same parameters and rows, for an org's Owners.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/owners/{ownerId}/audit-logs", func(w http.ResponseWriter, r *http.Request) {
		s.serveAuditLogs(w, r, r.PathValue("ownerId"), s.workspaceLog)
	})
	mux.HandleFunc("GET /v1/organizations/{orgId}/audit-logs", func(w http.ResponseWriter, r *http.Request) {
		s.serveAuditLogs(w, r, r.PathValue("orgId"), s.organizationLog)
	})
}

// serveAuditLogs answers one of Render's audit-log lists, the log of id. It
// authorizes before it judges the filter, like the deploy, jobs and metrics
// lists: an unauthorized caller reads the authz refusal, never a 400 naming
// which argument was wrong. A window alone is refused first (windowRefusal).
func (s *Service) serveAuditLogs(w http.ResponseWriter, r *http.Request, id string, open logReader) {
	filter, refusal := filterFromQuery(r.URL.Query(), s.Now(), s.firstDay())
	if window := (windowRefusal{}); errors.As(refusal, &window) {
		core.WriteErr(w, refusal)
		return
	}
	read, err := open(r.Context(), id)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	if refusal != nil {
		core.WriteErr(w, refusal)
		return
	}
	events, err := read(filter)
	if err != nil {
		core.WriteErr(w, renderPlanRefusal(err))
		return
	}
	if err := s.resolveActors(r.Context(), events); err != nil {
		core.WriteErr(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, toAuditLogList(events))
}

// renderPlanRefusal is the plan gate's refusal in Render's sentence (read
// live 2026-12-27, w6/451), its code and params kept. GraphQL, the
// dashboard's read, keeps bex's words, which name the plan to move to.
func renderPlanRefusal(err error) error {
	var coded *core.CodedError
	if errors.As(err, &coded) && coded.Code == core.PlanFeatureRequiredCode {
		return core.NewBadRequestError(coded.Code, "audit logs not available for this plan", coded.Params)
	}
	return err
}
