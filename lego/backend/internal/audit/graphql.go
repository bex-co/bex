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
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// graphql.go contributes the `auditLogs` root query — named to match the REST
// noun (t003), the dashboard's read path for the workspace Audit Log page.
// Resolves through the same List verb as REST, so the two surfaces can't
// diverge (t007 asserts this).

// auditMetadataGQLType projects the policy value or the `to` flag a toggle
// records (maintenance mode, a workspace's two-factor or Google-login requirement): REST's richer kind-keyed target metadata (w4/m26) is not mirrored
// here — the dashboard's one target need, the display name, ships as the
// flat `targetName` field on AuditLog below (w10/m5, the consumer the
// original scope cut waited for).
var auditMetadataGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AuditLogMetadata",
	Fields: graphql.Fields{
		"overlappingDeployPolicy": gqlutil.OptionalStrField(func(e Event) any { return e.OverlappingDeployPolicy }),
		"to": &graphql.Field{Type: graphql.Boolean, Resolve: gqlutil.Field(func(e Event) any {
			switch {
			case e.MaintenanceModeTo != nil:
				return *e.MaintenanceModeTo
			case e.TwoFactorRequiredTo != nil:
				return *e.TwoFactorRequiredTo
			case e.GoogleLoginRequiredTo != nil:
				return *e.GoogleLoginRequiredTo
			}
			return nil
		})},
	},
})

var auditLogGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AuditLog",
	Fields: graphql.Fields{
		"id":        gqlutil.StrField(func(e Event) any { return e.ID }),
		"timestamp": gqlutil.StrField(func(e Event) any { return e.At.UTC().Format(time.RFC3339) }),
		// actor answers what actorId does, "" where actorId is null: a person
		// by their usr- id, never by their internal identity or a deleted
		// person's marker (w37/m948).
		"actor":       gqlutil.StrField(func(e Event) any { return e.actorID() }),
		"actorMethod": gqlutil.StrField(func(e Event) any { return e.CallerMethod }),
		// REST's actor.id and actor.email (w9/m450): a person's usr- id and
		// current email, else the subject and null. A deleted user's row keeps
		// its usr- id, which Render's export names in place of an email.
		"actorId":    gqlutil.OptionalStrField(func(e Event) any { return e.actorID() }),
		"actorEmail": gqlutil.OptionalStrField(func(e Event) any { return e.ActorEmail }),
		// REST's actorDeleted (w9/099): the person has deleted their account.
		"actorDeleted": gqlutil.Typed(graphql.NewNonNull(graphql.Boolean), func(e Event) any { return e.actorDeleted() }),
		// Where the actor acted from, REST's metadata.source_ip and
		// metadata.user_agent; null on a row no request of the actor caused.
		"sourceIp":  gqlutil.OptionalStrField(func(e Event) any { return e.SourceIP }),
		"userAgent": gqlutil.OptionalStrField(func(e Event) any { return e.UserAgent }),
		// The instance a shell session ran on, REST's metadata.instance
		// (w9/m451); null on every other row.
		"instance": gqlutil.OptionalStrField(func(e Event) any { return e.InstanceID }),
		"action":   gqlutil.StrField(func(e Event) any { return renderEvent(e.Verb) }),
		// status keeps bex's richer denied value here: GraphQL is bex's own
		// dialect (Render has no public GraphQL), and the dashboard's badge
		// distinguishes a denial from an error. REST maps it onto Render's
		// closed success|error enum (renderStatus).
		"status": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(e Event) any {
			if denied(e) {
				return "denied"
			}
			return "success"
		})},
		// resource is what the row acted on: its target ("service:srv-…",
		// "project:prj-…") when it names one, else the workspace object, so
		// the dashboard's Resource column names a created or deleted service
		// instead of its workspace (w4/m321 t011).
		"resource": gqlutil.StrField(func(e Event) any { return cmp.Or(e.Target, e.Resource) }),
		// targetName is the target's stored display name (migration 0038);
		// null for pre-0038 rows (stored "") so the dashboard falls back to
		// the raw id rather than rendering an empty cell.
		"targetName": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(e Event) any {
			if e.TargetName == "" {
				return nil
			}
			return e.TargetName
		})},
		// What a rename, a custom-domain verb or an env-group link changed
		// (w5/183); empty for every other row.
		"displayNameFrom": gqlutil.StrField(func(e Event) any { return e.DisplayNameFrom }),
		"displayNameTo":   gqlutil.StrField(func(e Event) any { return e.DisplayNameTo }),
		"domain":          gqlutil.StrField(func(e Event) any { return e.Domain }),
		"envGroupId":      gqlutil.StrField(func(e Event) any { return e.EnvGroupID }),
		"envGroupName":    gqlutil.StrField(func(e Event) any { return e.EnvGroupName }),
		// The repository URLs a followed rename moved a service or Blueprint
		// between (w10/m490); empty for every other row.
		"repoFrom": gqlutil.StrField(func(e Event) any { return e.RepoFrom }),
		"repoTo":   gqlutil.StrField(func(e Event) any { return e.RepoTo }),
		// The variables an env var row created, changed or deleted, REST's
		// metadata.envVarKeys (w9/m449); null on every other row.
		"envVarKeys": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: gqlutil.Field(func(e Event) any {
			if len(e.EnvVarKeys) == 0 {
				return nil
			}
			return e.EnvVarKeys
		})},
		// The secret files an environment group's env var row names beside its
		// variables (w9-routine/100); null on every other row.
		"secretFileNames": gqlutil.StrsField(func(e Event) any { return emptyListAsNil(e.SecretFileNames) }),
		"relation":        gqlutil.StrField(func(e Event) any { return emptyAsNil(e.Relation) }),
		"oauthClientId":   gqlutil.StrField(func(e Event) any { return emptyAsNil(e.OAuthClientID) }),
		"oauthAudience":   gqlutil.StrField(func(e Event) any { return emptyAsNil(e.OAuthAudience) }),
		"oauthScopes": &graphql.Field{Type: graphql.NewList(graphql.String), Resolve: gqlutil.Field(func(e Event) any {
			if len(e.OAuthScopes) == 0 {
				return nil
			}
			return e.OAuthScopes
		})},
		// The scopes a GrantOAuthAccessEvent's member granted the client its
		// resource names (w4/m454), REST's metadata.scopes; null on every
		// other row.
		"oauthGrantScopes": gqlutil.StrsField(func(e Event) any { return emptyListAsNil(e.OAuthGrantScopes) }),
		"metadata": &graphql.Field{Type: auditMetadataGQLType, Resolve: gqlutil.Field(func(e Event) any {
			if e.MaintenanceModeTo == nil && e.TwoFactorRequiredTo == nil && e.GoogleLoginRequiredTo == nil && e.OverlappingDeployPolicy == "" && e.Verb != core.AuditVerbMaintenanceModeURIUpdated {
				return nil
			}
			return e
		})},
	},
})

