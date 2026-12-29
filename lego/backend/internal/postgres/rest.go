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

package postgres

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
)

type renderOwner struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Type  string `json:"type"`
}

// renderPostgres is the REST-only Render enrichment wrapping PostgresView
// (which now carries region/dashboardUrl) with the owner object.
type renderPostgres struct {
	PostgresView
	Owner *renderOwner `json:"owner,omitempty"`
}

// postgresWithCursor is components.schemas.postgresWithCursor — the list-item
// envelope GET /v1/postgres returns as a bare JSON array (cursor is a SIBLING
// of the postgres object, not a wrapper member; the same shape
// serviceWithCursor/ownerWithCursor use), verified against the render-oss/cli
// generated client.
type postgresWithCursor struct {
	Postgres renderPostgres `json:"postgres"`
	Cursor   string         `json:"cursor"`
}

func (s *Service) renderPostgres(ctx context.Context, pgs []PostgresView) []renderPostgres {
	ownerIDs := make([]string, 0, len(pgs))
	for _, pg := range pgs {
		ownerIDs = append(ownerIDs, pg.OwnerID)
	}
	owners := resourcemeta.ResolveOwners(ctx, s.Owners, ownerIDs)
	out := make([]renderPostgres, 0, len(pgs))
	for _, pg := range pgs {
		rendered := renderPostgres{PostgresView: pg}
		rendered.Plan = renderRESTPostgresPlan(pg.Plan)
		if owner, ok := owners[pg.OwnerID]; ok && owner.Available() {
			rendered.Owner = &renderOwner{ID: owner.ID, Name: owner.Name, Email: owner.Email, Type: owner.Type}
		}
		out = append(out, rendered)
	}
	return out
}

func (s *Service) renderOnePostgres(ctx context.Context, pg PostgresView) renderPostgres {
	return s.renderPostgres(ctx, []PostgresView{pg})[0]
}

func (s *Service) toPostgresList(ctx context.Context, pgs []PostgresView) []postgresWithCursor {
	rendered := s.renderPostgres(ctx, pgs)
	out := make([]postgresWithCursor, 0, len(pgs))
	for i, p := range pgs {
		// cursor is opaque in Render; the Database name/id is a stable, valid cursor.
		out = append(out, postgresWithCursor{Postgres: rendered[i], Cursor: p.ID})
	}
	return out
}

// environmentPublicIDs is the list's environmentId filter in public form.
func environmentPublicIDs(q url.Values) []string {
	envIDs := core.QueryList(q, "environmentId")
	for i := range envIDs {
		envIDs[i] = id.EnvironmentPublicID(envIDs[i])
	}
	return envIDs
}

// IncludeReplicasRefusal is Render's answer to an includeReplicas GET
// /postgres cannot convert (read live 2026-12-25, w6/401).
const IncludeReplicasRefusal = `could not parse filter parameters: schema: error converting value for "includeReplicas"`

// ParseIncludeReplicas reads GET /v1/postgres' includeReplicas as Render's
// list does (read live 2026-12-25, w6/401; Render's includeReplicasParam
// defaults to true): its values split at commas and only the last piece
// read, a blank one as though none were sent, any other by
// strconv.ParseBool's spellings (`1`, `t`, `TRUE`, `False`, ...). A piece
// that does not convert, a padded one included, is IncludeReplicasRefusal.
func ParseIncludeReplicas(q url.Values) (bool, error) {
	pieces := core.ListedValues(q, "includeReplicas")
	if len(pieces) == 0 || pieces[len(pieces)-1] == "" {
		return true, nil
	}
	include, err := strconv.ParseBool(pieces[len(pieces)-1])
	if err != nil {
		return false, core.BadRequestSentence(IncludeReplicasRefusal)
	}
	return include, nil
}

