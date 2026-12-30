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

package logstreams

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Audit verbs, one per operation, so a log reader finds who changed a stream.
const (
	AuditVerbGetOwner       = "logstreams.GetOwner"
	AuditVerbPutOwner       = "logstreams.PutOwner"
	AuditVerbDeleteOwner    = "logstreams.DeleteOwner"
	AuditVerbListResources  = "logstreams.ListResources"
	AuditVerbGetResource    = "logstreams.GetResource"
	AuditVerbPutResource    = "logstreams.PutResource"
	AuditVerbDeleteResource = "logstreams.DeleteResource"
	AuditVerbEligibility    = "logstreams.Eligibility"
)

// Store is the Service's seam to the control-plane store. *store.PGStore
// satisfies it; nil means the store is off (503).
type Store interface {
	PutLogStreamSetting(ctx context.Context, in store.LogStreamSetting) (store.LogStreamSetting, error)
	GetLogStreamSetting(ctx context.Context, workspaceID, resourceID string) (store.LogStreamSetting, bool, error)
	ListLogStreamSettings(ctx context.Context, workspaceID string) ([]store.LogStreamSetting, error)
	DeleteLogStreamSetting(ctx context.Context, workspaceID, resourceID string) (bool, error)
}

// Service manages a workspace's log stream settings: the metadata in the
// control-plane store, a token in OpenBao. One implementation behind REST and
// GraphQL.
type Service struct {
	*core.Base
	Store  Store
	Secret core.SecretKV
	// Resolve answers an endpoint host's addresses; nil uses the system
	// resolver.
	Resolve Resolver
}

// OwnerView is Render's owner log stream: the endpoint and `preview`. The
// token is never part of a view.
type OwnerView struct {
	OwnerID  string
	Endpoint string
	Preview  string
	// HasToken says a token is stored, for GraphQL only (Render's dashboard
	// shows that one is set); REST never carries it.
	HasToken bool
}

// ResourceView is Render's resource log stream override.
type ResourceView struct {
	OwnerID    string
	ResourceID string
	Setting    string
	Endpoint   string
	HasToken   bool
	// Resource names what the override is for; ListResources fills it.
	Resource Resource
}

// Resource types, as Render's logStreamSettings row names its resource (the
// dashboard bundle's enum; docs/render-artifacts/observability-page.md).
const (
	ResourceServer   = "SERVER"
	ResourceCronJob  = "CRON_JOB"
	ResourcePostgres = "POSTGRES"
	ResourceRedis    = "REDIS"
)

// Resource is the resource an override names, as Render's logStreamSettings
// row carries it: `resource {id name type subtype}`.
type Resource struct {
	ID   string
	Name string
	// Type is one of the Resource* types. A read replica is a POSTGRES.
	Type string
	// Subtype is a SERVER's kind (web, pserv, worker, static); "" for any
	// other type.
	Subtype string
}

// Eligibility is what the workspace's plan lets it override, as the dashboard
// asks before it shows the controls (Render's ownerLogStreamEligability).
type Eligibility struct {
	OwnerID     string
	Plan        string
	CanDrop     bool
	CanRedirect bool
}

// OwnerInput is PUT /logs/streams/owner/{ownerId}'s body. A nil Endpoint or
// Token is absent from the request.
type OwnerInput struct {
	Endpoint *string
	Token    *string
	Preview  string
}

// ResourceInput is PUT /logs/streams/resource/{resourceId}'s body.
type ResourceInput struct {
	Setting  string
	Endpoint *string
	Token    *string
}

func (s *Service) configured() bool { return s.Store != nil && s.Secret != nil }

func unavailable() error {
	return core.Unavailable("log streams are not configured on this platform")
}

func checkSetting(field, v string) error {
	if v != SettingSend && v != SettingDrop {
		return fmt.Errorf("%w: %s must be %q or %q", core.ErrBadRequest, field, SettingSend, SettingDrop)
	}
	return nil
}

// checkListedSettings is Render's refusal of a resource stream list's
// setting filter (read live 2026-12-25, w6/422): 400 `invalid setting <v>`
// for the first piece that is neither send nor drop, one in another case or
// padded included, after an undeclared parameter, a cursor and a limit and
// before the owners. A blank piece is dropped (core.QueryList). It repeats
// the setting only when it is made of an id's characters (core.IDCharacters,
// ADR006), where Render repeats it as sent.
func checkListedSettings(settings []string) error {
	for _, v := range settings {
		if v != SettingSend && v != SettingDrop {
			return core.BadRequestSentence("invalid setting" + core.RepeatedID(" ", v))
		}
	}
	return nil
}

