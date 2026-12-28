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

package notifications

import (
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/gqlutil"
)

// graphql.go is the notifications GraphQL fragment the dashboard's Settings
// page consumes: `notificationSettings` query + `updateNotificationSettings`
// mutation, both scoped to the caller (no workspaceId arg — same shape as
// `usage`).

var notificationSettingsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "NotificationSettings",
	Fields: graphql.Fields{
		"deployStarted":   gqlutil.BoolField(func(v SettingsView) any { return v.DeployStarted }),
		"deploySucceeded": gqlutil.BoolField(func(v SettingsView) any { return v.DeploySucceeded }),
		"deployFailed":    gqlutil.BoolField(func(v SettingsView) any { return v.DeployFailed }),
	},
})

// ownerNotificationSettingsGQLType is Render's owner notification settings
// object (w3/m271), the same fields REST serves.
var ownerNotificationSettingsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "OwnerNotificationSettings",
	Fields: graphql.Fields{
		"ownerId":                     gqlutil.ReqStrField(func(v OwnerSettingsWithSlack) any { return v.OwnerID }),
		"slackEnabled":                gqlutil.ReqBoolField(func(v OwnerSettingsWithSlack) any { return v.SlackEnabled }),
		"emailEnabled":                gqlutil.ReqBoolField(func(v OwnerSettingsWithSlack) any { return v.EmailEnabled }),
		"previewNotificationsEnabled": gqlutil.ReqBoolField(func(v OwnerSettingsWithSlack) any { return v.PreviewNotificationsEnabled }),
		"notificationsToSend":         gqlutil.ReqStrField(func(v OwnerSettingsWithSlack) any { return v.NotificationsToSend }),
		// The Slack destination (w6/m1034): Render's dashboard reads
		// slackConnected; the names say where bex posts. The webhook URL is
		// never a field.
		"slackConnected":   gqlutil.ReqBoolField(func(v OwnerSettingsWithSlack) any { return v.Connected }),
		"slackBroken":      gqlutil.ReqBoolField(func(v OwnerSettingsWithSlack) any { return v.Broken }),
		"slackAvailable":   gqlutil.ReqBoolField(func(v OwnerSettingsWithSlack) any { return v.Available }),
		"slackTeamName":    gqlutil.StrField(func(v OwnerSettingsWithSlack) any { return v.TeamName }),
		"slackChannelName": gqlutil.StrField(func(v OwnerSettingsWithSlack) any { return v.ChannelName }),
	},
})

// slackAuthorizationGQLType is slackAuth's result: where to send the browser.
var slackAuthorizationGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "SlackAuthorization",
	Fields: graphql.Fields{
		"authorizeUrl": gqlutil.ReqStrField(func(v SlackAuthorization) any { return v.AuthorizeURL }),
	},
})

var ownerNotificationSettingsGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "OwnerNotificationSettingsInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"emailEnabled":                &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
		"previewNotificationsEnabled": &graphql.InputObjectFieldConfig{Type: graphql.Boolean, Description: "Only false is accepted: bex has no preview environments."},
		"notificationsToSend":         &graphql.InputObjectFieldConfig{Type: graphql.String, Description: "none, failure or all."},
	},
})

func gqlOwnerSettingsInput(raw map[string]any) OwnerSettingsInput {
	var in OwnerSettingsInput
	if v, ok := raw["emailEnabled"].(bool); ok {
		in.EmailEnabled = &v
	}
	if v, ok := raw["previewNotificationsEnabled"].(bool); ok {
		in.PreviewNotificationsEnabled = &v
	}
	if v, ok := raw["notificationsToSend"].(string); ok {
		in.NotificationsToSend = &v
	}
	return in
}

