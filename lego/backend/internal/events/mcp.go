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
	"context"
	"fmt"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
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
// refuses what REST's request gate refuses (FilterOf, w2/m1008): an unknown
// type, a limit outside 1-100, a malformed bound and an inverted window.

// listEventsDefaultLookback is upstream list_events' window when the caller
// names no startTime (render-mcp-server pkg/event/tools.go defaultLookback).
const listEventsDefaultLookback = 7 * 24 * time.Hour

// listEventsArgs is Render's list_events input, names verbatim from the pin.
type listEventsArgs struct {
	ServiceID  string   `json:"serviceId" jsonschema:"the service id (srv-…, or crn-… for a cron job), as returned by list_services"`
	EventTypes []string `json:"eventTypes,omitempty" jsonschema:"filter to any of these event types, e.g. server_failed and deploy_ended; omit for all types"`
	StartTime  *string  `json:"startTime,omitempty" jsonschema:"RFC3339 start of the window; defaults to 7 days ago on the first page"`
	EndTime    *string  `json:"endTime,omitempty" jsonschema:"RFC3339 end of the window; defaults to now"`
	Cursor     string   `json:"cursor,omitempty" jsonschema:"resume after this cursor (the cursor of the last event of the previous page)"`
	Limit      *int     `json:"limit,omitempty" jsonschema:"page size, 1-100 (default 20)"`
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
		events, err := s.listWith(ctx, in.ServiceID, func() (Filter, error) {
			// An explicit limit outside 0-100 is refused as Render's REST
			// refuses the limit its list_events forwards unchanged, a zero
			// reads REST's first 1000, and an omitted one is the default page.
			limit, _, err := core.ZeroFirstThousand.OptionalPageLimit(in.Limit)
			if err != nil {
				return Filter{}, err
			}
			since, err := parseListEventsTime("startTime", in.StartTime)
			if err != nil {
				return Filter{}, err
			}
			until, err := parseListEventsTime("endTime", in.EndTime)
			if err != nil {
				return Filter{}, err
			}
			filter, err := filterOf("eventTypes", in.EventTypes, since, until, in.Cursor, limit)
			if err != nil {
				return Filter{}, err
			}
			filter.OpenStart = in.StartTime == nil && in.Cursor != ""
			if filter.Since.IsZero() && !filter.OpenStart {
				filter.Since = s.Now().Add(-listEventsDefaultLookback)
			}
			return filter, nil
		})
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

// parseListEventsTime reads list_events' startTime or endTime as Render's
// handler does (pkg/event/tools.go optionalTimeParam): nil is omitted, and a
// present value, "" included, must be RFC3339, refused in Render's sentence
// with time.Parse's reason (ADR006 § MCP argument refusals).
func parseListEventsTime(field string, value *string) (time.Time, error) {
	return core.ParseTimeArgAs(field, value, func(field string, parseErr error) string {
		return fmt.Sprintf("invalid %s, expected RFC3339 (e.g. 2024-01-01T12:00:00Z): %v", field, parseErr)
	})
}