// GetOwner returns the workspace's default stream. A workspace that has set
// none answers an empty endpoint and `preview: send`.
func (s *Service) GetOwner(ctx context.Context, ownerID string) (OwnerView, error) {
	ws, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbGetOwner, core.RelCanView, ownerID)
	if err != nil {
		return OwnerView{}, err
	}
	if s.Store == nil {
		return OwnerView{}, unavailable()
	}
	row, ok, err := s.Store.GetLogStreamSetting(ctx, ws, OwnerResource)
	if err != nil {
		return OwnerView{}, err
	}
	if !ok {
		return OwnerView{OwnerID: ws, Preview: SettingSend}, nil
	}
	return OwnerView{OwnerID: ws, Endpoint: row.Endpoint, Preview: row.Setting, HasToken: row.HasToken}, nil
}

// authorizeOwnerWrite is PutOwner's head for adapters that judge
// surface-required fields before calling it (the REST and GraphQL owner
// writes' preview presence): it authorizes canManage on the workspace before
// the adapter judges anything, so an unauthorized caller reads the authz
// refusal, never the field's 400. The deferred audit keeps an allowed head
// silent (the fetched tail records the one row once the write lands) while a
// denial is written at once under logstreams.PutOwner, so every path audits
// as PutOwner does. The checks after authorization run in PutOwner's own
// order. The export class comes first (ADR012 §7): a stream outlives the
// caller's own access.
func (s *Service) authorizeOwnerWrite(ctx context.Context, ownerID string) (context.Context, string, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return ctx, "", err
	}
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	ws, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbPutOwner, core.RelCanManage, ownerID)
	return ctx, ws, err
}

// putOwnerFetched is PutOwner for a caller the adapter already authorized
// (authorizeOwnerWrite): the checks after authorization, recording the one
// allowed-write row once the write lands, as PutOwner's own authorization
// does for direct callers.
func (s *Service) putOwnerFetched(ctx context.Context, ws string, in OwnerInput) (OwnerView, error) {
	if !s.configured() {
		return OwnerView{}, unavailable()
	}
	if err := checkSetting("preview", in.Preview); err != nil {
		return OwnerView{}, err
	}
	cur, had, err := s.Store.GetLogStreamSetting(ctx, ws, OwnerResource)
	if err != nil {
		return OwnerView{}, err
	}
	endpoint := cur.Endpoint
	if in.Endpoint != nil {
		if endpoint = *in.Endpoint; endpoint != "" {
			if endpoint, err = CheckEndpoint(ctx, endpoint, s.Resolve); err != nil {
				return OwnerView{}, err
			}
		}
	}
	ctx, cancel := SaveContext(ctx)
	defer cancel()
	hasToken, err := s.writeToken(ctx, ws, OwnerResource, endpoint, in.Token, had && cur.HasToken && endpoint == cur.Endpoint)
	if err != nil {
		return OwnerView{}, err
	}
	row, err := s.Store.PutLogStreamSetting(ctx, store.LogStreamSetting{
		WorkspaceID: ws, ResourceID: OwnerResource, Setting: in.Preview, Endpoint: endpoint, HasToken: hasToken,
	})
	if err != nil {
		return OwnerView{}, err
	}
	s.RecordAllowedWrite(ctx, AuditVerbPutOwner, core.RelCanManage, ws, "", "")
	return OwnerView{OwnerID: ws, Endpoint: row.Endpoint, Preview: row.Setting, HasToken: row.HasToken}, nil
}

// PutOwner sets the workspace's default stream. Admin only. `preview` alone is
// required, as in Render's schema: an omitted endpoint keeps the stored one,
// and an empty one stores none, which streams nothing (Render's Terraform
// provider sends "" for an unset endpoint, and Render answers 200). An omitted
// token keeps the stored token unless the endpoint changed, which drops it: a
// token meant for one provider is never sent to another.
func (s *Service) PutOwner(ctx context.Context, ownerID string, in OwnerInput) (OwnerView, error) {
	ctx, ws, err := s.authorizeOwnerWrite(ctx, ownerID)
	if err != nil {
		return OwnerView{}, err
	}
	return s.putOwnerFetched(ctx, ws, in)
}

