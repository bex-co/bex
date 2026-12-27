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

package apps

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// multiTenantWorkspace gives one identity membership in multiple workspaces
// with a configurable default workspace.
type multiTenantWorkspace struct {
	defaults    map[string]string
	memberships map[string][]string
}

func (m multiTenantWorkspace) Tenant(_ context.Context, id core.Identity) (string, bool) {
	tid, ok := m.defaults[id.Subject]
	return tid, ok
}

func (m multiTenantWorkspace) IsMember(_ context.Context, id core.Identity, tenantID string) (bool, error) {
	return slices.Contains(m.memberships[id.Subject], tenantID), nil
}

// postCreateMissClient wraps a fake controller-runtime client and hides newly
// created build source carriers from List/Get for the configured number of
// post-create reads, simulating Kubernetes informer cache lag (w33/018).
type postCreateMissClient struct {
	client.Client
	missesLeft map[string]int
}

func (c *postCreateMissClient) Create(ctx context.Context, obj client.Object, opts ...client.CreateOption) error {
	if err := c.Client.Create(ctx, obj, opts...); err != nil {
		return err
	}
	if a, ok := obj.(*appv1alpha1.App); ok && core.IsBuildSource(a) {
		if c.missesLeft == nil {
			c.missesLeft = map[string]int{}
		}
		c.missesLeft[a.Name] = 1
	}
	return nil
}

func (c *postCreateMissClient) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if err := c.Client.List(ctx, list, opts...); err != nil {
		return err
	}
	appsList, ok := list.(*appv1alpha1.AppList)
	if !ok || len(c.missesLeft) == 0 {
		return nil
	}
	kept := appsList.Items[:0]
	for i := range appsList.Items {
		item := appsList.Items[i]
		if n := c.missesLeft[item.Name]; n > 0 {
			c.missesLeft[item.Name] = n - 1
			continue
		}
		kept = append(kept, item)
	}
	appsList.Items = kept
	return nil
}

// raceBuildSourceStore wraps buildSourceStore so tests can inject a concurrent
// ErrBuildSourceNameTaken from SetAppDisplayName or a transient error from
// GetProject, and count SetAppSource calls.
type raceBuildSourceStore struct {
	*buildSourceStore
	renameErr      error
	projectErr     error
	setSourceCalls int
}

func (r *raceBuildSourceStore) SetAppDisplayName(ctx context.Context, id, name string) error {
	if r.renameErr != nil {
		return r.renameErr
	}
	return r.buildSourceStore.SetAppDisplayName(ctx, id, name)
}

func (r *raceBuildSourceStore) SetAppSource(ctx context.Context, id, repo, image, branch string, regCred *string) (bool, error) {
	r.setSourceCalls++
	return r.buildSourceStore.SetAppSource(ctx, id, repo, image, branch, regCred)
}

func (r *raceBuildSourceStore) GetProject(_ context.Context, _ string) (store.Project, error) {
	if r.projectErr != nil {
		return store.Project{}, r.projectErr
	}
	return store.Project{}, store.ErrNotFound
}

// m836AuditSink records every emitted AuditEvent in memory.
type m836AuditSink struct {
	events []core.AuditEvent
}

func (a *m836AuditSink) Record(_ context.Context, ev core.AuditEvent) error {
	a.events = append(a.events, ev)
	return nil
}

// m836MCPClient wires an in-memory MCP session over svc.RegisterMCP.
func m836MCPClient(t *testing.T, ctx context.Context, svc *Service) *mcp.ClientSession {
	t.Helper()
	srv := mcp.NewServer(&mcp.Implementation{Name: "m836-test", Version: "0"}, nil)
	svc.RegisterMCP(srv)
	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := srv.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	cli, err := mcp.NewClient(&mcp.Implementation{Name: "m836-test", Version: "0"}, nil).Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cli.Close() })
	return cli
}

// --- w36/m836 t001: CreateBuildSource hardening ---

