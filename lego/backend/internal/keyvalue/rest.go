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

package keyvalue

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"

	"k8s.io/utils/ptr"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/types/tiers"
)

// keyValueOwner is components.schemas.owner's resource wire subset.
type keyValueOwner struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	Type  string `json:"type"`
}

// keyValueOptionsView is components.schemas.keyValueOptions — Render nests
// maxmemoryPolicy/persistenceMode under "options", not top-level.
type keyValueOptionsView struct {
	MaxmemoryPolicy string `json:"maxmemoryPolicy,omitempty"`
	PersistenceMode string `json:"persistenceMode,omitempty"`
}

// renderKeyValue is the Render-shaped wire response for a single KeyValue —
// every REST handler below that answers a store returns this, not a bare
// KeyValueView, and so does
// every MCP tool that answers one store: the ones Render's MCP server shares
// (w4/m378) and bex's mutation tools beside them (w36/m981). Verified against the
// render-oss/cli generated KeyValueDetail type: bex's flat
// ownerId/maxmemoryPolicy/persistenceMode (the shape GraphQL reads directly
// off KeyValueView) silently zero-valued or failed to decode client-side
// because Render's real contract nests owner/options. The allow list is
// core.IPAllowListEntry — already Render's {cidrBlock, description} shape.
// Region/dashboardUrl/version are propagated from KeyValueView (populated by
// Service.view).
type renderKeyValue struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Plan      string `json:"plan"`
	Status    string `json:"status"`
	Suspended string `json:"suspended"`
	// StatusReason and StatusReasonCode say why an unavailable instance is
	// unavailable (bex extensions, w5/m129; see KeyValueView).
	StatusReason     string                  `json:"statusReason,omitempty"`
	StatusReasonCode string                  `json:"statusReasonCode,omitempty"`
	CreatedAt        string                  `json:"createdAt,omitempty"`
	UpdatedAt        string                  `json:"updatedAt,omitempty"`
	Owner            *keyValueOwner          `json:"owner,omitempty"`
	Region           string                  `json:"region,omitempty"`
	DashboardURL     string                  `json:"dashboardUrl,omitempty"`
	Version          string                  `json:"version,omitempty"`
	Options          keyValueOptionsView     `json:"options"`
	IPAllowList      []core.IPAllowListEntry `json:"ipAllowList"`
	EnvironmentID    string                  `json:"environmentId,omitempty"`
	ExternalHost     string                  `json:"externalHost,omitempty"`
	Public           bool                    `json:"public"`
	InternalAuth     bool                    `json:"internalAuth"`
	ProjectID        string                  `json:"projectId,omitempty"`
	// ExternalCertificate / ExternalCertificateReason: whether the external
	// endpoint is open yet (bex extensions, w4/m357; see KeyValueView).
	ExternalCertificate       string `json:"externalCertificate,omitempty"`
	ExternalCertificateReason string `json:"externalCertificateReason,omitempty"`
	// BlueprintID names the Blueprint managing this instance (w4/m125); a bex
	// extension, since Render does not enforce Blueprint ownership.
	BlueprintID string `json:"blueprintId,omitempty"`
	// InMemory marks Render's in-memory Free Key Value (bex extension,
	// w4/m726; see KeyValueView).
	InMemory bool `json:"inMemory,omitempty"`
}

func toRenderKeyValue(kv KeyValueView) renderKeyValue {
	return renderKeyValue{
		ID:               kv.ID,
		Name:             kv.Name,
		Plan:             kv.Plan,
		Status:           kv.Status,
		StatusReason:     kv.StatusReason,
		StatusReasonCode: kv.StatusReasonCode,
		Suspended:        kv.Suspended,
		CreatedAt:        kv.CreatedAt,
		UpdatedAt:        kv.UpdatedAt,
		Region:           kv.Region,
		DashboardURL:     kv.DashboardURL,
		Version:          kv.Version,
		Options: keyValueOptionsView{
			MaxmemoryPolicy: kv.MaxmemoryPolicy,
			PersistenceMode: kv.PersistenceMode,
		},
		IPAllowList:               kv.IPAllowList,
		EnvironmentID:             kv.EnvironmentID,
		ExternalHost:              kv.ExternalHost,
		Public:                    kv.Public,
		InternalAuth:              kv.InternalAuth,
		ProjectID:                 kv.ProjectID,
		ExternalCertificate:       kv.ExternalCertificate,
		ExternalCertificateReason: kv.ExternalCertificateReason,
		BlueprintID:               kv.BlueprintID,
		InMemory:                  kv.InMemory,
	}
}