var pushDeliveryEventGQLEnum = graphql.NewEnum(graphql.EnumConfig{
	Name: "PushNotificationEvent",
	Values: graphql.EnumValueConfigMap{
		"DEPLOY_STARTED":          &graphql.EnumValueConfig{Value: string(DeliveryEventDeployStarted)},
		"DEPLOY_SUCCEEDED":        &graphql.EnumValueConfig{Value: string(DeliveryEventDeploySucceeded)},
		"DEPLOY_FAILED":           &graphql.EnumValueConfig{Value: string(DeliveryEventDeployFailed)},
		"SERVER_FAILED":           &graphql.EnumValueConfig{Value: string(DeliveryEventServerFailed)},
		"SERVER_AVAILABLE":        &graphql.EnumValueConfig{Value: string(DeliveryEventServerAvailable)},
		"SERVICE_SUSPENDED":       &graphql.EnumValueConfig{Value: string(DeliveryEventServiceSuspended)},
		"SERVICE_RESUMED":         &graphql.EnumValueConfig{Value: string(DeliveryEventServiceResumed)},
		"CRON_FAILED":             &graphql.EnumValueConfig{Value: string(DeliveryEventCronFailed)},
		"AGENT_NEEDS_DECISION":    &graphql.EnumValueConfig{Value: string(DeliveryEventAgentNeedsDecision)},
		"AGENT_PR_READY":          &graphql.EnumValueConfig{Value: string(DeliveryEventAgentPRReady)},
		"AGENT_FAILED":            &graphql.EnumValueConfig{Value: string(DeliveryEventAgentFailed)},
		"AGENT_AUTOMATION_PAUSED": &graphql.EnumValueConfig{Value: string(DeliveryEventAgentAutomationPaused)},

		"POSTGRES_UNAVAILABLE":    &graphql.EnumValueConfig{Value: string(DeliveryEventPostgresUnavailable)},
		"POSTGRES_AVAILABLE":      &graphql.EnumValueConfig{Value: string(DeliveryEventPostgresAvailable)},
		"KEY_VALUE_UNHEALTHY":     &graphql.EnumValueConfig{Value: string(DeliveryEventKeyValueUnhealthy)},
		"KEY_VALUE_AVAILABLE":     &graphql.EnumValueConfig{Value: string(DeliveryEventKeyValueAvailable)},
		"POSTGRES_BACKUP_FAILED":  &graphql.EnumValueConfig{Value: string(DeliveryEventPostgresBackupFailed)},
		"POSTGRES_RESTORE_FAILED": &graphql.EnumValueConfig{Value: string(DeliveryEventPostgresRestoreFailed)},
		"POSTGRES_UPGRADE_FAILED": &graphql.EnumValueConfig{Value: string(DeliveryEventPostgresUpgradeFailed)},
	},
})

var pushUrgencyGQLEnum = graphql.NewEnum(graphql.EnumConfig{
	Name: "PushNotificationUrgency",
	Values: graphql.EnumValueConfigMap{
		"ROUTINE":   &graphql.EnumValueConfig{Value: string(DeliveryUrgencyRoutine)},
		"IMPORTANT": &graphql.EnumValueConfig{Value: string(DeliveryUrgencyImportant)},
		"CRITICAL":  &graphql.EnumValueConfig{Value: string(DeliveryUrgencyCritical)},
	},
})

var pushWeekdayGQLEnum = graphql.NewEnum(graphql.EnumConfig{
	Name: "PushNotificationWeekday",
	Values: graphql.EnumValueConfigMap{
		"SUNDAY": &graphql.EnumValueConfig{Value: "sunday"}, "MONDAY": &graphql.EnumValueConfig{Value: "monday"},
		"TUESDAY": &graphql.EnumValueConfig{Value: "tuesday"}, "WEDNESDAY": &graphql.EnumValueConfig{Value: "wednesday"},
		"THURSDAY": &graphql.EnumValueConfig{Value: "thursday"}, "FRIDAY": &graphql.EnumValueConfig{Value: "friday"},
		"SATURDAY": &graphql.EnumValueConfig{Value: "saturday"},
	},
})

var pushClockRangeGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "PushNotificationClockRange",
	Fields: graphql.Fields{
		"weekdays": gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushWeekdayGQLEnum))), func(v PushClockRangeView) any { return v.Weekdays }),
		"start":    gqlutil.ReqStrField(func(v PushClockRangeView) any { return v.Start }),
		"end":      gqlutil.ReqStrField(func(v PushClockRangeView) any { return v.End }),
	},
})

var pushServiceOverrideGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "PushNotificationServiceOverride",
	Fields: graphql.Fields{
		"serviceId": gqlutil.ReqStrField(func(v PushServiceOverrideView) any { return v.ServiceID }),
		"enabled": &graphql.Field{Type: graphql.Boolean, Resolve: gqlutil.Field(func(v PushServiceOverrideView) any {
			if v.Enabled == nil {
				return nil
			}
			return *v.Enabled
		})},
		"events": &graphql.Field{Type: graphql.NewList(graphql.NewNonNull(pushDeliveryEventGQLEnum)), Resolve: gqlutil.Field(func(v PushServiceOverrideView) any {
			if v.Events == nil {
				return nil
			}
			return gqlDeliveryEventOutput(*v.Events)
		})},
		"minimumUrgency": &graphql.Field{Type: pushUrgencyGQLEnum, Resolve: gqlutil.Field(func(v PushServiceOverrideView) any {
			if v.MinimumUrgency == nil {
				return nil
			}
			return string(*v.MinimumUrgency)
		})},
	},
})

var pushEventUrgencyGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "PushEventUrgency",
	Fields: graphql.Fields{
		"event":   gqlutil.Typed(graphql.NewNonNull(pushDeliveryEventGQLEnum), func(v PushEventUrgencyView) any { return string(v.Event) }),
		"urgency": gqlutil.Typed(graphql.NewNonNull(pushUrgencyGQLEnum), func(v PushEventUrgencyView) any { return string(v.Urgency) }),
		// sent is false for an event no producer emits yet (w4/349).
		"sent": gqlutil.Typed(graphql.NewNonNull(graphql.Boolean), func(v PushEventUrgencyView) any { return v.Sent }),
	},
})

var pushSettingsGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "PushNotificationSettings",
	Fields: graphql.Fields{
		"enabled":            gqlutil.ReqBoolField(func(v PushSettingsView) any { return v.Enabled }),
		"events":             gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushDeliveryEventGQLEnum))), func(v PushSettingsView) any { return gqlDeliveryEventOutput(v.Events) }),
		"minimumUrgency":     gqlutil.Typed(graphql.NewNonNull(pushUrgencyGQLEnum), func(v PushSettingsView) any { return string(v.MinimumUrgency) }),
		"timeZone":           gqlutil.ReqStrField(func(v PushSettingsView) any { return v.TimeZone }),
		"workingHours":       gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushClockRangeGQLType))), func(v PushSettingsView) any { return v.WorkingHours }),
		"quietHours":         gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushClockRangeGQLType))), func(v PushSettingsView) any { return v.QuietHours }),
		"maxDeferralSeconds": gqlutil.Typed(graphql.NewNonNull(graphql.Int), func(v PushSettingsView) any { return v.MaxDeferralSeconds }),
		"serviceOverrides":   gqlutil.Typed(graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushServiceOverrideGQLType))), func(v PushSettingsView) any { return v.ServiceOverrides }),
	},
})

var pushClockRangeGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "PushNotificationClockRangeInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"weekdays": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushWeekdayGQLEnum)))},
		"start":    &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"end":      &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
	},
})

var pushServiceOverrideGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "PushNotificationServiceOverrideInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"serviceId":      &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"enabled":        &graphql.InputObjectFieldConfig{Type: graphql.Boolean},
		"events":         &graphql.InputObjectFieldConfig{Type: graphql.NewList(graphql.NewNonNull(pushDeliveryEventGQLEnum))},
		"minimumUrgency": &graphql.InputObjectFieldConfig{Type: pushUrgencyGQLEnum},
	},
})

