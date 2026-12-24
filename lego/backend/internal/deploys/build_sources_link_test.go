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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render's link-services-to-build-source (w2/m914).

const linkTenant = "tea-link"

// headResolver answers every ref with one commit: the branch head.
type headResolver struct{ hash string }

func (h headResolver) ResolveCommit(context.Context, string, string, string) (store.CommitInfo, bool, error) {
	return store.CommitInfo{Hash: h.hash}, true, nil
}

// linkFixture is a build source and the services a test links to it, with
// apps' two hooks faked: a link refuses the service in another workspace and
// otherwise points the service's CR at the source, as apps' LinkBuildSource
// does; the ceiling check answers the services already linked.
type linkFixture struct {
	svc                                        *Service
	ds                                         *fakeStore
	bds                                        string
	auto, auto2, manual, susp, other, existing string

	mu       sync.Mutex
	links    []string
	checkErr error
}

// linkServiceIDs mints the services a fixture links, as srv- ids.
func newLinkFixture(t *testing.T, ds *fakeStore, carrier func(bds string) *appv1alpha1.App, extra ...client.Object) *linkFixture {
	t.Helper()
	cr := func(name string) string { return store.CRName(linkTenant, name) }
	f := &linkFixture{
		ds: ds, bds: ids.New(ids.BuildSource),
		auto: ids.New(ids.Service), auto2: ids.New(ids.Service), manual: ids.New(ids.Service),
		susp: ids.New(ids.Service), other: ids.New(ids.Service), existing: ids.New(ids.Service),
	}
	ds.mintIDs = true
	own := func(name, id string, autoDeploy bool) *appv1alpha1.App {
		a := sampleApp(cr(name), id)
		a.Labels[core.LabelTenant] = linkTenant
		a.Spec.AutoDeploy = autoDeploy
		return a
	}
	susp := own("susp", f.susp, true)
	susp.Spec.Suspended = true
	existing := linkedService(cr("existing"), f.existing, "", "", true)
	existing.Labels[core.LabelTenant] = linkTenant
	src := carrier(f.bds)
	src.Labels[core.LabelTenant] = linkTenant
	existing.Spec.BuildSource.Name = src.Name
	objs := append([]client.Object{src, own("auto", f.auto, true), own("auto2", f.auto2, true), own("manual", f.manual, false), susp,
		own("other", f.other, true), existing}, extra...)
	f.svc, _ = newService(ds, objs...)
	f.svc.CheckBuildSourceLinks = func(_ context.Context, carrier *appv1alpha1.App, serviceIDs []string) (map[string]bool, error) {
		if core.AppPublicID(carrier) != f.bds {
			return nil, fmt.Errorf("ceiling check of %s, want %s", core.AppPublicID(carrier), f.bds)
		}
		return map[string]bool{f.existing: true}, f.checkErr
	}
	f.svc.LinkBuildSource = func(ctx context.Context, serviceID, buildSourceID string) error {
		f.mu.Lock()
		f.links = append(f.links, serviceID)
		f.mu.Unlock()
		if serviceID == f.other {
			return fmt.Errorf("%w: buildSourceId names no build source in this workspace", core.ErrBadRequest)
		}
		a, err := f.svc.AuthorizeApp(ctx, core.RelCanView, serviceID)
		if err != nil {
			return err
		}
		var c appv1alpha1.App
		if err := f.svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: src.Name}, &c); err != nil {
			return err
		}
		a.Spec.Image, a.Spec.BuildSource = "", core.BuildSourceLinkTo(&c)
		return f.svc.Client.Update(ctx, a)
	}
	return f
}

func (f *linkFixture) linked() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.links)
}

// gitSource is a git build source that has never built.
func gitSource(bds string) *appv1alpha1.App {
	return sampleBuildSource(bds, "https://github.com/acme/mono")
}