func (s *Service) renderKeyValues(ctx context.Context, kvs []KeyValueView) []renderKeyValue {
	ownerIDs := make([]string, 0, len(kvs))
	for _, kv := range kvs {
		ownerIDs = append(ownerIDs, kv.OwnerID)
	}
	owners := resourcemeta.ResolveOwners(ctx, s.Owners, ownerIDs)
	out := make([]renderKeyValue, 0, len(kvs))
	for _, kv := range kvs {
		rendered := toRenderKeyValue(kv)
		if owner, ok := owners[kv.OwnerID]; ok && owner.Available() {
			rendered.Owner = &keyValueOwner{ID: owner.ID, Name: owner.Name, Email: owner.Email, Type: owner.Type}
		}
		out = append(out, rendered)
	}
	return out
}

func (s *Service) renderOneKeyValue(ctx context.Context, kv KeyValueView) renderKeyValue {
	return s.renderKeyValues(ctx, []KeyValueView{kv})[0]
}

// keyValueWithCursor is components.schemas.keyValueWithCursor — the list-item
// envelope GET /v1/key-value returns as a bare JSON array (cursor is a
// SIBLING of the keyValue object, not a wrapper member; the same shape
// postgresWithCursor/serviceWithCursor use), verified against the
// render-oss/cli generated client.
type keyValueWithCursor struct {
	KeyValue renderKeyValue `json:"keyValue"`
	Cursor   string         `json:"cursor"`
}

// redisWithCursor is components.schemas.redisWithCursor — the same list item
// under Render's deprecated /v1/redis family, keyed "redis" (w3/m274).
type redisWithCursor struct {
	Redis  renderKeyValue `json:"redis"`
	Cursor string         `json:"cursor"`
}

// redisConnectionInfo is components.schemas.redisConnectionInfo: Render's
// keyValueConnectionInfo with the CLI command spelled redisCLICommand.
type redisConnectionInfo struct {
	InternalConnectionString string `json:"internalConnectionString"`
	ExternalConnectionString string `json:"externalConnectionString"`
	RedisCLICommand          string `json:"redisCLICommand"`
}

// restDialect tells Render's two spellings of one Key Value API apart:
// /v1/key-value and the deprecated /v1/redis (Render's blueprint spec: "redis"
// is a deprecated alias for "keyvalue"). Both run the same verbs, so authz,
// errors and every other body are identical; only the list envelope key and
// the connection-info CLI field differ.
type restDialect struct {
	base       string
	listItem   func(kv renderKeyValue, cursor string) any
	connection func(KeyValueConnectionInfo) any
}

var (
	keyValueDialect = restDialect{
		base:       "/v1/key-value",
		listItem:   func(kv renderKeyValue, cursor string) any { return keyValueWithCursor{KeyValue: kv, Cursor: cursor} },
		connection: func(info KeyValueConnectionInfo) any { return info },
	}
	redisDialect = restDialect{
		base:     "/v1/redis",
		listItem: func(kv renderKeyValue, cursor string) any { return redisWithCursor{Redis: kv, Cursor: cursor} },
		connection: func(info KeyValueConnectionInfo) any {
			return redisConnectionInfo{
				InternalConnectionString: info.InternalConnectionString,
				ExternalConnectionString: info.ExternalConnectionString,
				RedisCLICommand:          info.CLICommand,
			}
		},
	}
)

func (s *Service) toKeyValueList(ctx context.Context, d restDialect, kvs []KeyValueView) []any {
	rendered := s.renderKeyValues(ctx, kvs)
	out := make([]any, 0, len(kvs))
	for i, kv := range kvs {
		// cursor is opaque in Render; the KeyValue name/id is a stable, valid cursor.
		out = append(out, d.listItem(rendered[i], kv.ID))
	}
	return out
}

