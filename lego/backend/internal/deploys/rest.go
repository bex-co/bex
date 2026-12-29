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

package deploys

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// rest.go is the deploy-history REST fragment (w2/m5's list/get/trigger,
// w2/m10's cancel/rollback): Render's GET .../deploys (the {deploy, cursor}
// list envelope, honoring status, created/updated/finished time bounds,
// cursor, and limit), GET .../deploys/{id}, POST .../deploys (trigger),
// POST .../deploys/{id}/cancel, and POST .../rollback. Served under both
// /v1/services, the canonical Render service route.
// Behavior lives in the Service, so GraphQL and MCP stay identical.

// renderCommit is Render's nested deploy.commit object — the resolved commit
// a build-from-git deploy ran (w9/001 + w2/m42). createdAt is the git author
// timestamp captured at deploy-open time; nil when unavailable (omitted, not
// faked).
type renderCommit struct {
	ID        string  `json:"id"`
	Message   string  `json:"message,omitempty"`
	CreatedAt *string `json:"createdAt,omitempty"`
}

// renderDeployImage is Render's nested deploy.image object
// (components.schemas.Deploy: "Image information used when creating the
// deploy. Not present for Git-backed deploys" — {ref, registryCredential,
// sha}), verified against the render-oss/cli generated client. Ref is the
// image string bex ran; Sha is the digest it resolved to once the deploy went
// live (w8/m122), omitted while unknown. RegistryCredential is the "name of
// credential used to pull the image, if provided" (w27/007), as it was when
// the deploy's release opened, omitted for an anonymous pull.
type renderDeployImage struct {
	Ref                string `json:"ref,omitempty"`
	Sha                string `json:"sha,omitempty"`
	RegistryCredential string `json:"registryCredential,omitempty"`
}

// renderDeploy mirrors Render's deploy object for the fields bex can honor
// (id, status, commit, timestamps) plus bex-native extras (trigger,
// rollbackOf). Commit (w9/001) is Render's nested commit object, present only
// when the deploy's triggering ref was resolved through the workspace's
// GitHub connection — omitted, not faked, otherwise.
type renderDeploy struct {
	ID         string             `json:"id"`
	ServiceID  string             `json:"serviceId,omitempty"`
	Status     string             `json:"status"`
	Trigger    string             `json:"trigger,omitempty"`    // Render's enum (renderTrigger); bex's own value is BexTrigger
	BexTrigger string             `json:"bexTrigger,omitempty"` // bex extra (w8/058): store.Trigger*, finer than Render's enum
	Image      *renderDeployImage `json:"image,omitempty"`      // Render's nested image object, not a bare string
	RollbackOf string             `json:"rollbackOf,omitempty"` // bex extra (w2/m10): the deploy this one restores, if any
	BuildID    string             `json:"buildId,omitempty"`    // the build source build this deploy shipped (w2/m254)
	Commit     *renderCommit      `json:"commit,omitempty"`
	CreatedAt  string             `json:"createdAt,omitempty"`
	UpdatedAt  string             `json:"updatedAt,omitempty"`
	StartedAt  string             `json:"startedAt,omitempty"`
	FinishedAt string             `json:"finishedAt,omitempty"`
	// PreDeployStatus is the pre-deploy command's outcome (bex extra, w1/m33):
	// "running" | "succeeded" | "failed" | "canceled" (the deploy ended while
	// the step was still running); omitted when no pre-deploy step ran.
	// Distinguishes a migration failure from a health-check failure (both
	// status=update_failed). Logs: GET /v1/logs?service=<id>&type=predeploy.
	PreDeployStatus string `json:"preDeployStatus,omitempty"`
	// InitialDeployHookStatus is how the Blueprint's one-time
	// initialDeployHook ran after this deploy went live (bex extra, w33/m435):
	// "running" | "succeeded" | "failed"; omitted when it did not run for this
	// deploy. It never changes status: the deploy is live before the hook
	// starts and stays live whatever it does. InitialDeployHookFinishedAt is
	// when the run ended. Its output: GET /v1/logs?resource=<id>&type=build.
	InitialDeployHookStatus     string `json:"initialDeployHookStatus,omitempty"`
	InitialDeployHookFinishedAt string `json:"initialDeployHookFinishedAt,omitempty"`
	// FailureReason is the actionable cause of a failed deploy (bex extra,
	// w9/011): the operator's diagnosis (crash loop with the $PORT hint,
	// image-pull failure, an unresolvable Secret/ConfigMap reference naming the
	// missing object — w7/m79 — or a build error) or a health-gate-timeout line.
	// Omitted unless the deploy failed.
	FailureReason string `json:"failureReason,omitempty"`
	// CancelReason is the neutral cause of a non-user cancel (bex extra, w4/089).
	// Omitted unless the cancel was a supersede.
	CancelReason string `json:"cancelReason,omitempty"`
	// StallReason is why an OPEN deploy is not progressing (bex extra,
	// w4/m112): the operator's live diagnosis of the current revision's pods —
	// a failing health check naming its path, a crash loop, an image pull, a
	// quota block. Omitted while the rollout progresses, and cleared when the
	// deploy goes terminal (failureReason takes over). An observation, not a
	// verdict: a deploy carrying one may still go live.
	StallReason string `json:"stallReason,omitempty"`
}

func formatTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	// Preserve sub-second transition order. The store guarantees updated_at is
	// monotonic even when multiple facts land in one wall-clock second; dropping
	// fractional precision here would make those real advances look identical.
	return t.UTC().Format(time.RFC3339Nano)
}

func formatTimePtr(t *time.Time) string {
	if t == nil {
		return ""
	}
	return formatTime(*t)
}

// RenderJSON is a deploy in Render's REST deploy shape, for a caller in another
// package that answers with the deploy it opened (secrets' rebuild save).
func RenderJSON(d DeployView) (json.RawMessage, error) { return json.Marshal(toRenderDeploy(d)) }

func toRenderDeploy(d DeployView) renderDeploy {
	out := renderDeploy{
		BuildID:         d.BuildID,
		ID:              d.ID,
		ServiceID:       d.ServiceID,
		Status:          d.Status,
		Trigger:         renderTrigger(d.Trigger),
		BexTrigger:      d.Trigger,
		RollbackOf:      d.RollbackOf,
		CreatedAt:       formatTime(d.CreatedAt),
		UpdatedAt:       formatTime(d.UpdatedAt),
		StartedAt:       formatTimePtr(d.StartedAt),
		FinishedAt:      formatTimePtr(d.FinishedAt),
		PreDeployStatus: d.PreDeployStatus,
		FailureReason:   d.FailureReason,
		CancelReason:    d.CancelReason,
		StallReason:     d.StallReason,

		InitialDeployHookStatus:     d.InitialDeployHookStatus,
		InitialDeployHookFinishedAt: formatTimePtr(d.InitialDeployHookFinishedAt),
	}
	if d.Image != "" {
		out.Image = &renderDeployImage{Ref: d.Image, Sha: d.ImageSHA, RegistryCredential: d.RegistryCredentialName}
	}
	if d.CommitID != "" {
		rc := &renderCommit{ID: d.CommitID, Message: d.CommitMessage}
		if d.CommitAuthorAt != nil {
			s := formatTime(*d.CommitAuthorAt)
			rc.CreatedAt = &s
		}
		out.Commit = rc
	}
	return out
}

// deployWithCursor is Render's deploy list-item envelope ({deploy, cursor}) —
// the same shape services/env-vars use. The cursor is the deploy's keyset,
// its creation time and id, which the REST gate issues opaque
// (api.renderCursors): another service's deploy cursor pages a service's
// deploys from its position, as Render's does, with no row looked up for it.
type deployWithCursor struct {
	Deploy renderDeploy `json:"deploy"`
	Cursor string       `json:"cursor"`
}

func toDeployList(deploys []DeployView) []deployWithCursor {
	out := make([]deployWithCursor, 0, len(deploys))
	for _, d := range deploys {
		out = append(out, deployWithCursor{Deploy: toRenderDeploy(d), Cursor: core.EncodeKeysetCursor(d.CreatedAt, d.ID)})
	}
	return out
}