// builtGitSource is a git build source whose current build, live, built
// commit c1.
func builtGitSource(ds *fakeStore) func(string) *appv1alpha1.App {
	return func(bds string) *appv1alpha1.App {
		a := gitSource(bds)
		a.Status.Image, a.Status.ActiveRevision = "registry.local/mono@sha256:c1", "r1"
		d, _ := ds.CreateDeploy(context.Background(), bds, store.TriggerAPI, "", 1, store.CommitInfo{Hash: "c1"}, "")
		for i, row := range ds.byApp[bds] {
			if row.ID == d.ID {
				ds.byApp[bds][i].Status, ds.byApp[bds][i].ResolvedImage = store.DeployLive, a.Status.Image
			}
		}
		return a
	}
}

// imageSource is an image build source; image "" is one not yet pulled.
func imageSource(image string) func(string) *appv1alpha1.App {
	return func(bds string) *appv1alpha1.App {
		a := sampleBuildSource(bds, "")
		a.Spec.Image = "registry.local/img:v1"
		if image != "" {
			a.Status.Image, a.Status.ActiveRevision = image, "r1"
		}
		return a
	}
}

func entry(t *testing.T, res LinkServicesResult, sid string) LinkedService {
	t.Helper()
	for _, e := range res.Services {
		if e.ServiceID == sid {
			return e
		}
	}
	t.Fatalf("no entry for %s in %+v", sid, res.Services)
	return LinkedService{}
}

// Each service links on its own, in request order, a repeated id once: a
// refused service is not_linked and the rest link. By default only the newly
// linked services with auto-deploy on deploy, all from one new build when
// the source has none; a suspended one is skipped with Render's reason.
func TestLinkServicesLinksEachServiceOnItsOwnInRequestOrder(t *testing.T) {
	ds := newFakeStore()
	f := newLinkFixture(t, ds, gitSource)
	res, err := f.svc.LinkServices(context.Background(), f.bds, LinkServicesRequest{
		ServiceIDs: []string{f.auto, f.manual, f.susp, f.auto, f.other, f.existing, " " + f.auto2 + " "},
	})
	if err != nil {
		t.Fatalf("LinkServices: %v", err)
	}
	var order []string
	for _, e := range res.Services {
		order = append(order, e.ServiceID)
	}
	if want := []string{f.auto, f.manual, f.susp, f.other, f.existing, f.auto2}; !slices.Equal(order, want) {
		t.Fatalf("entries = %v, want %v (request order, a repeated id once)", order, want)
	}
	if got := f.linked(); len(got) != 6 {
		t.Fatalf("links = %v, want each distinct service once", got)
	}
	if res.Build == nil || !strings.HasPrefix(res.Build.ID, "bld-") {
		t.Fatalf("build = %+v, want the new build", res.Build)
	}
	if n := len(ds.byApp[f.bds]); n != 1 {
		t.Fatalf("carrier builds = %d, want one shared build", n)
	}
	for _, sid := range []string{f.auto, f.auto2} {
		e := entry(t, res, sid)
		if e.Status != LinkStatusLinked || e.DeployID == "" || e.Error != "" {
			t.Errorf("%s = %+v, want linked with a deploy", sid, e)
		}
		d, err := ds.GetDeploy(context.Background(), sid, e.DeployID)
		if err != nil || !d.AwaitingBuild || d.BuildID != res.Build.ID {
			t.Errorf("%s deploy = %+v, %v; want one waiting for %s", sid, d, err, res.Build.ID)
		}
	}
	for _, sid := range []string{f.manual, f.existing} {
		if e := entry(t, res, sid); e.Status != LinkStatusLinked || e.DeployID != "" || len(ds.byApp[sid]) != 0 {
			t.Errorf("%s = %+v (%d deploys), want linked with no deploy", sid, e, len(ds.byApp[sid]))
		}
	}
	if e := entry(t, res, f.susp); e.Status != LinkStatusLinkedDeployNotStarted || e.DeploySkippedReason != SkipReasonSuspended || e.Error == "" || e.DeployID != "" {
		t.Errorf("suspended = %+v, want linked_deploy_not_started, suspended, with an error", e)
	}
	if e := entry(t, res, f.other); e.Status != LinkStatusNotLinked || !strings.Contains(e.Error, "no build source in this workspace") || e.DeployID != "" {
		t.Errorf("other workspace = %+v, want not_linked with the link's refusal", e)
	}
}