func TestCreateBuildSourceEnforcesBillingMutation(t *testing.T) {
	t.Run("billing enforced rejects git and image creates across service, REST, GraphQL, and MCP", func(t *testing.T) {
		svc, st, ctx := newBuildSourceService(t)
		sink := &m836AuditSink{}
		svc.Audit = sink
		svc.Billing = &enforcingBillingGate{enforced: "tea-a"}

		// Git build source rejected before any carrier or env write.
		_, err := svc.CreateBuildSource(ctx, monorepoSource)
		var coded *core.CodedError
		if !errors.Is(err, core.ErrBillingEnforced) || !errors.As(err, &coded) || coded.Code != core.BillingErrorEnforced {
			t.Fatalf("git CreateBuildSource err = %v, want 409 BILLING_ENFORCED", err)
		}
		// Image build source rejected too.
		_, err = svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
			OwnerID: "tea-a", Name: "Img", Image: &BuildSourceImage{ImageURL: "nginx:1"},
		})
		if !errors.Is(err, core.ErrBillingEnforced) {
			t.Fatalf("image CreateBuildSource err = %v, want BILLING_ENFORCED", err)
		}

		// REST returns 409 BILLING_ENFORCED.
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/build-sources",
			strings.NewReader(`{"ownerId":"tea-a","name":"RestImg","image":{"imageUrl":"nginx:1"}}`)).WithContext(ctx)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), core.BillingErrorEnforced) {
			t.Fatalf("REST POST /v1/build-sources = %d %s, want 409 %s", rec.Code, rec.Body.String(), core.BillingErrorEnforced)
		}

		// GraphQL returns BILLING_ENFORCED.
		schema, err := graphql.NewSchema(graphql.SchemaConfig{
			Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
			Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
		})
		if err != nil {
			t.Fatal(err)
		}
		gqlRes := graphql.Do(graphql.Params{
			Schema:        schema,
			Context:       ctx,
			RequestString: `mutation { createBuildSource(ownerId:"tea-a", name:"GqlImg", image:{imageUrl:"nginx:1"}) { id } }`,
		})
		if !gqlRes.HasErrors() || !strings.Contains(gqlRes.Errors[0].Message, "billing") {
			t.Fatalf("GraphQL createBuildSource = %+v, want billing enforcement error", gqlRes.Errors)
		}

		// MCP returns error.
		cli := m836MCPClient(t, ctx, svc)
		mcpRes, err := cli.CallTool(context.Background(), &mcp.CallToolParams{
			Name:      "create_build_source",
			Arguments: map[string]any{"name": "McpImg", "image": map[string]any{"imageUrl": "nginx:1"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		if !mcpRes.IsError {
			t.Fatalf("MCP create_build_source = %+v, want IsError=true", mcpRes)
		}

		var apps appv1alpha1.AppList
		if err := svc.Client.List(ctx, &apps); err != nil {
			t.Fatal(err)
		}
		if len(apps.Items) != 0 || len(st.rows) != 0 {
			t.Fatalf("billing-enforced creates wrote %d CRs and %d rows, want 0", len(apps.Items), len(st.rows))
		}
		for _, ev := range sink.events {
			if ev.Verb == "apps.CreateBuildSource" && ev.Outcome == core.AuditAllowed {
				t.Fatalf("billing-enforced create recorded allowed audit event: %+v", ev)
			}
		}
	})

	t.Run("healthy workspace without payment method can still create build sources", func(t *testing.T) {
		svc, _, ctx := newBuildSourceService(t)
		svc.Billing = &enforcingBillingGate{enforced: "tea-other"}
		svc.Payment = erroringPaymentGate{}

		created, err := svc.CreateBuildSource(ctx, monorepoSource)
		if err != nil {
			t.Fatalf("healthy workspace CreateBuildSource = %v, want nil", err)
		}
		if created.Name != monorepoSource.Name {
			t.Fatalf("created = %+v, want name %q", created, monorepoSource.Name)
		}
	})
}

func TestCreateBuildSourceRejectsCrossWorkspaceServiceLinksWhenOwnerOmitted(t *testing.T) {
	svc, st, _ := newBuildSourceService(t)
	svc.Base.Workspace = multiTenantWorkspace{
		defaults:    map[string]string{"user-multi": "tea-a"},
		memberships: map[string][]string{"user-multi": {"tea-a", "tea-b"}},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-multi", Method: "oauth2"})

	if _, err := svc.Create(core.WithWorkspace(ctx, "tea-a"), CreateRequest{
		OwnerID: "tea-a", Name: "srv-a", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(core.WithWorkspace(ctx, "tea-b"), CreateRequest{
		OwnerID: "tea-b", Name: "srv-b", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
	}); err != nil {
		t.Fatal(err)
	}

	beforeRows := len(st.rows)
	// Omit OwnerID and pass [srv-a, srv-b]: must fail before creating any carrier
	// or mutating srv-a.
	_, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		Name:       "CrossWS",
		Image:      &BuildSourceImage{ImageURL: "nginx:2"},
		ServiceIDs: []string{"srv-a", "srv-b"},
	})
	if err == nil {
		t.Fatal("omitted ownerId with cross-workspace serviceIds succeeded, want error")
	}
	if len(st.rows) != beforeRows || len(st.linked) != 0 {
		t.Fatalf("cross-workspace create leaked rows (%d->%d) or links %v", beforeRows, len(st.rows), st.linked)
	}
	srvA := getTenantApp(t, svc.Client, "tea-a", "srv-a")
	if srvA.Spec.BuildSource != nil || srvA.Spec.Image != "nginx:1" {
		t.Fatalf("srv-a was mutated on rejected create: %+v", srvA.Spec)
	}

	// Single foreign serviceId also fails before creating any carrier.
	if _, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		Name:       "CrossWS2",
		Image:      &BuildSourceImage{ImageURL: "nginx:2"},
		ServiceIDs: []string{"srv-b"},
	}); err == nil {
		t.Fatal("single foreign serviceId with omitted ownerId succeeded, want error")
	}
	if len(st.rows) != beforeRows {
		t.Fatalf("single foreign serviceId leaked carrier row: %d->%d", beforeRows, len(st.rows))
	}

	// Same-workspace serviceId with omitted OwnerID succeeds.
	created, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		Name:       "SameWS",
		Image:      &BuildSourceImage{ImageURL: "nginx:2"},
		ServiceIDs: []string{"srv-a"},
	})
	if err != nil {
		t.Fatalf("same-workspace create with omitted ownerId: %v", err)
	}
	if created.OwnerID != "tea-a" {
		t.Fatalf("created.OwnerID = %q, want tea-a", created.OwnerID)
	}
}

// A service links only to a build source of its own workspace, even for a
// member of both: another workspace's build source is answered as a missing
// one, and the service is left as it was.
func TestLinkBuildSourceRefusesAnotherWorkspacesBuildSource(t *testing.T) {
	svc, _, _ := newBuildSourceService(t)
	svc.Base.Workspace = multiTenantWorkspace{
		defaults:    map[string]string{"user-multi": "tea-a"},
		memberships: map[string][]string{"user-multi": {"tea-a", "tea-b"}},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-multi", Method: "oauth2"})
	inA, inB := core.WithWorkspace(ctx, "tea-a"), core.WithWorkspace(ctx, "tea-b")

	srvA, err := svc.Create(inA, CreateRequest{OwnerID: "tea-a", Name: "srv-a", Type: appv1alpha1.TypeWebService, Image: "nginx:1"})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := svc.CreateBuildSource(inB, CreateBuildSourceRequest{
		OwnerID: "tea-b", Name: "OtherWS", Image: &BuildSourceImage{ImageURL: "nginx:2"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// With the workspace named, and with none (the member's default, tea-a).
	for name, linkCtx := range map[string]context.Context{"named": inA, "default": ctx} {
		_, missingErr := svc.LinkBuildSource(linkCtx, srvA.ID, "bds-missing", nil, false)
		_, foreignErr := svc.LinkBuildSource(linkCtx, srvA.ID, foreign.ID, nil, false)
		if !errors.Is(foreignErr, core.ErrBadRequest) || missingErr == nil || foreignErr.Error() != missingErr.Error() {
			t.Fatalf("%s workspace: foreign link = %v, want the missing id's %v", name, foreignErr, missingErr)
		}
	}
	if got := getTenantApp(t, svc.Client, "tea-a", "srv-a"); got.Spec.BuildSource != nil || got.Spec.Image != "nginx:1" {
		t.Fatalf("srv-a after a refused link = %+v", got.Spec)
	}
}

func TestCreateBuildSourceNeverReturns404OnPostCreateReadMiss(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	svc.Client = &postCreateMissClient{Client: svc.Client}

	// 1. Direct service call.
	created, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a",
		Name:    "DirectMiss",
		Git:     &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "go", Region: "frankfurt"},
	})
	if err != nil {
		t.Fatalf("direct CreateBuildSource with read miss: %v", err)
	}
	if !strings.HasPrefix(created.ID, "bds-") || created.Name != "DirectMiss" || created.Git == nil || created.Git.Region != "frankfurt" {
		t.Fatalf("created = %+v (git %+v)", created, created.Git)
	}

	// 2. REST POST /v1/build-sources returns 201 (never 404).
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/build-sources",
		strings.NewReader(`{"ownerId":"tea-a","name":"RestMiss","image":{"imageUrl":"nginx:1"}}`)).WithContext(ctx)
	mux.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("REST POST /v1/build-sources with read miss = %d %s, want 201", rec.Code, rec.Body.String())
	}
	var restView BuildSourceView
	if err := json.Unmarshal(rec.Body.Bytes(), &restView); err != nil {
		t.Fatal(err)
	}
	if restView.Name != "RestMiss" || restView.Image == nil || restView.Image.ImageURL != "nginx:1" {
		t.Fatalf("REST created view = %+v (image %+v)", restView, restView.Image)
	}

	// 3. GraphQL createBuildSource succeeds.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gqlRes := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `mutation { createBuildSource(ownerId:"tea-a", name:"GqlMiss", image:{imageUrl:"nginx:1"}) { id name image { imageUrl } } }`,
	})
	if gqlRes.HasErrors() {
		t.Fatalf("GraphQL createBuildSource with read miss: %v", gqlRes.Errors)
	}

	// 4. MCP create_build_source succeeds.
	cli := m836MCPClient(t, ctx, svc)
	mcpRes, err := cli.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "create_build_source",
		Arguments: map[string]any{"name": "McpMiss", "image": map[string]any{"imageUrl": "nginx:1"}},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP create_build_source with read miss = %+v err=%v", mcpRes, err)
	}
}