// postgresListFilter parses GET /v1/postgres' query filters into one
// predicate, so the route registers its paging and rendering alone (the
// envGroupListFilter precedent). A malformed filter is a named 400 before
// anything is listed: the time filters, then suspended, the order Render's
// list judges them in, before the owners (w6/401, w6/421). The request gate
// has answered includeReplicas and suspended before the workspace. A region
// it does not know is answered after the owners (w6/385).
func postgresListFilter(u *url.URL) (func(PostgresView) bool, error) {
	q := u.Query()
	includeReplicas, err := ParseIncludeReplicas(q)
	if err != nil {
		return nil, err
	}
	// name filters by exact name, OR'd across repeated ?name= values (Render's
	// documented "Filter by name" — the official CLI resolves a bare name/id
	// argument to a database id by calling this with ?name=, and requires it to
	// narrow to exactly one match).
	names := core.QueryList(q, "name")
	envIDs := environmentPublicIDs(q)
	regions := core.QueryList(q, "region")
	// Time-window filters (w2/m53): RFC3339, named 400 on malformed, empty
	// timestamp passes (legacy DBs without stored timestamps are never excluded).
	created, err := core.QueryOrderedTimeWindow(q, "createdBefore", "createdAfter")
	if err != nil {
		return nil, err
	}
	updated, err := core.QueryOrderedTimeWindow(q, "updatedBefore", "updatedAfter")
	if err != nil {
		return nil, err
	}
	// suspended= is Render's string enum (w2/m53) declared as an array, yet
	// Render's list takes exactly one value (resourcemeta.PostgresListSuspended).
	suspended, err := resourcemeta.PostgresListSuspended(core.ListedValues(q, "suspended"))
	if err != nil {
		return nil, err
	}
	return func(p PostgresView) bool {
		return (includeReplicas || p.Role != RoleReplica) &&
			(len(names) == 0 || slices.Contains(names, p.Name) || slices.Contains(names, p.ID)) &&
			(len(envIDs) == 0 || slices.Contains(envIDs, p.EnvironmentID)) &&
			(len(regions) == 0 || slices.Contains(regions, p.Region)) &&
			(suspended == "" || p.Suspended == suspended) &&
			created.Contains(p.CreatedAt) && updated.Contains(p.UpdatedAt)
	}, nil
}

// decodeOr400 decodes the JSON body into dst, answering the flat 400 this
// surface uses on a malformed body; reports whether decoding succeeded.
func decodeOr400(w http.ResponseWriter, r *http.Request, dst any) bool {
	if err := core.DecodeJSON(r, dst); err != nil {
		// DecodeJSON's errors are already safe to echo and name the field
		// (`unknown field "x"`), as /v1/services reports them (w8/057).
		core.WriteErrStatus(w, http.StatusBadRequest, "bad request body: "+err.Error())
		return false
	}
	return true
}

// renderRESTPostgresPlan spells a bex Postgres tier id the way Render's REST
// enum does (w8/057): Render's Blueprint schema writes `basic-256mb`, its
// public API `basic_256mb`, and a REST client must read back a value from its
// own enum. Spec-based ids (`0.1c-256mb`) are hyphenated on both surfaces and
// stay as they are; input keeps accepting either spelling.
func renderRESTPostgresPlan(plan string) string {
	if restPostgresPlanFamily.MatchString(plan) {
		return strings.ReplaceAll(plan, "-", "_")
	}
	return plan
}

var restPostgresPlanFamily = regexp.MustCompile(`^(basic|pro|accelerated)-\d+(mb|gb)$`)

// respondPostgres writes the Render-enriched view with the given status, or
// the mapped error — the shared tail of every verb that answers a PostgresView.
func (s *Service) respondPostgres(w http.ResponseWriter, r *http.Request, status int, pg PostgresView, err error) {
	if err != nil {
		core.WriteErr(w, resourcemeta.RESTNameInUse(err))
		return
	}
	core.WriteJSON(w, status, s.renderOnePostgres(r.Context(), pg))
}

