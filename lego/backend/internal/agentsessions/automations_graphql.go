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
	"encoding/json"
	"maps"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// GraphQL for ADR101 agent automations, over the same core as REST and MCP.
// The shapes mirror the REST JSON field for field; the template's
// outputSchema is JSON text, as on a session create (GraphQL has no JSON
// scalar here).

func strList(f func(AutomationTemplate) any) *graphql.Field {
	return &graphql.Field{Type: graphql.NewList(graphql.NewNonNull(graphql.String)), Resolve: gqlutil.Field(f)}
}

var automationScheduleGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentAutomationSchedule",
	Description: "When an automation fires.", // ADR101 D2
	Fields: graphql.Fields{
		"frequency": gqlutil.ReqStrField(func(v AutomationSchedule) any { return v.Frequency }),
		"minute": gqlutil.IntField(func(v AutomationSchedule) any {
			if v.Minute == nil {
				return nil
			}
			return *v.Minute
		}),
		"at":       gqlutil.OptionalStrField(func(v AutomationSchedule) any { return v.At }),
		"weekdays": &graphql.Field{Type: graphql.NewList(graphql.NewNonNull(graphql.String)), Resolve: gqlutil.Field(func(v AutomationSchedule) any { return v.Weekdays })},
		"runAt":    gqlutil.TimeField(func(v AutomationSchedule) any { return v.RunAt }),
		"cron":     gqlutil.OptionalStrField(func(v AutomationSchedule) any { return v.Cron }),
		"timezone": gqlutil.ReqStrField(func(v AutomationSchedule) any { return v.Timezone }),
		"endsAt":   gqlutil.TimeField(func(v AutomationSchedule) any { return v.EndsAt }),
	},
})

var automationTriggerGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AgentAutomationTrigger",
	Fields: graphql.Fields{
		"type": gqlutil.ReqStrField(func(v AutomationTrigger) any { return v.Type }),
		"schedule": gqlutil.Typed(automationScheduleGQLType, func(v AutomationTrigger) any {
			if v.Schedule == nil {
				return nil
			}
			return *v.Schedule
		}),
	},
})

var automationAgentConfigGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AgentAutomationAgentConfig",
	Fields: graphql.Fields{
		"agent":    gqlutil.ReqStrField(func(v AutomationAgentConfig) any { return v.Agent }),
		"model":    gqlutil.OptionalStrField(func(v AutomationAgentConfig) any { return v.Model }),
		"template": gqlutil.OptionalStrField(func(v AutomationAgentConfig) any { return v.Template }),
		"githubCli": &graphql.Field{Type: graphql.Boolean, Description: "This automation's gh binding: null inherits the workspace's automations default, false turns gh off for its sessions, true turns it on against an inherited off. Its sessions read it live, so an edit applies from their next gh call.",
			Resolve: gqlutil.Field(func(v AutomationAgentConfig) any { return v.GitHubCLI })},
	},
})

var automationTemplateGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentAutomationTemplate",
	Description: "The session each fire starts.", // ADR101 D5
	Fields: graphql.Fields{
		"task":        gqlutil.ReqStrField(func(v AutomationTemplate) any { return v.Task }),
		"repo":        gqlutil.OptionalStrField(func(v AutomationTemplate) any { return v.Repo }),
		"branch":      gqlutil.OptionalStrField(func(v AutomationTemplate) any { return v.Branch }),
		"title":       gqlutil.OptionalStrField(func(v AutomationTemplate) any { return v.Title }),
		"tags":        strList(func(v AutomationTemplate) any { return v.Tags }),
		"agentConfig": gqlutil.Typed(graphql.NewNonNull(automationAgentConfigGQLType), func(v AutomationTemplate) any { return v.AgentConfig }),
		"maxSpendUSD": gqlutil.FloatField(func(v AutomationTemplate) any {
			if v.MaxSpendUSD == nil {
				return nil
			}
			return *v.MaxSpendUSD
		}),
		"secretNames": strList(func(v AutomationTemplate) any { return v.SecretNames }),
		"skills":      &graphql.Field{Type: graphql.NewList(graphql.NewNonNull(agentSessionSkillGQLType)), Resolve: gqlutil.Field(func(v AutomationTemplate) any { return v.Skills })},
		"outputSchema": jsonTextField("The JSON Schema each session's result must satisfy, as JSON text, or null.",
			func(v AutomationTemplate) any {
				if v.OutputSchema == nil {
					return nil
				}
				return v.OutputSchema
			}),
		"outputRequired": gqlutil.BoolField(func(v AutomationTemplate) any {
			if v.OutputRequired == nil {
				return nil
			}
			return *v.OutputRequired
		}),
		"egressAllowlist": strList(func(v AutomationTemplate) any { return v.EgressAllowlist }),
	},
})

var automationNotificationsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentAutomationNotifications",
	Description: "How an automation tells its creator about runs.", // w9/m343
	Fields: graphql.Fields{
		"email": &graphql.Field{Type: graphql.NewNonNull(graphql.String),
			Description: "always, on_failure, on_success or never: which run outcomes email the creator.",
			Resolve:     gqlutil.Field(func(v AutomationNotifications) any { return v.Email })},
		"includeFinalResponse": &graphql.Field{Type: graphql.NewNonNull(graphql.Boolean),
			Description: "Whether a run-end email (a run whose session completed or failed) includes the session's final agent response.",
			Resolve:     gqlutil.Field(func(v AutomationNotifications) any { return v.IncludeFinalResponse })},
	},
})

var agentAutomationGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentAutomation",
	Description: "A schedule trigger plus a session template that runs as the member who created it.", // ADR101
	Fields: graphql.Fields{
		"id":        gqlutil.ReqStrField(func(v AgentAutomation) any { return v.ID }),
		"ownerId":   gqlutil.ReqStrField(func(v AgentAutomation) any { return v.OwnerID }),
		"name":      gqlutil.ReqStrField(func(v AgentAutomation) any { return v.Name }),
		"enabled":   gqlutil.ReqBoolField(func(v AgentAutomation) any { return v.Enabled }),
		"createdBy": gqlutil.ReqStrField(func(v AgentAutomation) any { return v.CreatedBy }),
		"triggers": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(automationTriggerGQLType))),
			func(v AgentAutomation) any { return v.Triggers }),
		"template":            gqlutil.Typed(graphql.NewNonNull(automationTemplateGQLType), func(v AgentAutomation) any { return v.Template }),
		"overlapPolicy":       gqlutil.ReqStrField(func(v AgentAutomation) any { return v.OverlapPolicy }),
		"notifications":       gqlutil.Typed(graphql.NewNonNull(automationNotificationsGQLType), func(v AgentAutomation) any { return v.Notifications }),
		"nextFireAt":          gqlutil.TimeField(func(v AgentAutomation) any { return v.NextFireAt }),
		"lastFireAt":          gqlutil.TimeField(func(v AgentAutomation) any { return v.LastFireAt }),
		"lastSessionId":       gqlutil.OptionalStrField(func(v AgentAutomation) any { return v.LastSessionID }),
		"pausedReason":        gqlutil.OptionalStrField(func(v AgentAutomation) any { return v.PausedReason }),
		"consecutiveFailures": gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v AgentAutomation) any { return v.ConsecutiveFailures }),
		"version":             gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v AgentAutomation) any { return v.Version }),
		"createdAt":           gqlutil.TimeField(func(v AgentAutomation) any { return v.CreatedAt }),
		"updatedAt":           gqlutil.TimeField(func(v AgentAutomation) any { return v.UpdatedAt }),
	},
})

var agentAutomationListGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AgentAutomationList",
	Fields: graphql.Fields{
		"ownerId":     gqlutil.ReqStrField(func(v AgentAutomationList) any { return v.OwnerID }),
		"automations": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(agentAutomationGQLType))), func(v AgentAutomationList) any { return v.Automations }),
		"nextCursor":  gqlutil.OptionalStrField(func(v AgentAutomationList) any { return v.NextCursor }),
	},
})

var agentAutomationRunGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentAutomationRun",
	Description: "One fire of an automation.", // ADR101 D3, D7
	Fields: graphql.Fields{
		"automationId": gqlutil.ReqStrField(func(v AgentAutomationRun) any { return v.AutomationID }),
		"fireAt":       gqlutil.TimeField(func(v AgentAutomationRun) any { return v.FireAt }),
		"outcome":      gqlutil.ReqStrField(func(v AgentAutomationRun) any { return v.Outcome }),
		"sessionId":    gqlutil.OptionalStrField(func(v AgentAutomationRun) any { return v.SessionID }),
		"missedTicks":  gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v AgentAutomationRun) any { return v.MissedTicks }),
		"error":        gqlutil.OptionalStrField(func(v AgentAutomationRun) any { return v.Error }),
		"createdAt":    gqlutil.TimeField(func(v AgentAutomationRun) any { return v.CreatedAt }),
		"settledAt":    gqlutil.TimeField(func(v AgentAutomationRun) any { return v.SettledAt }),
		"session": &graphql.Field{Type: agentAutomationRunSessionGQLType,
			Description: "Where the session the run started stands: waiting for a sandbox machine, or a start that failed and why; null when the run started none or its session was deleted.",
			Resolve: gqlutil.Field(func(v AgentAutomationRun) any {
				if v.Session == nil {
					return nil
				}
				return *v.Session
			})},
	},
})

var agentAutomationRunSessionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name:        "AgentAutomationRunSession",
	Description: "An automation run's session as the run's activity shows it.", // ADR047 § w10/m497
	Fields: graphql.Fields{
		"state":             gqlutil.ReqStrField(func(v AgentAutomationRunSession) any { return v.State }),
		"failureReasonCode": gqlutil.OptionalStrField(func(v AgentAutomationRunSession) any { return v.FailureReasonCode }),
		"waitingFor":        &graphql.Field{Type: graphql.String, Description: waitingForDescription, Resolve: gqlutil.OptionalStrField(func(v AgentAutomationRunSession) any { return v.WaitingFor }).Resolve},
		"waitingSince":      &graphql.Field{Type: graphql.String, Description: waitingSinceDescription, Resolve: gqlutil.TimeField(func(v AgentAutomationRunSession) any { return v.WaitingSince }).Resolve},
		"failureCause":      &graphql.Field{Type: graphql.String, Description: failureCauseDescription, Resolve: gqlutil.OptionalStrField(func(v AgentAutomationRunSession) any { return v.FailureCause }).Resolve},
	},
})

var agentAutomationRunListGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "AgentAutomationRunList",
	Fields: graphql.Fields{
		"automationId": gqlutil.ReqStrField(func(v AgentAutomationRunList) any { return v.AutomationID }),
		"runs":         gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(agentAutomationRunGQLType))), func(v AgentAutomationRunList) any { return v.Runs }),
		"nextCursor":   gqlutil.OptionalStrField(func(v AgentAutomationRunList) any { return v.NextCursor }),
	},
})

func strListInput(description string) *graphql.InputObjectFieldConfig {
	return &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.NewNonNull(graphql.String)), Description: description}
}

var automationScheduleGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "AgentAutomationScheduleInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"frequency": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String), Description: "once, hour, day, week or custom."},
		"minute":    &graphql.InputObjectFieldConfig{Type: graphql.Int},
		"at":        &graphql.InputObjectFieldConfig{Type: graphql.String, Description: "HH:MM, 24-hour."},
		"weekdays":  strListInput("mon..sun"),
		"runAt":     &graphql.InputObjectFieldConfig{Type: graphql.String, Description: "RFC 3339 instant, for once."},
		"cron":      &graphql.InputObjectFieldConfig{Type: graphql.String, Description: "Five fields, for custom."},
		"timezone":  &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String), Description: "An IANA time zone name."},
		"endsAt":    &graphql.InputObjectFieldConfig{Type: graphql.String, Description: "RFC 3339 instant, exclusive."},
	},
})

var automationTriggerGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "AgentAutomationTriggerInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"type":     &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String), Description: "schedule"},
		"schedule": &graphql.InputObjectFieldConfig{Type: automationScheduleGQLInput},
	},
})

var automationAgentConfigGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "AgentAutomationAgentConfigInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"agent":     &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"model":     &graphql.InputObjectFieldConfig{Type: graphql.String},
		"template":  &graphql.InputObjectFieldConfig{Type: graphql.String},
		"githubCli": &graphql.InputObjectFieldConfig{Type: graphql.Boolean, Description: "Omit (or null) to inherit the workspace's automations default. Only a workspace admin may set or change a binding (AGENT_AUTOMATION_GITHUB_CLI_LOCKED, reason admin_required); an unchanged value is never re-checked. false turns gh off for the automation's sessions. true turns it on against an inherited off, which nobody may while the workspace's gh off is mandatory (reason mandatory)."},
	},
})

var automationTemplateGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name:        "AgentAutomationTemplateInput",
	Description: "The session each fire starts: a create-session request without resumeSessionId, attachments, inline secrets and idempotencyKey.",
	Fields: graphql.InputObjectConfigFieldMap{
		"task":            &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"repo":            &graphql.InputObjectFieldConfig{Type: graphql.String},
		"branch":          &graphql.InputObjectFieldConfig{Type: graphql.String},
		"title":           &graphql.InputObjectFieldConfig{Type: graphql.String},
		"tags":            strListInput(""),
		"agentConfig":     &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(automationAgentConfigGQLInput)},
		"maxSpendUSD":     &graphql.InputObjectFieldConfig{Type: graphql.Float, Description: "Required when the model is platform-metered."},
		"secretNames":     strListInput("Workspace agent secrets exposed as env vars."),
		"skills":          &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.NewNonNull(agentSessionSkillGQLInput))},
		"outputSchema":    &graphql.InputObjectFieldConfig{Type: graphql.String, Description: "A JSON Schema object as JSON text."},
		"outputRequired":  &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
		"egressAllowlist": strListInput(""),
	},
})

var automationNotificationsGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "AgentAutomationNotificationsInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"email": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String),
			Description: "always, on_failure (the default), on_success or never."},
		"includeFinalResponse": &graphql.InputObjectFieldConfig{Type: graphql.Boolean,
			Description: "Include the session's final agent response in run-end emails. Default false on create; omitted on update keeps the stored value."},
	},
})

var agentAutomationGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name:        "AgentAutomationInput",
	Description: "An automation's fields. On update, omitted fields keep their value; triggers and template replace the stored ones whole.",
	Fields: graphql.InputObjectConfigFieldMap{
		"name":     &graphql.InputObjectFieldConfig{Type: graphql.String},
		"enabled":  &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
		"triggers": &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.NewNonNull(automationTriggerGQLInput)), Description: "Exactly one trigger, of type schedule."},
		"template": &graphql.InputObjectFieldConfig{Type: automationTemplateGQLInput},
		"overlapPolicy": &graphql.InputObjectFieldConfig{Type: graphql.String,
			Description: "skip (the default and the only policy so far): a fire while the previous run's session is still active is recorded skipped_overlap."},
		"notifications": &graphql.InputObjectFieldConfig{Type: automationNotificationsGQLInput,
			Description: "Which run outcomes email the creator and whether a run-end email includes the agent's final response; on create the default is {email: on_failure, includeFinalResponse: false}."},
		"ifVersion": &graphql.InputObjectFieldConfig{Type: graphql.Int, Description: "Update only: refuse unless the automation is still at this version."},
	},
})

// automationInputArg reads the input object through the REST JSON shape, so
// the template's strict decoding and its named refusals apply here too. The
// resolvers refuse an input it cannot read once the caller is authorized
// (refuseAutomationInput).
func automationInputArg(raw any) (AgentAutomationInput, error) {
	var in AgentAutomationInput
	m, _ := raw.(map[string]any)
	if tpl, ok := m["template"].(map[string]any); ok {
		tpl = maps.Clone(tpl)
		if text, ok := tpl["outputSchema"].(string); ok {
			var schema map[string]any
			if json.Unmarshal([]byte(text), &schema) != nil || schema == nil {
				return in, automationInvalid("template.outputSchema", "outputSchema must be a JSON object")
			}
			tpl["outputSchema"] = schema
		}
		m = maps.Clone(m)
		m["template"] = tpl
	}
	data, err := json.Marshal(m)
	if err != nil {
		return in, automationInvalid("input", "the input is not valid JSON")
	}
	if err := json.Unmarshal(data, &in); err != nil {
		return in, automationDecodeError("input", data, err)
	}
	return in, nil
}

func automationRefArgs() graphql.FieldConfigArgument {
	return graphql.FieldConfigArgument{
		"ownerId": gqlutil.Arg(graphql.String),
		"id":      &graphql.ArgumentConfig{Type: graphql.NewNonNull(graphql.String), Description: "The automation's aut- id or its name."},
	}
}

func (s *Service) automationQueries() graphql.Fields {
	runsArgs := automationRefArgs()
	runsArgs["cursor"] = gqlutil.Arg(graphql.String)
	runsArgs["limit"] = gqlutil.Arg(graphql.Int)
	return graphql.Fields{
		"agentAutomations": &graphql.Field{
			Type:        graphql.NewNonNull(agentAutomationListGQLType),
			Description: "The workspace's agent automations, newest first. mine keeps the caller's own.",
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"mine":    gqlutil.Arg(graphql.Boolean),
				"cursor":  gqlutil.Arg(graphql.String),
				"limit":   gqlutil.Arg(graphql.Int),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize-first head, like the deploy, jobs and audit
				// lists: the list's workspace is authorized before the limit
				// is judged, so an unauthorized caller reads the authz
				// refusal, never the limit's 400.
				workspaceID, err := s.authorizeAutomationsList(p.Context, gqlutil.Str(p.Args, "ownerId"))
				if err != nil {
					return nil, err
				}
				limit, err := automationLimitArg(p.Args)
				if err != nil {
					return nil, err
				}
				return s.agentAutomationsFetched(p.Context, workspaceID, gqlutil.Bool(p.Args, "mine"), gqlutil.Str(p.Args, "cursor"), limit)
			},
		},
		"agentAutomation": &graphql.Field{
			Type:        graphql.NewNonNull(agentAutomationGQLType),
			Description: "One automation by aut- id or name.",
			Args:        automationRefArgs(),
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.AgentAutomation(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "id"))
			},
		},
		"agentAutomationRuns": &graphql.Field{
			Type:        graphql.NewNonNull(agentAutomationRunListGQLType),
			Description: "An automation's runs, newest first.",
			Args:        runsArgs,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				// Authorize-first head, like the deploy, jobs and audit
				// lists: the runs read is authorized before the limit is
				// judged, so an unauthorized caller reads the authz refusal,
				// never the limit's 400.
				row, err := s.authorizeAutomationRuns(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "id"))
				if err != nil {
					return nil, err
				}
				limit, err := automationLimitArg(p.Args)
				if err != nil {
					return nil, err
				}
				return s.automationRunsFetched(p.Context, row, gqlutil.Str(p.Args, "cursor"), limit)
			},
		},
	}
}