var pushSettingsGQLInput = graphql.NewInputObject(graphql.InputObjectConfig{
	Name: "PushNotificationSettingsInput",
	Fields: graphql.InputObjectConfigFieldMap{
		"enabled":            &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.Boolean)},
		"events":             &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushDeliveryEventGQLEnum)))},
		"minimumUrgency":     &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(pushUrgencyGQLEnum)},
		"timeZone":           &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.String)},
		"workingHours":       &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushClockRangeGQLInput)))},
		"quietHours":         &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushClockRangeGQLInput)))},
		"maxDeferralSeconds": &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.Int)},
		"serviceOverrides":   &graphql.InputObjectFieldConfig{Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushServiceOverrideGQLInput)))},
	},
})

var deviceSubscriptionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "NotificationDeviceSubscription",
	Fields: graphql.Fields{
		"deviceId":         gqlutil.StrField(func(v DeviceSubscriptionView) any { return v.DeviceID }),
		"provider":         gqlutil.StrField(func(v DeviceSubscriptionView) any { return v.Provider }),
		"platform":         gqlutil.StrField(func(v DeviceSubscriptionView) any { return v.Platform }),
		"preferenceRef":    gqlutil.StrField(func(v DeviceSubscriptionView) any { return v.PreferenceRef }),
		"createdAt":        gqlutil.StrField(func(v DeviceSubscriptionView) any { return v.CreatedAt.Format(time.RFC3339Nano) }),
		"updatedAt":        gqlutil.StrField(func(v DeviceSubscriptionView) any { return v.UpdatedAt.Format(time.RFC3339Nano) }),
		"lastRegisteredAt": gqlutil.StrField(func(v DeviceSubscriptionView) any { return v.LastRegisteredAt.Format(time.RFC3339Nano) }),
	},
})

var webPushSubscriptionGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "NotificationWebPushSubscription",
	Fields: graphql.Fields{
		"browserId":        gqlutil.StrField(func(v WebPushSubscriptionView) any { return v.BrowserID }),
		"createdAt":        gqlutil.StrField(func(v WebPushSubscriptionView) any { return v.CreatedAt.Format(time.RFC3339Nano) }),
		"updatedAt":        gqlutil.StrField(func(v WebPushSubscriptionView) any { return v.UpdatedAt.Format(time.RFC3339Nano) }),
		"lastRegisteredAt": gqlutil.StrField(func(v WebPushSubscriptionView) any { return v.LastRegisteredAt.Format(time.RFC3339Nano) }),
	},
})

var pushNotificationGQLType = graphql.NewObject(graphql.ObjectConfig{
	Name: "PushNotification",
	Fields: graphql.Fields{
		"id":           gqlutil.ReqStrField(func(v PushNotificationView) any { return v.ID }),
		"event":        gqlutil.Typed(graphql.NewNonNull(pushDeliveryEventGQLEnum), func(v PushNotificationView) any { return v.Event }),
		"title":        gqlutil.ReqStrField(func(v PushNotificationView) any { return v.Title }),
		"body":         gqlutil.ReqStrField(func(v PushNotificationView) any { return v.Body }),
		"urgency":      gqlutil.Typed(graphql.NewNonNull(pushUrgencyGQLEnum), func(v PushNotificationView) any { return v.Urgency }),
		"resourceKind": gqlutil.ReqStrField(func(v PushNotificationView) any { return v.ResourceKind }),
		"resourceId":   gqlutil.ReqStrField(func(v PushNotificationView) any { return v.ResourceID }),
		"deepLink":     gqlutil.ReqStrField(func(v PushNotificationView) any { return v.DeepLink }),
		"occurredAt":   gqlutil.ReqStrField(func(v PushNotificationView) any { return v.OccurredAt.UTC().Format(time.RFC3339Nano) }),
		"createdAt":    gqlutil.ReqStrField(func(v PushNotificationView) any { return v.CreatedAt.UTC().Format(time.RFC3339Nano) }),
		"readAt": &graphql.Field{Type: graphql.String, Resolve: gqlutil.Field(func(v PushNotificationView) any {
			if v.ReadAt == nil {
				return nil
			}
			return v.ReadAt.UTC().Format(time.RFC3339Nano)
		})},
	},
})