// --- w36/m836 t002: Multi-workspace tenancy, authz-first, atomicity, no-op/rename ---

func TestUpdateBuildSourceAuthorizesBeforeValidation(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)

	// Nonexistent build source with BOTH git and image must return 404 (never 400).
	_, err := svc.UpdateBuildSource(ctx, "bds-00000000000000000000", UpdateBuildSourceRequest{
		Git:   &BuildSourceGitPatch{RepoURL: strPtr("https://github.com/acme/mono")},
		Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("UpdateBuildSource(missing, git+image) = %v, want ErrNotFound", err)
	}

	// Unauthorized caller (Viewer lacking RelCanCreate) on an existing build
	// source with both git and image must return 403 (never 400).
	created, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	svc.Authz = buildSourceRoleAuthz{allowed: map[string]map[string]bool{
		"user:viewer": {core.RelCanView: true},
		"user:user-a": {core.RelCanView: true, core.RelCanCreate: true},
	}}
	svc.Base.Workspace = fakeWorkspace{"viewer": "tea-a", "user-a": "tea-a"}
	viewerCtx := core.WithIdentity(context.Background(), core.Identity{Subject: "viewer", Method: "oauth2"})

	_, err = svc.UpdateBuildSource(viewerCtx, created.ID, UpdateBuildSourceRequest{
		Git:   &BuildSourceGitPatch{RepoURL: strPtr("https://github.com/acme/mono")},
		Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("viewer UpdateBuildSource(git+image) = %v, want ErrForbidden", err)
	}
}

func TestUpdateAndDeleteBuildSourceNonDefaultWorkspaceAndAtomicity(t *testing.T) {
	svc, baseStore, _ := newBuildSourceService(t)
	raceStore := &raceBuildSourceStore{buildSourceStore: baseStore}
	svc.Store = raceStore
	sink := &m836AuditSink{}
	svc.Audit = sink
	svc.Base.Workspace = multiTenantWorkspace{
		defaults:    map[string]string{"user-multi": "tea-default"},
		memberships: map[string][]string{"user-multi": {"tea-default", "tea-other"}},
	}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-multi", Method: "oauth2"})

	// Create "Shared" in tea-default, and "Other1" + "Other2" in tea-other.
	if _, err := svc.CreateBuildSource(core.WithWorkspace(ctx, "tea-default"), CreateBuildSourceRequest{
		OwnerID: "tea-default", Name: "Shared", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	}); err != nil {
		t.Fatal(err)
	}
	other1, err := svc.CreateBuildSource(core.WithWorkspace(ctx, "tea-other"), CreateBuildSourceRequest{
		OwnerID: "tea-other", Name: "Other1", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	other2, err := svc.CreateBuildSource(core.WithWorkspace(ctx, "tea-other"), CreateBuildSourceRequest{
		OwnerID: "tea-other", Name: "Other2", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 1. Renaming Other1 in tea-other to "Shared" (taken ONLY in tea-default)
	//    without an explicit workspace on ctx must succeed.
	renamed, err := svc.UpdateBuildSource(ctx, other1.ID, UpdateBuildSourceRequest{Name: strPtr("Shared")})
	if err != nil {
		t.Fatalf("rename in non-default workspace to name taken only in default: %v", err)
	}
	if renamed.Name != "Shared" {
		t.Fatalf("renamed.Name = %q, want Shared", renamed.Name)
	}

	// 2. Rename-only must NOT stamp pending-source and must emit AuditVerbSetDisplayName.
	carrier1 := getTenantApp(t, svc.Client, "tea-other", other1.ID)
	if carrier1.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != "" {
		t.Fatalf("rename-only stamped pending-source annotation: %v", carrier1.Annotations)
	}
	lastEv := sink.events[len(sink.events)-1]
	if lastEv.Verb != core.AuditVerbSetDisplayName || lastEv.DisplayNameFrom != "Other1" || lastEv.DisplayNameTo != "Shared" {
		t.Fatalf("rename-only audit = %+v, want %s (Other1 -> Shared)", lastEv, core.AuditVerbSetDisplayName)
	}

	// 3. No-op same-name update performs zero writes and emits zero audit events.
	eventsBefore := len(sink.events)
	updatedAtBefore := carrier1.Annotations[resourcemeta.UpdatedAtAnnotation]
	if _, err := svc.UpdateBuildSource(ctx, other1.ID, UpdateBuildSourceRequest{Name: strPtr("Shared")}); err != nil {
		t.Fatalf("no-op same-name update: %v", err)
	}
	if len(sink.events) != eventsBefore {
		t.Fatalf("no-op same-name emitted audit events: %+v", sink.events[eventsBefore:])
	}
	if got := getTenantApp(t, svc.Client, "tea-other", other1.ID); got.Annotations[resourcemeta.UpdatedAtAnnotation] != updatedAtBefore ||
		got.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != "" {
		t.Fatalf("no-op same-name mutated carrier annotations: %v", got.Annotations)
	}

	// 4. Renaming Other2 in tea-other to "Shared" (taken in tea-other) while
	//    also changing image must fail cleanly before SetAppSource or markSourcePending.
	sourceCallsBefore := raceStore.setSourceCalls
	_, err = svc.UpdateBuildSource(ctx, other2.ID, UpdateBuildSourceRequest{
		Name:  strPtr("Shared"),
		Image: &BuildSourceImage{ImageURL: "busybox:1.36"},
	})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != BuildSourceNameTakenCode {
		t.Fatalf("duplicate rename in tea-other = %v, want %s", err, BuildSourceNameTakenCode)
	}
	if raceStore.setSourceCalls != sourceCallsBefore {
		t.Fatalf("SetAppSource was called on duplicate rename (%d->%d)", sourceCallsBefore, raceStore.setSourceCalls)
	}
	if got := getTenantApp(t, svc.Client, "tea-other", other2.ID); got.Spec.Image != "nginx:1" ||
		got.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != "" {
		t.Fatalf("duplicate rename mutated other2: image=%q ann=%v", got.Spec.Image, got.Annotations)
	}

	// 5. Concurrent race: SetAppDisplayName returns ErrBuildSourceNameTaken
	//    on a name+image patch -> SetAppSource and markSourcePending must NOT run.
	raceStore.renameErr = store.ErrBuildSourceNameTaken
	_, err = svc.UpdateBuildSource(ctx, other2.ID, UpdateBuildSourceRequest{
		Name:  strPtr("RacedName"),
		Image: &BuildSourceImage{ImageURL: "alpine:3.20"},
	})
	raceStore.renameErr = nil
	if !errors.As(err, &coded) || coded.Code != BuildSourceNameTakenCode {
		t.Fatalf("raced SetAppDisplayName err = %v, want %s", err, BuildSourceNameTakenCode)
	}
	if raceStore.setSourceCalls != sourceCallsBefore {
		t.Fatalf("SetAppSource ran before raced SetAppDisplayName (%d->%d)", sourceCallsBefore, raceStore.setSourceCalls)
	}
	if got := getTenantApp(t, svc.Client, "tea-other", other2.ID); got.Spec.Image != "nginx:1" ||
		got.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != "" {
		t.Fatalf("raced rename mutated other2: image=%q ann=%v", got.Spec.Image, got.Annotations)
	}

	// 6. DeleteBuildSource in non-default workspace reconciles EnsureNamespaces
	//    on a.Labels[core.LabelTenant] ("tea-other"), NOT s.Tenant(ctx) ("tea-default").
	var ensured []string
	svc.EnsureNamespaces = func(_ context.Context, tenantID string) error {
		ensured = append(ensured, tenantID)
		return nil
	}
	if err := svc.DeleteBuildSource(ctx, other2.ID); err != nil {
		t.Fatalf("DeleteBuildSource(other2): %v", err)
	}
	if !slices.Equal(ensured, []string{"tea-other"}) {
		t.Fatalf("DeleteBuildSource EnsureNamespaces calls = %v, want [tea-other]", ensured)
	}
}

// --- w36/m836 t003: Wire-contract parity bugs ---

func TestUpdateBuildSourceEmptyStringClearsAcrossAllSurfaces(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	credID := "rgc-123"
	svc.RegistryCreds = &fakePullSecrets{name: "pull-secret", ok: true}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	cli := m836MCPClient(t, ctx, svc)

	seed := func(name string) BuildSourceView {
		t.Helper()
		v, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
			OwnerID: "tea-a",
			Name:    name,
			Git: &BuildSourceGit{
				RepoURL:              "https://github.com/acme/mono",
				Branch:               "release",
				Runtime:              "docker",
				RootDir:              "sub",
				DockerfilePath:       "Dockerfile.custom",
				DockerContext:        "ctx",
				RegistryCredentialID: &credID,
			},
		})
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		return v
	}

	// 1. REST PATCH: omitted preserves; explicit "" clears (Docker paths read back defaults "./Dockerfile" and ".").
	restSrc := seed("RestClear")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/build-sources/"+restSrc.ID,
		strings.NewReader(`{"git":{"rootDir":"","dockerfilePath":"","dockerContext":"","buildCommand":"","branch":"","registryCredentialId":""}}`)).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST clear = %d %s", rec.Code, rec.Body.String())
	}
	var restGot BuildSourceView
	if err := json.Unmarshal(rec.Body.Bytes(), &restGot); err != nil {
		t.Fatal(err)
	}
	if restGot.Git.RootDir != "" || restGot.Git.DockerfilePath != "./Dockerfile" || restGot.Git.DockerContext != "." ||
		restGot.Git.BuildCommand != "" || restGot.Git.Branch != appv1alpha1.DefaultBranch ||
		(restGot.Git.RegistryCredentialID != nil && *restGot.Git.RegistryCredentialID != "") {
		t.Fatalf("REST after empty-string clear = %+v", restGot.Git)
	}
	if carrier := getTenantApp(t, svc.Client, "tea-a", restSrc.ID); carrier.Spec.DockerContext != "" || carrier.Spec.RootDir != "" ||
		carrier.Spec.DockerfilePath != "" || carrier.Spec.BuildCommand != "" {
		t.Fatalf("REST carrier spec after clear = %+v, want empty fields", carrier.Spec)
	}

	// 2. GraphQL updateBuildSource: omitted preserves, explicit "" clears.
	gqlSrc := seed("GqlClear")
	res := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: ctx,
		RequestString: `mutation { updateBuildSource(id:"` + gqlSrc.ID + `", git:{rootDir:"", dockerfilePath:"", dockerContext:""}) {
			git { rootDir dockerfilePath dockerContext buildCommand branch }
		} }`,
	})
	if res.HasErrors() {
		t.Fatalf("GraphQL clear errors: %v", res.Errors)
	}
	gqlGit := res.Data.(map[string]any)["updateBuildSource"].(map[string]any)["git"].(map[string]any)
	if gqlGit["rootDir"] != nil || gqlGit["dockerfilePath"] != "./Dockerfile" || gqlGit["dockerContext"] != "." ||
		gqlGit["branch"] != "release" {
		t.Fatalf("GraphQL after partial clear = %+v, want cleared rootDir, default Docker paths, and preserved branch", gqlGit)
	}

	// 3. MCP update_build_source: explicit "" clears, omitted preserves.
	mcpSrc := seed("McpClear")
	mcpRes, err := cli.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "update_build_source",
		Arguments: map[string]any{
			"buildSourceId": mcpSrc.ID,
			"git": map[string]any{
				"rootDir":        "",
				"dockerfilePath": "",
				"buildCommand":   "",
				"branch":         "",
			},
		},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP clear = %+v err=%v", mcpRes, err)
	}
	got, err := svc.GetBuildSource(ctx, mcpSrc.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Git.RootDir != "" || got.Git.DockerfilePath != "./Dockerfile" || got.Git.BuildCommand != "" ||
		got.Git.Branch != appv1alpha1.DefaultBranch || got.Git.DockerContext != "ctx" {
		t.Fatalf("MCP after clear = %+v, want cleared rootDir/buildCommand/branch, default dockerfilePath, and preserved dockerContext", got.Git)
	}
}