// writeToken stores a supplied token with the endpoint it is for, keeps the
// stored one when keep holds, none was supplied and it is for endpoint, and
// otherwise removes it. It reports whether a token is stored afterwards.
func (s *Service) writeToken(ctx context.Context, ws, resourceID, endpoint string, token *string, keep bool) (bool, error) {
	path := SecretPath(ws, resourceID)
	switch {
	case token != nil && *token != "":
		if err := s.Secret.Put(ctx, path, map[string]string{SecretKey: *token, secretEndpointKey: endpoint}); err != nil {
			return false, fmt.Errorf("store log stream token: %w", err)
		}
		return true, nil
	case keep && s.tokenIsFor(ctx, path, endpoint):
		return true, nil
	default:
		if err := s.Secret.Delete(ctx, path); err != nil {
			return false, fmt.Errorf("remove log stream token: %w", err)
		}
		return false, nil
	}
}

// tokenIsFor reports whether the token stored at path was saved for endpoint.
// One that cannot be read is taken to be: a save that changes no destination
// does not need OpenBao, and the forwarder checks the entry itself.
func (s *Service) tokenIsFor(ctx context.Context, path, endpoint string) bool {
	entry, err := s.Secret.Get(ctx, path)
	if err != nil {
		return true
	}
	token, ok := TokenFor(entry, endpoint)
	return ok && token != ""
}

// DeleteOwner removes the workspace's default stream and its token. Admin
// only, on the export class, as setting it is.
func (s *Service) DeleteOwner(ctx context.Context, ownerID string) error {
	return s.deleteOwner(ctx, ownerID, nil)
}

// deleteOwner is DeleteOwner refusing invalid, an argument the adapter
// judged, once the caller is authorized.
func (s *Service) deleteOwner(ctx context.Context, ownerID string, invalid error) error {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return err
	}
	ws, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbDeleteOwner, core.RelCanManage, ownerID)
	if err != nil {
		return err
	}
	if invalid != nil {
		return invalid
	}
	if !s.configured() {
		return unavailable()
	}
	return s.remove(ctx, ws, OwnerResource, "log stream")
}

func (s *Service) remove(ctx context.Context, ws, resourceID, what string) error {
	if err := s.Secret.Delete(ctx, SecretPath(ws, resourceID)); err != nil {
		return fmt.Errorf("remove log stream token: %w", err)
	}
	existed, err := s.Store.DeleteLogStreamSetting(ctx, ws, resourceID)
	if err != nil {
		return err
	}
	if !existed {
		return core.NotFound(what)
	}
	return nil
}

// resolveResource finds the workspace and canonical id of a service, cron job,
// Postgres, Postgres read replica or Key Value named by id, authorizing
// relation on it. A read replica (`<dpg- id>-ro-<key>`, core.ReadReplicaID)
// is authorized as its Postgres, which owns it, and keeps its own id, as
// Render's Terraform provider reads and writes each replica's override by
// the replica's id.
func (s *Service) resolveResource(ctx context.Context, verb, relation, id string) (ws, canonical string, err error) {
	id = strings.TrimSpace(id)
	switch {
	case strings.HasPrefix(id, "dpg-"):
		primary, replica, isReplica := core.SplitReadReplicaID(id)
		if !isReplica {
			primary = id
		}
		d, err := s.AuthorizeDatabaseAs(ctx, verb, relation, primary)
		if err != nil {
			return "", "", err
		}
		if !isReplica {
			return d.Labels[core.LabelTenant], d.Name, nil
		}
		if !core.HasReadReplica(d, replica) {
			return "", "", core.NotFound("read replica")
		}
		return d.Labels[core.LabelTenant], core.ReadReplicaID(d.Name, replica), nil
	case strings.HasPrefix(id, "red-"):
		kv, err := s.AuthorizeKeyValueAs(ctx, verb, relation, id)
		if err != nil {
			return "", "", err
		}
		return kv.Labels[core.LabelTenant], kv.Name, nil
	default:
		a, err := s.AuthorizeAppAs(ctx, verb, relation, id)
		if err != nil {
			return "", "", err
		}
		return a.Labels[core.LabelTenant], core.AppPublicID(a), nil
	}
}