// The services that deploy share the source's up-to-date build when it has
// one, opening no build; once the branch head moved past it, one new build.
func TestLinkServicesReusesAnUpToDateBuild(t *testing.T) {
	ctx := context.Background()
	t.Run("up to date", func(t *testing.T) {
		ds := newFakeStore()
		f := newLinkFixture(t, ds, builtGitSource(ds))
		f.svc.Commits = headResolver{hash: "c1"}
		live := ds.byApp[f.bds][0]
		res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto, f.auto2}})
		if err != nil {
			t.Fatalf("LinkServices: %v", err)
		}
		if n := len(ds.byApp[f.bds]); n != 1 {
			t.Fatalf("carrier builds = %d, want none started", n)
		}
		if res.Build == nil || res.Build.ID != store.DeployBuildID(live.ID) {
			t.Fatalf("build = %+v, want the reused %s", res.Build, store.DeployBuildID(live.ID))
		}
		for _, sid := range []string{f.auto, f.auto2} {
			e := entry(t, res, sid)
			d, err := ds.GetDeploy(ctx, sid, e.DeployID)
			if e.Status != LinkStatusLinked || err != nil || d.BuildID != store.DeployBuildID(live.ID) || d.AwaitingBuild {
				t.Errorf("%s = %+v, deploy %+v, %v; want a deploy of the reused build", sid, e, d, err)
			}
		}
	})
	t.Run("head moved", func(t *testing.T) {
		ds := newFakeStore()
		f := newLinkFixture(t, ds, builtGitSource(ds))
		f.svc.Commits = headResolver{hash: "c2"}
		res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto, f.auto2}})
		if err != nil {
			t.Fatalf("LinkServices: %v", err)
		}
		if n := len(ds.byApp[f.bds]); n != 2 {
			t.Fatalf("carrier builds = %d, want the old one and one new", n)
		}
		for _, sid := range []string{f.auto, f.auto2} {
			if d, err := ds.GetDeploy(ctx, sid, entry(t, res, sid).DeployID); err != nil || d.BuildID != res.Build.ID || !d.AwaitingBuild {
				t.Errorf("%s deploy = %+v, %v; want one waiting for the new build %s", sid, d, err, res.Build.ID)
			}
		}
	})
}

// buildingGitSource is a git build source that has never built, with a build
// of commit c1 still running under scope: "" is the first build a source's
// create starts.
func buildingGitSource(ds *fakeStore, scope string) func(string) *appv1alpha1.App {
	return func(bds string) *appv1alpha1.App {
		if _, err := ds.CreateDeploy(store.WithBuildDeployScope(context.Background(), scope), bds, store.TriggerCreate, "", 1, store.CommitInfo{Hash: "c1"}, ""); err != nil {
			panic(err)
		}
		return gitSource(bds)
	}
}

