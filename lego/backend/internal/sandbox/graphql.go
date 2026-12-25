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

package sandbox

import (
	"cmp"
	"fmt"
	"maps"
	"slices"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/types/datacenters"
)

// networkPolicyTypeField resolves both `type` and its `default` alias.
var networkPolicyTypeField = gqlutil.ReqStrField(func(p *NetworkPolicy) any { return string(p.Default) })

var sandboxNetworkPolicyRuleGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxNetworkPolicyRule",
	Fields: graphql.Fields{
		"domain":   gqlutil.ReqStrField(func(r NetworkPolicyRule) any { return r.Domain }),
		"protocol": gqlutil.ReqStrField(func(r NetworkPolicyRule) any { return r.Protocol }),
	},
})

var sandboxNetworkPolicyGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxNetworkPolicy",
	Fields: graphql.Fields{
		"type":    networkPolicyTypeField,
		"default": networkPolicyTypeField, // Render's deprecated alias of type
		// Allow-list destinations; null for allow-all and deny-all, as REST
		// and MCP omit them.
		"rules": gqlutil.Typed(graphql.NewList(graphql.NewNonNull(sandboxNetworkPolicyRuleGQLType)), func(p *NetworkPolicy) any {
			if p.Rules == nil {
				return nil
			}
			return p.Rules
		}),
	},
})

var sandboxNetworkPolicyRuleInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "SandboxNetworkPolicyRuleInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"domain":   &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"protocol": &graphql.InputObjectFieldConfig{Type: graphql.String},
	},
})

var sandboxNetworkPolicyInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "SandboxNetworkPolicyInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"type":    &graphql.InputObjectFieldConfig{Type: graphql.String},
		"default": &graphql.InputObjectFieldConfig{Type: graphql.String},
		"rules":   &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.NewNonNull(sandboxNetworkPolicyRuleInput))},
	},
})

// networkPolicyFromArgs decodes the GraphQL input into the shared create shape:
// an absent `rules` stays nil (so allow-all/deny-all are not refused), a
// present one — even empty — is passed on for the shared validation.
func networkPolicyFromArgs(raw map[string]any) *NetworkPolicy {
	policy := &NetworkPolicy{Default: NetworkPolicyDefault(gqlutil.Str(raw, "default")), Type: NetworkPolicyDefault(gqlutil.Str(raw, "type"))}
	if items, ok := raw["rules"].([]any); ok {
		policy.Rules = make([]NetworkPolicyRule, 0, len(items))
		for _, item := range items {
			rule, _ := item.(map[string]any)
			policy.Rules = append(policy.Rules, NetworkPolicyRule{Domain: gqlutil.Str(rule, "domain"), Protocol: gqlutil.Str(rule, "protocol")})
		}
	}
	return policy
}

// sandboxExecutionGQLType is Render's execution record (w32/m298).
var sandboxExecutionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SandboxExecution",
	Fields: graphql.Fields{
		"id":        gqlutil.ReqStrField(func(e Execution) any { return e.ID }),
		"sandboxId": gqlutil.ReqStrField(func(e Execution) any { return e.SandboxID }),
		"type":      gqlutil.ReqStrField(func(e Execution) any { return e.Type }),
		"operation": gqlutil.ReqStrField(func(e Execution) any { return e.Operation }),
		"command":   gqlutil.StrField(func(e Execution) any { return e.Command }),
		"userId":    gqlutil.ReqStrField(func(e Execution) any { return e.UserID }),
		"startedAt": gqlutil.TimeField(func(e Execution) any { return e.StartedAt }),
		"stoppedAt": gqlutil.TimeField(func(e Execution) any { return e.StoppedAt }),
		"exitCode":  gqlutil.IntField(func(e Execution) any { return e.ExitCode }),
	},
})