// GraphQLQuery contributes the `notificationSettings` query to the root Query.
func (s *Service) GraphQLQuery() graphql.Fields {
	return graphql.Fields{
		"notificationSettings": &graphql.Field{
			Type: notificationSettingsGQLType,
			Args: graphql.FieldConfigArgument{
				// ownerId names the workspace the preferences belong to
				// (w4/m128). Omitted resolves the caller's default, which is
				// all this query could reach before.
				"ownerId": gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GetSettings(p.Context, gqlutil.Str(p.Args, "ownerId"))
			},
		},
		// The workspace notification policy (w3/m271), Render's owner settings.
		"ownerNotificationSettings": &graphql.Field{
			Type: graphql.NewNonNull(ownerNotificationSettingsGQLType),
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.getOwnerSettingsWithSlack(p.Context, gqlutil.Str(p.Args, "ownerId"))
			},
		},
		"pushNotificationSettings": &graphql.Field{
			Type: pushSettingsGQLType,
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.GetPushSettings(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")))
			},
		},
		// The urgency each selectable event is delivered at (w4/m231), so the
		// panel can mark a selection the minimum urgency drops.
		"pushEventUrgencies": &graphql.Field{
			Type:    graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushEventUrgencyGQLType))),
			Resolve: func(graphql.ResolveParams) (any, error) { return pushEventUrgencies, nil },
		},
		"pushNotificationsAvailable": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.IsPushAvailable(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")))
			},
		},
		"webPushAvailable": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.IsWebPushAvailable(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")))
			},
		},
		"webPushVapidPublicKey": &graphql.Field{
			Type: graphql.String,
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				key, err := s.WebPushVAPIDPublicKey(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")))
				if err != nil || key == "" {
					return nil, err
				}
				return key, nil
			},
		},
		"notificationDeviceSubscriptions": &graphql.Field{
			Type: graphql.NewList(deviceSubscriptionGQLType),
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ListDeviceSubscriptions(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")))
			},
		},
		"notificationWebPushSubscriptions": &graphql.Field{
			Type: graphql.NewList(webPushSubscriptionGQLType),
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ListWebPushSubscriptions(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")))
			},
		},
		"notificationInbox": &graphql.Field{
			Type: graphql.NewNonNull(graphql.NewList(graphql.NewNonNull(pushNotificationGQLType))),
			Args: graphql.FieldConfigArgument{
				"ownerId":  gqlutil.Arg(graphql.String),
				"limit":    &graphql.ArgumentConfig{Type: graphql.Int, DefaultValue: defaultNotificationInboxLimit},
				"language": &graphql.ArgumentConfig{Type: graphql.String, Description: "Write the titles and bodies in this language, a tag such as ja. English when left out, and for a language bex does not write."},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.ListNotificationInbox(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")), p.Args["limit"].(int), gqlutil.Str(p.Args, "language"))
			},
		},
		"unreadPushNotificationCount": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Int),
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.UnreadPushNotificationCount(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")))
			},
		},
	}
}

const alertLanguageArg = "The language to write this destination's alerts in, a tag such as ja. English when left out, and for a language bex does not write."