// w2/107: a link that lands while a build of the branch head is still running
// opens no second build. The service's deploy waits for the running build,
// and when that succeeds the service deploys once, the deploy the link
// answered, whatever the build's scope: the source's first build (no scope)
// also deploys every waiting service, and a none build deploys no other.
func TestLinkServicesWaitsForTheHeadBuildStillRunning(t *testing.T) {
	const built = "registry.local/mono@sha256:c1"
	for _, scope := range []string{"", BuildDeployScopeNone, BuildDeployScopeAutoDeployOnly} {
		t.Run("scope "+scope, func(t *testing.T) {
			ctx := context.Background()
			ds := newFakeStore()
			f := newLinkFixture(t, ds, buildingGitSource(ds, scope))
			f.svc.Commits = headResolver{hash: "c1"}
			running := ds.byApp[f.bds][0]
			res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto}})
			if err != nil {
				t.Fatalf("LinkServices: %v", err)
			}
			if n := len(ds.byApp[f.bds]); n != 1 {
				t.Fatalf("carrier builds = %d, want only the running one", n)
			}
			if res.Build == nil || res.Build.ID != store.DeployBuildID(running.ID) {
				t.Fatalf("build = %+v, want the running %s", res.Build, store.DeployBuildID(running.ID))
			}
			e := entry(t, res, f.auto)
			if e.Status != LinkStatusLinked || e.DeployID == "" {
				t.Fatalf("auto = %+v, want linked with a deploy", e)
			}
			if d, err := ds.GetDeploy(ctx, f.auto, e.DeployID); err != nil || !d.AwaitingBuild || d.BuildID != res.Build.ID || d.Commit != "c1" {
				t.Fatalf("auto deploy = %+v, %v; want one waiting for %s", d, err, res.Build.ID)
			}

			// The build succeeds; the linked service still waits for its first.
			ds.links = []store.App{{ID: f.auto, TenantID: linkTenant, Name: "auto", BuildSourceID: f.bds}}
			if ok, _ := ds.CloseDeploy(ctx, running.ID, store.DeployLive, built); !ok {
				t.Fatal("the running build did not go live")
			}
			if err := f.svc.BuildSucceeded(ctx, store.BuiltSource{TenantID: linkTenant, CarrierID: f.bds, DeployID: running.ID, BuildDeployScope: scope,
				Commit: running.CommitInfo(), Namespace: "default", Carrier: f.bds, Image: built}); err != nil {
				t.Fatalf("BuildSucceeded: %v", err)
			}
			got := ds.byApp[f.auto]
			if len(got) != 1 || got[0].ID != e.DeployID || got[0].AwaitingBuild || got[0].BuildID != res.Build.ID || ds.builds[f.auto] != built {
				t.Fatalf("auto deploys = %+v (build %q), want one: the link's %s, shipping %s", got, ds.builds[f.auto], e.DeployID, built)
			}
		})
	}
}

// A running build of a commit the branch head has moved past is not shared:
// the link opens one build of the head.
func TestLinkServicesBuildsTheHeadPastARunningBuild(t *testing.T) {
	ds := newFakeStore()
	f := newLinkFixture(t, ds, buildingGitSource(ds, ""))
	f.svc.Commits = headResolver{hash: "c2"}
	res, err := f.svc.LinkServices(context.Background(), f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto}})
	if err != nil {
		t.Fatalf("LinkServices: %v", err)
	}
	if n := len(ds.byApp[f.bds]); n != 2 || res.Build == nil || res.Build.ID != store.DeployBuildID(ds.byApp[f.bds][0].ID) {
		t.Fatalf("build = %+v (%d carrier builds), want a new build of the head", res.Build, n)
	}
}

// closingBuildStore is a fakeStore whose running build goes live just before
// a link plans deploys on it, as the reconciler may close it in between.
type closingBuildStore struct {
	*fakeStore
	cl    client.Client
	image string
}

func (c *closingBuildStore) CreateAwaitingDeploysOnOpenBuild(ctx context.Context, carrierID, buildID string, appIDs []string, trigger string, commit store.CommitInfo, triggeredBy string) ([]store.Deploy, error) {
	deployID, _ := buildDeployID(buildID)
	if ok, _ := c.CloseDeploy(ctx, deployID, store.DeployLive, c.image); !ok {
		return nil, fmt.Errorf("close %s", deployID)
	}
	var carrier appv1alpha1.App
	if err := c.cl.Get(ctx, client.ObjectKey{Namespace: "default", Name: carrierID}, &carrier); err != nil {
		return nil, err
	}
	carrier.Status.Image, carrier.Status.ActiveRevision = c.image, "r1"
	if err := c.cl.Update(ctx, &carrier); err != nil {
		return nil, err
	}
	return c.fakeStore.CreateAwaitingDeploysOnOpenBuild(ctx, carrierID, buildID, appIDs, trigger, commit, triggeredBy)
}

