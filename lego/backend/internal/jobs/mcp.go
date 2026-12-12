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

package jobs

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/mcputil"
)

// mcp.go is the MCP fragment: list_jobs, create_job, get_job, cancel_job.
// Upstream ships no job tools, so the parity pin classifies all four as
// Extension (internal/api/mcp_parity.go asserts this rather than this comment
// claiming it). They mirror Render's REST shape, and run one-off jobs since
// w6/m998.

type listJobsArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (bex App name), as returned by list_services"`
	Limit     *int   `json:"limit,omitempty" jsonschema:"page size, 1-100 (default: all)"`
	Cursor    string `json:"cursor,omitempty" jsonschema:"keyset cursor from the previous list_jobs call; omit for the first page"`
}

type listJobsResult struct {
	Jobs   []renderJob `json:"jobs"`
	Cursor string      `json:"cursor"`
}

type createJobArgs struct {
	ServiceID    string `json:"serviceId"    jsonschema:"the service id (bex App name)"`
	StartCommand string `json:"startCommand" jsonschema:"the command to run, launched as the service's own start command is, on its most recent successful deploy"`
	PlanID       string `json:"planId,omitempty" jsonschema:"optional compute plan id (plan-srv-006 … plan-srv-014, or plan-crn-003 … plan-crn-008 for a cron job); default: the service's own plan"`
}

type jobIDArgs struct {
	ServiceID string `json:"serviceId" jsonschema:"the service id (bex App name)"`
	JobID     string `json:"jobId"     jsonschema:"the job id (job-…), as returned by list_jobs or create_job"`
}

// RegisterMCP adds the one-off job tools to the shared MCP server.
func (s *Service) RegisterMCP(srv *mcp.Server) {
	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "list_jobs",
		Title:       "List one-off jobs",
		Description: "bex extension: list one-off jobs for a service, newest first. Returns the full history unless `limit` is set; pass the returned `cursor` back to page.",
		InputSchema: mcputil.InputSchema[listJobsArgs](
			mcputil.NonNullProps("limit"),
		),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in listJobsArgs) (*mcp.CallToolResult, listJobsResult, error) {
		// Authorize before judging the limit, like the REST list: an
		// unauthorized caller reads forbidden, never the argument's
		// refusal. The As seam keeps the jobs.List audit verb the s.List
		// call recorded instead of the closure's frame.
		a, err := s.AuthorizeAppAs(ctx, "jobs.List", core.RelCanView, in.ServiceID)
		if err != nil {
			return nil, listJobsResult{}, err
		}
		limit, _, err := core.ValidateOptionalPageLimit(in.Limit)
		if err != nil {
			return nil, listJobsResult{}, err
		}
		filter, err := FilterFromStrings(nil, "", "", "", "", "", "", in.Cursor, limit)
		if err != nil {
			return nil, listJobsResult{}, err
		}
		views, err := s.listFetched(ctx, a, in.ServiceID, filter)
		if err != nil {
			return nil, listJobsResult{}, err
		}
		out := make([]renderJob, len(views))
		for i, v := range views {
			out[i] = toRenderJob(v)
		}
		res := listJobsResult{Jobs: out}
		if len(views) > 0 {
			res.Cursor = views[len(views)-1].ID
		}
		return nil, res, nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "create_job",
		Title:       "Create one-off job",
		Description: "bex extension: Render's `jobs create`. Run a one-off command on a service's most recent successful deploy, with its environment variables, on its plan or the planId given; billed per second while it runs. The job is pending until its instance starts; poll get_job until its status is succeeded, failed or canceled, and read its output with list_logs on the job's id.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in createJobArgs) (*mcp.CallToolResult, renderJob, error) {
		v, err := s.Create(ctx, in.ServiceID, in.StartCommand, in.PlanID)
		if err != nil {
			return nil, renderJob{}, err
		}
		return nil, toRenderJob(v), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "get_job",
		Title:       "Get one-off job",
		Description: "bex extension: get a one-off job's current status (pending, running, succeeded, failed or canceled) and when it started and finished.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in jobIDArgs) (*mcp.CallToolResult, renderJob, error) {
		v, err := s.Get(ctx, in.ServiceID, in.JobID)
		if err != nil {
			return nil, renderJob{}, err
		}
		return nil, toRenderJob(v), nil
	})

	mcputil.AddTool(srv, &mcp.Tool{
		Name:        "cancel_job",
		Title:       "Cancel one-off job",
		Description: "bex extension: cancel a pending or running one-off job. Returns 409 if the job is already in a terminal state (succeeded/failed/canceled).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in jobIDArgs) (*mcp.CallToolResult, renderJob, error) {
		v, err := s.Cancel(ctx, in.ServiceID, in.JobID)
		if err != nil {
			return nil, renderJob{}, err
		}
		return nil, toRenderJob(v), nil
	})
}