// writeBadRequestBody answers a JSON-decode failure with Render's error
// contract ({id,message} alongside bex's {error}), matching core.WriteErr —
// a hand-written {"error": "..."} literal here would swallow the real reason
// into the official CLI's generic "unknown error" (docs/cli-compatibility-
// checklist.md RC1) exactly as it does for every other bex-api error path.
func writeBadRequestBody(w http.ResponseWriter, err error) {
	core.WriteErr(w, fmt.Errorf("%w: bad request body: %s", core.ErrBadRequest, err))
}

// respondKeyValue writes the Render-enriched view with the given status, or the
// mapped error — the shared tail of every verb answering a KeyValueView
// (mirrors postgres.respondPostgres).
func (s *Service) respondKeyValue(w http.ResponseWriter, r *http.Request, status int, kv KeyValueView, err error) {
	if err != nil {
		core.WriteErr(w, resourcemeta.RESTNameInUse(err))
		return
	}
	core.WriteJSON(w, status, s.renderOneKeyValue(r.Context(), kv))
}

// RegisterREST adds the managed key-value endpoints, Render-shaped
// (/v1/key-value), mirroring the postgres feature's /v1/postgres surface, plus
// Render's deprecated /v1/redis spelling of the same eight operations
// (w3/m274). delete => 204, create => 201 (Render conventions).
func (s *Service) RegisterREST(mux *http.ServeMux) {
	s.registerDialectREST(mux, keyValueDialect)
	s.registerDialectREST(mux, redisDialect)
	base := keyValueDialect.base

	// IP allowlist (Render's Networking control) — same GET/PUT pair the
	// postgres feature exposes at /v1/postgres/{id}/ip-allow-list. The official
	// CLI's `keyvalues update --ip-allow-list` / `--clear-ip-allow-list` goes
	// through the PATCH route instead (KeyValuePatch.IPAllowList, w7/m45),
	// which writes the same kv.Spec.IPAllowList this PUT does — both converge.
	// This GET/PUT pair stays for parity with postgres; {"cidrs": [...]} stays
	// bex-native-plain in the response since nothing
	// Render-side depends on this endpoint's shape; descriptions travel
	// through the Render-shaped create/get/list. The PUT body remains this
	// route's documented string list and explicitly lifts each CIDR into an
	// entry with an empty description.
	mux.HandleFunc("GET "+base+"/{id}/ip-allow-list", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		list, err := s.GetIPAllowList(r.Context(), r.PathValue("id"))
		if err != nil {
			return nil, err
		}
		return map[string][]string{"cidrs": core.AllowListCIDRs(list)}, nil
	}))
	mux.HandleFunc("PUT "+base+"/{id}/ip-allow-list", s.handleSetIPAllowList)

	// Render's "Enable Internal Authentication" is a dashboard control with no
	// REST field; bex serves it on every surface (ADR008), so REST gets this
	// extension. 202 like the lifecycle verbs: the operator converges it.
	mux.HandleFunc("POST "+base+"/{id}/internal-auth", func(w http.ResponseWriter, r *http.Request) {
		kv, err := s.EnableInternalAuth(r.Context(), r.PathValue("id"))
		s.respondKeyValue(w, r, http.StatusAccepted, kv, err)
	})

	// --- logs (w3/m30) ---
	mux.HandleFunc("GET "+base+"/{id}/logs", s.handleKeyValueLogs)
}

// registerDialectREST mounts Render's eight Key Value operations (list, create,
// get, patch, delete, connection-info, suspend, resume) under one dialect's
// base path. The bex-native extras above stay on /v1/key-value alone.
func (s *Service) registerDialectREST(mux *http.ServeMux, d restDialect) {
	base := d.base
	mux.HandleFunc("GET "+base, func(w http.ResponseWriter, r *http.Request) { s.handleListKeyValues(w, r, d) })
	mux.HandleFunc("POST "+base, s.handleCreateKeyValue)
	mux.HandleFunc("GET "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		kv, err := s.GetKeyValue(r.Context(), r.PathValue("id"))
		s.respondKeyValue(w, r, http.StatusOK, kv, err)
	})
	mux.HandleFunc("PATCH "+base+"/{id}", s.handleUpdateKeyValue)
	mux.HandleFunc("DELETE "+base+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
		if err := s.DeleteKeyValue(ctx, r.PathValue("id")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent) // Render: delete => 204
	})
	mux.HandleFunc("GET "+base+"/{id}/connection-info", core.HandleMapped(http.StatusOK, func(r *http.Request) (KeyValueConnectionInfo, error) {
		return s.KeyValueConnectionInfo(r.Context(), r.PathValue("id"))
	}, d.connection))

	// Lifecycle verbs give Render's answer: 202 Accepted with no body (the pinned
	// spec declares no content for either, w1/314), as Postgres and services do.
	lifecycle := func(path string, verb func(context.Context, string) (KeyValueView, error)) {
		mux.HandleFunc("POST "+base+"/{id}"+path, core.HandleNoBody(http.StatusAccepted, func(r *http.Request) error {
			ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
			_, err := verb(ctx, r.PathValue("id"))
			return err
		}))
	}
	lifecycle("/suspend", s.Suspend)
	lifecycle("/resume", s.Resume)
}