// w34-routine/616: a new image is its source's current build as soon as it is
// saved. The carrier's edit is a release of its own, with a build row that
// names the image, and carries the Secret the linked services pull it with.
// Every other edit is saved for a build that is triggered apart.
func TestUpdateBuildSourceReleasesANewImage(t *testing.T) {
	const first, second = "docker.io/acme/web:v1", "docker.io/acme/web:v2"
	image := func(url string, credential *string) UpdateBuildSourceRequest {
		return UpdateBuildSourceRequest{Image: &BuildSourceImage{ImageURL: url, RegistryCredentialID: credential}}
	}
	for name, tc := range map[string]struct {
		git, unbuilt bool
		edit         UpdateBuildSourceRequest
		released     bool
		current      string
		pullSecret   string
	}{
		"another tag":            {edit: image(second, nil), released: true, current: second},
		"a private image":        {edit: image(second, strPtr("rgc-1")), released: true, current: second, pullSecret: "pull-rgc-1"},
		"only the credential":    {edit: image("", strPtr("rgc-1")), current: first, pullSecret: "pull-rgc-1"},
		"before its first build": {unbuilt: true, edit: image(second, nil)},
		"a Git source's switch":  {git: true, edit: image(second, strPtr("rgc-1")), released: true, current: second, pullSecret: "pull-rgc-1"},
		"a switch to Git":        {edit: UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{RepoURL: strPtr("https://github.com/acme/mono"), Runtime: strPtr("docker")}}, current: first},
		"a Git source's branch":  {git: true, edit: UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{Branch: strPtr("next")}}, current: "zot/src@sha256:built"},
	} {
		t.Run(name, func(t *testing.T) {
			svc, st, ctx := newBuildSourceService(t)
			svc.RegistryCreds = &fakePullSecrets{name: tc.pullSecret, ok: tc.pullSecret != ""}
			create := CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Web", Image: &BuildSourceImage{ImageURL: first}}
			built := first
			if tc.git {
				create, built = monorepoSource, "zot/src@sha256:built"
			}
			created, err := svc.CreateBuildSource(ctx, create)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.unbuilt {
				a := getTenantApp(t, svc.Client, "tea-a", created.ID)
				a.Status.Image, a.Status.ActiveRevision, a.Status.ReleaseGeneration = built, "rev-1", 1
				if err := svc.Client.Update(ctx, a); err != nil {
					t.Fatal(err)
				}
			}
			before, rows := getTenantApp(t, svc.Client, "tea-a", created.ID), len(st.deployCalls)

			if _, err := svc.UpdateBuildSource(ctx, created.ID, tc.edit); err != nil {
				t.Fatal(err)
			}
			got := getTenantApp(t, svc.Client, "tea-a", created.ID)
			if current := core.CurrentBuild(got); current != tc.current {
				t.Errorf("current build = %q, want %q", current, tc.current)
			}
			if got.Spec.ExternalRegistryPullSecret != tc.pullSecret {
				t.Errorf("pull secret = %q, want %q", got.Spec.ExternalRegistryPullSecret, tc.pullSecret)
			}
			pending, _ := appv1alpha1.GenerationAnnotation(got, appv1alpha1.AnnotationPendingSourceGeneration)
			release, _ := appv1alpha1.GenerationAnnotation(got, appv1alpha1.AnnotationReleaseGeneration)
			if released := release >= pending && got.Spec.RestartedAt != before.Spec.RestartedAt; released != tc.released {
				t.Errorf("released = %v (release %d, pending save %d), want %v", released, release, pending, tc.released)
			}
			opened := st.deployCalls[rows:]
			if !tc.released {
				if len(opened) != 0 {
					t.Fatalf("a save recorded builds %+v", opened)
				}
				return
			}
			if len(opened) != 1 || opened[0].AppID != created.ID || opened[0].Image != tc.current || opened[0].Commit != "" || opened[0].Generation != release {
				t.Fatalf("recorded builds = %+v, want one of %s at release %d", opened, tc.current, release)
			}
		})
	}
}