// sandboxGQLType is the GraphQL projection of a Sandbox, keeping the third
// surface behavior-identical to REST/MCP (the three-adapter
// parity). Extra fields (owner/workspace/image) are a safe superset over the
// Render REST shape.
var sandboxGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "Sandbox",
	// The drawer's fields (w1/m658) beside the REST shape.
	Fields: withFields(sandboxDetailFields(), graphql.Fields{
		"id": gqlutil.ReqStrField(func(s Sandbox) any { return s.ID }),
		// Render's optional sandbox name (w5/m287); null when unnamed.
		"name": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(s Sandbox) any {
			if s.Name == nil {
				return nil
			}
			return *s.Name
		})},
		"plan":      gqlutil.StrField(func(s Sandbox) any { return string(s.Plan) }),
		"status":    gqlutil.ReqStrField(func(s Sandbox) any { return string(s.Status) }),
		"owner":     gqlutil.StrField(func(s Sandbox) any { return s.Owner }),
		"workspace": gqlutil.StrField(func(s Sandbox) any { return s.Workspace }),
		"image":     gqlutil.StrField(func(s Sandbox) any { return s.Image }),
		"region":    gqlutil.StrField(func(s Sandbox) any { return s.Region }),
		// The data center the sandbox runs in, the one its region maps to
		// (ADR128); the drawer names it in place of the region (w10/m1021).
		"dataCenter": gqlutil.DataCenterField(func(s Sandbox) datacenters.DataCenter { return datacenters.ForRegion(s.Region) }),
		// Render's createdAt and nullable terminatedAt (w3/m318), RFC3339.
		"createdAt":    gqlutil.TimeField(func(s Sandbox) any { return s.CreatedAt }),
		"terminatedAt": gqlutil.TimeField(func(s Sandbox) any { return s.TerminatedAt }),
		"timeoutSeconds": &graphql.Field{Type: graphql.Int, Resolve: gqlutil.Field(func(s Sandbox) any {
			return s.TimeoutSeconds
		})},
		"idleTimeoutSeconds": &graphql.Field{Type: graphql.Int, Resolve: gqlutil.Field(func(s Sandbox) any {
			return s.IdleTimeoutSeconds
		})},
		"networkPolicy": &graphql.Field{Type: sandboxNetworkPolicyGQLType, Resolve: gqlutil.Field(func(s Sandbox) any {
			return s.NetworkPolicy
		})},
		// The group the sandbox belongs to (w22/m311); null for an agent-session
		// sandbox and when the deployment has no group store.
		"sandboxGroupId": gqlutil.OptionalStrField(func(s Sandbox) any { return s.SandboxGroupID }),
		// Its public ports (w22/m939), on the detail read.
		"exposedPorts": sandboxExposedPortsField,
	}),
})

// withFields is extra with base's fields added.
func withFields(extra, base graphql.Fields) graphql.Fields {
	maps.Copy(extra, base)
	return extra
}

// envFromArgs turns GraphQL's `[{key, value}]` into Render's env map. A
// sandbox has no generated values, and a repeated key is ambiguous.
func envFromArgs(raw any) (map[string]string, error) {
	list, _ := raw.([]any)
	if len(list) == 0 {
		return nil, nil
	}
	env := make(map[string]string, len(list))
	// A refusal names the entry by its index: its key is not yet checked
	// against the key rule, and may be anything (ADR006, w22/m1214).
	for i, item := range list {
		m, _ := item.(map[string]any)
		key, _ := m["key"].(string)
		if generate, _ := m["generateValue"].(bool); generate {
			return nil, core.NewBadRequestError(CodeSandboxEnvInvalid,
				fmt.Sprintf("env[%d].generateValue is not supported for sandboxes; pass a value", i),
				map[string]any{"field": "env", "index": i})
		}
		if _, dup := env[key]; dup {
			return nil, core.NewBadRequestError(CodeSandboxEnvInvalid,
				fmt.Sprintf("env[%d].key is given more than once; give each key once", i),
				map[string]any{"field": "env", "index": i})
		}
		env[key], _ = m["value"].(string)
	}
	return env, nil
}

// selectsSandboxDetails reports whether the GraphQL selection requests any
// field populated by Service.withDetails (lifecycle start/trigger/source or
// imported-image name).
func selectsSandboxDetails(p graphql.ResolveParams) bool {
	return slices.ContainsFunc([]string{"startedAt", "trigger", "source", "sourceBuild"}, func(field string) bool {
		return gqlutil.Selects(p, field)
	})
}