// automationLimitArg: absent is the default page; a non-positive limit is the
// same 400 REST answers.
func automationLimitArg(args map[string]any) (int, error) {
	if _, ok := args["limit"]; !ok {
		return 0, nil
	}
	n := gqlutil.Int(args, "limit")
	if n < 1 {
		return 0, core.ErrLimitNotPositive
	}
	return n, nil
}

func (s *Service) automationMutations() graphql.Fields {
	verb := func(description string, call func(*Service, graphql.ResolveParams) (any, error), out graphql.Output) *graphql.Field {
		return &graphql.Field{Type: out, Description: description, Args: automationRefArgs(),
			Resolve: func(p graphql.ResolveParams) (any, error) { return call(s, p) }}
	}
	ref := func(p graphql.ResolveParams) (string, string) {
		return gqlutil.Str(p.Args, "ownerId"), gqlutil.Str(p.Args, "id")
	}
	updateArgs := automationRefArgs()
	updateArgs["input"] = gqlutil.ReqArg(agentAutomationGQLInput)
	nonNull := graphql.NewNonNull(agentAutomationGQLType)
	return graphql.Fields{
		"createAgentAutomation": &graphql.Field{
			Type:        nonNull,
			Description: "Add an automation owned by the caller.",
			Args:        graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String), "input": gqlutil.ReqArg(agentAutomationGQLInput)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				owner := gqlutil.Str(p.Args, "ownerId")
				in, err := automationInputArg(p.Args["input"])
				if err != nil {
					return nil, s.refuseAutomationInput(p.Context, owner, "", err)
				}
				return s.CreateAgentAutomation(p.Context, owner, in)
			},
		},
		"updateAgentAutomation": &graphql.Field{
			Type:        nonNull,
			Description: "Change an automation (its creator only).",
			Args:        updateArgs,
			Resolve: func(p graphql.ResolveParams) (any, error) {
				owner, id := ref(p)
				in, err := automationInputArg(p.Args["input"])
				if err != nil {
					return nil, s.refuseAutomationInput(p.Context, owner, id, err)
				}
				return s.UpdateAgentAutomation(p.Context, owner, id, in)
			},
		},
		"deleteAgentAutomation": verb("Delete an automation and its run history (its creator or a workspace admin).",
			func(s *Service, p graphql.ResolveParams) (any, error) {
				owner, id := ref(p)
				if err := s.DeleteAgentAutomation(p.Context, owner, id); err != nil {
					return nil, err
				}
				return true, nil
			}, graphql.Boolean),
		"pauseAgentAutomation": verb("Stop an automation firing.", func(s *Service, p graphql.ResolveParams) (any, error) {
			owner, id := ref(p)
			return s.PauseAgentAutomation(p.Context, owner, id)
		}, nonNull),
		"resumeAgentAutomation": verb("Re-enable an automation.", func(s *Service, p graphql.ResolveParams) (any, error) {
			owner, id := ref(p)
			return s.ResumeAgentAutomation(p.Context, owner, id)
		}, nonNull),
		"takeOverAgentAutomation": verb("Make the calling workspace admin the automation's creator.", func(s *Service, p graphql.ResolveParams) (any, error) {
			owner, id := ref(p)
			return s.TakeOverAgentAutomation(p.Context, owner, id)
		}, nonNull),
		"runAgentAutomation": verb("Fire an automation now, as a normal run.", func(s *Service, p graphql.ResolveParams) (any, error) {
			owner, id := ref(p)
			return s.RunAgentAutomationNow(p.Context, owner, id)
		}, graphql.NewNonNull(agentAutomationRunGQLType)),
	}
}