// A build that went live before the link could plan on it is the up-to-date
// build: the services deploy it at once, and no build opens.
func TestLinkServicesDeploysABuildThatClosedBeforePlanning(t *testing.T) {
	ctx := context.Background()
	ds := newFakeStore()
	f := newLinkFixture(t, ds, buildingGitSource(ds, ""))
	f.svc.Commits = headResolver{hash: "c1"}
	f.svc.Store = &closingBuildStore{fakeStore: ds, cl: f.svc.Client, image: "registry.local/mono@sha256:c1"}
	running := ds.byApp[f.bds][0]
	res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto}})
	if err != nil {
		t.Fatalf("LinkServices: %v", err)
	}
	if n := len(ds.byApp[f.bds]); n != 1 || res.Build == nil || res.Build.ID != store.DeployBuildID(running.ID) {
		t.Fatalf("build = %+v (%d carrier builds), want the build that went live", res.Build, n)
	}
	e := entry(t, res, f.auto)
	d, err := ds.GetDeploy(ctx, f.auto, e.DeployID)
	if e.Status != LinkStatusLinked || err != nil || d.AwaitingBuild || d.BuildID != res.Build.ID || len(ds.byApp[f.auto]) != 1 {
		t.Fatalf("auto = %+v, deploy %+v, %v; want one deploy of %s", e, d, err, res.Build.ID)
	}
}

// serviceScope none links all and deploys none; custom deploys exactly the
// listed services whatever their auto-deploy.
func TestLinkServicesDeployScopes(t *testing.T) {
	ctx := context.Background()
	t.Run("none", func(t *testing.T) {
		ds := newFakeStore()
		f := newLinkFixture(t, ds, gitSource)
		res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto, f.manual}, Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeNone}})
		if err != nil {
			t.Fatalf("LinkServices: %v", err)
		}
		if res.Build != nil || len(ds.byApp[f.bds]) != 0 {
			t.Fatalf("build = %+v (%d carrier rows), want none", res.Build, len(ds.byApp[f.bds]))
		}
		for _, e := range res.Services {
			if e.Status != LinkStatusLinked || e.DeployID != "" {
				t.Errorf("entry = %+v, want linked with no deploy", e)
			}
		}
	})
	t.Run("custom", func(t *testing.T) {
		ds := newFakeStore()
		f := newLinkFixture(t, ds, gitSource)
		listed := []string{f.manual, f.existing}
		res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{
			ServiceIDs: []string{f.auto, f.manual, f.existing},
			Deploy:     &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &listed},
		})
		if err != nil {
			t.Fatalf("LinkServices: %v", err)
		}
		if e := entry(t, res, f.auto); e.DeployID != "" || len(ds.byApp[f.auto]) != 0 {
			t.Errorf("unlisted auto-deploy service = %+v, want no deploy", e)
		}
		for _, sid := range listed {
			if e := entry(t, res, sid); e.Status != LinkStatusLinked || e.DeployID == "" {
				t.Errorf("listed %s = %+v, want a deploy", sid, e)
			}
		}
	})
}