// authorizeResourceWrite takes the export class, as the workspace's default
// stream does, resolves a resource the caller can see and then requires the
// workspace Admin role on its workspace.
func (s *Service) authorizeResourceWrite(ctx context.Context, verb, id string) (string, string, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return "", "", err
	}
	ws, canonical, err := s.resolveResource(ctx, verb, core.RelCanView, id)
	if err != nil {
		return "", "", err
	}
	if _, err := s.AuthorizeWorkspaceAs(ctx, verb, core.RelCanManage, ws); err != nil {
		return "", "", err
	}
	return ws, canonical, nil
}

// GetResource returns one resource's override.
func (s *Service) GetResource(ctx context.Context, resourceID string) (ResourceView, error) {
	ws, id, err := s.resolveResource(ctx, AuditVerbGetResource, core.RelCanView, resourceID)
	if err != nil {
		return ResourceView{}, err
	}
	if s.Store == nil {
		return ResourceView{}, unavailable()
	}
	row, ok, err := s.Store.GetLogStreamSetting(ctx, ws, id)
	if err != nil {
		return ResourceView{}, err
	}
	if !ok {
		return ResourceView{}, core.NotFound("log stream override")
	}
	return resourceView(row), nil
}

func resourceView(r store.LogStreamSetting) ResourceView {
	return ResourceView{OwnerID: r.WorkspaceID, ResourceID: r.ResourceID, Setting: r.Setting, Endpoint: r.Endpoint, HasToken: r.HasToken}
}

// authorizePutResource is PutResource's head for adapters that judge
// surface-required fields before calling it (the REST resource write's
// setting presence): it authorizes before the adapter judges anything, so an
// unauthorized caller reads the authz refusal, never the field's 400. The
// deferred audit keeps an allowed head silent (the fetched tail records the
// one row once the write lands) while a denial is written at once under
// logstreams.PutResource, so every path audits as PutResource does. The
// checks after authorization run in PutResource's own order.
func (s *Service) authorizePutResource(ctx context.Context, resourceID string) (context.Context, string, string, error) {
	ctx = core.WithDeferredAllowedWriteAudit(ctx)
	ws, id, err := s.authorizeResourceWrite(ctx, AuditVerbPutResource, resourceID)
	return ctx, ws, id, err
}

// putResourceFetched is PutResource for a caller the adapter already
// authorized (authorizePutResource): the checks after authorization,
// recording the one allowed-write row once the write lands, as PutResource's
// own authorization does for direct callers.
func (s *Service) putResourceFetched(ctx context.Context, ws, id string, in ResourceInput) (ResourceView, error) {
	if !s.configured() {
		return ResourceView{}, unavailable()
	}
	if err := checkSetting("setting", in.Setting); err != nil {
		return ResourceView{}, err
	}
	feature, endpoint := core.FeatureLogStreamDrop, ""
	if in.Setting == SettingDrop {
		if (in.Endpoint != nil && *in.Endpoint != "") || (in.Token != nil && *in.Token != "") {
			return ResourceView{}, fmt.Errorf("%w: endpoint and token cannot be present if setting is drop", core.ErrBadRequest)
		}
	} else {
		feature = core.FeatureLogStreamRedirect
		if in.Endpoint == nil || *in.Endpoint == "" {
			return ResourceView{}, fmt.Errorf("%w: endpoint must be present if setting is send", core.ErrBadRequest)
		}
		// The endpoint's syntax before the plan gate a valid redirect
		// meets, as the body rules above answer on every plan: a malformed
		// endpoint is a 400 the caller acts on, never masked by an upgrade
		// prompt. Resolution and the public-host refusal stay behind the
		// gate with the full check below, as metricsstream keeps its URL
		// check's lookup half there.
		if _, _, err := CheckEndpointForm(*in.Endpoint); err != nil {
			return ResourceView{}, err
		}
	}
	if err := s.RequirePlanFeature(ctx, ws, feature); err != nil {
		return ResourceView{}, err
	}
	cur, had, err := s.Store.GetLogStreamSetting(ctx, ws, id)
	if err != nil {
		return ResourceView{}, err
	}
	if in.Setting == SettingSend {
		if endpoint, err = CheckEndpoint(ctx, *in.Endpoint, s.Resolve); err != nil {
			return ResourceView{}, err
		}
	}
	ctx, cancel := SaveContext(ctx)
	defer cancel()
	hasToken, err := s.writeToken(ctx, ws, id, endpoint, in.Token, had && cur.HasToken && endpoint != "" && endpoint == cur.Endpoint)
	if err != nil {
		return ResourceView{}, err
	}
	row, err := s.Store.PutLogStreamSetting(ctx, store.LogStreamSetting{
		WorkspaceID: ws, ResourceID: id, Setting: in.Setting, Endpoint: endpoint, HasToken: hasToken,
	})
	if err != nil {
		return ResourceView{}, err
	}
	s.RecordAllowedWrite(ctx, AuditVerbPutResource, core.RelCanManage, ws, "", "")
	return resourceView(row), nil
}