func (s *Service) GraphQLQuery() graphql.Fields {
	fields := graphql.Fields{
		"sandboxes": &graphql.Field{
			Type: graphql.NewList(sandboxGQLType),
			Args: gqlutil.PageArgs(graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				// Render's list `status` filter; omitted = every status but terminated.
				"status": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(graphql.String))),
				// Render's exact-match name filter.
				"name": gqlutil.Arg(graphql.String),
				// Render's group filter (w22/m311): the group must belong to ownerId.
				"sandboxGroupId": gqlutil.Arg(graphql.String),
			}),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				ctx := gqlutil.OwnerScoped(p)
				out, err := s.listFiltered(ctx, gqlutil.StringList(p.Args["status"]), gqlutil.Str(p.Args, "name"), gqlutil.Str(p.Args, "sandboxGroupId"))
				if err != nil {
					return nil, err
				}
				// A limit outside 1 to 100 answers the sandbox lists'
				// sentence, as REST's gate does, before PageInOrder's.
				if _, err := listPageLimit(gqlutil.IntPtr(p.Args, "limit")); err != nil {
					return nil, err
				}
				// REST's order: newest first, which a page keeps.
				page, err := gqlutil.PageInOrder(p, core.ZeroRefused, out, func(b Sandbox) string { return b.ID }, ids.Sandbox)
				if err != nil {
					return nil, err
				}
				if selectsSandboxDetails(p) {
					return s.withDetails(ctx, s.WorkspaceOrDefault(ctx), page)
				}
				return page, nil
			},
		},
		// Render's execution history, newest first (w32/m298).
		"sandboxExecutions": &graphql.Field{
			Type: graphql.NewList(sandboxExecutionGQLType),
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
				"cursor":  gqlutil.Arg(graphql.String),
				"limit":   gqlutil.Arg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Resolve (and authorize) the sandbox before judging the
				// limit, like the sibling lists: a denied caller reads
				// the refusal, never the limit's 400. The As seam keeps
				// the sandbox.ListExecutions audit verb the REST/MCP
				// verb recorded (w21/093), not this resolver's name.
				h, err := s.executionsTargetAs(gqlutil.OwnerScoped(p), p.Args["id"].(string), core.RelCanView, "sandbox.ListExecutions")
				if err != nil {
					return nil, err
				}
				limit, err := listPageLimit(gqlutil.IntPtr(p.Args, "limit"))
				if err != nil {
					return nil, err
				}
				envelopes, err := s.listExecutionsFetched(gqlutil.OwnerScoped(p), h, gqlutil.Str(p.Args, "cursor"), limit)
				if err != nil {
					return nil, err
				}
				views := make([]Execution, len(envelopes))
				for i, e := range envelopes {
					views[i] = e.Execution
				}
				return views, nil
			},
		},
		"sandboxExecution": &graphql.Field{
			Type: sandboxExecutionGQLType,
			Args: graphql.FieldConfigArgument{
				"id":          gqlutil.ReqArg(graphql.String),
				"executionId": gqlutil.ReqArg(graphql.String),
				"ownerId":     gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GetExecution(gqlutil.OwnerScoped(p), p.Args["id"].(string), p.Args["executionId"].(string))
			},
		},
		"sandbox": &graphql.Field{
			Type: sandboxGQLType,
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// The drawer's details cost a read of their own; a by-id lookup
				// (a link) asks for none of them, and only the drawer's read
				// asks what the sandbox cost (w1/m759).
				cost := gqlutil.Selects(p, "cost")
				if cost || selectsSandboxDetails(p) {
					return s.GetDetailed(gqlutil.OwnerScoped(p), p.Args["id"].(string), cost)
				}
				return s.Get(gqlutil.OwnerScoped(p), p.Args["id"].(string))
			},
		},
	}
	maps.Copy(fields, s.groupQueryFields())
	maps.Copy(fields, s.credentialQueryFields())
	maps.Copy(fields, s.imageQueryFields())
	maps.Copy(fields, s.snapshotQueryFields())
	maps.Copy(fields, s.groupPageQueryFields())
	return s.limitedFields("Query", fields)
}

