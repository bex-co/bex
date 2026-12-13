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

package agentsessions

import (
	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// GraphQL for ADR099 workspace skills, over the same core as REST and MCP.

var agentSkillGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentSkill",
	Description: "A workspace skill for cloud agents (ADR099): a SKILL.md every session of the workspace receives. body and content are on single reads only.",
	Fields: graphql.Fields{
		"id":          gqlutil.ReqStrField(func(v AgentSkill) any { return v.ID }),
		"ownerId":     gqlutil.ReqStrField(func(v AgentSkill) any { return v.OwnerID }),
		"name":        gqlutil.ReqStrField(func(v AgentSkill) any { return v.Name }),
		"description": gqlutil.ReqStrField(func(v AgentSkill) any { return v.Description }),
		"triggers": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(graphql.String))),
			func(v AgentSkill) any { return v.Triggers }),
		"enabled":   gqlutil.ReqBoolField(func(v AgentSkill) any { return v.Enabled }),
		"body":      gqlutil.OptionalStrField(func(v AgentSkill) any { return v.Body }),
		"content":   gqlutil.OptionalStrField(func(v AgentSkill) any { return v.Content }),
		"version":   gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v AgentSkill) any { return v.Version }),
		"updatedBy": gqlutil.OptionalStrField(func(v AgentSkill) any { return v.UpdatedBy }),
		"createdAt": gqlutil.TimeField(func(v AgentSkill) any { return v.CreatedAt }),
		"updatedAt": gqlutil.TimeField(func(v AgentSkill) any { return v.UpdatedAt }),
	},
})

var agentSkillListGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AgentSkillList",
	Fields: graphql.Fields{
		"ownerId": gqlutil.ReqStrField(func(v AgentSkillList) any { return v.OwnerID }),
		"skills":  gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(agentSkillGQLType))), func(v AgentSkillList) any { return v.Skills }),
	},
})

var agentSkillVersionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentSkillVersion",
	Description: "One saved version of a workspace skill (ADR099 D2). content, previousVersion and diff are on a single version read only; diff is a unified line diff against the previous version.",
	Fields: graphql.Fields{
		"skillId":         gqlutil.ReqStrField(func(v AgentSkillVersion) any { return v.SkillID }),
		"ownerId":         gqlutil.ReqStrField(func(v AgentSkillVersion) any { return v.OwnerID }),
		"version":         gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v AgentSkillVersion) any { return v.Version }),
		"shortId":         gqlutil.ReqStrField(func(v AgentSkillVersion) any { return v.ShortID }),
		"message":         gqlutil.ReqStrField(func(v AgentSkillVersion) any { return v.Message }),
		"createdBy":       gqlutil.OptionalStrField(func(v AgentSkillVersion) any { return v.CreatedBy }),
		"createdAt":       gqlutil.TimeField(func(v AgentSkillVersion) any { return v.CreatedAt }),
		"current":         gqlutil.ReqBoolField(func(v AgentSkillVersion) any { return v.Current }),
		"content":         gqlutil.OptionalStrField(func(v AgentSkillVersion) any { return v.Content }),
		"previousVersion": gqlutil.Typed(graphql.Int, func(v AgentSkillVersion) any { return optionalInt(v.PreviousVersion) }),
		"diff":            gqlutil.OptionalStrField(func(v AgentSkillVersion) any { return v.Diff }),
	},
})

var agentSkillVersionListGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AgentSkillVersionList",
	Fields: graphql.Fields{
		"skillId": gqlutil.ReqStrField(func(v AgentSkillVersionList) any { return v.SkillID }),
		"ownerId": gqlutil.ReqStrField(func(v AgentSkillVersionList) any { return v.OwnerID }),
		"versions": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(agentSkillVersionGQLType))),
			func(v AgentSkillVersionList) any { return v.Versions }),
		"nextCursor": gqlutil.OptionalStrField(func(v AgentSkillVersionList) any { return v.NextCursor }),
	},
})

// optionalInt maps 0 (absent) to null.
func optionalInt(n int) any {
	if n == 0 {
		return nil
	}
	return n
}

var agentSkillGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name:        "AgentSkillInput",
	Description: "A workspace skill's fields, or a whole SKILL.md as content. On update, omitted fields keep their value.",
	Fields: graphql.InputObjectConfigFieldMap{
		"name":        &graphql.InputObjectFieldConfig{Type: graphql.String},
		"description": &graphql.InputObjectFieldConfig{Type: graphql.String},
		"triggers":    &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.NewNonNull(graphql.String)), Description: `["user","model"] (default) or ["user"] (only when invoked).`},
		"enabled":     &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
		"body":        &graphql.InputObjectFieldConfig{Type: graphql.String},
		"content":     &graphql.InputObjectFieldConfig{Type: graphql.String, Description: "A whole SKILL.md, instead of name, description, triggers and body."},
		"ifVersion":   &graphql.InputObjectFieldConfig{Type: graphql.Int, Description: "Update only: refuse unless the skill is still at this version."},
	},
})

var agentSessionSkillGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name:        "AgentSessionSkillInput",
	Description: "A workspace skill a turn must follow (ADR099), with optional arguments for $ARGUMENTS.",
	Fields: graphql.InputObjectConfigFieldMap{
		"name":      &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"arguments": &graphql.InputObjectFieldConfig{Type: graphql.String},
	},
})

var agentSessionSkillGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AgentSessionSkill",
	Fields: graphql.Fields{
		"name":      gqlutil.ReqStrField(func(v SkillInvocation) any { return v.Name }),
		"arguments": gqlutil.OptionalStrField(func(v SkillInvocation) any { return v.Arguments }),
	},
})

func skillInputArg(raw any) AgentSkillInput {
	m, _ := raw.(map[string]any)
	in := AgentSkillInput{
		Name: gqlutil.StrPtr(m, "name"), Description: gqlutil.StrPtr(m, "description"),
		Enabled: gqlutil.BoolPtr(m, "enabled"), Body: gqlutil.StrPtr(m, "body"), Content: gqlutil.StrPtr(m, "content"),
		Triggers: gqlutil.StringList(m["triggers"]),
	}
	if v, ok := m["ifVersion"].(int); ok {
		in.IfVersion = &v
	}
	return in
}

// skillsArg reads the ADR099 invocations shared by create and steer.
func skillsArg(args map[string]any) []SkillInvocation {
	raw, _ := args["skills"].([]any)
	var out []SkillInvocation
	for _, item := range raw {
		m, _ := item.(map[string]any)
		out = append(out, SkillInvocation{Name: gqlutil.Str(m, "name"), Arguments: gqlutil.Str(m, "arguments")})
	}
	return out
}

func skillRefArgs() graphql.FieldConfigArgument {
	return graphql.FieldConfigArgument{
		"ownerId": gqlutil.Arg(graphql.String),
		"skill":   gqlutil.ReqArg(graphql.String),
	}
}

func (s *Service) skillQueries() graphql.Fields {
	return graphql.Fields{
		"agentSkills": &graphql.Field{
			Type:        graphql.NewNonNull(agentSkillListGQLType),
			Description: "The workspace's skills for cloud agents, without bodies.",
			Args:        graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.AgentSkills(p.Context, gqlutil.Str(p.Args, "ownerId"))
			},
		},
		"agentSkill": &graphql.Field{
			Type:        graphql.NewNonNull(agentSkillGQLType),
			Description: "One workspace skill by skl- id or name, with its body and SKILL.md.",
			Args:        skillRefArgs(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.AgentSkill(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "skill"))
			},
		},
		"agentSkillVersions": &graphql.Field{
			Type:        graphql.NewNonNull(agentSkillVersionListGQLType),
			Description: "A workspace skill's saved versions, newest first, without content. id is a skl- id or name.",
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"id":      gqlutil.ReqArg(graphql.String),
				"cursor":  gqlutil.Arg(graphql.String),
				"limit":   gqlutil.Arg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize-first head, like the session list.
				row, err := s.authorizeAgentSkillVersions(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "id"))
				if err != nil {
					return nil, err
				}
				limit, err := automationLimitArg(p.Args)
				if err != nil {
					return nil, err
				}
				return s.agentSkillVersionsFetched(p.Context, row, gqlutil.Str(p.Args, "cursor"), limit)
			},
		},
		"agentSkillVersion": &graphql.Field{
			Type:        graphql.NewNonNull(agentSkillVersionGQLType),
			Description: "One saved version of a workspace skill with its content and the diff against the previous version.",
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"id":      gqlutil.ReqArg(graphql.String),
				"version": gqlutil.ReqArg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.AgentSkillVersion(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "id"), gqlutil.Int(p.Args, "version"))
			},
		},
	}
}

func (s *Service) skillMutations() graphql.Fields {
	updateArgs := skillRefArgs()
	updateArgs["input"] = gqlutil.ReqArg(agentSkillGQLInput)
	return graphql.Fields{
		"createAgentSkill": &graphql.Field{
			Type:        graphql.NewNonNull(agentSkillGQLType),
			Description: "Add a workspace skill (admins only).",
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"input":   gqlutil.ReqArg(agentSkillGQLInput),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.CreateAgentSkill(p.Context, gqlutil.Str(p.Args, "ownerId"), skillInputArg(p.Args["input"]))
			},
		},
		"updateAgentSkill": &graphql.Field{
			Type:        graphql.NewNonNull(agentSkillGQLType),
			Description: "Change a workspace skill (admins only).",
			Args:        updateArgs,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.UpdateAgentSkill(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "skill"), skillInputArg(p.Args["input"]))
			},
		},
		"deleteAgentSkill": &graphql.Field{
			Type:        graphql.Boolean,
			Description: "Delete a workspace skill (admins only).",
			Args:        skillRefArgs(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				if err := s.DeleteAgentSkill(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "skill")); err != nil {
					return nil, err
				}
				return true, nil
			},
		},
	}
}