// GraphQLQuery contributes `auditLogs(ownerId, startTime, endTime, direction,
// cursor, limit)` to the root Query. direction is read by the verb
// (Service.List), so a value other than forward is newest-first over REST and
// here alike (w6/364).
//
// organizationAuditLogs(organizationId, …) is the org log in the same dialect
// (w7/m464, ADR115 D7), through ListOrganization, which REST's org route
// also calls.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		// Each field authorizes before the arguments are judged, like the
		// REST routes: an unauthorized caller reads the authz refusal,
		// never a 400 naming which argument was wrong. The verbs are
		// explicit so denials audit as audit.List /
		// audit.ListOrganization, as the s.List / s.ListOrganization calls
		// recorded.
		"auditLogs": s.auditLogsField("ownerId", func(ctx context.Context, id string) (func(Filter) ([]Event, error), error) {
			ownerID, err := s.AuthorizeWorkspaceAuditLogAs(ctx, "audit.List", id)
			if err != nil {
				return nil, err
			}
			return func(f Filter) ([]Event, error) { return s.listAuthorized(ctx, ownerID, f) }, nil
		}),
		"organizationAuditLogs": s.auditLogsField("organizationId", func(ctx context.Context, id string) (func(Filter) ([]Event, error), error) {
			orgKey, err := s.AuthorizeOrganizationAuditLogAs(ctx, "audit.ListOrganization", id)
			if err != nil {
				return nil, err
			}
			return func(f Filter) ([]Event, error) { return s.listOrganizationAuthorized(ctx, id, orgKey, f) }, nil
		}),
	}
}

// auditLogsField is one audit-log list field: authorize reads the id, judges
// the shared arguments once, then reads. authorize runs first so the filter
// is never judged for a caller who cannot read the log.
func (s *Service) auditLogsField(key string, authorize func(context.Context, string) (func(Filter) ([]Event, error), error)) *graphql.Field {
	return &graphql.Field{
		Type: graphql.NewList(auditLogGQLType),
		Args: graphql.FieldConfigArgument{
			key:         gqlutil.ReqArg(graphql.String),
			"startTime": gqlutil.Arg(graphql.String),
			"endTime":   gqlutil.Arg(graphql.String),
			"direction": gqlutil.Arg(graphql.String),
			"cursor":    gqlutil.Arg(graphql.String),
			"limit":     gqlutil.Arg(graphql.Int),
		},
		Resolve: func(p graphql.ResolveParams) (any, error) {
			read, err := authorize(p.Context, p.Args[key].(string))
			if err != nil {
				return nil, err
			}
			f, err := FilterOf(
				gqlutil.StrPtr(p.Args, "startTime"), gqlutil.StrPtr(p.Args, "endTime"),
				gqlutil.Str(p.Args, "direction"), gqlutil.Str(p.Args, "cursor"), gqlutil.Int(p.Args, "limit"),
			)
			if err != nil {
				return nil, err
			}
			// An explicit zero is REST's: no row. The argument map tells it
			// from an omitted limit, which reads as zero once an int.
			if limit := gqlutil.IntPtr(p.Args, "limit"); limit != nil && *limit == 0 {
				f.Empty = true
			}
			events, err := read(f)
			if err != nil {
				return nil, err
			}
			if err := s.resolveActors(p.Context, events); err != nil {
				return nil, err
			}
			return events, nil
		},
	}
}

func emptyListAsNil(list []string) any {
	if len(list) == 0 {
		return nil
	}
	return list
}

func emptyAsNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}