// unwrittenPullSecrets accepts a credential and fails to write its Secret.
type unwrittenPullSecrets struct{ *fakePullSecrets }

func (unwrittenPullSecrets) MaterializePullSecret(context.Context, string, *appv1alpha1.App, string, *string) (string, bool, error) {
	return "", false, errors.New("the secret store is down")
}

// A new image whose credential cannot be written changes nothing: the services
// that deployed it could not pull it.
func TestUpdateBuildSourceImageRefusedWithoutItsPullSecret(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	created, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{OwnerID: "tea-a", Name: "Web", Image: &BuildSourceImage{ImageURL: "docker.io/acme/web:v1"}})
	if err != nil {
		t.Fatal(err)
	}
	before, rows := getTenantApp(t, svc.Client, "tea-a", created.ID), len(st.deployCalls)
	svc.RegistryCreds = unwrittenPullSecrets{&fakePullSecrets{}}
	if _, err := svc.UpdateBuildSource(ctx, created.ID, UpdateBuildSourceRequest{
		Name: strPtr("Renamed"), Image: &BuildSourceImage{ImageURL: "docker.io/acme/web:v2", RegistryCredentialID: strPtr("rgc-1")},
	}); err == nil {
		t.Fatal("the edit was saved without the Secret its image pulls with")
	}
	got := getTenantApp(t, svc.Client, "tea-a", created.ID)
	if !reflect.DeepEqual(got.Spec, before.Spec) || !reflect.DeepEqual(got.Annotations, before.Annotations) || len(st.deployCalls) != rows || st.rows[created.ID].DisplayName != "Web" {
		t.Fatalf("a refused edit wrote spec %+v, annotations %v, name %q", got.Spec, got.Annotations, st.rows[created.ID].DisplayName)
	}
}