// handleListKeyValues is GET /v1/key-value (and /v1/redis) — Render's
// filtered, cursor-paged list in the dialect's envelope.
func (s *Service) handleListKeyValues(w http.ResponseWriter, r *http.Request, d restDialect) {
	q := r.URL.Query()
	envIDs := core.QueryList(q, "environmentId")
	for i := range envIDs {
		envIDs[i] = id.EnvironmentPublicID(envIDs[i])
	}
	// name filters by exact name, OR'd across repeated ?name= values (Render's
	// documented "Filter by name" — the official CLI resolves a bare
	// name/id argument to a key-value id by calling this with ?name=, and
	// requires it to narrow to exactly one match).
	names := core.QueryList(q, "name")
	regions := core.QueryList(q, "region")
	// suspended reads as GET /v1/postgres reads it, where Render declares it an
	// array: repeated and comma-joined values are OR'd, and each must be one of
	// the two (w34-routine/207). Render's list-key-value declares none; bex
	// admits it as an extension (w5/060).
	suspended := core.QueryList(q, "suspended")
	for _, value := range suspended {
		if _, err := core.ParseEnum("suspended", value, core.RenderSuspended, core.RenderNotSuspended); err != nil {
			core.WriteErr(w, err)
			return
		}
	}
	created, err := core.QueryOrderedTimeWindow(q, "createdBefore", "createdAfter")
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	updated, err := core.QueryOrderedTimeWindow(q, "updatedBefore", "updatedAfter")
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	// After the filters that do not parse, the first owner the caller cannot
	// find is 404 `not found: owner: <id>`, then a region outside Render's is
	// `not found: region: <r>`, then the first environment it cannot find is
	// `not found: environment: <id>` (read live 2026-12-25, w6/385, w6/421).
	owners := core.EnvironmentOwners(r.Context(), core.ListedValues(q, "ownerId"), envIDs, s.EnvironmentWorkspace)
	out, err := core.ListForCaller(r.Context(), s.Base, core.FirstOwnerNotFound, owners, s.ListKeyValues)
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	if err := resourcemeta.DatastoreListRegionError(core.ListedValues(q, "region")); err != nil {
		core.WriteErr(w, err)
		return
	}
	if err := core.FirstEnvironmentNotFound(r.Context(), core.ListedValues(q, "environmentId"), s.EnvironmentWorkspace); err != nil {
		core.WriteErr(w, err)
		return
	}
	out = core.Filter(out, func(kv KeyValueView) bool {
		return (len(names) == 0 || slices.Contains(names, kv.Name) || slices.Contains(names, kv.ID)) &&
			(len(envIDs) == 0 || slices.Contains(envIDs, kv.EnvironmentID)) &&
			(len(regions) == 0 || slices.Contains(regions, kv.Region)) &&
			(len(suspended) == 0 || slices.Contains(suspended, kv.Suspended)) &&
			created.Contains(kv.CreatedAt) && updated.Contains(kv.UpdatedAt)
	})
	// Render's cursor-pagination envelope — a bare array breaks the official
	// CLI's list decode (ListKeyValueResponse.JSON200 is *[]KeyValueWithCursor).
	// Like Render, omitted params are the first page of 20 (w8/191); pages use
	// stable id order so a full walk has no gaps or duplicates.
	after, limit := core.ZeroEveryRow.PageParams(q)
	page := core.StablePage(out, after, limit, true, func(kv KeyValueView) string { return kv.ID })
	core.WriteJSON(w, http.StatusOK, s.toKeyValueList(r.Context(), d, page)) // [{keyValue|redis, cursor}, ...]
}

