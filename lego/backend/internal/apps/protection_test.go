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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// protection_test.go exercises the protected-environment rule (protection.go).
// It is Render's (w8/187, render.com/docs/projects): in a protectedStatus=protected
// Environment only a workspace Admin may delete, suspend or resume a service or
// toggle its maintenance mode; everything else — deploys, rollbacks, settings — is
// open to anyone who may do it elsewhere, and no verb asks for a typed phrase.
// (Before w8/187 w6/m19, w4/m126 and w4/m127 gated a wider set behind
// ProtectedConfirmation phrases for every caller.)

// denyWorkspaceManage allows every relation except the admin can_manage on a
// workspace — a Developer in the role ladder. Other objects' can_manage checks
// (the ordinary per-verb authorization) are untouched.
type denyWorkspaceManage struct{}

func (denyWorkspaceManage) Check(_ context.Context, _, relation, object string) (bool, error) {
	return !(relation == core.RelCanManage && strings.HasPrefix(object, "workspace:")), nil
}

// allowAllRelations is an admin caller.
type allowAllRelations struct{}

func (allowAllRelations) Check(context.Context, string, string, string) (bool, error) {
	return true, nil
}

// asNonAdmin makes svc's caller a non-admin; asAdmin an admin (the identity both
// need is ctxAs).
func asNonAdmin(svc *Service) { svc.Authz = denyWorkspaceManage{} }
func asAdmin(svc *Service)    { svc.Authz = allowAllRelations{} }

// inProtectedEnvironment labels a a member of env-production, the environment
// whose id a refusal names; the recording store answers its protection.
func inProtectedEnvironment(a *appv1alpha1.App) *appv1alpha1.App {
	a.Labels[core.LabelEnvironment] = "env-production"
	return a
}

// adminOnlyRefusal reports err as the coded refusal a protected environment
// gives a non-Admin, as a datastore's is (w4/728): 403,
// PROTECTED_ENVIRONMENT_ADMIN_REQUIRED, and the environment's id in params.
func adminOnlyRefusal(err error) bool {
	var coded *core.CodedError
	return errors.As(err, &coded) && coded.Code == core.ProtectedPlacementCode &&
		errors.Is(err, core.ErrForbidden) && coded.Params["environmentId"] == "env-production"
}