// TestUpdateBuildSourceRegionSwitchesAndLinkedServiceCompatibility (w36/m836,
// w10/m1020): an image->git switch records the git.region it names, a pure
// git patch still refuses one (Render: "the cluster is pinned for an existing
// build"), a switch back to git that names no region keeps the prior one,
// and one that names another region records it: bex builds in one data
// center, and every carrier records a region from its create, so Render's
// "must match the prior build region" cannot tell a prior build's region from
// an image source's own. Linked services keep their links whatever region
// each names; the start-command rule still holds across runtime switches.
func TestUpdateBuildSourceRegionSwitchesAndLinkedServiceCompatibility(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)

	// 1. Image-created build source switched to git with explicit region persists it.
	img, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImgToGit", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	switched, err := svc.UpdateBuildSource(ctx, img.ID, UpdateBuildSourceRequest{
		Git: &BuildSourceGitPatch{
			RepoURL: strPtr("https://github.com/acme/mono"),
			Runtime: strPtr("docker"),
			Region:  strPtr("frankfurt"),
		},
	})
	if err != nil {
		t.Fatalf("image->git with frankfurt: %v", err)
	}
	if switched.Git == nil || switched.Git.Region != "frankfurt" {
		t.Fatalf("switched.Git = %+v, want region frankfurt", switched.Git)
	}

	// 2. Pure git patch rejects git.region.
	if _, err := svc.UpdateBuildSource(ctx, img.ID, UpdateBuildSourceRequest{
		Git: &BuildSourceGitPatch{Region: strPtr("oregon")},
	}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("pure git patch with region = %v, want bad request", err)
	}

	// 3. Switch git (frankfurt) -> image -> git: omitting region on the switch
	//    back keeps the prior build region frankfurt.
	if _, err := svc.UpdateBuildSource(ctx, img.ID, UpdateBuildSourceRequest{
		Image: &BuildSourceImage{ImageURL: "nginx:2"},
	}); err != nil {
		t.Fatalf("git->image: %v", err)
	}
	back, err := svc.UpdateBuildSource(ctx, img.ID, UpdateBuildSourceRequest{
		Git: &BuildSourceGitPatch{
			RepoURL: strPtr("https://github.com/acme/mono"),
			Runtime: strPtr("docker"),
		},
	})
	if err != nil || back.Git == nil || back.Git.Region != "frankfurt" {
		t.Fatalf("switch back without region = %+v err=%v, want frankfurt", back.Git, err)
	}
	// ... and a switch back that names another region records it.
	if _, err := svc.UpdateBuildSource(ctx, img.ID, UpdateBuildSourceRequest{
		Image: &BuildSourceImage{ImageURL: "nginx:3"},
	}); err != nil {
		t.Fatalf("git->image again: %v", err)
	}
	backOregon, err := svc.UpdateBuildSource(ctx, img.ID, UpdateBuildSourceRequest{
		Git: &BuildSourceGitPatch{
			RepoURL: strPtr("https://github.com/acme/mono"),
			Runtime: strPtr("docker"),
			Region:  strPtr("oregon"),
		},
	})
	if err != nil || backOregon.Git == nil || backOregon.Git.Region != "oregon" {
		t.Fatalf("switch back naming oregon = %+v err=%v, want oregon", backOregon.Git, err)
	}

	// 4. A first-time image->git switch keeps the region the image source
	//    recorded at its create when it names none, and records any region it
	//    names.
	imgDefault, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImgDefaultRegion", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	defSwitched, err := svc.UpdateBuildSource(ctx, imgDefault.ID, UpdateBuildSourceRequest{
		Git: &BuildSourceGitPatch{RepoURL: strPtr("https://github.com/acme/mono"), Runtime: strPtr("docker")},
	})
	if err != nil || defSwitched.Git == nil || defSwitched.Git.Region != resourcemeta.ResourceRegion(getTenantApp(t, svc.Client, "tea-a", imgDefault.ID)) {
		t.Fatalf("first-time image->git default region = %+v err=%v, want the region the source recorded", defSwitched.Git, err)
	}
	for _, region := range []string{"oregon", "singapore"} {
		imgNamed, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
			OwnerID: "tea-a", Name: "ImgNamedRegion-" + region, Image: &BuildSourceImage{ImageURL: "nginx:1"},
		})
		if err != nil {
			t.Fatal(err)
		}
		named, err := svc.UpdateBuildSource(ctx, imgNamed.ID, UpdateBuildSourceRequest{
			Git: &BuildSourceGitPatch{RepoURL: strPtr("https://github.com/acme/mono"), Runtime: strPtr("docker"), Region: strPtr(region)},
		})
		if err != nil || named.Git == nil || named.Git.Region != region {
			t.Fatalf("first-time image->git naming %s = %+v err=%v, want %s", region, named.Git, err, region)
		}
	}

	// 5. Image->git with a linked service in oregon and git.region=frankfurt
	//    switches, and the service stays linked in oregon.
	linkedImg, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "LinkedImg", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "oregon-svc", Type: appv1alpha1.TypeWebService, Region: "oregon", BuildSourceID: linkedImg.ID,
	}); err != nil {
		t.Fatal(err)
	}
	switchedLinked, err := svc.UpdateBuildSource(ctx, linkedImg.ID, UpdateBuildSourceRequest{
		Git: &BuildSourceGitPatch{
			RepoURL: strPtr("https://github.com/acme/mono"),
			Runtime: strPtr("docker"),
			Region:  strPtr("frankfurt"),
		},
	})
	if err != nil || switchedLinked.Git == nil || switchedLinked.Git.Region != "frankfurt" {
		t.Fatalf("image->git in frankfurt with an oregon service linked = %+v err=%v, want frankfurt", switchedLinked.Git, err)
	}
	oregonSvc := getTenantApp(t, svc.Client, "tea-a", "oregon-svc")
	if carrier := getTenantApp(t, svc.Client, "tea-a", linkedImg.ID); oregonSvc.Spec.BuildSource == nil || oregonSvc.Spec.BuildSource.Name != carrier.Name ||
		resourcemeta.ResourceRegion(oregonSvc) != "oregon" {
		t.Fatalf("oregon-svc after the switch = %+v in %q, want linked to %s in oregon", oregonSvc.Spec.BuildSource, resourcemeta.ResourceRegion(oregonSvc), linkedImg.ID)
	}
	// Back to an image, so the runtime switches below start from one.
	if _, err := svc.UpdateBuildSource(ctx, linkedImg.ID, UpdateBuildSourceRequest{
		Image: &BuildSourceImage{ImageURL: "nginx:1"},
	}); err != nil {
		t.Fatalf("git->image of the linked source: %v", err)
	}

	// 6. Image/Docker -> native switch with linked service lacking startCommand fails.
	var coded *core.CodedError
	_, err = svc.UpdateBuildSource(ctx, linkedImg.ID, UpdateBuildSourceRequest{
		Git: &BuildSourceGitPatch{
			RepoURL:      strPtr("https://github.com/acme/mono"),
			Runtime:      strPtr("node"),
			BuildCommand: strPtr("npm ci"),
			Region:       strPtr("oregon"),
		},
	})
	if !errors.As(err, &coded) || coded.Code != "BUILD_SOURCE_COMMAND_INCOMPATIBLE" {
		t.Fatalf("image->native with commandless linked service = %v, want BUILD_SOURCE_COMMAND_INCOMPATIBLE", err)
	}

	// 7. Native -> Docker/image switch with linked service having startCommand fails.
	nativeSrc, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "native-svc", Type: appv1alpha1.TypeWebService,
		BuildSourceID: nativeSrc.ID, StartCommand: "node index.js",
	}); err != nil {
		t.Fatal(err)
	}
	_, err = svc.UpdateBuildSource(ctx, nativeSrc.ID, UpdateBuildSourceRequest{
		Git: &BuildSourceGitPatch{Runtime: strPtr("docker")},
	})
	if !errors.As(err, &coded) || coded.Code != "BUILD_SOURCE_COMMAND_INCOMPATIBLE" {
		t.Fatalf("native->docker with startCommand linked service = %v, want BUILD_SOURCE_COMMAND_INCOMPATIBLE", err)
	}
}

func TestLinkBuildSourceDryRunPreviewsLinkedServiceAcrossSurfaces(t *testing.T) {
	svc, st, ctx := newBuildSourceService(t)
	sink := &m836AuditSink{}
	svc.Audit = sink

	imgSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImgDry", Image: &BuildSourceImage{ImageURL: "nginx:2"},
	})
	if err != nil {
		t.Fatal(err)
	}
	web, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
	})
	if err != nil {
		t.Fatal(err)
	}
	eventsBefore := len(sink.events)

	// 1. Direct LinkBuildSource dryRun returns previewed BuildSourceID.
	preview, err := svc.LinkBuildSource(ctx, web.Name, imgSrc.ID, nil, true)
	if err != nil {
		t.Fatalf("LinkBuildSource dryRun: %v", err)
	}
	if preview.BuildSourceID != imgSrc.ID || preview.SourceImage != "" || preview.Repo != "" {
		t.Fatalf("preview = %+v, want buildSourceId=%s and cleared image/repo", preview, imgSrc.ID)
	}

	// 2. REST PATCH /v1/services/{id}?dryRun=true returns previewed buildSourceId.
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/"+web.Name+"?dryRun=true",
		strings.NewReader(`{"buildSourceId":"`+imgSrc.ID+`"}`)).WithContext(ctx))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST dryRun link = %d %s", rec.Code, rec.Body.String())
	}
	var restBody map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &restBody); err != nil {
		t.Fatal(err)
	}
	if restBody["buildSourceId"] != imgSrc.ID {
		t.Fatalf("REST dryRun link body = %+v, want buildSourceId=%s", restBody, imgSrc.ID)
	}

	// 3. MCP link_service_to_build_source(dryRun: true) returns previewed buildSourceId.
	cli := m836MCPClient(t, ctx, svc)
	mcpRes, err := cli.CallTool(context.Background(), &mcp.CallToolParams{
		Name:      "link_service_to_build_source",
		Arguments: map[string]any{"serviceId": web.Name, "buildSourceId": imgSrc.ID, "dryRun": true},
	})
	if err != nil || mcpRes.IsError {
		t.Fatalf("MCP dryRun link = %+v err=%v", mcpRes, err)
	}
	raw, _ := json.Marshal(mcpRes.StructuredContent)
	if !strings.Contains(string(raw), imgSrc.ID) {
		t.Fatalf("MCP dryRun link structuredContent = %s, want %s", raw, imgSrc.ID)
	}

	// Nothing persisted, linked, or audited.
	got := getTenantApp(t, svc.Client, "tea-a", "web")
	if got.Spec.BuildSource != nil || got.Spec.Image != "nginx:1" {
		t.Fatalf("dryRun mutated CR: %+v", got.Spec)
	}
	if len(st.linked) != 0 || len(sink.events) != eventsBefore {
		t.Fatalf("dryRun wrote links=%v or audit=%v", st.linked, sink.events[eventsBefore:])
	}
}