// filterFromQuery translates Render's ListDeploysParams query params — status
// (repeatable), created/updated/finished before/after bounds (RFC3339), cursor,
// and limit —
// into a ListFilter (w2/m31), over the one shared translator (FilterOf) the
// GraphQL and MCP fragments also use. An absent limit is Render's page of 20
// (w10/m377; GraphQL and MCP keep their own defaults), and a zero the first
// 1000 deploys (core.ZeroFirstThousand). A limit the caller spelled wrong or set outside
// Render's limitParam (1-100) is a 400, not the default page or a clamped one
// (w37/m978).
func filterFromQuery(q url.Values) (ListFilter, error) {
	limit, err := core.ZeroFirstThousand.QueryPageLimit(q)
	if err != nil {
		return ListFilter{}, err
	}
	// The REST cursor is a deploy's keyset (toDeployList); a deploy id, which
	// a request that skipped the gate may send, pages as GraphQL's does.
	cursor, after := q.Get("cursor"), core.KeysetCursor{}
	if cursor != "" {
		if keyset, err := core.DecodeKeysetCursor(cursor); err == nil {
			cursor, after = "", keyset
		}
	}
	// Render splits each status at its commas, and refuses a blank piece as
	// a status it does not know (read live 2026-12-25, w6/414).
	f, err := FilterOf(
		core.ListedValues(q, "status"),
		core.QueryArg(q, "createdBefore"), core.QueryArg(q, "createdAfter"),
		core.QueryArg(q, "updatedBefore"), core.QueryArg(q, "updatedAfter"),
		core.QueryArg(q, "finishedBefore"), core.QueryArg(q, "finishedAfter"),
		cursor, limit,
	)
	if err != nil {
		return ListFilter{}, err
	}
	f.After = after
	return f, nil
}