// RegisterREST adds the managed-Postgres endpoints, Render-shaped (/v1/postgres)
// using Render's canonical /v1/postgres noun.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	// lifecycle maps suspend/resume/restart to Render's answer: 202 Accepted with
	// no body (the pinned spec declares no content for any of them, w4/697; a
	// service restart is 200, w4/m379). Errors keep their mapped shapes.
	lifecycle := func(fn func(context.Context, string) (PostgresView, error)) http.HandlerFunc {
		return core.HandleNoBody(http.StatusAccepted, func(r *http.Request) error {
			ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
			_, err := fn(ctx, r.PathValue("id"))
			return err
		})
	}
	const base = "/v1/postgres"
	mux.HandleFunc("GET "+base, core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		keep, err := postgresListFilter(r.URL)
		if err != nil {
			return nil, err
		}
		// After the filters that do not parse, the first owner the caller
		// cannot find is 404 `not found: owner: <id>`, then a region outside
		// Render's is `not found: region: <r>`, then the first environment it
		// cannot find is `not found: environment: <id>` (read live
		// 2026-12-25, w6/385, w6/421).
		owners := core.EnvironmentOwners(r.Context(), core.ListedValues(q, "ownerId"), environmentPublicIDs(q), s.EnvironmentWorkspace)
		out, err := core.ListForCaller(r.Context(), s.Base, core.FirstOwnerNotFound, owners, func(ctx context.Context, ownerID string) ([]PostgresView, error) {
			return s.listPostgres(ctx, ownerID, true)
		})
		if err != nil {
			return nil, err
		}
		if err := resourcemeta.DatastoreListRegionError(core.ListedValues(q, "region")); err != nil {
			return nil, err
		}
		if err := core.FirstEnvironmentNotFound(r.Context(), core.ListedValues(q, "environmentId"), s.EnvironmentWorkspace); err != nil {
			return nil, err
		}
		// Render's cursor-pagination envelope (components.schemas.postgresWithCursor),
		// verified against the render-oss/cli generated client: a bare array of
		// Postgres objects breaks the official CLI's list decode. Like Render,
		// omitted paging params are the first page of 20 (w8/191); the stable id
		// order makes a full walk gap/duplicate-free.
		after, limit := core.ZeroEveryRow.PageParams(q)
		page := core.StablePage(core.Filter(out, keep), after, limit, true, func(p PostgresView) string { return p.ID })
		return s.toPostgresList(r.Context(), page), nil // [{postgres, cursor}, ...]
	}))
	mux.HandleFunc("POST "+base, func(w http.ResponseWriter, r *http.Request) {
		// `public` is a bex extension absent from Render's create schema and
		// therefore from the official CLI. The pointer preserves an explicit
		// bex caller's `public:false` intent; omission resolves to Render's
		// reachable-by-default (CreateExposure).
		var wire struct {
			CreatePostgresRequest
			Public *bool `json:"public"`
			// Region shadows the request's, so a region sent blank, which
			// Render refuses, is told from one left out (w6/400), and Plan
			// so a plan sent blank is refused as Render refuses it.
			Region *string `json:"region"`
			Plan   *string `json:"plan"`
		}
		if !decodeOr400(w, r, &wire) {
			return
		}
		req := wire.CreatePostgresRequest
		req.Region, req.regionSent = ptr.Deref(wire.Region, ""), wire.Region != nil
		req.Plan = ptr.Deref(wire.Plan, "")
		req.renderCreate = true
		if err := s.judgeRESTCreate(r.Context(), req, wire.Plan); err != nil {
			core.WriteErr(w, err)
			return
		}
		req.Public, req.IPAllowList = CreateExposure(wire.Public, req.IPAllowList)
		req.DryRun = core.DryRunRequested(r, req.DryRun)
		pg, err := s.CreatePostgres(r.Context(), req)
		err = core.RESTEnvironmentNotFound(resourcemeta.RESTDatastoreRegion(err), req.EnvironmentID)
		status := http.StatusCreated // Render: create => 201
		if req.DryRun {
			status = http.StatusOK // dry-run: 200 (nothing created, w2/m29)
		}
		s.respondPostgres(w, r, status, pg, err)
	})
	mux.HandleFunc("GET "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		pg, err := s.GetPostgres(r.Context(), r.PathValue("id"))
		s.respondPostgres(w, r, http.StatusOK, pg, err)
	})
	// PATCH carries ?confirm= for the protected-environment phrase a rename or
	// version upgrade needs (w4/m127); handleUpdatePostgres threads it.
	mux.HandleFunc("PATCH "+base+"/{id}", s.handleUpdatePostgres)
	mux.HandleFunc("DELETE "+base+"/{id}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
		return s.DeletePostgres(ctx, r.PathValue("id")) // Render: delete => 204
	}))
	mux.HandleFunc("GET "+base+"/{id}/connection-info", core.HandleByID(s.PostgresConnectionInfo))
	mux.HandleFunc("POST "+base+"/{id}/query", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			SQL         string `json:"sql"`
			AllowWrites bool   `json:"allowWrites"`
			// Confirm carries the protected-environment phrase for a WRITABLE
			// query (w4/m127); a read-only query never needs one. Accepted in
			// the body as well as the query string, since this route already
			// takes a body and an SQL statement does not belong in a URL.
			Confirm string `json:"confirm"`
		}
		if !decodeOr400(w, r, &req) {
			return
		}
		confirm := req.Confirm
		if confirm == "" {
			confirm = r.URL.Query().Get("confirm")
		}
		ctx := core.WithConfirm(r.Context(), confirm)
		result, err := s.ExecuteQuery(ctx, r.PathValue("id"), req.SQL, req.AllowWrites)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, result)
	})

	// --- lifecycle (Render: POST /postgres/{id}/{suspend,resume,restart,failover}) ---
	// Render: all four answer 202 Accepted with no response body.
	mux.HandleFunc("POST "+base+"/{id}/suspend", lifecycle(s.Suspend))
	mux.HandleFunc("POST "+base+"/{id}/resume", lifecycle(s.Resume))
	mux.HandleFunc("POST "+base+"/{id}/restart", lifecycle(s.Restart))
	mux.HandleFunc("POST "+base+"/{id}/failover", core.HandleNoBody(http.StatusAccepted, func(r *http.Request) error {
		ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
		return s.Failover(ctx, r.PathValue("id"))
	}))

	// Render recovery routes adapt its wire names to the shared recovery verbs.
	mux.HandleFunc("GET "+base+"/{id}/recovery", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		info, err := s.RecoveryInfo(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		status := "NOT_AVAILABLE"
		if info.Enabled {
			status = "BACKUP_NOT_READY"
			if info.EarliestRecoveryTime != "" && info.LatestRecoveryTime != "" {
				status = "AVAILABLE"
			}
		}
		return struct {
			Status   string `json:"recoveryStatus"`
			StartsAt string `json:"startsAt,omitempty"`
		}{status, info.EarliestRecoveryTime}, nil
	}))
	mux.HandleFunc("POST "+base+"/{id}/recovery", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			RestoreName   string  `json:"restoreName"`
			RestoreTime   *string `json:"restoreTime"`
			Plan          string  `json:"plan"`
			EnvironmentID string  `json:"environmentId"`
			DatadogAPIKey *string `json:"datadogApiKey"`
			DatadogSite   *string `json:"datadogSite"`
		}
		if !decodeOr400(w, r, &req) {
			return
		}
		pg, err := s.Recover(r.Context(), r.PathValue("id"), RecoverRequest{
			Name:          req.RestoreName,
			TargetTime:    req.RestoreTime,
			Plan:          req.Plan,
			EnvironmentID: req.EnvironmentID,
			DatadogAPIKey: req.DatadogAPIKey,
			DatadogSite:   req.DatadogSite,
		})
		s.respondPostgres(w, r, http.StatusOK, pg, err)
	})
	// Native aliases keep their existing request/response contracts.
	mux.HandleFunc("POST "+base+"/{id}/recovery-info", core.HandleByID(s.RecoveryInfo))
	mux.HandleFunc("POST "+base+"/{id}/recover", func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			RecoverRequest
			EnvironmentID *string `json:"environmentId"` // a pointer, to tell a blank one from none
		}
		if !decodeOr400(w, r, &body) {
			return
		}
		req := body.RecoverRequest
		req.EnvironmentID, req.invalid = ptr.Deref(body.EnvironmentID, ""), blankRecoveryEnvironment(body.EnvironmentID)
		pg, err := s.Recover(r.Context(), r.PathValue("id"), req)
		s.respondPostgres(w, r, http.StatusCreated, pg, err) // a new instance => 201
	})
	mux.HandleFunc("GET "+base+"/{id}/export", core.HandleByID(s.ListExports))
	// Render: export => 202 with no response body.
	mux.HandleFunc("POST "+base+"/{id}/export", core.HandleNoBody(http.StatusAccepted, func(r *http.Request) error {
		_, err := s.CreateExport(r.Context(), r.PathValue("id"))
		return err
	}))

	// --- access: IP allowlist + users ---
	// The bex-native GET/PUT pair keeps its plain {"cidrs": [...]} response
	// shape (nothing Render-side depends on this endpoint); descriptions
	// travel through the Render-shaped create/PATCH/get/list. The PUT body's
	// array elements remain the route's documented string list. Structured
	// entries and descriptions travel through Render's create/PATCH/get/list.
	mux.HandleFunc("GET "+base+"/{id}/ip-allow-list", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		list, err := s.GetIPAllowList(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return map[string][]string{"cidrs": core.AllowListCIDRs(list)}, nil
	}))
	mux.HandleFunc("PUT "+base+"/{id}/ip-allow-list", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			CIDRs core.StringListField `json:"cidrs"`
		}
		if !decodeOr400(w, r, &req) {
			return
		}
		pg, err := s.SetIPAllowList(r.Context(), r.PathValue("id"), core.AllowListFromCIDRs(req.CIDRs))
		s.respondPostgres(w, r, http.StatusOK, pg, core.SetAllowListArgs.Refusal(err, nil))
	})
	mux.HandleFunc("GET "+base+"/{id}/users", core.HandleByID(s.ListUsers))
	mux.HandleFunc("GET "+base+"/{id}/credentials", core.HandleByID(s.ListCredentials))
	mux.HandleFunc("POST "+base+"/{id}/users", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Name string `json:"name"`
		}
		if !decodeOr400(w, r, &req) {
			return
		}
		res, err := s.CreateUser(r.Context(), r.PathValue("id"), req.Name)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, res)
	})
	mux.HandleFunc("DELETE "+base+"/{id}/users/{user}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		return s.DeleteUser(r.Context(), r.PathValue("id"), r.PathValue("user"))
	}))
	// Render answers 201 with an empty object (202 and no body until its
	// 2026-12-14 document, round 14, w2/m1156): the password is read back
	// through connection-info.
	mux.HandleFunc("POST "+base+"/{id}/credentials", func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			Username string `json:"username"`
		}
		if !decodeOr400(w, r, &req) {
			return
		}
		if _, err := s.CreateCredential(r.Context(), r.PathValue("id"), req.Username); err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, struct{}{})
	})
	mux.HandleFunc("DELETE "+base+"/{id}/credentials/{user}", core.HandleNoBody(http.StatusNoContent, func(r *http.Request) error {
		_, err := s.DeleteCredential(r.Context(), r.PathValue("id"), r.PathValue("user"))
		return err
	}))

	// --- logs (w3/m28) ---
	mux.HandleFunc("GET "+base+"/{id}/logs", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		q := r.URL.Query()
		return s.QueryDatabaseLogs(r.Context(), r.PathValue("id"), DatabaseLogQuery{
			Search:       q.Get("text"),
			StartTimeRaw: core.QueryArg(q, "startTime"),
			EndTimeRaw:   core.QueryArg(q, "endTime"),
			LimitRaw:     core.QueryArg(q, "limit"),
			Direction:    q.Get("direction"),
			Instance:     q["instance"],
		})
	}))

	// --- observability: processes / top-queries / sizes / table-scans / parameter-overrides ---
	mux.HandleFunc("GET "+base+"/{id}/query/processes", core.HandleMapped(http.StatusOK, func(r *http.Request) ([]ProcessView, error) {
		return s.Processes(r.Context(), r.PathValue("id"))
	}, toRenderProcesses))
	mux.HandleFunc("GET "+base+"/{id}/query/top-queries", core.HandleMapped(http.StatusOK, func(r *http.Request) ([]TopQueryView, error) {
		return s.TopQueries(r.Context(), r.PathValue("id"))
	}, toRenderTopQueries))
	mux.HandleFunc("GET "+base+"/{id}/query/sizes", core.HandleMapped(http.StatusOK, func(r *http.Request) (SizesView, error) {
		return s.Sizes(r.Context(), r.PathValue("id"))
	}, toRenderSizes))
	mux.HandleFunc("GET "+base+"/{id}/query/table-scans", core.HandleMapped(http.StatusOK, func(r *http.Request) ([]TableScanView, error) {
		return s.TableScans(r.Context(), r.PathValue("id"))
	}, toRenderTableScans))
	mux.HandleFunc("GET "+base+"/{id}/processes", core.HandleByID(s.Processes))
	mux.HandleFunc("GET "+base+"/{id}/top-queries", core.HandleByID(s.TopQueries))
	mux.HandleFunc("GET "+base+"/{id}/sizes", core.HandleByID(s.Sizes))
	mux.HandleFunc("GET "+base+"/{id}/table-scans", core.HandleByID(s.TableScans))
	// The observed pg_settings config (mostly the operator's own settings),
	// bex-only: Render's own path, parameter-overrides, answers its refusal.
	mux.HandleFunc("GET "+base+"/{id}/observed-parameters", core.HandleByID(s.ParameterOverrides))
	refuseOverrides := core.HandleNoBody(http.StatusOK, func(r *http.Request) error {
		return s.parameterOverridesNotAllowed(r.Context(), r.PathValue("id"))
	})
	mux.HandleFunc("GET "+base+"/{id}/parameter-overrides", refuseOverrides)
	mux.HandleFunc("GET "+base+"/{id}/parameter-overrides/available", refuseOverrides)
	// The DECLARED set (Database.spec.parameters), read-only since
	// parameterOverrides was retired (w2/066): whatever a database already
	// declares keeps applying, and nothing can change it through the API.
	mux.HandleFunc("GET "+base+"/{id}/parameters", core.HandleByID(s.ParameterSpec))
}