// GraphQLMutation contributes the `updateNotificationSettings` mutation.
func (s *Service) GraphQLMutation() graphql.Fields {
	return graphql.Fields{
		"updateNotificationSettings": &graphql.Field{
			Type: notificationSettingsGQLType,
			Args: graphql.FieldConfigArgument{
				"deployStarted":   &graphql.ArgumentConfig{Type: graphql.Boolean, Description: "Only false is accepted: a deploy starting is not emailed, as on Render."},
				"deploySucceeded": &graphql.ArgumentConfig{Type: graphql.Boolean, Description: "Only false is accepted: live deploys are not emailed, as on Render."},
				"deployFailed":    &graphql.ArgumentConfig{Type: graphql.Boolean, Description: "Email me about failures. Left out, it keeps its stored value."},
				"ownerId":         gqlutil.Arg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				flag := func(name string) *bool {
					if v, ok := p.Args[name].(bool); ok {
						return &v
					}
					return nil
				}
				return s.patchSettings(p.Context, gqlutil.Str(p.Args, "ownerId"),
					flag("deployStarted"), flag("deploySucceeded"), flag("deployFailed"))
			},
		},
		"updateOwnerNotificationSettings": &graphql.Field{
			Type: graphql.NewNonNull(ownerNotificationSettingsGQLType),
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"input":   gqlutil.ReqArg(ownerNotificationSettingsGQLInput),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.updateOwnerSettingsWithSlack(p.Context, gqlutil.Str(p.Args, "ownerId"), gqlOwnerSettingsInput(p.Args["input"].(map[string]any)))
			},
		},
		// Connect Slack and its removal (w6/m1034): Render's slackAuth and
		// removeSlackAuth. Admin only.
		"slackAuth": &graphql.Field{
			Type: graphql.NewNonNull(slackAuthorizationGQLType),
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.StartSlackConnect(p.Context, gqlutil.Str(p.Args, "ownerId"))
			},
		},
		"removeSlackAuth": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return true, s.DisconnectSlack(p.Context, gqlutil.Str(p.Args, "ownerId"))
			},
		},
		"updatePushNotificationSettings": &graphql.Field{
			Type: pushSettingsGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId":  gqlutil.Arg(graphql.String),
				"settings": gqlutil.ReqArg(pushSettingsGQLInput),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.UpdatePushSettings(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")), gqlPushSettings(p.Args["settings"].(map[string]any)))
			},
		},
		"registerNotificationDeviceSubscription": &graphql.Field{
			Type: deviceSubscriptionGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId":   gqlutil.Arg(graphql.String),
				"deviceId":  gqlutil.ReqArg(graphql.String),
				"sessionId": gqlutil.ReqArg(graphql.String),
				"provider":  gqlutil.ReqArg(graphql.String),
				"platform":  gqlutil.ReqArg(graphql.String),
				"token":     gqlutil.ReqArg(graphql.String),
				"language":  &graphql.ArgumentConfig{Type: graphql.String, Description: alertLanguageArg},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.RegisterDeviceSubscription(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")), RegisterDeviceInput{
					DeviceID: p.Args["deviceId"].(string), Provider: p.Args["provider"].(string),
					SessionID: p.Args["sessionId"].(string), Platform: p.Args["platform"].(string), Token: p.Args["token"].(string),
					Language: gqlutil.Str(p.Args, "language"),
				})
			},
		},
		"unregisterNotificationDeviceSubscription": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"ownerId":  gqlutil.Arg(graphql.String),
				"deviceId": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.UnregisterDeviceSubscription(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")), p.Args["deviceId"].(string))
			},
		},
		"revokeNotificationDeviceSubscriptions": &graphql.Field{
			Type: graphql.Int,
			Args: graphql.FieldConfigArgument{"ownerId": gqlutil.Arg(graphql.String)},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				count, err := s.RevokeDeviceSubscriptions(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")))
				return int(count), err
			},
		},
		"revokeNotificationDeviceSession": &graphql.Field{
			Type:        graphql.Int,
			Description: "Revoke what one device registered during one login session, in all of the caller's workspaces. Returns the number of registrations revoked.",
			Args: graphql.FieldConfigArgument{
				"deviceId":  gqlutil.ReqArg(graphql.String),
				"sessionId": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				count, err := s.RevokeDeviceSession(p.Context, p.Args["deviceId"].(string), p.Args["sessionId"].(string))
				return int(count), err
			},
		},
		"registerNotificationWebPushSubscription": &graphql.Field{
			Type: webPushSubscriptionGQLType,
			Args: graphql.FieldConfigArgument{
				"ownerId":   gqlutil.Arg(graphql.String),
				"browserId": gqlutil.ReqArg(graphql.String),
				"endpoint":  gqlutil.ReqArg(graphql.String),
				"p256dh":    gqlutil.ReqArg(graphql.String),
				"auth":      gqlutil.ReqArg(graphql.String),
				"language":  &graphql.ArgumentConfig{Type: graphql.String, Description: alertLanguageArg},
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.RegisterWebPushSubscription(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")), RegisterWebPushInput{
					BrowserID: p.Args["browserId"].(string), Endpoint: p.Args["endpoint"].(string),
					P256dh: p.Args["p256dh"].(string), Auth: p.Args["auth"].(string),
					Language: gqlutil.Str(p.Args, "language"),
				})
			},
		},
		"unregisterNotificationWebPushSubscription": &graphql.Field{
			Type: graphql.Boolean,
			Args: graphql.FieldConfigArgument{
				"ownerId":   gqlutil.Arg(graphql.String),
				"browserId": gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.UnregisterWebPushSubscription(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")), p.Args["browserId"].(string))
			},
		},
		"markPushNotificationRead": &graphql.Field{
			Type: graphql.NewNonNull(graphql.Boolean),
			Args: graphql.FieldConfigArgument{
				"ownerId": gqlutil.Arg(graphql.String),
				"id":      gqlutil.ReqArg(graphql.String),
			},
			Resolve: func(p graphql.ResolveParams) (any, error) {
				return s.MarkPushNotificationRead(core.WithWorkspace(p.Context, gqlutil.Str(p.Args, "ownerId")), p.Args["id"].(string))
			},
		},
	}
}