func TestSetRuntimeRejectsEmptyAndLinkedServicesAndSkipsNoOpRestart(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	sink := &m836AuditSink{}
	svc.Audit = sink

	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "img-svc", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "docker-svc", Type: appv1alpha1.TypeWebService,
		Repo: "https://github.com/acme/repo", Runtime: "docker",
	}); err != nil {
		t.Fatal(err)
	}
	imgSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ImgRuntime", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "linked-svc", Type: appv1alpha1.TypeWebService, BuildSourceID: imgSrc.ID,
	}); err != nil {
		t.Fatal(err)
	}

	// 1. Empty / whitespace runtime rejected on image and repo services.
	for _, svcName := range []string{"img-svc", "docker-svc"} {
		for _, rt := range []string{"", "   "} {
			if _, err := svc.SetRuntime(ctx, svcName, rt, nil, nil); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("SetRuntime(%s, %q) = %v, want ErrBadRequest", svcName, rt, err)
			}
		}
	}

	// 2. Build-source-linked service refuses runtime changes ("docker", "").
	for _, rt := range []string{"docker", ""} {
		if _, err := svc.SetRuntime(ctx, "linked-svc", rt, nil, nil); !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("SetRuntime(linked-svc, %q) = %v, want ErrBadRequest", rt, err)
		}
	}

	// 3. No-op same-runtime write on docker-svc skips RestartedAt and audit.
	beforeApp := getTenantApp(t, svc.Client, "tea-a", "docker-svc")
	eventsBefore := len(sink.events)
	if _, err := svc.SetRuntime(ctx, "docker-svc", "docker", nil, nil); err != nil {
		t.Fatalf("no-op SetRuntime(docker-svc, docker): %v", err)
	}
	afterApp := getTenantApp(t, svc.Client, "tea-a", "docker-svc")
	if afterApp.Spec.RestartedAt != beforeApp.Spec.RestartedAt {
		t.Fatalf("no-op SetRuntime bumped RestartedAt %q -> %q", beforeApp.Spec.RestartedAt, afterApp.Spec.RestartedAt)
	}
	if len(sink.events) != eventsBefore {
		t.Fatalf("no-op SetRuntime emitted audit events: %+v", sink.events[eventsBefore:])
	}
}

func TestTenantNamesExcludesBuildSourceCarriers(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	if _, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "web", Image: &BuildSourceImage{ImageURL: "nginx:1"},
	}); err != nil {
		t.Fatal(err)
	}

	avail, err := svc.NameAvailable(ctx, "web")
	if err != nil {
		t.Fatalf("NameAvailable: %v", err)
	}
	if !avail.Available || avail.Suggestion != "" {
		t.Fatalf("NameAvailable(web) with build source named web = %+v, want Available=true", avail)
	}

	// Create a service named "web", rename it to "web-old", then create a
	// second service named "web" while the build source named "web" still exists.
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.SetDisplayName(ctx, "web", "web-old"); err != nil {
		t.Fatal(err)
	}
	avail, err = svc.NameAvailable(ctx, "web")
	if err != nil || !avail.Available {
		t.Fatalf("NameAvailable(web) after rename = %+v err=%v, want Available=true", avail, err)
	}
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1", DryRun: true,
	}); err != nil {
		t.Fatalf("Create(web, dryRun) after rename with build source named web: %v", err)
	}
}

// --- w36/m836 t004: Validation, authz-first listing, no raw ID echo ---

func TestBuildSourceNamesEnforceTrimmedLabel(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	created, err := svc.CreateBuildSource(ctx, monorepoSource)
	if err != nil {
		t.Fatal(err)
	}
	longName := strings.Repeat("a", core.MaxLabelLength+1)
	for _, tc := range []struct {
		name string
		code string
	}{
		{"bad\nname", "DISPLAY_NAME_CONTROL_CHARACTER"},
		{"bad\rname", "DISPLAY_NAME_CONTROL_CHARACTER"},
		{"bad\x1bname", "DISPLAY_NAME_CONTROL_CHARACTER"},
		{"bad\u2028name", "DISPLAY_NAME_CONTROL_CHARACTER"},
		{longName, "DISPLAY_NAME_TOO_LONG"},
	} {
		req := monorepoSource
		req.Name = tc.name
		_, err := svc.CreateBuildSource(ctx, req)
		var coded *core.CodedError
		if !errors.As(err, &coded) || coded.Code != tc.code {
			t.Errorf("CreateBuildSource(%q) err = %v, want %s", tc.name, err, tc.code)
		}
		_, err = svc.UpdateBuildSource(ctx, created.ID, UpdateBuildSourceRequest{Name: strPtr(tc.name)})
		if !errors.As(err, &coded) || coded.Code != tc.code {
			t.Errorf("UpdateBuildSource(%q) err = %v, want %s", tc.name, err, tc.code)
		}
	}
}