// handleCreateKeyValue is POST /v1/key-value.
func (s *Service) handleCreateKeyValue(w http.ResponseWriter, r *http.Request) {
	// CreateKeyValueRequest.IPAllowList decodes Render's structured
	// {cidrBlock, description} objects directly.
	var wire struct {
		CreateKeyValueRequest
		Public *bool `json:"public"`
		// Region shadows the request's, so a region sent blank, which Render
		// refuses, is told from one left out (w6/400), and so do the plan,
		// maxmemoryPolicy and persistenceMode, which Render refuses sent
		// blank too.
		Region          *string `json:"region"`
		Plan            *string `json:"plan"`
		MaxmemoryPolicy *string `json:"maxmemoryPolicy"`
		PersistenceMode *string `json:"persistenceMode"`
	}
	if err := core.DecodeJSON(r, &wire); err != nil {
		writeBadRequestBody(w, err)
		return
	}
	req := wire.CreateKeyValueRequest
	req.Region, req.regionSent = ptr.Deref(wire.Region, ""), wire.Region != nil
	req.Plan = ptr.Deref(wire.Plan, "")
	req.MaxmemoryPolicy, req.PersistenceMode = ptr.Deref(wire.MaxmemoryPolicy, ""), ptr.Deref(wire.PersistenceMode, "")
	if err := s.judgeRESTCreate(r.Context(), req, wire.Plan, wire.MaxmemoryPolicy, wire.PersistenceMode); err != nil {
		core.WriteErr(w, err)
		return
	}
	req.Public = CreateExposure(wire.Public, req.IPAllowList)
	req.DryRun = core.DryRunRequested(r, req.DryRun)
	status := http.StatusCreated // Render: create => 201
	if req.DryRun {
		status = http.StatusOK // dry-run: 200 (nothing created, w2/m29)
	}
	kv, err := s.CreateKeyValue(r.Context(), req)
	s.respondKeyValue(w, r, status, kv, core.RESTEnvironmentNotFound(resourcemeta.RESTDatastoreRegion(err), req.EnvironmentID))
}

// judgeRESTCreate judges what Render's REST Key Value create refuses before
// the region, in its order and words (read live 2026-12-25, w6/400 and
// w6/m1169): the name, an ownerId left out or blank, the plan, the allow
// list, maxmemoryPolicy, persistenceMode and then an ownerId it cannot find,
// which a workspace the caller cannot reach reads as. Every other refusal of
// the caller answers first. CreateKeyValue judges each field again in bex's
// words for GraphQL and MCP. plan, policy and mode are what the body sent,
// nil for a field it left out.
func (s *Service) judgeRESTCreate(ctx context.Context, req CreateKeyValueRequest, plan, policy, mode *string) error {
	_, err := s.authorizeCreateKeyValue(ctx, req)
	unreachable := err != nil && errors.Is(s.ValidateNamedWorkspace(core.WithWorkspace(ctx, req.OwnerID)), core.ErrForbidden)
	if err != nil && !unreachable {
		return err
	}
	if req.Name == "" {
		return resourcemeta.DatastoreNameRequired()
	}
	if req.OwnerID == "" {
		return resourcemeta.KeyValueCreateOwnerRequired()
	}
	if plan != nil && !keyValuePlanKnown(*plan) {
		return resourcemeta.KeyValuePlanError(*plan, keyValuePlanSelectable)
	}
	if err := resourcemeta.RESTDatastoreAllowList(req.IPAllowList); err != nil {
		return err
	}
	if policy != nil && !maxmemoryPolicyKnown(*policy) {
		return resourcemeta.KeyValueMaxmemoryPolicyError(*policy)
	}
	if mode != nil && !persistenceModeKnown(*mode) {
		return resourcemeta.KeyValuePersistenceModeError(*mode)
	}
	if unreachable {
		return resourcemeta.DatastoreOwnerNotFound()
	}
	return nil
}

// keyValuePlanKnown reports whether plan names a Key Value tier, in its id,
// its Blueprint spelling or a Render alias for it; keyValuePlanSelectable,
// whether that tier is one a create may choose.
func keyValuePlanKnown(plan string) bool {
	_, ok := tiers.Valkey.ByID(tiers.Valkey.CanonicalID(plan))
	return ok
}