func gqlPushSettings(raw map[string]any) PushSettingsView {
	view := PushSettingsView{
		Enabled: raw["enabled"].(bool), Events: gqlDeliveryEvents(raw["events"]),
		MinimumUrgency: DeliveryUrgency(raw["minimumUrgency"].(string)), TimeZone: raw["timeZone"].(string),
		WorkingHours: gqlPushClockRanges(raw["workingHours"]), QuietHours: gqlPushClockRanges(raw["quietHours"]),
		MaxDeferralSeconds: raw["maxDeferralSeconds"].(int),
	}
	for _, item := range raw["serviceOverrides"].([]any) {
		input := item.(map[string]any)
		override := PushServiceOverrideView{ServiceID: input["serviceId"].(string)}
		if value, ok := input["enabled"].(bool); ok {
			override.Enabled = &value
		}
		if events, ok := input["events"]; ok {
			value := gqlDeliveryEvents(events)
			override.Events = &value
		}
		if urgency, ok := input["minimumUrgency"].(string); ok {
			value := DeliveryUrgency(urgency)
			override.MinimumUrgency = &value
		}
		view.ServiceOverrides = append(view.ServiceOverrides, override)
	}
	return view
}

func gqlDeliveryEvents(raw any) []DeliveryEvent {
	values, _ := raw.([]any)
	out := make([]DeliveryEvent, 0, len(values))
	for _, value := range values {
		out = append(out, DeliveryEvent(value.(string)))
	}
	return out
}

func gqlDeliveryEventOutput(events []DeliveryEvent) []string {
	out := make([]string, 0, len(events))
	for _, event := range events {
		out = append(out, string(event))
	}
	return out
}

func gqlPushClockRanges(raw any) []PushClockRangeView {
	values, _ := raw.([]any)
	out := make([]PushClockRangeView, 0, len(values))
	for _, value := range values {
		item := value.(map[string]any)
		rangeView := PushClockRangeView{Start: item["start"].(string), End: item["end"].(string)}
		for _, weekday := range item["weekdays"].([]any) {
			rangeView.Weekdays = append(rangeView.Weekdays, weekday.(string))
		}
		out = append(out, rangeView)
	}
	return out
}