func TestDelete_NonAdminBlockedWhenProtected(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	svc, cl := newService(rec, inProtectedEnvironment(managedApp("web", "srv-1")))
	asNonAdmin(svc)

	if err := svc.Delete(ctxAs("user-a"), "web"); !adminOnlyRefusal(err) {
		t.Fatalf("Delete on a protected member by a non-admin: got %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	// The App must survive a blocked delete.
	getApp(t, cl, "web")
}

func TestDelete_AdminSucceedsWithNoPhrase(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	svc, cl := newService(rec, managedApp("web", "srv-1"))
	asAdmin(svc)

	if err := svc.Delete(ctxAs("user-a"), "web"); err != nil {
		t.Fatalf("Delete by an admin: %v", err)
	}
	var got appv1alpha1.AppList
	if err := cl.List(ctxAs("user-a"), &got); err != nil {
		t.Fatalf("list: %v", err)
	}
	if len(got.Items) != 0 {
		t.Fatalf("App should be deleted, got %d remaining", len(got.Items))
	}
}

// A typed phrase no longer clears anything for a non-admin.
func TestDelete_ConfirmPhraseDoesNotSubstituteForTheAdminRole(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	svc, _ := newService(rec, inProtectedEnvironment(managedApp("web", "srv-1")))
	asNonAdmin(svc)

	ctx := core.WithConfirm(ctxAs("user-a"), "sudo delete service web")
	if err := svc.Delete(ctx, "web"); !adminOnlyRefusal(err) {
		t.Fatalf("Delete with the old phrase by a non-admin: got %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
}

func TestDelete_UnprotectedNeedsNoAdmin(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "unprotected"}}
	svc, _ := newService(rec, managedApp("web", "srv-1"))
	asNonAdmin(svc)

	if err := svc.Delete(ctxAs("user-a"), "web"); err != nil {
		t.Fatalf("Delete on an unprotected member: %v", err)
	}
}

func TestDelete_RetryRemovesCRAfterSourceRowIsGone(t *testing.T) {
	rec := &recordingStore{err: store.ErrNotFound}
	svc, cl := newService(rec, managedApp("web", "srv-1"))

	if err := svc.Delete(ctxAs("user-a"), "web"); err != nil {
		t.Fatalf("Delete after row-first interruption: %v", err)
	}
	gone(t, cl, "web")
}

func TestSuspendAndResume_NonAdminBlockedWhenProtected(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	running := inProtectedEnvironment(managedApp("web", "srv-1"))
	stopped := inProtectedEnvironment(managedApp("idle", "srv-1"))
	stopped.Spec.Suspended = true
	svc, cl := newService(rec, running, stopped)
	asNonAdmin(svc)

	if _, err := svc.Suspend(ctxAs("user-a"), "web"); !adminOnlyRefusal(err) {
		t.Fatalf("Suspend on a protected member by a non-admin: got %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	if getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("a blocked suspend must not patch the CR")
	}
	if _, err := svc.Resume(ctxAs("user-a"), "idle"); !adminOnlyRefusal(err) {
		t.Fatalf("Resume on a protected member by a non-admin: got %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	if !getApp(t, cl, "idle").Spec.Suspended {
		t.Fatal("a blocked resume must not patch the CR")
	}
}

func TestSuspendAndResume_AdminSucceedsWithNoPhrase(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	app := managedApp("web", "srv-1")
	svc, cl := newService(rec, app)
	asAdmin(svc)

	if _, err := svc.Suspend(ctxAs("user-a"), "web"); err != nil {
		t.Fatalf("Suspend by an admin: %v", err)
	}
	if !getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("App should be suspended")
	}
	if _, err := svc.Resume(ctxAs("user-a"), "web"); err != nil {
		t.Fatalf("Resume by an admin: %v", err)
	}
	if getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("App should be resumed")
	}
}

// A deploy of a different image is not one of the actions Render restricts,
// so a Developer may run it in a protected environment with no phrase.
func TestDeployStack_OverrideNeedsNoPhraseOrAdmin(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	existing := managedApp("web", "srv-1")
	existing.Spec.Image = "old:1"
	svc, cl := newService(rec, existing)
	asNonAdmin(svc)

	changed := "services:\n  - {name: web, type: web, runtime: image, image: {url: new:1}}\n"
	if _, err := svc.DeployStack(ctxAs("user-a"), DeployRequest{Manifest: changed}); err != nil {
		t.Fatalf("DeployStack override on a protected member by a non-admin: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Image; got != "new:1" {
		t.Fatalf("image = %q, want new:1", got)
	}
}

func TestSyncBlueprint_ProtectedOverrideNeedsNoPhrase(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	existing := managedApp("web", "srv-1")
	existing.Labels[core.LabelBlueprint] = "blp-1"
	existing.Spec.Image = "old:1"
	svc, cl := newService(rec, existing)
	asNonAdmin(svc)
	svc.Blueprints = newFakeBlueprintStore(store.Blueprint{
		ID:       "blp-1",
		Manifest: "services:\n  - {name: web, type: web, runtime: image, image: {url: new:1}}\n",
		Status:   "active",
	})

	if _, err := svc.SyncBlueprint(ctxAs("user-a"), "blp-1", "", "", "", nil); err != nil {
		t.Fatalf("SyncBlueprint override on a protected member: %v", err)
	}
	if got := getApp(t, cl, "web").Spec.Image; got != "new:1" {
		t.Fatalf("image = %q, want new:1", got)
	}
}

// TestDeployStack_NewServiceNeverBlocked proves a brand-new service (no
// existing App to override) is exempt.
func TestDeployStack_NewServiceNeverBlocked(t *testing.T) {
	rec := &recordingStore{}
	svc, cl := newService(rec)

	manifest := "services:\n  - {name: web, type: web, runtime: image, image: {url: new:1}}\n"
	if _, err := svc.DeployStack(ctxAs("user-a"), DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack for a brand-new service: %v", err)
	}
	getApp(t, cl, "web")
}

// --- the verbs Render leaves open ---------------------------------------------

// protectedCall is one verb bound to a fixture: build the App, run the verb
// against a Service, and report whether the spec actually changed.
type protectedCall struct {
	name    string
	app     func() *appv1alpha1.App
	call    func(ctx context.Context, svc *Service, name string) error
	applied func(a *appv1alpha1.App) bool
}

func openVerbCalls() []protectedCall {
	str := func(s string) *string { return &s }
	docker := func() *appv1alpha1.App {
		a := managedRepoApp("web")
		a.Spec.Runtime = "docker"
		a.Spec.BuildCommand = ""
		return a
	}
	return []protectedCall{{
		name: "setImage",
		app:  func() *appv1alpha1.App { return managedApp("web", "srv-test") },
		call: func(ctx context.Context, svc *Service, n string) error {
			_, err := svc.SetSourceAndRegistryCredential(ctx, n, sourcePatch{Image: str("mendhak/http-https-echo:35")})
			return err
		},
		applied: func(a *appv1alpha1.App) bool { return a.Spec.Image == "mendhak/http-https-echo:35" },
	}, {
		name: "setBranch",
		app:  func() *appv1alpha1.App { return managedRepoApp("web") },
		call: func(ctx context.Context, svc *Service, n string) error {
			_, err := svc.SetSourceAndRegistryCredential(ctx, n, sourcePatch{Branch: str("release")})
			return err
		},
		applied: func(a *appv1alpha1.App) bool { return a.Spec.Branch == "release" },
	}, {
		name: "setStartCommand",
		app:  func() *appv1alpha1.App { return managedRepoApp("web") },
		call: func(ctx context.Context, svc *Service, n string) error {
			_, err := svc.SetCommands(ctx, n, nil, str("./app --serve"))
			return err
		},
		applied: func(a *appv1alpha1.App) bool { return a.Spec.StartCommand == "./app --serve" },
	}, {
		name: "setRootDir",
		app:  func() *appv1alpha1.App { return managedRepoApp("web") },
		call: func(ctx context.Context, svc *Service, n string) error {
			_, err := svc.SetRootDir(ctx, n, "services/api")
			return err
		},
		applied: func(a *appv1alpha1.App) bool { return a.Spec.RootDir == "services/api" },
	}, {
		name: "setDockerfilePath",
		app:  docker,
		call: func(ctx context.Context, svc *Service, n string) error {
			_, err := svc.SetDockerfilePath(ctx, n, "ops/Dockerfile")
			return err
		},
		applied: func(a *appv1alpha1.App) bool { return a.Spec.DockerfilePath == "ops/Dockerfile" },
	}, {
		name: "setPreDeployCommand",
		app:  func() *appv1alpha1.App { return managedRepoApp("web") },
		call: func(ctx context.Context, svc *Service, n string) error {
			_, err := svc.SetPreDeployCommand(ctx, n, "./migrate")
			return err
		},
		applied: func(a *appv1alpha1.App) bool { return a.Spec.PreDeployCommand == "./migrate" },
	}, {
		name: "updateCronJob command",
		app: func() *appv1alpha1.App {
			a := managedRepoApp("web")
			a.Spec.Type = appv1alpha1.TypeCronJob
			a.Spec.Schedule = "0 0 * * *"
			return a
		},
		call: func(ctx context.Context, svc *Service, n string) error {
			_, err := svc.SetCronJob(ctx, n, str("0 0 * * *"), str("/bin/run"))
			return err
		},
		applied: func(a *appv1alpha1.App) bool { return a.Spec.Command == "/bin/run" },
	}}
}

func maintenanceApp() *appv1alpha1.App {
	a := managedApp("web", "srv-test")
	a.Spec.Type = appv1alpha1.TypeWebService
	a.Spec.Tier = "standard"
	return a
}

// Render restricts only delete, suspend/resume and maintenance mode: a
// Developer changes the code a protected service runs, with no phrase.
func TestProtectedMemberSettingsNeedNeitherPhraseNorAdmin(t *testing.T) {
	for _, c := range openVerbCalls() {
		t.Run(c.name, func(t *testing.T) {
			rec := &recordingStore{protectedStatus: map[string]string{"srv-test": "protected"}}
			svc, cl := newService(rec, c.app())
			asNonAdmin(svc)

			if err := c.call(ctxAs("user-a"), svc, "web"); err != nil {
				t.Fatalf("on a protected member by a non-admin: %v", err)
			}
			if !c.applied(getApp(t, cl, "web")) {
				t.Fatal("the verb must have applied")
			}
		})
	}
}

// Render keeps toggling maintenance mode to Admins in a protected environment
// (render.com/docs/projects), so only an Admin turns it on and only an Admin
// turns it off. Before w4/725 turning it off was open to a Developer.
func TestProtectedMemberMaintenanceModeNeedsAdmin(t *testing.T) {
	for _, on := range []bool{true, false} {
		t.Run(fmt.Sprintf("turn on=%t", on), func(t *testing.T) {
			rec := &recordingStore{protectedStatus: map[string]string{"srv-test": "protected"}}
			a := inProtectedEnvironment(maintenanceApp())
			if !on {
				a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: true}
			}
			svc, cl := newService(rec, a)
			asNonAdmin(svc)
			enabled := func() bool {
				m := getApp(t, cl, "web").Spec.MaintenanceMode
				return m != nil && m.Enabled
			}

			if _, err := svc.SetMaintenanceMode(ctxAs("user-a"), "web", MaintenanceModeView{Enabled: on}); !adminOnlyRefusal(err) {
				t.Fatalf("a non-admin's toggle: got %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
			}
			if enabled() == on {
				t.Fatal("a refused verb must not have changed the spec")
			}

			asAdmin(svc)
			if _, err := svc.SetMaintenanceMode(ctxAs("user-a"), "web", MaintenanceModeView{Enabled: on}); err != nil {
				t.Fatalf("an admin's toggle: %v", err)
			}
			if enabled() != on {
				t.Fatalf("maintenance mode enabled = %t, want %t", enabled(), on)
			}
		})
	}
}

// Changing only the maintenance page's URL toggles nothing, so a Developer
// may still do it on a protected member, with maintenance mode on or off.
func TestProtectedMaintenancePageEditStaysOpen(t *testing.T) {
	for _, on := range []bool{true, false} {
		t.Run(fmt.Sprintf("on=%t", on), func(t *testing.T) {
			rec := &recordingStore{protectedStatus: map[string]string{"srv-test": "protected"}}
			a := inProtectedEnvironment(maintenanceApp())
			a.Spec.MaintenanceMode = &appv1alpha1.MaintenanceModeSpec{Enabled: on}
			svc, cl := newService(rec, a)
			asNonAdmin(svc)

			const uri = "https://status.example.com/maintenance"
			if _, err := svc.SetMaintenanceMode(ctxAs("user-a"), "web", MaintenanceModeView{Enabled: on, URI: uri}); err != nil {
				t.Fatalf("a URL-only edit by a non-admin: %v", err)
			}
			if m := getApp(t, cl, "web").Spec.MaintenanceMode; m == nil || m.Enabled != on || m.URI != uri {
				t.Fatalf("maintenance mode = %+v, want enabled=%t with the new URL", m, on)
			}
		})
	}
}

func TestUnprotectedMemberNeedsNoAdmin(t *testing.T) {
	svc, _ := newService(&recordingStore{}, maintenanceApp())
	asNonAdmin(svc)
	if _, err := svc.SetMaintenanceMode(ctxAs("user-a"), "web", MaintenanceModeView{Enabled: true}); err != nil {
		t.Fatalf("unprotected member: %v", err)
	}
}

// TestProtectionLookupFailureFailsClosed: the rule is only as good as the lookup
// behind it, so a control-plane outage must refuse a restricted verb rather than
// wave it through.
func TestProtectionLookupFailureFailsClosed(t *testing.T) {
	rec := &recordingStore{protectedErr: errors.New("control plane unavailable")}
	svc, cl := newService(rec, managedApp("web", "srv-test"))

	if _, err := svc.Suspend(ctxAs("user-a"), "web"); err == nil {
		t.Fatal("want an error when the protection lookup fails")
	}
	if getApp(t, cl, "web").Spec.Suspended {
		t.Fatal("the service must not be suspended when protection could not be read")
	}
}

// The GraphQL mutations keep their confirm argument for clients written against
// the phrase (it is now ignored), so a refactor must not drop it.
func TestGuardedMutationsKeepTheirConfirmArgument(t *testing.T) {
	svc := &Service{}
	mutations := svc.GraphQLMutation()
	for _, name := range []string{"deleteService", "suspendService", "setImage", "setMaintenanceMode"} {
		field, ok := mutations[name]
		if !ok {
			t.Errorf("mutation %s is missing", name)
			continue
		}
		if _, ok := field.Args["confirm"]; !ok {
			t.Errorf("mutation %s lost its confirm argument", name)
		}
	}
}

// Shell access to a protected environment's service is an Admin's (w8/193), on
// both transports: the browser terminal ticket and native SSH.
func TestProtectedMemberShellNeedsAdmin(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	svc, _ := newService(rec, inProtectedEnvironment(managedApp("web", "srv-1")))
	asNonAdmin(svc)

	if _, err := svc.CreateShellSession(ctxAs("user-a"), "web", "", nil); !adminOnlyRefusal(err) {
		t.Fatalf("CreateShellSession by a non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}
	if _, err := svc.ResolveSSHSession(ctxAs("user-a"), "web"); !adminOnlyRefusal(err) {
		t.Fatalf("ResolveSSHSession by a non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
	}

	asAdmin(svc)
	if _, err := svc.CreateShellSession(ctxAs("user-a"), "web", "", nil); errors.Is(err, core.ErrForbidden) {
		t.Fatalf("CreateShellSession by an admin was refused for protection: %v", err)
	}
}

// A blank instance is judged after the protected environment's Admin check
// (w7/114): a non-Admin reads that refusal, on REST and GraphQL alike, and
// only an Admin reads the 400 that names the argument.
func TestProtectedMemberShellBlankInstanceAnswersAdminFirst(t *testing.T) {
	rec := &recordingStore{protectedStatus: map[string]string{"srv-1": "protected"}}
	svc, _ := newService(rec, inProtectedEnvironment(managedApp("web", "srv-1")))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	rest := func() *httptest.ResponseRecorder {
		rr := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/v1/services/web/shell-ticket?instance=", nil)
		mux.ServeHTTP(rr, req.WithContext(ctxAs("user-a")))
		return rr
	}
	gql := func() string {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
			RequestString: `mutation { createShellSession(id: "web", instanceId: "") { ticket } }`})
		if len(res.Errors) == 0 {
			return ""
		}
		return res.Errors[0].Message
	}

	asNonAdmin(svc)
	if rr := rest(); rr.Code != http.StatusForbidden || !strings.Contains(rr.Body.String(), core.ProtectedPlacementCode) {
		t.Errorf("REST blank instance by a non-admin = %d %s, want 403 %s", rr.Code, rr.Body, core.ProtectedPlacementCode)
	}
	if msg := gql(); strings.Contains(msg, "must name an instance") || msg == "" {
		t.Errorf("GraphQL blank instanceId by a non-admin = %q, want the protected environment's refusal", msg)
	}

	asAdmin(svc)
	if rr := rest(); rr.Code != http.StatusBadRequest || !strings.Contains(rr.Body.String(), "instance must name an instance of the service") {
		t.Errorf("REST blank instance by an admin = %d %s, want 400 naming instance", rr.Code, rr.Body)
	}
	if msg := gql(); !strings.Contains(msg, "instanceId must name an instance of the service") {
		t.Errorf("GraphQL blank instanceId by an admin = %q, want the 400 naming instanceId", msg)
	}
}

// Persistent disk create, delete, and snapshot restore on a protected
// environment's service are Admin-only (w35/m823), while UpdateDisk (non-
// destructive config/resize) stays open to Developers.
func TestProtectedMemberDiskVerbsNeedAdmin(t *testing.T) {
	t.Run("protected", func(t *testing.T) {
		app := inProtectedEnvironment(diskEligibleApp("web"))
		svc, cl, st := newDiskService(app)
		st.protectedStatus = map[string]string{"srv-web": core.ProtectedStatusProtected}
		svc.DiskSnapshots = &fakeSnapshotLister{objects: []DiskSnapshotObject{snapshotObject(1)}}
		svc.SnapshotSecret = snapshotSecret

		// Developer cannot attach a disk to a protected service.
		asNonAdmin(svc)
		if _, err := svc.AddDisk(ctxAs("user-a"), "web", "data", "/var/data", 10); !adminOnlyRefusal(err) {
			t.Fatalf("AddDisk by non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		if len(st.disks) != 0 || getApp(t, cl, "web").Spec.Disk != nil {
			t.Fatalf("refused AddDisk mutated state: disks=%d spec=%+v", len(st.disks), getApp(t, cl, "web").Spec.Disk)
		}

		// Admin succeeds attaching the disk.
		asAdmin(svc)
		disk, err := svc.AddDisk(ctxAs("user-a"), "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk by admin: %v", err)
		}
		views, err := svc.ListDiskSnapshots(ctxAs("user-a"), disk.ID)
		if err != nil || len(views) == 0 {
			t.Fatalf("ListDiskSnapshots: %v (%d views)", err, len(views))
		}

		// Developer can update (grow) a disk on a protected service, matching
		// Render's non-destructive settings policy, but cannot restore or delete.
		asNonAdmin(svc)
		newSize := int32(20)
		if updated, err := svc.UpdateDisk(ctxAs("user-a"), disk.ID, nil, nil, &newSize); err != nil || updated.SizeGB != 20 {
			t.Fatalf("UpdateDisk by non-admin = %+v, %v; want allowed resize to 20GB", updated, err)
		}
		if _, err := svc.RestoreDiskSnapshot(ctxAs("user-a"), disk.ID, views[0].SnapshotKey, ""); !adminOnlyRefusal(err) {
			t.Fatalf("RestoreDiskSnapshot by non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		if got := getApp(t, cl, "web"); got.Spec.Disk == nil || got.Spec.Disk.RestoreSnapshot != "" ||
			got.Annotations[appv1alpha1.DiskRestoreRequestedAtAnnotation] != "" {
			t.Fatalf("refused RestoreDiskSnapshot mutated CR: disk=%+v annotations=%v", got.Spec.Disk, got.Annotations)
		}
		if _, err := svc.DeleteDisk(ctxAs("user-a"), disk.ID); !adminOnlyRefusal(err) {
			t.Fatalf("DeleteDisk by non-admin = %v, want PROTECTED_ENVIRONMENT_ADMIN_REQUIRED", err)
		}
		if st.disks[disk.ID].DeletedAt != nil || getApp(t, cl, "web").Spec.Disk == nil {
			t.Fatalf("refused DeleteDisk mutated state: deletedAt=%v spec=%+v", st.disks[disk.ID].DeletedAt, getApp(t, cl, "web").Spec.Disk)
		}

		// Admin succeeds restoring and deleting the disk.
		asAdmin(svc)
		if _, err := svc.RestoreDiskSnapshot(ctxAs("user-a"), disk.ID, views[0].SnapshotKey, ""); err != nil {
			t.Fatalf("RestoreDiskSnapshot by admin: %v", err)
		}
		if _, err := svc.DeleteDisk(ctxAs("user-a"), disk.ID); err != nil {
			t.Fatalf("DeleteDisk by admin: %v", err)
		}
		if st.disks[disk.ID].DeletedAt == nil || getApp(t, cl, "web").Spec.Disk != nil {
			t.Fatalf("admin DeleteDisk did not remove disk: deletedAt=%v spec=%+v", st.disks[disk.ID].DeletedAt, getApp(t, cl, "web").Spec.Disk)
		}
	})

	t.Run("unprotected", func(t *testing.T) {
		app := diskEligibleApp("web")
		svc, _, st := newDiskService(app)
		st.protectedStatus = map[string]string{"srv-web": core.ProtectedStatusUnprotected}
		svc.DiskSnapshots = &fakeSnapshotLister{objects: []DiskSnapshotObject{snapshotObject(1)}}
		svc.SnapshotSecret = snapshotSecret
		asNonAdmin(svc)

		disk, err := svc.AddDisk(ctxAs("user-a"), "web", "data", "/var/data", 10)
		if err != nil {
			t.Fatalf("AddDisk on unprotected service by non-admin: %v", err)
		}
		views, err := svc.ListDiskSnapshots(ctxAs("user-a"), disk.ID)
		if err != nil || len(views) == 0 {
			t.Fatalf("ListDiskSnapshots: %v", err)
		}
		if _, err := svc.RestoreDiskSnapshot(ctxAs("user-a"), disk.ID, views[0].SnapshotKey, ""); err != nil {
			t.Fatalf("RestoreDiskSnapshot on unprotected service by non-admin: %v", err)
		}
		if _, err := svc.DeleteDisk(ctxAs("user-a"), disk.ID); err != nil {
			t.Fatalf("DeleteDisk on unprotected service by non-admin: %v", err)
		}
	})
}

// Cross-surface parity (w35/m823 t005): REST, GraphQL, and MCP all return
// PROTECTED_ENVIRONMENT_ADMIN_REQUIRED when a non-Admin Developer attempts
// AddDisk, DeleteDisk, or RestoreDiskSnapshot on a protected service.
func TestProtectedMemberDiskVerbsAcrossRESTGraphQLMCP(t *testing.T) {
	app := inProtectedEnvironment(diskEligibleApp("web"))
	svc, _, st := newDiskService(app)
	st.protectedStatus = map[string]string{"srv-web": core.ProtectedStatusProtected}
	svc.DiskSnapshots = &fakeSnapshotLister{objects: []DiskSnapshotObject{snapshotObject(1)}}
	svc.SnapshotSecret = snapshotSecret

	// Seed a disk + snapshot key as Admin so DeleteDisk and RestoreDiskSnapshot
	// reach the protection check; also test AddDisk against a second protected app.
	asAdmin(svc)
	disk, err := svc.AddDisk(ctxAs("user-a"), "web", "data", "/var/data", 10)
	if err != nil {
		t.Fatalf("seed AddDisk: %v", err)
	}
	views, err := svc.ListDiskSnapshots(ctxAs("user-a"), disk.ID)
	if err != nil || len(views) == 0 {
		t.Fatalf("seed ListDiskSnapshots: %v", err)
	}
	snapKey := views[0].SnapshotKey

	// Switch to non-Admin Developer.
	asNonAdmin(svc)
	ctx := ctxAs("user-a")
	mux := diskRESTMux(t, svc)

	// 1. REST: POST /v1/disks, DELETE /v1/disks/{id}, POST /v1/disks/{id}/snapshots/restore
	for _, tc := range []struct {
		name, method, path, body string
	}{
		{"POST /v1/disks", http.MethodPost, "/v1/disks", `{"serviceId":"web","name":"data","mountPath":"/var/data","sizeGB":10}`},
		{"DELETE /v1/disks/{id}", http.MethodDelete, "/v1/disks/" + disk.ID, ""},
		{"POST /v1/disks/{id}/snapshots/restore", http.MethodPost, "/v1/disks/" + disk.ID + "/snapshots/restore", fmt.Sprintf(`{"snapshotKey":%q}`, snapKey)},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, tc.path, strings.NewReader(tc.body)).WithContext(ctx)
		mux.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden || !strings.Contains(rec.Body.String(), core.ProtectedPlacementCode) {
			t.Errorf("REST %s => %d %s, want 403 %s", tc.name, rec.Code, rec.Body.String(), core.ProtectedPlacementCode)
		}
	}

	// 2. GraphQL: addDisk, deleteDisk, restoreDiskSnapshot
	schema := mustSchema(t, svc)
	for name, query := range map[string]string{
		"addDisk":             `mutation { addDisk(serviceId: "web", name: "data", mountPath: "/var/data", sizeGB: 10) { id } }`,
		"deleteDisk":          fmt.Sprintf(`mutation { deleteDisk(id: %q) }`, disk.ID),
		"restoreDiskSnapshot": fmt.Sprintf(`mutation { restoreDiskSnapshot(id: %q, snapshotKey: %q) { id } }`, disk.ID, snapKey),
	} {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: query})
		if len(res.Errors) == 0 || res.Errors[0].Extensions["code"] != core.ProtectedPlacementCode {
			t.Errorf("GraphQL %s errors = %+v, want code %s", name, res.Errors, core.ProtectedPlacementCode)
		}
	}

	// 3. MCP: add_disk, delete_disk, restore_disk_snapshot
	mcpServer := mcp.NewServer(&mcp.Implementation{Name: "protection-test", Version: "0"}, nil)
	mcpServer.AddReceivingMiddleware(func(next mcp.MethodHandler) mcp.MethodHandler {
		return func(c context.Context, method string, req mcp.Request) (mcp.Result, error) {
			return next(core.WithIdentity(c, core.Identity{Subject: "user-a", Method: "session"}), method, req)
		}
	})
	svc.RegisterMCP(mcpServer)
	serverT, clientT := mcp.NewInMemoryTransports()
	if _, err := mcpServer.Connect(context.Background(), serverT, nil); err != nil {
		t.Fatalf("mcp server connect: %v", err)
	}
	session, err := mcp.NewClient(&mcp.Implementation{Name: "protection-test", Version: "0"}, nil).Connect(context.Background(), clientT, nil)
	if err != nil {
		t.Fatalf("mcp client connect: %v", err)
	}
	t.Cleanup(func() { _ = session.Close() })
	for _, tc := range []struct {
		tool string
		args map[string]any
	}{
		{"add_disk", map[string]any{"serviceId": "web", "name": "data", "mountPath": "/var/data", "sizeGB": 10}},
		{"delete_disk", map[string]any{"diskId": disk.ID}},
		{"restore_disk_snapshot", map[string]any{"diskId": disk.ID, "snapshotKey": snapKey}},
	} {
		res, callErr := session.CallTool(ctx, &mcp.CallToolParams{Name: tc.tool, Arguments: tc.args})
		if callErr != nil {
			t.Errorf("MCP %s transport err = %v", tc.tool, callErr)
			continue
		}
		if !res.IsError {
			t.Errorf("MCP %s succeeded for non-admin on protected service", tc.tool)
			continue
		}
		var text string
		for _, c := range res.Content {
			if tc, ok := c.(*mcp.TextContent); ok {
				text += tc.Text
			}
		}
		if !strings.Contains(text, core.ProtectedPlacementCode) {
			t.Errorf("MCP %s error = %q, want %s", tc.tool, text, core.ProtectedPlacementCode)
		}
	}
}