// PutResource sets one resource's override. Admin only. `drop` needs Pro or
// higher and `send` Scale or higher, checked after authorization. Render's
// body rules: `send` needs an endpoint, `drop` allows none.
func (s *Service) PutResource(ctx context.Context, resourceID string, in ResourceInput) (ResourceView, error) {
	ctx, ws, id, err := s.authorizePutResource(ctx, resourceID)
	if err != nil {
		return ResourceView{}, err
	}
	return s.putResourceFetched(ctx, ws, id, in)
}

// DeleteResource removes one resource's override, so its logs follow the
// workspace default again. Admin only.
func (s *Service) DeleteResource(ctx context.Context, resourceID string) error {
	ws, id, err := s.authorizeResourceWrite(ctx, AuditVerbDeleteResource, resourceID)
	if err != nil {
		return err
	}
	if !s.configured() {
		return unavailable()
	}
	return s.remove(ctx, ws, id, "log stream override")
}

// authorizeResourcesList is the resource-list read's head for the adapter
// that judges the setting filter before listing (the REST resource list): it
// authorizes canView on every workspace the list will read before the adapter
// judges anything, so an unauthorized caller reads the authz refusal, never
// the filter's 400. The owners its ownerId pieces name are read as the
// fan-out reads them: those it cannot find are 404 `not found: owners <ids>`
// (core.OwnersNotFound, read live 2026-12-25, w6/421), and any other refusal
// fails the request. With no owners the fan-out skips what the caller cannot
// read, so there is nothing to refuse and the head only surfaces a fan-out
// failure. Reads record no allowed row, so the head needs no deferral and
// every path audits as ListResources does.
func (s *Service) authorizeResourcesList(ctx context.Context, pieces []string) error {
	_, named, err := core.FindOwners(ctx, core.OwnersNotFound, pieces, func(ctx context.Context, owner string) error {
		_, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbListResources, core.RelCanView, owner)
		return err
	})
	if err != nil || named {
		return err
	}
	members, err := s.Base.ListOwnerIDs(ctx, nil)
	if err != nil {
		return err
	}
	if len(members) == 0 {
		_, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbListResources, core.RelCanView, "")
		return err
	}
	return nil
}

// ListResources lists a workspace's overrides, by resource id, each naming
// its resource. ownerID "" means the caller's own workspace. An override of a
// resource that is gone is not listed: deletes remove it (OverrideRemover),
// and one written before they did, or whose removal failed, names nothing, as
// no row of Render's does.
func (s *Service) ListResources(ctx context.Context, ownerID string) ([]ResourceView, error) {
	ws, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbListResources, core.RelCanView, ownerID)
	if err != nil {
		return nil, err
	}
	if s.Store == nil {
		return nil, unavailable()
	}
	rows, err := s.Store.ListLogStreamSettings(ctx, ws)
	if err != nil {
		return nil, err
	}
	rows = slices.DeleteFunc(rows, func(r store.LogStreamSetting) bool { return r.ResourceID == OwnerResource })
	out := make([]ResourceView, 0, len(rows))
	if len(rows) == 0 {
		return out, nil
	}
	resources, err := s.workspaceResources(ctx, ws)
	if err != nil {
		return nil, err
	}
	for _, r := range rows {
		if res, ok := resources[r.ResourceID]; ok {
			v := resourceView(r)
			v.Resource = res
			out = append(out, v)
		}
	}
	return out, nil
}

// serverSubtypes is Render's SERVER subtype of each service type a log
// stream override names; a cron job is a CRON_JOB of its own.
var serverSubtypes = map[string]string{
	"": "web", appv1alpha1.TypeWebService: "web", appv1alpha1.TypePrivateService: "pserv",
	appv1alpha1.TypeBackgroundWorker: "worker", appv1alpha1.TypeStaticSite: "static",
}