func (s *Service) GraphQLMutation() graphql.Fields {
	fields := graphql.Fields{
		"createSandbox": &graphql.Field{
			Type: sandboxGQLType,
			Args: graphql.FieldConfigArgument{
				"template":       gqlutil.Arg(graphql.String),
				"plan":           gqlutil.Arg(graphql.String),
				"ownerId":        gqlutil.Arg(graphql.String),
				"region":         gqlutil.Arg(graphql.String),
				"timeoutSeconds": gqlutil.Arg(graphql.Int),
				// Render's idleTimeoutSeconds: omitted = 900, 0 disables idle
				// suspension; see resolveIdleTimeout.
				"idleTimeoutSeconds": gqlutil.Arg(graphql.Int),
				"networkPolicy":      gqlutil.Arg(sandboxNetworkPolicyInput),
				"name":               gqlutil.Arg(graphql.String),
				// Render's sandboxGroupId (w22/m311): omitted = the default group.
				"sandboxGroupId": gqlutil.Arg(graphql.String),
				// Render's buildId / buildName (w2/m358): start from an image
				// imported into the sandbox's group.
				"buildId":   gqlutil.Arg(graphql.String),
				"buildName": gqlutil.Arg(graphql.String),
				// Render's snapshotId / snapshotName (w32/m285): start from a
				// snapshot of the sandbox's group.
				"snapshotId":   gqlutil.Arg(graphql.String),
				"snapshotName": gqlutil.Arg(graphql.String),
				// Render's create-time env; write-only, so no read field.
				"env": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(gqlutil.EnvVarInputType))),
				// Render's exposedPorts (w22/m939): ports served at public
				// URLs from the start.
				"exposedPorts": gqlutil.Arg(graphql.NewList(graphql.NewNonNull(sandboxPortInput))),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				env, envErr := envFromArgs(p.Args["env"])
				var policy *NetworkPolicy
				if raw, ok := p.Args["networkPolicy"].(map[string]any); ok {
					policy = networkPolicyFromArgs(raw)
				}
				box, err := s.Create(p.Context, CreateRequest{
					OwnerID:            gqlutil.Str(p.Args, "ownerId"),
					Template:           gqlutil.Str(p.Args, "template"),
					Plan:               Plan(gqlutil.Str(p.Args, "plan")),
					Region:             gqlutil.Str(p.Args, "region"),
					TimeoutSeconds:     gqlutil.IntPtr(p.Args, "timeoutSeconds"),
					IdleTimeoutSeconds: gqlutil.IntPtr(p.Args, "idleTimeoutSeconds"),
					Name:               gqlutil.Str(p.Args, "name"),
					NetworkPolicy:      policy,
					Env:                env,
					envErr:             envErr,
					SandboxGroupID:     gqlutil.Str(p.Args, "sandboxGroupId"),
					BuildID:            gqlutil.Str(p.Args, "buildId"),
					BuildName:          gqlutil.Str(p.Args, "buildName"),
					SnapshotID:         gqlutil.Str(p.Args, "snapshotId"),
					SnapshotName:       gqlutil.Str(p.Args, "snapshotName"),
					ExposedPorts:       portsFromArgs(p.Args["exposedPorts"]),
				})
				if err != nil {
					return nil, err
				}
				if selectsSandboxDetails(p) {
					ws := cmp.Or(box.Workspace, s.WorkspaceOrDefault(gqlutil.OwnerScoped(p)))
					enriched, err := s.withDetails(core.WithWorkspace(p.Context, ws), ws, []Sandbox{box})
					if err != nil {
						return nil, err
					}
					return enriched[0], nil
				}
				return box, nil
			},
		},
		"suspendSandbox": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if err := s.Suspend(gqlutil.OwnerScoped(p), p.Args["id"].(string)); err != nil {
					return false, err
				}
				return true, nil
			},
		},
		// Render's stop-sandbox-execution as a bex extension (w3/m749): true
		// once the command has ended, and when it had already finished.
		"stopSandboxExecution": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{
				"sandboxId":   gqlutil.ReqArg(graphql.String),
				"executionId": gqlutil.ReqArg(graphql.String),
				"ownerId":     gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if err := s.StopExecution(gqlutil.OwnerScoped(p), p.Args["sandboxId"].(string), p.Args["executionId"].(string)); err != nil {
					return false, err
				}
				return true, nil
			},
		},
		"terminateSandbox": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{
				"id":      gqlutil.ReqArg(graphql.String),
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if err := s.Terminate(gqlutil.OwnerScoped(p), p.Args["id"].(string)); err != nil {
					return false, err
				}
				return true, nil
			},
		},
	}
	maps.Copy(fields, s.portMutationFields())
	maps.Copy(fields, s.groupMutationFields())
	maps.Copy(fields, s.credentialMutationFields())
	maps.Copy(fields, s.imageMutationFields())
	maps.Copy(fields, s.snapshotMutationFields())
	maps.Copy(fields, s.shellMutationFields())
	return s.limitedFields("Mutation", fields)
}