// Nothing links when the batch would pass the ceiling, when deploy is
// invalid, or when the caller may not deploy a listed service.
func TestLinkServicesRefusesTheWholeBatchBeforeLinking(t *testing.T) {
	custom := func(sids ...string) *BuildDeployScope {
		return &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &sids}
	}
	for _, tc := range []struct {
		name  string
		setup func(f *linkFixture) LinkServicesRequest
		want  error
	}{
		{"no serviceIds", func(f *linkFixture) LinkServicesRequest { return LinkServicesRequest{} }, core.ErrBadRequest},
		{"past the ceiling", func(f *linkFixture) LinkServicesRequest {
			f.checkErr = fmt.Errorf("%w: A Build Source can have at most 150 linked services.", core.ErrBadRequest)
			return LinkServicesRequest{ServiceIDs: []string{f.auto, f.manual}}
		}, core.ErrBadRequest},
		{"unknown scope", func(f *linkFixture) LinkServicesRequest {
			return LinkServicesRequest{ServiceIDs: []string{f.auto}, Deploy: &BuildDeployScope{ServiceScope: "all"}}
		}, core.ErrBadRequest},
		{"custom without serviceIds", func(f *linkFixture) LinkServicesRequest {
			return LinkServicesRequest{ServiceIDs: []string{f.auto}, Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeCustom}}
		}, core.ErrBadRequest},
		{"custom outside serviceIds", func(f *linkFixture) LinkServicesRequest {
			return LinkServicesRequest{ServiceIDs: []string{f.auto}, Deploy: custom(f.manual)}
		}, core.ErrBadRequest},
		{"custom the caller may not deploy", func(f *linkFixture) LinkServicesRequest {
			f.svc.Base.Authz = operateDenier{}
			return LinkServicesRequest{ServiceIDs: []string{f.auto, f.manual}, Deploy: custom(f.manual)}
		}, core.ErrForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ds := newFakeStore()
			f := newLinkFixture(t, ds, gitSource)
			_, err := f.svc.LinkServices(signedIn(), f.bds, tc.setup(f))
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if got := f.linked(); len(got) != 0 {
				t.Fatalf("linked %v before refusing", got)
			}
		})
	}
}

// A batch names services by identity, not by spelling: the same service under
// its srv- id and its object name links once, with one entry, and the ceiling
// and deploy-subset checks read the canonical id — as TriggerBuild's custom
// scope already treats a twice-named service (w34-routine/412) and the single
// link's gate treats a re-link. The ceiling the batch enforces and the ceiling
// each link enforces are then the same set.
func TestLinkServicesCountsOneLinkedSetHoweverSpelled(t *testing.T) {
	ctx := context.Background()
	autoName := linkTenant + "-auto"
	manualName := linkTenant + "-manual"
	existingName := linkTenant + "-existing"

	t.Run("a twice-named service links once with one entry", func(t *testing.T) {
		ds := newFakeStore()
		f := newLinkFixture(t, ds, gitSource)
		var checked []string
		f.svc.CheckBuildSourceLinks = func(_ context.Context, carrier *appv1alpha1.App, serviceIDs []string) (map[string]bool, error) {
			checked = slices.Clone(serviceIDs)
			return map[string]bool{}, nil
		}
		res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{
			ServiceIDs: []string{f.auto, autoName, f.manual},
		})
		if err != nil {
			t.Fatalf("LinkServices: %v", err)
		}
		if want := []string{f.auto, f.manual}; !slices.Equal(checked, want) {
			t.Fatalf("ceiling check saw %v, want canonical %v", checked, want)
		}
		var order []string
		for _, e := range res.Services {
			order = append(order, e.ServiceID)
		}
		if want := []string{f.auto, f.manual}; !slices.Equal(order, want) {
			t.Fatalf("entries = %v, want one per distinct service %v", order, want)
		}
		if got := f.linked(); !slices.Equal(slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values([]string{f.auto, f.manual}))) {
			t.Fatalf("links = %v, want each distinct service once", got)
		}
		if n := len(ds.byApp[f.auto]); n != 1 {
			t.Fatalf("deploys of %s = %d, want one shared deploy", f.auto, n)
		}
	})

	t.Run("a name-spelled re-link at the ceiling is admitted", func(t *testing.T) {
		ds := newFakeStore()
		f := newLinkFixture(t, ds, gitSource)
		f.svc.CheckBuildSourceLinks = func(_ context.Context, _ *appv1alpha1.App, serviceIDs []string) (map[string]bool, error) {
			for _, sid := range serviceIDs {
				if sid != f.existing {
					return nil, fmt.Errorf("%w: A Build Source can have at most 150 linked services.", core.ErrBadRequest)
				}
			}
			return map[string]bool{f.existing: true}, nil
		}
		res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{ServiceIDs: []string{existingName}})
		if err != nil {
			t.Fatalf("LinkServices: %v", err)
		}
		if e := entry(t, res, f.existing); e.Status != LinkStatusLinked || e.DeployID != "" {
			t.Fatalf("re-link = %+v, want linked with no deploy: the batch ceiling reads the canonical id, as the single link's gate does", e)
		}
	})

	t.Run("custom deploy subset compares identity", func(t *testing.T) {
		ds := newFakeStore()
		f := newLinkFixture(t, ds, gitSource)
		listed := []string{manualName}
		res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{
			ServiceIDs: []string{f.manual},
			Deploy:     &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &listed},
		})
		if err != nil {
			t.Fatalf("LinkServices: %v", err)
		}
		if e := entry(t, res, f.manual); e.Status != LinkStatusLinked || e.DeployID == "" {
			t.Fatalf("listed-by-name %s = %+v, want linked with a deploy", f.manual, e)
		}
	})
}