// judgeRESTCreate judges what Render's REST Postgres create refuses before
// the region, in its order and words (read live 2026-12-25 and 2026-12-26,
// w6/m1169, w6/424): the owner, a workspace the caller cannot reach reading
// as one that does not exist (404 `not found`), then the name, the version,
// none included, the plan and the allow list. CreatePostgres judges each
// again for GraphQL and MCP. plan is the plan the body sent, nil when it sent
// none.
func (s *Service) judgeRESTCreate(ctx context.Context, req CreatePostgresRequest, plan *string) error {
	if _, err := s.authorizeCreatePostgres(ctx, req); err != nil {
		if errors.Is(s.ValidateNamedWorkspace(core.WithWorkspace(ctx, req.OwnerID)), core.ErrForbidden) {
			return resourcemeta.DatastoreOwnerNotFound()
		}
		return err
	}
	if req.Name == "" {
		return resourcemeta.DatastoreNameRequired()
	}
	if err := renderVersionRefusal(req.Version); err != nil {
		return err
	}
	if plan != nil && !postgresPlanKnown(*plan) {
		return resourcemeta.PostgresPlanError(*plan, postgresPlanKnown)
	}
	return resourcemeta.RESTDatastoreAllowList(req.IPAllowList)
}

// handleUpdatePostgres is PATCH /v1/postgres/{id} —
// pulled out of RegisterREST to keep that registration function's own
// complexity down. Render's PostgresPATCHInput (verified against the
// render-oss/cli generated client, cli/pkg/client/types_gen.go): every field
// is a pointer — omitted means "leave unchanged", NOT "clear" or "zero
// value". A prior version of this handler decoded Plan as a plain string and
// called SetPlan unconditionally, so any update that didn't touch plan (a
// rename, a disk resize, an HA toggle, an ip-allow-list replace) 400'd with
// "plan must be one of ..." — found running `render postgres update <name>
// --name <new>` (and --disk-size-gb / --high-availability / --ip-allow-list)
// against a live bex-api: every one of those failed end to end.
func (s *Service) handleUpdatePostgres(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name          *string `json:"name,omitempty"`
		DatadogAPIKey *string `json:"datadogAPIKey,omitempty"`
		DatadogSite   *string `json:"datadogSite,omitempty"`
		Plan          *string `json:"plan,omitempty"`
		// Version and Public are refused on a null (core.StringField,
		// core.BoolField): the pinned spec does not validate them, and GraphQL
		// and MCP refuse a null (w2/120).
		Version                core.StringField `json:"version"`
		DiskSizeGB             *int32           `json:"diskSizeGB,omitempty"`
		EnableDiskAutoscaling  *bool            `json:"enableDiskAutoscaling,omitempty"`
		EnableHighAvailability *bool            `json:"enableHighAvailability,omitempty"`
		// Pooler is bex's native bool form; ConnectionPool is Render's enum
		// alias (w2/024). Both optional; resolvePooler folds them (identical
		// intent fine, contradiction or unknown enum a named 400).
		Pooler         *bool                    `json:"pooler,omitempty"`
		ConnectionPool *string                  `json:"connectionPool,omitempty"`
		IPAllowList    *[]core.IPAllowListEntry `json:"ipAllowList,omitempty"`
		// ParameterOverrides is retired (w2/066): decoded only so that a request
		// carrying it, {} included, is refused by name (PostgresPatch.validate).
		ParameterOverrides *map[string]string `json:"parameterOverrides,omitempty"`
		// Public is bex's explicit external-endpoint control (w4/m116). Render
		// clients never send it; omitted leaves the endpoint as it is.
		Public core.BoolField `json:"public"`
		// ReadReplicas is Render's full replacement replica set; [] removes all.
		ReadReplicas *[]ReadReplicaInput `json:"readReplicas,omitempty"`
		// PasswordEncryption is Render's switch to SCRAM (w2/106).
		PasswordEncryption *string `json:"passwordEncryption,omitempty"`
		DryRun             bool    `json:"dryRun,omitempty"`
	}
	if !decodeOr400(w, r, &req) {
		return
	}
	id := r.PathValue("id")
	patch := PostgresPatch{
		Name: req.Name, DatadogAPIKey: req.DatadogAPIKey, DatadogSite: req.DatadogSite,
		Plan: req.Plan, Version: req.Version.Ptr(), DiskSizeGB: req.DiskSizeGB,
		EnableDiskAutoscaling: req.EnableDiskAutoscaling, EnableHighAvailability: req.EnableHighAvailability,
		Pooler:             req.Pooler,
		ConnectionPool:     req.ConnectionPool,
		IPAllowList:        req.IPAllowList,
		ParameterOverrides: req.ParameterOverrides,
		Public:             req.Public.Ptr(),
		ReadReplicas:       req.ReadReplicas,
		PasswordEncryption: req.PasswordEncryption,
	}
	// The protected-environment phrase for a rename or version upgrade (w4/m127).
	ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
	if core.DryRunRequested(r, req.DryRun) {
		pg, err := s.UpdatePostgresDryRun(ctx, id, patch)
		s.respondPostgres(w, r, http.StatusOK, pg, err)
		return
	}
	pg, err := s.UpdatePostgres(ctx, id, patch)
	s.respondPostgres(w, r, http.StatusOK, pg, err)
}