func keyValuePlanSelectable(plan string) bool {
	return keyValuePlanKnown(plan) && !tiers.Valkey.Paused(tiers.Valkey.CanonicalID(plan))
}

// handleSetIPAllowList is PUT /v1/key-value/{id}/ip-allow-list. The body stays
// this route's documented string list and explicitly lifts each CIDR into an
// entry with an empty description.
func (s *Service) handleSetIPAllowList(w http.ResponseWriter, r *http.Request) {
	var req struct {
		CIDRs core.StringListField `json:"cidrs"`
	}
	if err := core.DecodeJSON(r, &req); err != nil {
		writeBadRequestBody(w, err)
		return
	}
	// The restart phrase a first enable needs on a Persistence Off store.
	ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
	kv, err := s.SetIPAllowList(ctx, r.PathValue("id"), core.AllowListFromCIDRs(req.CIDRs))
	s.respondKeyValue(w, r, http.StatusOK, kv, core.SetAllowListArgs.Refusal(err, nil))
}

// handleKeyValueLogs is GET /v1/key-value/{id}/logs (w3/m30). Raw filter
// inputs ride through to QueryKeyValueLogs unresolved so authorization runs
// before input validation, like the Postgres logs endpoint.
func (s *Service) handleKeyValueLogs(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	entries, err := s.QueryKeyValueLogs(r.Context(), r.PathValue("id"), KeyValueLogQuery{
		Search:       q.Get("text"),
		StartTimeRaw: core.QueryArg(q, "startTime"),
		EndTimeRaw:   core.QueryArg(q, "endTime"),
		LimitRaw:     core.QueryArg(q, "limit"),
		Direction:    q.Get("direction"),
		Instance:     q["instance"],
	})
	if err != nil {
		core.WriteErr(w, err)
		return
	}
	core.WriteJSON(w, http.StatusOK, entries)
}

// handleUpdateKeyValue is PATCH /v1/key-value/{id} — pulled out of RegisterREST
// to keep that function's complexity down (mirrors postgres.handleUpdatePostgres).
// Render's KeyValuePATCHInput is all-pointer: an omitted field means "leave
// unchanged", not "clear". The prior handler decoded plan as a plain string and
// called SetPlan unconditionally, so `keyvalues update <name> --name <new>`
// (which sends no plan) 400'd with "plan must be one of ..." — the same class of
// bug the identical Postgres handler fixed. Routing to the item by its opaque
// red- id is what makes the official CLI's rename land on the right store.
func (s *Service) handleUpdateKeyValue(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Name            *string                  `json:"name,omitempty"`
		Plan            *string                  `json:"plan,omitempty"`
		MaxmemoryPolicy *string                  `json:"maxmemoryPolicy,omitempty"`
		PersistenceMode *string                  `json:"persistenceMode,omitempty"`
		IPAllowList     *[]core.IPAllowListEntry `json:"ipAllowList,omitempty"`
		// Public is bex's explicit external-endpoint control (w4/m116). Render
		// clients never send it; a nonempty ipAllowList publishes on its own.
		Public core.BoolField `json:"public"`
		DryRun bool           `json:"dryRun,omitempty"`
	}
	if err := core.DecodeJSON(r, &req); err != nil {
		writeBadRequestBody(w, err)
		return
	}
	id := r.PathValue("id")
	patch := KeyValuePatch{Name: req.Name, Plan: req.Plan, MaxmemoryPolicy: req.MaxmemoryPolicy, PersistenceMode: req.PersistenceMode, IPAllowList: req.IPAllowList, Public: req.Public.Ptr()}
	apply := s.UpdateKeyValue
	if core.DryRunRequested(r, req.DryRun) {
		apply = s.UpdateKeyValueDryRun
	}
	// The protected-environment phrase for a rename or an eviction or
	// durability change (w4/m127), as the Postgres route reads it, and the
	// restart phrase a first enable needs on a Persistence Off store (w4/m233).
	ctx := core.WithConfirm(r.Context(), r.URL.Query().Get("confirm"))
	kv, err := apply(ctx, id, patch)
	s.respondKeyValue(w, r, http.StatusOK, kv, err)
}
