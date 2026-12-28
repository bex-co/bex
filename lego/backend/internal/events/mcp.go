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

package events

import (
	"cmp"
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// mcp.go is the events MCP fragment: Render's list_events and a bex-only
// single-event lookup.
//
//   - list_events is Render's contract, argument for argument: serviceId
//     (required), eventTypes (an array), startTime, endTime, cursor, limit, plus
//     the workspaceId every scoped tool gets from the api package's middleware.
//     Like upstream the first page defaults to the LAST 7 DAYS
//     (listEventsDefaultLookback) — an agent written against Render's tool
//     asks "why did this restart last night?" without a startTime.
//   - get_service_event (one event by evt-… id) remains a bex extension;
//     upstream still has no equivalent.
//
// list_events answers from the one Service.List over the one FilterOf
// translator REST and GraphQL use, so there is no fourth events vocabulary: the
// same types, ids, details and cursors, and the same multi-type semantics —
// eventTypes ["a","b"] is REST's `?type=a,b`, exactly the collapse Render's own
// server performs (pkg/event/tools.go: strings.Join(eventTypes, ",")). It
// refuses what REST's request gate refuses (w2/m1008), relayed as Render's
// handler relays its REST list's answer (mcputil.RelayedRefusal, w6/453,
// w6/477): an unknown type, a cursor no list issued, a limit outside 0-100 and
// a service it cannot find. tools/list shows FilterTypes as eventTypes' enum,
// which the registered schema leaves to that refusal, as Render's server does
// (api.mcpForwardedEnums). A bound that does not parse and a datastore's id are
// the handler's own refusals, in its own words. An inverted window lists
// nothing.

// listEventsDefaultLookback is upstream list_events' window when the caller
// names no startTime (render-mcp-server pkg/event/tools.go defaultLookback).
const listEventsDefaultLookback = 7 * 24 * time.Hour

// listEventsArgs is Render's list_events input, names verbatim from the pin.
// Limit is a number, not an integer, since Render's handler drops a fraction
// (w6/477).
type listEventsArgs struct {
	ServiceID  string   `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	EventTypes []string `json:"eventTypes,omitempty" jsonschema:"filter to any of these event types, e.g. server_failed and deploy_ended; omit for all types"`
	StartTime  *string  `json:"startTime,omitempty" jsonschema:"RFC3339 start of the window; defaults to 7 days ago on the first page"`
	EndTime    *string  `json:"endTime,omitempty" jsonschema:"RFC3339 end of the window; defaults to now"`
	Cursor     string   `json:"cursor,omitempty" jsonschema:"resume after this cursor (the cursor of the last event of the previous page)"`
	Limit      *float64 `json:"limit,omitempty" jsonschema:"page size, 1-100 (default 20)"`
}

type getServiceEventArgs struct {
	ID string `json:"id" jsonschema:"the evt-… id from a webhook data.id or a service event list item"`
}

type getServiceEventResult struct {
	Event renderEvent `json:"event"`
}

// RegisterMCP adds the events tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "get_service_event",
		Title: "Get service event",
		Description: "Retrieve one authorized service, Postgres, or Key Value event by its evt-… id: its type, timestamp, serviceId and details. " +
			"Use the data.id from a Bex outbound webhook to hydrate its thin payload. " +
			"Render's official MCP server does not currently expose an event retrieval tool.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in getServiceEventArgs) (*mcp.CallToolResult, getServiceEventResult, error) {
		event, err := s.Get(ctx, in.ID)
		if err != nil {
			return nil, getServiceEventResult{}, err
		}
		return nil, getServiceEventResult{Event: toRenderEvent(event)}, nil
	})
	mcputil.AddTool(srv, &mcp.Tool{
		Name:  "list_events",
		Title: "List service events",
		Description: "List a service's event history, newest first: deploys and builds started/ended, " +
			"server failures and recoveries, suspends and resumes, restarts, scaling, plan changes, " +
			"env-var and config writes — each with who did it and when. The first page defaults to the LAST 7 DAYS; " +
			"set startTime to reach older events. Page with cursor. Env-var VALUES never appear in an event. " +
			"Events cover services only, not Postgres or Key Value instances.",
		InputSchema: mcputil.InputSchema[listEventsArgs](),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listEventsArgs) (*mcp.CallToolResult, any, error) {
		// Render's handler reads the bounds, then refuses a datastore's id, and
		// its REST list judges the types, the cursor and the limit before it
		// looks the service up (read live 2026-12-28, w6/453, w6/477). Each
		// refusal is the same for every service. The service is authorized
		// first all the same, so a denied caller leaves its row.
		a, found := s.AuthorizeVisibleAppAs(ctx, "events.List", core.RelCanViewActivity, in.ServiceID)
		since, until, refusal := in.window()
		if refusal == nil && core.CannotFind(found) {
			refusal = datastoreRefusal(in.ServiceID)
		}
		filter, listRefusal := in.filter(since, until)
		if refusal == nil {
			refusal = listRefusal
		}
		if err := mcputil.ServiceListRefusal(found, refusal, ": ", in.ServiceID); err != nil {
			return nil, nil, err
		}
		filter.OpenStart = in.StartTime == nil && in.Cursor != ""
		if filter.Since.IsZero() && !filter.OpenStart {
			filter.Since = s.Now().Add(-listEventsDefaultLookback)
		}
		events, err := s.listFetched(ctx, a, filter)
		if err != nil {
			return nil, nil, err
		}
		out := make([]renderEvent, 0, len(events))
		cursor := ""
		for _, event := range events {
			out = append(out, toRenderEvent(event))
			cursor = event.Cursor
		}
		// Render returns text, not structured output: a bare event array followed
		// by the last item's cursor (or a quoted empty string for an empty page).
		return mcputil.RenderListWithCursor(out, cursor)
	})
}

// window is the call's bounds, or Render's handler's refusal of the first that
// does not parse.
func (in listEventsArgs) window() (since, until time.Time, err error) {
	if since, err = parseListEventsTime("startTime", in.StartTime); err != nil {
		return since, until, err
	}
	until, err = parseListEventsTime("endTime", in.EndTime)
	return since, until, err
}

// filter is the call's Filter over its bounds, or Render's REST list's refusal,
// relayed, of the first argument it does not take: the types, the cursor, then
// the limit.
func (in listEventsArgs) filter(since, until time.Time) (Filter, error) {
	if _, err := typesOf(typeArg, in.EventTypes); err != nil {
		return Filter{}, mcputil.RelayedRefusal(err)
	}
	if _, err := core.DecodeKeysetCursor(in.Cursor); err != nil {
		return Filter{}, mcputil.RelayedRefusal(err)
	}
	limit, _, err := mcputil.RelayedPageLimit(core.ZeroFirstThousand, mcputil.TruncatedNumber(in.Limit))
	if err != nil {
		return Filter{}, err
	}
	return filterOf(typeArg, in.EventTypes, since, until, in.Cursor, limit)
}

// datastoreRefusal is Render's handler's answer to a serviceId that starts as
// a Postgres's or a Key Value's id does, and nil for any other (read live
// 2026-12-28, w6/477). It says nothing of whether the datastore exists: one of
// another workspace, one that exists nowhere and a bare `dpg-` answer alike. A
// bex service may be named that way, so it answers only for a value that finds
// no service.
func datastoreRefusal(id string) error {
	var is, tool string
	switch kind, _ := mcputil.MetricsResourcePrefixKind(id); kind {
	case ids.Postgres:
		is, tool = "Postgres database", "get_postgres"
	case ids.KeyValue:
		is, tool = "Key Value instance", "get_key_value"
	default:
		return nil
	}
	return core.BadRequestSentence(fmt.Sprintf("%s is a %s; events are only available for services. Use %s for its current status",
		cmp.Or(core.RepeatedID("", id), "serviceId"), is, tool))
}

// parseListEventsTime reads list_events' startTime or endTime as Render's
// handler does (pkg/event/tools.go optionalTimeParam): nil is omitted, and a
// present value, "" included, must be RFC3339, refused in Render's sentence
// with time.Parse's reason (ADR006 § MCP argument refusals).
func parseListEventsTime(field string, value *string) (time.Time, error) {
	return core.ParseTimeArgAs(field, value, func(field string, parseErr error) string {
		return fmt.Sprintf("invalid %s, expected RFC3339 (e.g. 2024-01-01T12:00:00Z): %v", field, parseErr)
	})
}
