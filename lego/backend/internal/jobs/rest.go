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
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rest.go is the one-off jobs REST fragment: Render's
//
//	GET  /v1/services/{id}/jobs                  → list jobs (array of {job, cursor})
//	POST /v1/services/{id}/jobs                  → create job (job 201, w6/m998)
//	GET  /v1/services/{id}/jobs/{jobId}          → get job (job 200)
//	POST /v1/services/{id}/jobs/{jobId}/cancel   → cancel job (job 200)
//	POST /v1/services/{id}/ephemeral-shell       → create ephemeral shell ({id} 201, w6/m1000)
//
// Behavior lives in the Service so GraphQL and MCP stay identical. The
// ephemeral shell is REST only: its one client is the pinned CLI's
// `ssh --ephemeral`, and Render's MCP has no such tool.

// renderJobStatus maps Render's job status values — the same set the CLI's
// types_gen.go declares (pending/running/succeeded/failed/canceled).
type renderJob struct {
	ID           string     `json:"id"`
	ServiceID    string     `json:"serviceId"`
	StartCommand string     `json:"startCommand"`
	PlanID       string     `json:"planId"`
	Status       *string    `json:"status,omitempty"`
	CreatedAt    time.Time  `json:"createdAt"`
	StartedAt    *time.Time `json:"startedAt,omitempty"`
	FinishedAt   *time.Time `json:"finishedAt,omitempty"`
	// Reason is why a failed job failed, the sentence Render's One-Off Jobs
	// page shows in its Error notice; absent for any other job.
	Reason string `json:"reason,omitempty"`
}

// jobWithCursor wraps a job for the list response — Render's {job, cursor}
// envelope (matching how services/deploys/postgres already wrap their lists).
type jobWithCursor struct {
	Job    renderJob `json:"job"`
	Cursor string    `json:"cursor"`
}

func toRenderJob(v JobView) renderJob {
	rj := renderJob{
		ID:           v.ID,
		ServiceID:    v.ServiceID,
		StartCommand: v.StartCommand,
		PlanID:       v.PlanID,
		CreatedAt:    v.CreatedAt,
		StartedAt:    v.StartedAt,
		FinishedAt:   v.FinishedAt,
		Reason:       v.Reason,
	}
	if v.Status != "" {
		rj.Status = &v.Status
	}
	return rj
}

func toJobList(views []JobView) []jobWithCursor {
	out := make([]jobWithCursor, 0, len(views))
	for _, v := range views {
		out = append(out, jobWithCursor{Job: toRenderJob(v), Cursor: v.ID})
	}
	return out
}

// filterFromQuery translates Render's ListJobParams query params into a
// ListFilter. An absent limit is Render's page of 20 (w10/m377), as for
// deploys, a zero the first 1000 jobs (core.ZeroFirstThousand), and a present-but-bad one a
// 400; see FilterFromStrings for why presence has to be judged here.
func filterFromQuery(q url.Values) (ListFilter, error) {
	limit, err := core.ZeroFirstThousand.QueryPageLimit(q)
	if err != nil {
		return ListFilter{}, err
	}
	// Render splits each status at its commas and refuses a blank piece as
	// a status it does not know (read live 2026-12-25, w6/422).
	return FilterFromStrings(
		core.ListedValues(q, "status"),
		core.QueryArg(q, "createdBefore"), core.QueryArg(q, "createdAfter"),
		core.QueryArg(q, "startedBefore"), core.QueryArg(q, "startedAfter"),
		core.QueryArg(q, "finishedBefore"), core.QueryArg(q, "finishedAfter"),
		q.Get("cursor"), limit,
	)
}

// RegisterREST adds the Render-shaped one-off jobs endpoints to the mux.
// Store unconfigured ⇒ the Service returns ErrJobsUnavailable ⇒ 503.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	const base = "/v1/services"
	mux.HandleFunc("GET "+base+"/{id}/jobs", func(w http.ResponseWriter, r *http.Request) {
		// The service resolves (and authorizes) before the filter is
		// judged, like the deploy and metrics lists: an unauthorized caller
		// reads 403/404, never a 400 naming which argument was wrong. The As
		// seam keeps the audit verb the s.List call recorded (jobs.List)
		// instead of the closure's frame.
		a, err := s.AuthorizeAppAs(r.Context(), "jobs.List", core.RelCanViewActivity, r.PathValue("id"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		filter, err := filterFromQuery(r.URL.Query())
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		jobs, err := s.listFetched(r.Context(), a, r.PathValue("id"), filter)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toJobList(jobs))
	})

	mux.HandleFunc("POST "+base+"/{id}/jobs", func(w http.ResponseWriter, r *http.Request) {
		body, err := core.DecodeBody[struct {
			StartCommand string `json:"startCommand"`
			PlanID       string `json:"planId"`
		}](r)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		// An empty startCommand is Create's refusal, after authorization, as on
		// GraphQL and MCP.
		j, err := s.Create(r.Context(), r.PathValue("id"), body.StartCommand, body.PlanID)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, toRenderJob(j))
	})

	mux.HandleFunc("POST "+base+"/{id}/ephemeral-shell", func(w http.ResponseWriter, r *http.Request) {
		serviceID := r.PathValue("id")
		// Authorize before decoding the optional JSON body so an unauthorized
		// caller or missing service gets 403/404 instead of 400. The As seam
		// keeps the audit verb jobs.CreateEphemeralShell.
		a, err := s.AuthorizeAppAs(r.Context(), "jobs.CreateEphemeralShell", core.RelCanViewSensitive, serviceID)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		if err := s.authorizeEphemeralShell(r.Context(), a); err != nil {
			core.WriteErr(w, err)
			return
		}
		var body struct {
			Plan string `json:"plan"`
		}
		// The CLI sends a body only with --plan; chunked/HTTP2 requests with an
		// empty body arrive with ContentLength == -1 and decode as io.EOF.
		if r.Body != nil && r.Body != http.NoBody {
			req := r.WithContext(core.WithStrictJSONDecoding(r.Context()))
			if err := core.DecodeJSON(req, &body); err != nil && !errors.Is(err, io.EOF) {
				core.WriteErr(w, fmt.Errorf("%w: %s", core.ErrBadRequest, err.Error()))
				return
			}
		}
		id, err := s.createEphemeralShellFetched(r.Context(), a, serviceID, body.Plan)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, map[string]string{"id": id})
	})

	mux.HandleFunc("GET "+base+"/{id}/jobs/{jobId}", func(w http.ResponseWriter, r *http.Request) {
		j, err := s.Get(r.Context(), r.PathValue("id"), r.PathValue("jobId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderJob(j))
	})

	mux.HandleFunc("POST "+base+"/{id}/jobs/{jobId}/cancel", func(w http.ResponseWriter, r *http.Request) {
		j, err := s.Cancel(r.Context(), r.PathValue("id"), r.PathValue("jobId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderJob(j))
	})
}