func TestListBuildSourcesAuthorizesBeforeFilterValidationAndListsNoneInAnInvertedRange(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query: graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	cli := m836MCPClient(t, ctx, svc)

	// 1. Foreign ownerId with malformed timestamp / inverted range / invalid limit
	//    must return 403 (never 400) across GraphQL and MCP, whose ownerId
	//    names the one workspace they read. REST's is Render's list filter,
	//    which lists no row of an owner it cannot find, a workspace the
	//    caller is not in as one that exists nowhere, and judges the filter
	//    as it does without one (w6/421).
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/v1/build-sources?ownerId=tea-foreign&createdAfter=not-a-date", nil).WithContext(ctx))
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("REST foreign ownerId + bad date = %d %s, want 400", rec.Code, rec.Body.String())
	}
	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/build-sources?ownerId=tea-foreign", nil).WithContext(ctx))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Fatalf("REST foreign ownerId = %d %s, want 200 []", rec.Code, rec.Body.String())
	}

	gqlRes := graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `query { buildSources(ownerId:"tea-foreign", createdAfter:"not-a-date", limit:-1) { id } }`,
	})
	if !gqlRes.HasErrors() || !strings.Contains(strings.ToLower(gqlRes.Errors[0].Message), "forbidden") {
		t.Fatalf("GraphQL foreign ownerId + bad filter = %+v, want forbidden", gqlRes.Errors)
	}

	mcpRes, err := cli.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_build_sources",
		Arguments: map[string]any{
			"ownerId":      "tea-foreign",
			"createdAfter": "not-a-date",
			"limit":        -1,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !mcpRes.IsError || !strings.Contains(strings.ToLower(mcpText(t, mcpRes)), "forbidden") {
		t.Fatalf("MCP foreign ownerId + bad filter = %+v, want forbidden", mcpRes)
	}

	// 2. An authorized inverted window lists none across REST, GraphQL, MCP and
	// direct calls, as Render's list does (w6/m1173), and equal bounds too.
	if _, err := svc.CreateBuildSource(ctx, monorepoSource); err != nil {
		t.Fatal(err)
	}
	if all, err := svc.ListBuildSources(ctx, "tea-a", BuildSourceFilter{}); err != nil || len(all) == 0 {
		t.Fatalf("the workspace's build sources = %v, %v, want some", all, err)
	}
	later := time.Date(2126, 12, 7, 12, 0, 0, 0, time.UTC)
	earlier := time.Date(2000, 12, 7, 10, 0, 0, 0, time.UTC)
	for name, f := range map[string]BuildSourceFilter{
		"inverted created": {CreatedAfter: later, CreatedBefore: earlier},
		"inverted updated": {UpdatedAfter: later, UpdatedBefore: earlier},
		"equal created":    {CreatedAfter: earlier, CreatedBefore: earlier},
	} {
		if got, err := svc.ListBuildSources(ctx, "tea-a", f); err != nil || len(got) != 0 {
			t.Errorf("direct %s = %v, %v, want none", name, got, err)
		}
	}
	if got, err := svc.ListBuildSources(ctx, "tea-a", BuildSourceFilter{CreatedAfter: earlier, CreatedBefore: later}); err != nil || len(got) == 0 {
		t.Errorf("a window around them = %v, %v, want some", got, err)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet,
		"/v1/build-sources?ownerId=tea-a&createdAfter=2126-12-07T12:00:00Z&createdBefore=2000-12-07T10:00:00Z", nil).WithContext(ctx))
	if rec.Code != http.StatusOK || strings.TrimSpace(rec.Body.String()) != "[]" {
		t.Errorf("REST inverted created range = %d %s, want 200 []", rec.Code, rec.Body.String())
	}

	gqlRes = graphql.Do(graphql.Params{
		Schema:        schema,
		Context:       ctx,
		RequestString: `query { buildSources(ownerId:"tea-a", updatedAfter:"2126-12-07T12:00:00Z", updatedBefore:"2000-12-07T10:00:00Z") { id } }`,
	})
	if rows, _ := gqlRes.Data.(map[string]any)["buildSources"].([]any); gqlRes.HasErrors() || len(rows) != 0 {
		t.Errorf("GraphQL inverted updated range = %+v %v, want none", gqlRes.Data, gqlRes.Errors)
	}

	mcpRes, err = cli.CallTool(context.Background(), &mcp.CallToolParams{
		Name: "list_build_sources",
		Arguments: map[string]any{
			"ownerId":       "tea-a",
			"createdAfter":  "2126-12-07T12:00:00Z",
			"createdBefore": "2000-12-07T10:00:00Z",
		},
	})
	if err != nil || mcpRes.IsError || strings.Contains(mcpText(t, mcpRes), "bds-") {
		t.Errorf("MCP inverted created range = %+v err=%v, want none", mcpRes, err)
	}
}

func TestBuildSourceValidatorsNeverEchoUntrustedIDs(t *testing.T) {
	svc, baseStore, ctx := newBuildSourceService(t)
	raceStore := &raceBuildSourceStore{buildSourceStore: baseStore}
	svc.Store = raceStore
	svc.EnvGroups = newFakeEnvGroups("shared")

	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
	}); err != nil {
		t.Fatal(err)
	}

	// 1. buildSourceLink never echoes untrusted buildSourceId.
	if _, err := svc.LinkBuildSource(ctx, "web", "SECRET_BDS_CANARY", nil, false); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), "SECRET_") {
		t.Fatalf("LinkBuildSource(untrusted) = %v, want value-free ErrBadRequest", err)
	}

	// 2. checkBuildSourceProject never echoes untrusted projectId.
	if _, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ProjTest", ProjectID: "SECRET_PRJ_CANARY",
		Image: &BuildSourceImage{ImageURL: "nginx:1"},
	}); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), "SECRET_") {
		t.Fatalf("CreateBuildSource(untrusted projectId) = %v, want value-free ErrBadRequest", err)
	}

	// 3. checkBuildSourceProject propagates non-ErrNotFound store errors instead of 400.
	raceStore.projectErr = errors.New("db connection reset")
	if _, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "ProjErr", ProjectID: "prj-123",
		Image: &BuildSourceImage{ImageURL: "nginx:1"},
	}); err == nil || errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("CreateBuildSource(GetProject db error) = %v, want non-400 store error", err)
	}
	raceStore.projectErr = nil

	// 4. buildSourceCreateGroups never echoes untrusted envGroupIds.
	req := monorepoSource
	req.Name = "GroupTest"
	req.EnvGroupIDs = []string{"SECRET_EVG_CANARY"}
	if _, err := svc.CreateBuildSource(ctx, req); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), "SECRET_") {
		t.Fatalf("CreateBuildSource(untrusted envGroupIds) = %v, want value-free ErrBadRequest", err)
	}

	// 5. Unknown or duplicate serviceIds never echo untrusted values.
	req = monorepoSource
	req.Name = "UnknownSrvTest"
	req.ServiceIDs = []string{"SECRET_SRV_CANARY"}
	if _, err := svc.CreateBuildSource(ctx, req); err == nil || strings.Contains(err.Error(), "SECRET_") {
		t.Fatalf("CreateBuildSource(unknown serviceIds) = %v, want value-free error", err)
	}
	if _, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "DupSrvTest",
		Image:      &BuildSourceImage{ImageURL: "nginx:1"},
		ServiceIDs: []string{"web", "web"},
	}); !errors.Is(err, core.ErrBadRequest) || strings.Contains(err.Error(), "web") {
		t.Fatalf("CreateBuildSource(duplicate serviceIds) = %v, want value-free ErrBadRequest", err)
	}
}

func TestRESTPatchEmptyBuildSourceIDEnforcesKeyGrantsFirst(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	if _, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "web", Type: appv1alpha1.TypeWebService, Image: "nginx:1",
	}); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	// Read-only key lacking services.manage / buildsources.manage gets 403 on {"buildSourceId":""}.
	svc.KeyGrants = m836KeyGrants(core.KeyGrantFromEntries([]string{"services:read"}))
	roCtx := core.WithIdentity(context.Background(), core.Identity{
		Subject:  "user-a",
		ClientID: "key-ro",
		Method:   core.MethodOAuth2,
	})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/web?dryRun=true",
		strings.NewReader(`{"buildSourceId":""}`)).WithContext(roCtx))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("read-only key PATCH {buildSourceId:\"\"} = %d %s, want 403", rec.Code, rec.Body.String())
	}
}

type m836KeyGrants core.KeyGrant

func (g m836KeyGrants) APIKeyGrant(_ context.Context, _ string) (core.KeyGrant, error) {
	return core.KeyGrant(g), nil
}

func mcpText(t *testing.T, res *mcp.CallToolResult) string {
	t.Helper()
	var parts []string
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			parts = append(parts, tc.Text)
		}
	}
	return strings.Join(parts, "\n")
}