// RegisterREST adds the Render-shaped deploy-history endpoints. Store
// unconfigured => the Service returns core.ErrDeploysUnavailable => 503 on
// these routes only.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	s.registerBuildSourceRoutes(mux)
	const base = "/v1/services"
	// Deploy-hook management is authenticated like every other service setting.
	// The URL itself is the credential, so prevent intermediary/browser caches
	// from retaining either a read or a newly rotated value.
	mux.HandleFunc("GET "+base+"/{id}/deploy-hook", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		hook, err := s.GetDeployHook(r.Context(), r.PathValue("id"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, hook)
	})
	mux.HandleFunc("POST "+base+"/{id}/deploy-hook/regenerate", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		hook, err := s.RegenerateDeployHook(r.Context(), r.PathValue("id"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, hook)
	})
	mux.HandleFunc("GET "+base+"/{id}/deploys", func(w http.ResponseWriter, r *http.Request) {
		// The service resolves (and authorizes) before the filter is
		// judged, like the metrics surface: an unauthorized caller reads
		// 403/404, never a 400 naming which argument was wrong. The As
		// seam keeps the audit verb the s.List call recorded
		// (deploys.List) instead of the closure's frame.
		a, err := s.AuthorizeAppAs(r.Context(), "deploys.List", core.RelCanViewActivity, r.PathValue("id"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		filter, err := filterFromQuery(r.URL.Query())
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		deploys, err := s.listFetched(r.Context(), a, filter)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toDeployList(deploys))
	})
	mux.HandleFunc("GET "+base+"/{id}/deploys/{deployId}", func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Get(r.Context(), r.PathValue("id"), r.PathValue("deployId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderDeploy(d))
	})
	// Trigger (Render's POST .../deploys): decode the optional body fields
	// bex can honestly honor (commitId, deployMode, clearCache). clearCache is
	// Render's string enum "clear" | "do_not_clear" (cli/pkg/client/types_gen.go's
	// CreateDeployJSONBodyClearCache) — NOT a bool; the official CLI always
	// sends it explicitly (defaulting to "do_not_clear" absent --clear-cache),
	// so a bool-typed field here 400s every deploys-create call the CLI makes.
	// With the operator's build cache on (BEX_BUILD_CACHE=s3 in production,
	// w9/m492), "clear" stamps a release-scoped rebuild that purges the App's
	// cache and skips its import (w7/m88); with the gate off both values remain
	// behavioral no-ops (ephemeral Jobs start empty). Enum validation lives in
	// shared validateTrigger so REST/GraphQL/MCP reject typos identically.
	mux.HandleFunc("POST "+base+"/{id}/deploys", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CommitID   *string `json:"commitId"`
			ClearCache string  `json:"clearCache"`
			DeployMode string  `json:"deployMode"`
			ImageURL   *string `json:"imageUrl"`
			BuildID    *string `json:"buildId"`
		}
		if err := core.DecodeJSON(r, &body); err != nil && !errors.Is(err, io.EOF) {
			core.WriteErr(w, fmt.Errorf("%w: %v", core.ErrBadRequest, err))
			return
		}
		p := paramsAsSent(body.CommitID, body.ImageURL, body.BuildID)
		p.DeployMode, p.ClearCache = body.DeployMode, body.ClearCache
		// ?confirm=<phrase> arms an imageUrl/commitId deploy on a protected
		// member (w4/m176).
		d, err := s.Trigger(core.WithSettleDeployRow(core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))), r.PathValue("id"), p)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		// Render's contract answers a trigger that waits behind the deploy in
		// progress 202 Queued with no body (w8/378), as the deploy hook does
		// (w4/635). The pinned CLI reads a 201's deploy and, on a 202, finds the
		// queued one with ?status=queued&limit=1 (views.WaitForDeployCreate).
		if d.Status == store.DeployQueued {
			w.WriteHeader(http.StatusAccepted)
			return
		}
		core.WriteJSON(w, http.StatusCreated, toRenderDeploy(d))
	})
	// Cancel (Render's POST .../deploys/{deployId}/cancel, w2/m10): past the
	// cancelable window this is a 409, never a silent no-op.
	mux.HandleFunc("POST "+base+"/{id}/deploys/{deployId}/cancel", func(w http.ResponseWriter, r *http.Request) {
		d, err := s.Cancel(r.Context(), r.PathValue("id"), r.PathValue("deployId"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toRenderDeploy(d))
	})
	// Rollback (Render's POST .../rollback {deployId}, w2/m10): a fresh
	// deploy restoring deployId's exact image, never a history rewrite. It
	// turns auto-deploy off, as render.com/docs/rollbacks now says for the API
	// too; Render's OpenAPI still describes the endpoint as leaving it on
	// (w41/004).
	mux.HandleFunc("POST "+base+"/{id}/rollback", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			DeployID string `json:"deployId"`
		}
		if err := core.DecodeJSON(r, &body); err != nil {
			core.WriteErr(w, fmt.Errorf("%w: %v", core.ErrBadRequest, err))
			return
		}
		d, err := s.Rollback(core.WithConfirm(r.Context(), r.URL.Query().Get("confirm")), r.PathValue("id"), body.DeployID)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, toRenderDeploy(d))
	})
}

// renderTrigger maps bex's deploy trigger onto Render's closed `trigger` enum
// (components.schemas.deploy.properties.trigger) so a strictly generated
// Render client can decode every deploy (w8/058). A settings-driven rollout
// is Render's service_updated, and a Blueprint sync's rollout (stored
// "blueprint") its blueprint_sync (w8/301). A service's first deploy is
// `manual`, as Render's reads for a service created through its API (read
// live, w37/070). The rest are spelled alike, the deploy a resume opens
// (service_resumed, w3/m643) among them. Unknown values map to `other`, as a
// restart does; TestRenderConformance seeds every store.AllTriggers entry.
func renderTrigger(trigger string) string {
	switch trigger {
	case store.TriggerConfigChange, store.TriggerSettingsChange:
		return "service_updated"
	case store.TriggerBlueprintSync:
		return "blueprint_sync"
	case store.TriggerCreate:
		return "manual"
	case store.TriggerAPI, store.TriggerManual, store.TriggerDeployHook, store.TriggerRollback, store.TriggerNewCommit, store.TriggerDeployedByRender, store.TriggerServiceResumed:
		return trigger
	case "":
		return ""
	default:
		return "other"
	}
}