// A deploy that waits behind one in progress is linked_deploy_queued, with
// no deployId; the build it will ship is still the response's.
func TestLinkServicesReportsAQueuedDeploy(t *testing.T) {
	ds := newDeferringStore()
	f := newLinkFixture(t, ds.fakeStore, builtGitSource(ds.fakeStore))
	f.svc.Store = ds
	f.svc.Commits = headResolver{hash: "c1"}
	if _, err := ds.CreateDeploy(context.Background(), f.auto, store.TriggerAPI, "", 5, store.CommitInfo{}, ""); err != nil {
		t.Fatal(err)
	}
	res, err := f.svc.LinkServices(context.Background(), f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto, f.auto2}})
	if err != nil {
		t.Fatalf("LinkServices: %v", err)
	}
	if e := entry(t, res, f.auto); e.Status != LinkStatusLinkedDeployQueued || e.DeployID != "" || e.Error != "" {
		t.Errorf("busy service = %+v, want linked_deploy_queued with no deployId", e)
	}
	if e := entry(t, res, f.auto2); e.Status != LinkStatusLinked || e.DeployID == "" {
		t.Errorf("idle service = %+v, want linked with a deploy", e)
	}
	if res.Build == nil {
		t.Error("build = nil, want the reused build")
	}
}

// An image source's services deploy its image, and Render's response then
// has no build; one with no image yet starts no deploy and says why.
func TestLinkServicesFromAnImageSource(t *testing.T) {
	ctx := context.Background()
	ds := newFakeStore()
	f := newLinkFixture(t, ds, imageSource("registry.local/img@sha256:v1"))
	res, err := f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto}})
	if err != nil {
		t.Fatalf("LinkServices: %v", err)
	}
	if e := entry(t, res, f.auto); res.Build != nil || e.Status != LinkStatusLinked || e.DeployID == "" || ds.builds[f.auto] != "registry.local/img@sha256:v1" {
		t.Fatalf("image source = %+v, %+v (build %q), want a deploy of the image and no build", res.Build, e, ds.builds[f.auto])
	}

	ds = newFakeStore()
	f = newLinkFixture(t, ds, imageSource(""))
	res, err = f.svc.LinkServices(ctx, f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto}})
	if err != nil {
		t.Fatalf("LinkServices: %v", err)
	}
	if e := entry(t, res, f.auto); res.Build != nil || e.Status != LinkStatusLinkedDeployNotStarted || !strings.Contains(e.Error, "has not built yet") || e.DeploySkippedReason != "" {
		t.Fatalf("unpulled image source = %+v, %+v; want linked_deploy_not_started with why", res.Build, e)
	}
}

// signedIn is a request by a signed-in member, whom the fixture's checker
// decides about.
func signedIn() context.Context {
	return core.WithWorkspace(core.WithIdentity(context.Background(), core.Identity{Subject: "member", Method: core.MethodSession}), linkTenant)
}

// operateDenier refuses can_operate (to deploy or build) and allows the
// rest: the fixture's checker sees the workspace, not the service.
type operateDenier struct{}

func (operateDenier) Check(_ context.Context, _, relation, _ string) (bool, error) {
	return relation != core.RelCanOperate, nil
}

