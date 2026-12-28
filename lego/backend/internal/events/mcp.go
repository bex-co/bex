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
// refuses what REST's request gate refuses (w2/m1008), relayed as Render's
// handler relays its REST list's 400 (mcputil.RelayedRefusal, w6/453): an
// unknown type, a cursor no list issued and a limit outside 0-100. A bound that
// does not parse is the handler's own refusal, in its own words. An inverted
// window lists nothing.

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
		// Render's handler reads the bounds, then its REST list judges the
		// types, before the service (read live 2026-12-27 and 2026-12-28,
		// w6/453). The types are a public vocabulary, so their refusal tells a
		// caller who may not read the service nothing about it; every other
		// refusal waits for the authorization.
		since, until, boundErr := in.window()
		if boundErr == nil {
			if _, err := typesOf(typeArg, in.EventTypes); err != nil {
				return nil, nil, mcputil.RelayedRefusal(err)
			}
		}
		events, err := s.listWith(ctx, in.ServiceID, func() (Filter, error) {
			if boundErr != nil {
				return Filter{}, boundErr
			}
			if _, err := core.DecodeKeysetCursor(in.Cursor); err != nil {
				return Filter{}, mcputil.RelayedRefusal(err)
			}
			limit, err := in.pageLimit()
			if err != nil {
				return Filter{}, err
			}
			filter, err := filterOf(typeArg, in.EventTypes, since, until, in.Cursor, limit)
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

// window is the call's bounds, or Render's handler's refusal of the first that
// does not parse.
func (in listEventsArgs) window() (since, until time.Time, err error) {
	if since, err = parseListEventsTime("startTime", in.StartTime); err != nil {
		return since, until, err
	}
	until, err = parseListEventsTime("endTime", in.EndTime)
	return since, until, err
}

// pageLimit is the page the call's limit reads: the default when it is left
// out, the first 1000 events for a zero, as Render's REST list reads the one
// its tool forwards, and that list's refusal, relayed, of one outside 0-100.
func (in listEventsArgs) pageLimit() (int, error) {
	limit, _, err := core.ZeroFirstThousand.OptionalPageLimit(in.Limit)
	if err != nil {
		return 0, mcputil.RelayedRefusal(core.BadRequestSentence(core.LimitRangeSentence(int64(*in.Limit), core.MaxPageLimit, core.ZeroLimitSentence)))
	}
	return limit, nil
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