// workspaceResources is every resource of ws an override can name, by its
// id: its services, its Postgres instances and their read replicas (a
// replica by its own name, as REST, GraphQL and MCP name it, ADR129 D8d),
// and its Key Values.
func (s *Service) workspaceResources(ctx context.Context, ws string) (map[string]Resource, error) {
	out := map[string]Resource{}
	var apps appv1alpha1.AppList
	if err := s.ListByTenant(ctx, &apps, ws); err != nil {
		return nil, err
	}
	services := core.ServiceApps(apps.Items)
	for i := range services {
		a := &services[i]
		r := Resource{ID: core.AppPublicID(a), Name: core.AppPublicName(a), Type: ResourceServer, Subtype: serverSubtypes[a.Spec.Type]}
		if a.Spec.Type == appv1alpha1.TypeCronJob {
			r.Type = ResourceCronJob
		}
		out[r.ID] = r
	}
	var dbs appv1alpha1.DatabaseList
	if err := s.ListByTenant(ctx, &dbs, ws); err != nil {
		return nil, err
	}
	for i := range dbs.Items {
		d := &dbs.Items[i]
		out[d.Name] = Resource{ID: d.Name, Name: cmp.Or(d.Spec.Name, d.Name), Type: ResourcePostgres}
		for _, r := range d.Spec.ReadReplicas {
			id := core.ReadReplicaID(d.Name, r.IDKey())
			out[id] = Resource{ID: id, Name: r.Name, Type: ResourcePostgres}
		}
	}
	var kvs appv1alpha1.KeyValueList
	if err := s.ListByTenant(ctx, &kvs, ws); err != nil {
		return nil, err
	}
	for i := range kvs.Items {
		kv := &kvs.Items[i]
		out[kv.Name] = Resource{ID: kv.Name, Name: cmp.Or(kv.Spec.Name, kv.Name), Type: ResourceRedis}
	}
	return out, nil
}

// Eligibility reports what the workspace's plan lets it override.
func (s *Service) Eligibility(ctx context.Context, ownerID string) (Eligibility, error) {
	ws, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbEligibility, core.RelCanView, ownerID)
	if err != nil {
		return Eligibility{}, err
	}
	plan, ok, err := s.WorkspacePlanOf(ctx, ws)
	if err != nil {
		return Eligibility{}, err
	}
	if !ok {
		return Eligibility{OwnerID: ws, CanDrop: true, CanRedirect: true}, nil
	}
	return Eligibility{
		OwnerID: ws, Plan: plan,
		CanDrop:     core.PlanAllows(plan, core.FeatureLogStreamDrop),
		CanRedirect: core.PlanAllows(plan, core.FeatureLogStreamRedirect),
	}, nil
}

// OverrideRemover deletes the overrides, tokens included, of resources that
// are gone: a deleted service's (apps.Service.LogStreamOverrides) and Key
// Value's (keyvalue.Service.LogStreamOverrides), a deleted Postgres's and its
// read replicas', and a replica its Postgres no longer has
// (postgres.Service.LogStreamOverrides). A replica's id is its name, so one
// added again under that name starts with no override, as a new replica does
// on Render. It is not a Service method: it is an internal operation without
// caller authorization, as WorkspacePurger is.
type OverrideRemover struct{ *Service }

// RemoveOverrides implements core.LogStreamOverrideRemover. An absent
// override is no error.
func (r *OverrideRemover) RemoveOverrides(ctx context.Context, workspaceID string, resourceIDs ...string) error {
	if r == nil || r.Service == nil || !r.configured() || workspaceID == "" {
		return nil
	}
	for _, id := range resourceIDs {
		if err := r.remove(ctx, workspaceID, id, "log stream override"); err != nil && !errors.Is(err, core.ErrNotFound) {
			return err
		}
	}
	return nil
}

// WorkspacePurger removes a workspace's tokens from OpenBao before its row is
// deleted; the database cascade removes the settings.
type WorkspacePurger struct{ *Service }

// PurgeWorkspace is an internal operation without caller authorization. It is
// idempotent: deleting an absent path succeeds.
func (p *WorkspacePurger) PurgeWorkspace(ctx context.Context, tenantID string) error {
	if p == nil || p.Service == nil || !p.configured() {
		return nil
	}
	rows, err := p.Store.ListLogStreamSettings(ctx, tenantID)
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := p.Secret.Delete(ctx, SecretPath(tenantID, r.ResourceID)); err != nil {
			return fmt.Errorf("delete log stream token: %w", err)
		}
	}
	return nil
}