// A refused build leaves the links standing: each service that was to
// deploy is linked_deploy_not_started with the refusal.
func TestLinkServicesKeepsTheLinksWhenTheBuildIsRefused(t *testing.T) {
	ds := newFakeStore()
	f := newLinkFixture(t, ds, gitSource)
	f.svc.Base.Authz = operateDenier{}
	res, err := f.svc.LinkServices(signedIn(), f.bds, LinkServicesRequest{ServiceIDs: []string{f.auto, f.manual}})
	if err != nil {
		t.Fatalf("LinkServices: %v", err)
	}
	if e := entry(t, res, f.auto); e.Status != LinkStatusLinkedDeployNotStarted || e.Error == "" || e.DeploySkippedReason != "" {
		t.Errorf("auto = %+v, want linked_deploy_not_started with the refusal", e)
	}
	if e := entry(t, res, f.manual); e.Status != LinkStatusLinked {
		t.Errorf("manual = %+v, want linked", e)
	}
	if res.Build != nil || len(ds.byApp[f.bds]) != 0 {
		t.Errorf("build = %+v (%d carrier rows), want none", res.Build, len(ds.byApp[f.bds]))
	}
}

// REST and GraphQL answer the same entries for the same input.
func TestLinkServicesRESTAndGraphQLAgree(t *testing.T) {
	type shape struct {
		Status, Reason string
		Deployed       bool
		Failed         bool
	}
	shapes := func(f *linkFixture, services []LinkedService) map[string]shape {
		out := map[string]shape{}
		names := map[string]string{f.auto: "auto", f.manual: "manual", f.susp: "susp", f.other: "other"}
		for _, e := range services {
			out[names[e.ServiceID]] = shape{e.Status, e.DeploySkippedReason, e.DeployID != "", e.Error != ""}
		}
		return out
	}
	body := func(f *linkFixture) []string { return []string{f.auto, f.manual, f.susp, f.other} }

	rf := newLinkFixture(t, newFakeStore(), gitSource)
	mux := http.NewServeMux()
	rf.svc.RegisterREST(mux)
	payload, _ := json.Marshal(map[string]any{"serviceIds": body(rf)})
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/build-sources/"+rf.bds+"/services", strings.NewReader(string(payload))))
	if rec.Code != http.StatusOK {
		t.Fatalf("REST = %d %s", rec.Code, rec.Body)
	}
	var restRes LinkServicesResult
	if err := json.Unmarshal(rec.Body.Bytes(), &restRes); err != nil {
		t.Fatal(err)
	}
	if restRes.Build == nil {
		t.Fatalf("REST build missing: %s", rec.Body)
	}

	gf := newLinkFixture(t, newFakeStore(), gitSource)
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: gf.svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: gf.svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	quoted, _ := json.Marshal(body(gf))
	gql := graphql.Do(graphql.Params{Schema: schema, Context: context.Background(), RequestString: `mutation { linkServicesToBuildSource(buildSourceId:"` + gf.bds + `", serviceIds:` + string(quoted) + `) { build { id } services { serviceId status deployId deploySkippedReason error } } }`})
	if gql.HasErrors() {
		t.Fatal(gql.Errors)
	}
	encoded, _ := json.Marshal(gql.Data.(map[string]any)["linkServicesToBuildSource"])
	var gqlRes struct {
		Build    *struct{ ID string } `json:"build"`
		Services []LinkedService      `json:"services"`
	}
	if err := json.Unmarshal(encoded, &gqlRes); err != nil {
		t.Fatal(err)
	}
	if gqlRes.Build == nil || !strings.HasPrefix(gqlRes.Build.ID, "bld-") {
		t.Fatalf("GraphQL build = %s", encoded)
	}
	rest, gq := shapes(rf, restRes.Services), shapes(gf, gqlRes.Services)
	if len(rest) != 4 || fmt.Sprint(rest) != fmt.Sprint(gq) {
		t.Fatalf("REST entries %v, GraphQL entries %v; want the same four", rest, gq)
	}
}
