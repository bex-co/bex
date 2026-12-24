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

package envgroups

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Render: "Use the Link dropdown to choose how to apply the change… If you
// select Link only, your service uses the group's values on its next
// deploy" (render.com/docs/configure-environment-variables, read
// 2026-12-01). Its dashboard sends the choice as deployMode on
// addEnvGroupToServiceV2 and removeEnvGroupFromServiceV2, preselecting the
// first choice with Auto-Deploy on and "Link only" with it off (w4/m740).
// w32/m423 had read the 2026-11-16 wording, which named no choice, as "a link
// deploys whatever the Auto-Deploy setting".

// trackedRepoApp is repoApp with the control-plane labels that give a service
// deploy history, so a test can count the deploy rows a write opens.
func trackedRepoApp(name string, autoDeploy bool) *appv1alpha1.App {
	a := repoApp(name, autoDeploy)
	a.Labels = managedApp(name).Labels
	return a
}

// trackedStaticSite is a store-managed repo-backed static site.
func trackedStaticSite(name string, autoDeploy bool) *appv1alpha1.App {
	a := trackedRepoApp(name, autoDeploy)
	a.Spec.Type = appv1alpha1.TypeStaticSite
	a.Spec.PublishPath = "dist"
	return a
}

// trackedBuildSource is a store-managed git build source carrier.
func trackedBuildSource(name string) *appv1alpha1.App {
	a := trackedRepoApp(name, true)
	a.Spec.Type = appv1alpha1.TypeBuildSource
	return a
}

// recordedService is a service over apps whose rollouts land in rec.
func recordedService(rec *recordingDeploys, apps ...*appv1alpha1.App) *Service {
	objs := make([]client.Object, len(apps))
	for i, a := range apps {
		objs[i] = a
	}
	svc := newService(newFakeStore(), objs...)
	svc.Rollout = &rollout.Tracker{Store: rec}
	return svc
}

// rebuilds records each rebuild and build-source build the service starts.
func rebuilds(svc *Service) *[]string {
	var started []string
	svc.RebuildService = func(_ context.Context, id string) (string, error) {
		started = append(started, "rebuild "+id)
		return "dep-rebuild-" + id, nil
	}
	svc.BuildBuildSource = func(_ context.Context, id string) (string, error) {
		started = append(started, "build "+id)
		return "bld-" + id, nil
	}
	return &started
}

// wantRunsGroup fails unless the service's running spec mounts gid, with
// nothing left staged for it.
func wantRunsGroup(t *testing.T, a *appv1alpha1.App, gid string) {
	t.Helper()
	if !slices.Contains(a.Spec.EnvFromSecrets, envSecretName(gid)) || !slices.Contains(a.Spec.FilesFromSecrets, filesSecretName(gid)) {
		t.Fatalf("spec does not mount group %s: env %v files %v", gid, a.Spec.EnvFromSecrets, a.Spec.FilesFromSecrets)
	}
	if staged := a.Annotations[appv1alpha1.AnnotationPendingGroupLinks]; staged != "" {
		t.Fatalf("the link is still staged for the next deploy: %s", staged)
	}
}

// wantStaged fails unless a still runs its release while the link (linked) or
// unlink of gid waits for the next one, which carries it.
func wantStaged(t *testing.T, before, a *appv1alpha1.App, gid string, linked bool) {
	t.Helper()
	if a.Spec.RestartedAt != before.Spec.RestartedAt || !slices.Equal(a.Spec.EnvFromSecrets, before.Spec.EnvFromSecrets) {
		t.Fatalf("the change reached the running release: before %+v, after %+v", before.Spec, a.Spec)
	}
	if mountsGroup(a, gid) != linked {
		t.Fatalf("mountsGroup = %v, want the staged change to read as %v", !linked, linked)
	}
	next := a.DeepCopy()
	rollout.PrepareGroupRefsForRelease(next)
	if slices.Contains(next.Spec.EnvFromSecrets, envSecretName(gid)) != linked {
		t.Fatalf("the next release's refs %v do not carry the change", next.Spec.EnvFromSecrets)
	}
}

// An owner's link applies the mode chosen, on a repo-backed web service and
// static site whose Auto-Deploy is off: "Link only" opens nothing and the
// next deploy carries the group, "Link and deploy" rolls the served build in
// one recorded deploy, and "Link, rebuild, and deploy" starts a rebuild whose
// release carries the staged link.
func TestAnOwnersLinkAppliesTheChosenMode(t *testing.T) {
	for name, app := range map[string]func() *appv1alpha1.App{
		"web service": func() *appv1alpha1.App { return trackedRepoApp("off", false) },
		"static site": func() *appv1alpha1.App { return trackedStaticSite("off", false) },
	} {
		t.Run(name, func(t *testing.T) {
			for _, mode := range []DeployMode{DeployModeNoDeploy, DeployModeDeployOnly, DeployModeBuildAndDeploy} {
				t.Run(string(mode), func(t *testing.T) {
					ctx := testCtx()
					rec := &recordingDeploys{}
					svc := recordedService(rec, app())
					started := rebuilds(svc)
					group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
						Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "MESSAGE", Value: "grp-v1", ValueSet: true}},
					})
					if err != nil {
						t.Fatalf("create group: %v", err)
					}
					before := getApp(t, svc.Client, "off")

					_, err = svc.LinkService(ctx, group.ID, "off", mode)
					if name == "static site" && mode == DeployModeDeployOnly {
						if !errors.Is(err, core.ErrBadRequest) || mountsGroup(getApp(t, svc.Client, "off"), group.ID) {
							t.Fatalf("static DEPLOY_ONLY link = %v; want refusal before staging", err)
						}
						return
					}
					if err != nil {
						t.Fatalf("link: %v", err)
					}
					linked := getApp(t, svc.Client, "off")
					switch mode {
					case DeployModeNoDeploy:
						if len(rec.rows) != 0 || len(*started) != 0 {
							t.Fatalf("Link only deployed: rows %+v, builds %v", rec.rows, *started)
						}
						wantStaged(t, before, linked, group.ID, true)
					case DeployModeDeployOnly:
						if len(rec.rows) != 1 || rec.rows[0].Trigger != store.TriggerConfigChange || rec.rows[0].AppID != "srv-off" || len(*started) != 0 {
							t.Fatalf("Link and deploy opened rows %+v, builds %v; want one config_change deploy of srv-off", rec.rows, *started)
						}
						wantRunsGroup(t, linked, group.ID)
						if got := linked.Annotations[appv1alpha1.AnnotationReleaseGeneration]; got != strconv.FormatInt(rec.rows[0].Generation, 10) {
							t.Fatalf("release generation %q, row generation %d: the row must name the release the operator adopts", got, rec.rows[0].Generation)
						}
					case DeployModeBuildAndDeploy:
						if len(rec.rows) != 0 || !slices.Equal(*started, []string{"rebuild srv-off"}) {
							t.Fatalf("Link, rebuild, and deploy: rows %+v, builds %v; want one rebuild of srv-off and no roll of its own", rec.rows, *started)
						}
						wantStaged(t, before, linked, group.ID, true)
					}
					if !slices.Contains(getGroup(t, svc, group.ID).ServiceLinks, "srv-off") {
						t.Fatal("the group does not list the linked service")
					}
				})
			}
		})
	}
}

// An owner's unlink applies its mode the same way, on a service running the
// group.
func TestAnOwnersUnlinkAppliesTheChosenMode(t *testing.T) {
	for _, mode := range []DeployMode{DeployModeNoDeploy, DeployModeDeployOnly, DeployModeBuildAndDeploy} {
		t.Run(string(mode), func(t *testing.T) {
			ctx := testCtx()
			rec := &recordingDeploys{}
			svc := recordedService(rec, trackedRepoApp("on", true))
			started := rebuilds(svc)
			group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			if _, err := svc.LinkService(ctx, group.ID, "on", DeployModeDeployOnly); err != nil {
				t.Fatalf("link: %v", err)
			}
			before := getApp(t, svc.Client, "on")
			rec.rows = nil

			if _, err := svc.UnlinkService(ctx, group.ID, "on", mode); err != nil {
				t.Fatalf("unlink: %v", err)
			}
			after := getApp(t, svc.Client, "on")
			switch mode {
			case DeployModeNoDeploy:
				if len(rec.rows) != 0 || len(*started) != 0 {
					t.Fatalf("Unlink only deployed: rows %+v, builds %v", rec.rows, *started)
				}
				wantStaged(t, before, after, group.ID, false)
			case DeployModeDeployOnly:
				if len(rec.rows) != 1 || rec.rows[0].AppID != "srv-on" || len(*started) != 0 || mountsGroup(after, group.ID) {
					t.Fatalf("Unlink and deploy: rows %+v, builds %v, spec %+v", rec.rows, *started, after.Spec)
				}
			case DeployModeBuildAndDeploy:
				if len(rec.rows) != 0 || !slices.Equal(*started, []string{"rebuild srv-on"}) {
					t.Fatalf("Unlink, rebuild, and deploy: rows %+v, builds %v", rec.rows, *started)
				}
				wantStaged(t, before, after, group.ID, false)
			}
			if slices.Contains(getGroup(t, svc, group.ID).ServiceLinks, "srv-on") {
				t.Fatal("the group still lists the unlinked service")
			}
		})
	}
}

// With no mode, a link and an unlink follow Render's dashboard default: the
// first choice for the service's kind with Auto-Deploy on, "Link only" with
// it off. REST always does, since Render's REST link and unlink take no mode.
func TestAnOmittedModeFollowsRendersDefault(t *testing.T) {
	builtFromSource := managedApp("off")
	builtFromSource.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "bds-carrier", Image: "registry/bds:1"}
	suspended := trackedRepoApp("off", true)
	suspended.Spec.Suspended = true
	for _, tc := range []struct {
		name string
		app  *appv1alpha1.App
		// rows is the deploys the link rolls itself, started the builds it
		// starts.
		rows    int
		started []string
		staged  bool
	}{
		{"repo-backed, auto-deploy on: rebuild", trackedRepoApp("off", true), 0, []string{"rebuild srv-off"}, true},
		{"static site, auto-deploy on: rebuild", trackedStaticSite("off", true), 0, []string{"rebuild srv-off"}, true},
		{"repo-backed, auto-deploy off: link only", trackedRepoApp("off", false), 0, nil, true},
		{"image-backed: deploy", managedApp("off"), 1, nil, false},
		{"built from a build source, auto-deploy off: link only", builtFromSource, 0, nil, true},
		{"suspended: link only", suspended, 0, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := &recordingDeploys{}
			svc := recordedService(rec, tc.app)
			started := rebuilds(svc)
			group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			before := getApp(t, svc.Client, "off")
			if res := serveREST(svc, http.MethodPost, "/v1/env-groups/"+group.ID+"/services/off", ""); res.Code != http.StatusOK {
				t.Fatalf("POST link = %d %s", res.Code, res.Body)
			}
			if len(rec.rows) != tc.rows || !slices.Equal(*started, tc.started) {
				t.Fatalf("rows %+v, builds %v; want %d rows and builds %v", rec.rows, *started, tc.rows, tc.started)
			}
			after := getApp(t, svc.Client, "off")
			if tc.staged {
				wantStaged(t, before, after, group.ID, true)
			} else {
				wantRunsGroup(t, after, group.ID)
			}
		})
	}
}

func TestLinkModesFollowServiceKind(t *testing.T) {
	const (
		build  = DeployModeBuildAndDeploy
		deploy = DeployModeDeployOnly
		none   = DeployModeNoDeploy
	)
	for _, tc := range []struct {
		name    string
		spec    appv1alpha1.AppSpec
		allowed []DeployMode
	}{
		{"web", appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Repo: "r"}, []DeployMode{build, deploy, none}},
		{"private", appv1alpha1.AppSpec{Type: appv1alpha1.TypePrivateService, Repo: "r"}, []DeployMode{build, deploy, none}},
		{"worker", appv1alpha1.AppSpec{Type: appv1alpha1.TypeBackgroundWorker, Repo: "r"}, []DeployMode{build, deploy, none}},
		{"cron", appv1alpha1.AppSpec{Type: appv1alpha1.TypeCronJob, Repo: "r"}, []DeployMode{build, deploy, none}},
		{"static", appv1alpha1.AppSpec{Type: appv1alpha1.TypeStaticSite, Repo: "r"}, []DeployMode{build, none}},
		{"image", appv1alpha1.AppSpec{Image: "nginx"}, []DeployMode{deploy, none}},
		{"from build source", appv1alpha1.AppSpec{BuildSource: &appv1alpha1.BuildSourceLink{Name: "source"}}, []DeployMode{deploy, none}},
		{"git build source", appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Repo: "r"}, []DeployMode{build, none}},
		{"image build source", appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Image: "nginx"}, []DeployMode{none}},
		{"suspended", appv1alpha1.AppSpec{Suspended: true, Repo: "r"}, []DeployMode{none}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := &appv1alpha1.App{Spec: tc.spec}
			for _, mode := range []DeployMode{build, deploy, none} {
				err := mode.validate(ownerDeployModes(app))
				if slices.Contains(tc.allowed, mode) {
					if err != nil {
						t.Errorf("%s was refused: %v", mode, err)
					}
				} else if !errors.Is(err, core.ErrBadRequest) {
					t.Errorf("%s = %v, want bad request", mode, err)
				}
			}
		})
	}
}

func TestImageLinkAndUnlinkRejectRebuildBeforeChangingTheLink(t *testing.T) {
	ctx := testCtx()
	deploys := &recordingDeploys{}
	svc := recordedService(deploys, managedApp("image"))
	started := rebuilds(svc)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatal(err)
	}
	check := func(err error, wantLinked bool) {
		t.Helper()
		var coded *core.CodedError
		if !errors.As(err, &coded) || !errors.Is(err, core.ErrBadRequest) || coded.Code != "ENV_GROUP_DEPLOY_MODE_INVALID" {
			t.Fatalf("rebuild mode returned %v, want a deploy-mode 400", err)
		}
		allowed, _ := coded.Params["allowedDeployModes"].([]string)
		if !slices.Equal(allowed, []string{"DEPLOY_ONLY", "NO_DEPLOY"}) {
			t.Errorf("offered modes = %v", allowed)
		}
		if len(*started) != 0 || len(deploys.rows) != 0 ||
			mountsGroup(getApp(t, svc.Client, "image"), group.ID) != wantLinked ||
			slices.Contains(getGroup(t, svc, group.ID).ServiceLinks, "srv-image") != wantLinked {
			t.Fatal("a refused deploy mode changed the link or started a release")
		}
	}

	_, err = svc.LinkService(ctx, group.ID, "image", DeployModeBuildAndDeploy)
	check(err, false)
	if _, err := svc.LinkService(ctx, group.ID, "image", DeployModeNoDeploy); err != nil {
		t.Fatal(err)
	}
	_, err = svc.UnlinkService(ctx, group.ID, "image", DeployModeBuildAndDeploy)
	check(err, true)
}

// The rule as a table: the mode each kind of service gets, asked for or not,
// and the gate a change nobody chose a mode for keeps.
func TestWhichModeALinkApplies(t *testing.T) {
	buildSource := appv1alpha1.AppSpec{Type: appv1alpha1.TypeBuildSource, Repo: "r", AutoDeploy: true}
	off := appv1alpha1.AppSpec{Repo: "r"}
	on := appv1alpha1.AppSpec{Repo: "r", AutoDeploy: true}
	image := appv1alpha1.AppSpec{Image: "nginx"}
	fromSource := appv1alpha1.AppSpec{Image: "nginx", BuildSource: &appv1alpha1.BuildSourceLink{Name: "bds"}}
	fromSourceOn := appv1alpha1.AppSpec{Image: "nginx", BuildSource: &appv1alpha1.BuildSourceLink{Name: "bds"}, AutoDeploy: true}
	asleep := appv1alpha1.AppSpec{Repo: "r", AutoDeploy: true, Suspended: true}
	const (
		build  = DeployModeBuildAndDeploy
		deploy = DeployModeDeployOnly
		none   = DeployModeNoDeploy
	)
	for _, tc := range []struct {
		name      string
		spec      appv1alpha1.AppSpec
		requested DeployMode
		want      DeployMode
	}{
		{"auto-deploy on, default", on, "", build},
		{"auto-deploy off, default", off, "", none},
		{"auto-deploy off, deploy asked", off, deploy, deploy},
		{"auto-deploy off, rebuild asked", off, build, build},
		{"auto-deploy on, link only asked", on, none, none},
		{"image-backed, default", image, "", deploy},
		{"image-backed, link only asked", image, none, none},
		{"built from a build source, default", fromSource, "", none},
		{"built from a build source, auto-deploy on, default", fromSourceOn, "", deploy},
		{"build source, default", buildSource, "", none},
		{"build source, rebuild asked", buildSource, build, build},
		{"suspended, default", asleep, "", none},
	} {
		if got := ownerMode(&appv1alpha1.App{Spec: tc.spec}, tc.requested); got != tc.want {
			t.Errorf("%s: ownerMode = %q, want %q", tc.name, got, tc.want)
		}
	}
	for _, tc := range []struct {
		name string
		spec appv1alpha1.AppSpec
		want DeployMode
	}{
		{"auto-deploy off", off, none},
		{"auto-deploy on", on, deploy},
		{"image-backed", image, deploy},
		{"built from a build source, auto-deploy off", fromSource, none},
		{"built from a build source, auto-deploy on", fromSourceOn, deploy},
		{"build source", buildSource, none},
	} {
		if got := gatedMode(&appv1alpha1.App{Spec: tc.spec}); got != tc.want {
			t.Errorf("%s: gatedMode = %q, want %q", tc.name, got, tc.want)
		}
	}
}

// A build source links for its next build unless the owner asks to rebuild
// it ("Link and rebuild"), which builds the source itself (w2/m254).
func TestABuildSourceLinksForItsNextBuildOrRebuilds(t *testing.T) {
	for _, mode := range []DeployMode{"", DeployModeNoDeploy, DeployModeDeployOnly, DeployModeBuildAndDeploy} {
		t.Run(string(mode), func(t *testing.T) {
			rec := &recordingDeploys{}
			svc := recordedService(rec, trackedBuildSource("bds"))
			started := rebuilds(svc)
			group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			before := getApp(t, svc.Client, "bds")
			got, err := svc.LinkService(core.WithBuildSources(testCtx()), group.ID, "bds", mode)
			if mode == DeployModeDeployOnly {
				if !errors.Is(err, core.ErrBadRequest) || len(*started) != 0 || mountsGroup(getApp(t, svc.Client, "bds"), group.ID) {
					t.Fatalf("build-source DEPLOY_ONLY link = %v, want refusal before staging", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("link: %v", err)
			}
			var want []string
			var wantStarted LinkStarted
			if mode == DeployModeBuildAndDeploy {
				want = []string{"build srv-bds"}
				wantStarted = LinkStarted{BuildID: "bld-srv-bds"}
			}
			if len(rec.rows) != 0 || !slices.Equal(*started, want) {
				t.Fatalf("rows %+v, builds %v; want no roll and builds %v", rec.rows, *started, want)
			}
			// The dashboard opens the build a "Link and rebuild" started (w4/773).
			if got != wantStarted {
				t.Fatalf("the link answered it started %+v, want %+v", got, wantStarted)
			}
			wantStaged(t, before, getApp(t, svc.Client, "bds"), group.ID, true)
		})
	}
}

// A rebuild the deploys verb refuses comes back as the link's error after the
// link is recorded, as Render's dashboard reports "Linked …" and then "We
// weren't able to trigger a deploy": the service takes the group at its next
// deploy.
func TestARefusedRebuildLeavesTheLinkForTheNextDeploy(t *testing.T) {
	svc := recordedService(&recordingDeploys{}, trackedRepoApp("on", true))
	refused := errors.New("billing refused")
	svc.RebuildService = func(context.Context, string) (string, error) { return "", refused }
	group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	before := getApp(t, svc.Client, "on")
	if _, err := svc.LinkService(testCtx(), group.ID, "on", ""); !errors.Is(err, refused) {
		t.Fatalf("link = %v, want the rebuild's refusal", err)
	}
	if !slices.Contains(getGroup(t, svc, group.ID).ServiceLinks, "srv-on") {
		t.Fatal("the link must stay recorded")
	}
	wantStaged(t, before, getApp(t, svc.Client, "on"), group.ID, true)

	// A create names such a service pending instead of failing the create.
	created, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "created", ServiceIDs: []string{"on"}})
	if err != nil {
		t.Fatalf("create with serviceIds: %v", err)
	}
	if !slices.Equal(created.PendingServiceIDs, []string{"srv-on"}) {
		t.Fatalf("pendingServiceIds = %v, want the service whose rebuild was refused", created.PendingServiceIDs)
	}
}

// GraphQL answers a rebuild refused after the link or unlink stood beside the
// change, as Render's dashboard reports "Linked … We weren't able to trigger
// a deploy. <reason>" (w4/777): the change stays, nothing opened, and the
// reason is the refusal's own. Render gives that warning only for a refusal
// it has a reason for, so one with no public message stays the call's error,
// and REST and MCP answer the refusal as they did.
func TestARefusedRebuildIsAnsweredBesideTheChange(t *testing.T) {
	refusal := core.NewBillingEnforcedError()
	setup := func(t *testing.T, app *appv1alpha1.App, refused error) (*Service, string) {
		t.Helper()
		svc := recordedService(&recordingDeploys{}, app)
		svc.RebuildService = func(context.Context, string) (string, error) { return "", refused }
		svc.BuildBuildSource = func(context.Context, string) (string, error) { return "", refused }
		group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
		if err != nil {
			t.Fatalf("create group: %v", err)
		}
		return svc, group.ID
	}
	// answer runs one mutation and returns its errors and what it answered.
	// The context lets a build source be linked as well.
	answer := func(t *testing.T, svc *Service, field string) ([]string, map[string]any) {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: *envGroupSchema(t, svc), Context: core.WithBuildSources(testCtx()),
			RequestString: `mutation { answered: ` + field + ` { deployId buildId rolloutError } }`})
		var errs []string
		for _, e := range res.Errors {
			errs = append(errs, e.Message)
		}
		data, _ := res.Data.(map[string]any)
		answered, _ := data["answered"].(map[string]any)
		return errs, answered
	}
	wantBeside := func(t *testing.T, errs []string, answered map[string]any) {
		t.Helper()
		if len(errs) > 0 {
			t.Fatalf("the call failed with %v, want the change answered", errs)
		}
		if answered["rolloutError"] != refusal.Error() || answered["deployId"] != nil || answered["buildId"] != nil {
			t.Fatalf("answered %v, want rolloutError %q and nothing started", answered, refusal.Error())
		}
	}

	t.Run("a link", func(t *testing.T) {
		svc, gid := setup(t, trackedRepoApp("on", true), refusal)
		before := getApp(t, svc.Client, "on")
		errs, answered := answer(t, svc, `linkEnvGroup(id: "`+gid+`", serviceId: "on", deployMode: BUILD_AND_DEPLOY)`)
		wantBeside(t, errs, answered)
		if !slices.Contains(getGroup(t, svc, gid).ServiceLinks, "srv-on") {
			t.Fatal("the link must stay recorded")
		}
		wantStaged(t, before, getApp(t, svc.Client, "on"), gid, true)
	})
	t.Run("an unlink", func(t *testing.T) {
		svc, gid := setup(t, trackedRepoApp("on", true), refusal)
		if _, err := svc.LinkService(testCtx(), gid, "on", DeployModeDeployOnly); err != nil {
			t.Fatalf("link: %v", err)
		}
		before := getApp(t, svc.Client, "on")
		errs, answered := answer(t, svc, `unlinkEnvGroup(id: "`+gid+`", serviceId: "on", deployMode: BUILD_AND_DEPLOY)`)
		wantBeside(t, errs, answered)
		if slices.Contains(getGroup(t, svc, gid).ServiceLinks, "srv-on") {
			t.Fatal("the unlink must stay recorded")
		}
		wantStaged(t, before, getApp(t, svc.Client, "on"), gid, false)
	})
	t.Run("a build source's link and rebuild", func(t *testing.T) {
		svc, gid := setup(t, trackedBuildSource("bds"), refusal)
		errs, answered := answer(t, svc, `linkEnvGroup(id: "`+gid+`", serviceId: "bds", deployMode: BUILD_AND_DEPLOY)`)
		wantBeside(t, errs, answered)
		if !slices.Contains(getGroup(t, svc, gid).ServiceLinks, "srv-bds") {
			t.Fatal("the link must stay recorded")
		}
	})
	t.Run("a refusal with no public message stays the error", func(t *testing.T) {
		svc, gid := setup(t, trackedRepoApp("on", true), errors.New("dial tcp: connection refused"))
		errs, answered := answer(t, svc, `linkEnvGroup(id: "`+gid+`", serviceId: "on", deployMode: BUILD_AND_DEPLOY)`)
		if len(errs) == 0 || answered != nil {
			t.Fatalf("answered %v (errors %v), want the error", answered, errs)
		}
	})
	t.Run("a refused link stays the error", func(t *testing.T) {
		svc, gid := setup(t, trackedRepoApp("on", true), refusal)
		errs, _ := answer(t, svc, `linkEnvGroup(id: "`+gid+`", serviceId: "nope", deployMode: BUILD_AND_DEPLOY)`)
		if len(errs) == 0 {
			t.Fatal("a link to a missing service answered no error")
		}
	})
	t.Run("REST and MCP answer the refusal", func(t *testing.T) {
		svc, gid := setup(t, trackedRepoApp("on", true), refusal)
		// REST takes the dashboard's default, a rebuild on this service.
		rec := serveREST(svc, http.MethodPost, "/v1/env-groups/"+gid+"/services/on", "")
		if rec.Code == http.StatusOK || !strings.Contains(rec.Body.String(), refusal.Error()) {
			t.Fatalf("REST link = %d %s, want the refusal", rec.Code, rec.Body)
		}
		res, err := mcpSession(t, svc).CallTool(testCtx(), &mcp.CallToolParams{
			Name: "unlink_env_group", Arguments: map[string]any{"id": gid, "serviceId": "on", "deployMode": "BUILD_AND_DEPLOY"},
		})
		if err == nil && (res == nil || !res.IsError) {
			t.Fatalf("MCP unlink answered %+v, want the refusal", res)
		}
	})
}

// A mode Render does not have is refused before anything is read or written.
func TestAnUnknownModeIsRefused(t *testing.T) {
	svc := recordedService(&recordingDeploys{}, trackedRepoApp("on", true))
	group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	for name, call := range map[string]func() error{
		"link": func() error {
			_, err := svc.LinkService(testCtx(), group.ID, "on", "deploy")
			return err
		},
		"unlink": func() error {
			_, err := svc.UnlinkService(testCtx(), group.ID, "on", "BUILD")
			return err
		},
	} {
		var coded *core.CodedError
		if err := call(); !errors.As(err, &coded) || coded.Code != "ENV_GROUP_DEPLOY_MODE_INVALID" || !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("%s = %v, want ENV_GROUP_DEPLOY_MODE_INVALID (400)", name, err)
		}
	}
	if links := getGroup(t, svc, group.ID).ServiceLinks; len(links) != 0 {
		t.Fatalf("a refused link wrote links %v", links)
	}
}

// A link refuses a mode Render does not have on every service kind, as an
// unlink does: ownerMode resolves the effective mode only for a requested
// mode that validates, so an unknown one is never laundered into NO_DEPLOY
// on a suspended service or a build source. Either verb refuses before
// anything is written, and a refused unlink leaves the link standing.
func TestAnUnknownModeIsRefusedOnEveryServiceKind(t *testing.T) {
	apps := map[string]func() *appv1alpha1.App{
		"suspended web service": func() *appv1alpha1.App {
			a := trackedRepoApp("off", false)
			a.Spec.Suspended = true
			return a
		},
		"build source": func() *appv1alpha1.App { return trackedBuildSource("bds") },
	}
	serviceName := map[string]string{
		"suspended web service": "off",
		"build source":          "bds",
	}
	wantRefused := func(t *testing.T, err error, verb string) {
		t.Helper()
		var coded *core.CodedError
		if err == nil {
			t.Fatalf("%s took an unknown mode", verb)
		} else if !errors.As(err, &coded) || coded.Code != "ENV_GROUP_DEPLOY_MODE_INVALID" || !errors.Is(err, core.ErrBadRequest) {
			t.Fatalf("%s = %v, want ENV_GROUP_DEPLOY_MODE_INVALID (400)", verb, err)
		}
	}
	ctxFor := func(name string) context.Context {
		if name == "build source" {
			return core.WithBuildSources(testCtx())
		}
		return testCtx()
	}
	for name, makeApp := range apps {
		t.Run(name+" link", func(t *testing.T) {
			rec := &recordingDeploys{}
			svc := recordedService(rec, makeApp())
			group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			_, err = svc.LinkService(ctxFor(name), group.ID, serviceName[name], "BOGUS")
			wantRefused(t, err, "link")
			if links := getGroup(t, svc, group.ID).ServiceLinks; len(links) != 0 {
				t.Fatalf("a refused link wrote links %v", links)
			}
			if len(rec.rows) != 0 {
				t.Fatalf("a refused link opened deploys %+v", rec.rows)
			}
		})
		t.Run(name+" unlink", func(t *testing.T) {
			rec := &recordingDeploys{}
			svc := recordedService(rec, makeApp())
			group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			if _, err := svc.LinkService(ctxFor(name), group.ID, serviceName[name], DeployModeNoDeploy); err != nil {
				t.Fatalf("stage the link: %v", err)
			}
			rec.rows = nil
			_, err = svc.UnlinkService(ctxFor(name), group.ID, serviceName[name], "BOGUS")
			wantRefused(t, err, "unlink")
			if links := getGroup(t, svc, group.ID).ServiceLinks; len(links) != 1 {
				t.Fatalf("a refused unlink moved the link: links %v", links)
			}
			if len(rec.rows) != 0 {
				t.Fatalf("a refused unlink opened deploys %+v", rec.rows)
			}
		})
	}
	// MCP's deployMode is a JSON-schema hint, not a gate: a raw string
	// reaches the verb, so a suspended link must refuse it there.
	t.Run("suspended MCP link", func(t *testing.T) {
		a := trackedRepoApp("off", false)
		a.Spec.Suspended = true
		svc := recordedService(&recordingDeploys{}, a)
		group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
		if err != nil {
			t.Fatalf("create group: %v", err)
		}
		res, err := mcpSession(t, svc).CallTool(testCtx(), &mcp.CallToolParams{
			Name: "link_env_group", Arguments: map[string]any{"id": group.ID, "serviceId": "off", "deployMode": "BOGUS"},
		})
		if err == nil && (res == nil || !res.IsError) {
			t.Fatalf("a suspended MCP link took deployMode BOGUS")
		}
		if links := getGroup(t, svc, group.ID).ServiceLinks; len(links) != 0 {
			t.Fatalf("a refused MCP link wrote links %v", links)
		}
	})
}

// Authorization runs before deployMode validation, on both verbs: a caller
// who may not touch the service or the group learns that (403/404), not that
// their mode string is unknown (400). The mode check stays where an
// authorized caller still meets it — before anything is read or written
// (TestAnUnknownModeIsRefused) — it just stops masking the authz answer.
func TestAnUnknownModeStillAuthorizesFirst(t *testing.T) {
	resolver := coretest.Members{"dana": {"tea-a", "tea-b"}}
	newSvc := func(objs ...client.Object) *Service {
		return withGroups(&Service{
			Base:  &core.Base{Client: fakeClient(objs...), Namespace: "default", Workspace: resolver},
			Store: newFakeStore(),
		})
	}
	ctx := core.WithIdentity(testCtx(), core.Identity{Subject: "dana", Method: "session"})

	t.Run("unknown service", func(t *testing.T) {
		svc := newSvc(ownedApp("web", "tea-a"))
		group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "alpha-secrets", OwnerID: "tea-a"})
		if err != nil {
			t.Fatalf("create group: %v", err)
		}
		if _, err := svc.LinkService(ctx, group.ID, "no-such-service", "BOGUS"); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("link an unknown service with a bad mode = %v, want ErrNotFound", err)
		}
		if _, err := svc.UnlinkService(ctx, group.ID, "no-such-service", "BOGUS"); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("unlink an unknown service with a bad mode = %v, want ErrNotFound", err)
		}
	})

	t.Run("foreign group", func(t *testing.T) {
		svc := newSvc(ownedApp("web", "tea-a"))
		group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "bravo-secrets", OwnerID: "tea-b"})
		if err != nil {
			t.Fatalf("create group: %v", err)
		}
		if _, err := svc.LinkService(ctx, group.ID, "web", "BOGUS"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("link a foreign group with a bad mode = %v, want ErrForbidden", err)
		}
		if _, err := svc.UnlinkService(ctx, group.ID, "web", "BOGUS"); !errors.Is(err, core.ErrForbidden) {
			t.Fatalf("unlink a foreign group with a bad mode = %v, want ErrForbidden", err)
		}
		got, err := svc.GetEnvGroup(ctx, group.ID)
		if err != nil {
			t.Fatalf("read the group back: %v", err)
		}
		if len(got.ServiceLinks) != 0 {
			t.Fatalf("a refused link wrote links %v", got.ServiceLinks)
		}
	})
}

// A group delete is Render's modify rule ("including deleting it"): a linked
// Auto-Deploy-off service keeps serving its release, and the next deploy
// drops the group.
func TestGroupDeleteStillWaitsOnAnAutoDeployOffService(t *testing.T) {
	ctx := testCtx()
	rec := &recordingDeploys{}
	svc := recordedService(rec, trackedRepoApp("off", false), trackedRepoApp("on", true))
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	for _, name := range []string{"off", "on"} {
		if _, err := svc.LinkService(ctx, group.ID, name, DeployModeDeployOnly); err != nil {
			t.Fatalf("link %s: %v", name, err)
		}
	}
	if len(rec.rows) != 2 {
		t.Fatalf("linking both services opened %d rows, want one each", len(rec.rows))
	}
	before := getApp(t, svc.Client, "off")

	if err := svc.DeleteEnvGroup(ctx, group.ID); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	if len(rec.rows) != 3 || rec.rows[2].AppID != "srv-on" {
		t.Fatalf("delete opened rows %+v, want one more, for the Auto-Deploy-on service only", rec.rows[2:])
	}
	after := getApp(t, svc.Client, "off")
	if after.Spec.RestartedAt != before.Spec.RestartedAt || mountsGroup(after, group.ID) {
		t.Fatalf("delete rolled the Auto-Deploy-off service or left it mounted: %+v %v", after.Spec, after.Annotations)
	}
	rollout.PrepareGroupRefsForRelease(after)
	if len(after.Spec.EnvFromSecrets)+len(after.Spec.FilesFromSecrets) != 0 {
		t.Fatalf("the next release must drop the deleted group: %+v", after.Spec)
	}
}

// An owner who unlinks a group from an Auto-Deploy-off service and then links
// it again with "Link and deploy" gets the group, deployed: the staged unlink
// must not ride the link's release and drop the group it just linked.
func TestRelinkingAfterAStagedUnlinkKeepsTheGroup(t *testing.T) {
	ctx := testCtx()
	rec := &recordingDeploys{}
	svc := recordedService(rec, trackedRepoApp("off", false))
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	if _, err := svc.LinkService(ctx, group.ID, "off", DeployModeDeployOnly); err != nil {
		t.Fatalf("link: %v", err)
	}
	if _, err := svc.UnlinkService(ctx, group.ID, "off", ""); err != nil {
		t.Fatalf("unlink: %v", err)
	}
	if staged := getApp(t, svc.Client, "off").Annotations[appv1alpha1.AnnotationPendingGroupLinks]; staged == "" {
		t.Fatal("fixture: the unlink should be staged")
	}

	svc.Base.Clock = func() time.Time { return time.Unix(2_000_000, 0).UTC() } // a later request
	if _, err := svc.LinkService(ctx, group.ID, "off", DeployModeDeployOnly); err != nil {
		t.Fatalf("relink: %v", err)
	}
	wantRunsGroup(t, getApp(t, svc.Client, "off"), group.ID)
	if len(rec.rows) != 2 {
		t.Fatalf("deploy rows = %d, want the link's and the relink's", len(rec.rows))
	}
}

// Another group's staged change still rides a link's release, as it rides
// any release the owner starts.
func TestALinksReleaseCarriesOtherStagedGroupChanges(t *testing.T) {
	ctx := testCtx()
	svc := recordedService(&recordingDeploys{}, trackedRepoApp("off", false))
	older, newer := twoGroups(t, svc)
	if err := svc.LinkEnvGroup(ctx, "a", "off"); err != nil { // a Blueprint sync's link waits
		t.Fatalf("sync link: %v", err)
	}
	if _, err := svc.LinkService(ctx, newer, "off", DeployModeDeployOnly); err != nil {
		t.Fatalf("link: %v", err)
	}
	a := getApp(t, svc.Client, "off")
	wantCreationOrder(t, a.Spec.EnvFromSecrets, a.Spec.FilesFromSecrets, older, newer)
	if staged := a.Annotations[appv1alpha1.AnnotationPendingGroupLinks]; staged != "" {
		t.Fatalf("the release left a change staged: %s", staged)
	}
}

// A link a Blueprint sync makes is not one Render documents a deploy for, so
// it keeps the Auto-Deploy gate (w4/m239).
func TestABlueprintSyncLinkStillWaitsOnAnAutoDeployOffService(t *testing.T) {
	ctx := testCtx()
	rec := &recordingDeploys{}
	svc := recordedService(rec, trackedRepoApp("off", false))
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	before := getApp(t, svc.Client, "off")

	if err := svc.LinkEnvGroup(ctx, "shared", "off"); err != nil {
		t.Fatalf("sync link: %v", err)
	}
	after := getApp(t, svc.Client, "off")
	if len(rec.rows) != 0 || after.Spec.RestartedAt != before.Spec.RestartedAt || len(after.Spec.EnvFromSecrets) != 0 {
		t.Fatalf("a sync link deployed: rows %d, spec %+v", len(rec.rows), after.Spec)
	}
	if !mountsGroup(after, group.ID) {
		t.Fatal("the sync link must stay staged for the next deploy")
	}
}

// A sync about to deploy the service links first, and that link waits for the
// sync's release whatever Auto-Deploy says, so the two are one deploy (w36/035).
func TestASaveOnlyBlueprintSyncLinkWaitsForTheSyncsOwnRelease(t *testing.T) {
	ctx := testCtx()
	rec := &recordingDeploys{}
	svc := recordedService(rec, trackedRepoApp("on", true))
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	before := getApp(t, svc.Client, "on")
	if err := svc.LinkEnvGroup(rollout.WithSaveOnly(ctx), "shared", "on"); err != nil {
		t.Fatalf("sync link: %v", err)
	}
	after := getApp(t, svc.Client, "on")
	if len(rec.rows) != 0 {
		t.Fatalf("the link opened %d deploys", len(rec.rows))
	}
	wantStaged(t, before, after, group.ID, true)
	rollout.PrepareGroupRefsForRelease(after)
	wantRunsGroup(t, after, group.ID)
}

// A service built from a build source with Auto-Deploy off opts out of the
// changes nobody chose a mode for, like a repo-backed service with it off:
// a Blueprint sync's link and a group delete's unlink stage instead of
// deploying (gatedMode; the dashboard already defaults these to "only",
// w1/m700).
func TestGatedChangesWaitOnABuildSourceBuiltServiceWithAutoDeployOff(t *testing.T) {
	ctx := testCtx()
	rec := &recordingDeploys{}
	fromSource := managedApp("off")
	fromSource.Spec.BuildSource = &appv1alpha1.BuildSourceLink{Name: "bds-carrier", Image: "registry/bds:1"}
	svc := recordedService(rec, fromSource)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
	if err != nil {
		t.Fatalf("create group: %v", err)
	}
	before := getApp(t, svc.Client, "off")

	if err := svc.LinkEnvGroup(ctx, "shared", "off"); err != nil {
		t.Fatalf("sync link: %v", err)
	}
	linked := getApp(t, svc.Client, "off")
	if len(rec.rows) != 0 || linked.Spec.RestartedAt != before.Spec.RestartedAt || len(linked.Spec.EnvFromSecrets) != 0 {
		t.Fatalf("a sync link deployed: rows %d, spec %+v", len(rec.rows), linked.Spec)
	}
	if !mountsGroup(linked, group.ID) {
		t.Fatal("the sync link must stay staged for the next deploy")
	}

	// Editing the group's values with Auto-Deploy off also leaves the service
	// pending instead of rolling it, matching repo-backed services and the
	// dashboard's groupDeploysOnChange (w1/m700).
	patchRes, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "K", Value: "v", ValueSet: true}}, SaveMode: SaveModeDeploy,
	})
	if err != nil {
		t.Fatalf("group write: %v", err)
	}
	if len(rec.rows) != 0 || getApp(t, svc.Client, "off").Spec.RestartedAt != before.Spec.RestartedAt {
		t.Fatalf("group write rolled the Auto-Deploy-off service: rows %d", len(rec.rows))
	}
	if len(patchRes.PendingServiceIDs) != 1 || patchRes.PendingServiceIDs[0] != "srv-off" {
		t.Fatalf("PendingServiceIDs = %v, want [srv-off]", patchRes.PendingServiceIDs)
	}

	if err := svc.DeleteEnvGroup(ctx, group.ID); err != nil {
		t.Fatalf("delete group: %v", err)
	}
	after := getApp(t, svc.Client, "off")
	if len(rec.rows) != 0 {
		t.Fatalf("a group delete deployed: rows %+v", rec.rows)
	}
	if after.Spec.RestartedAt != before.Spec.RestartedAt || mountsGroup(after, group.ID) {
		t.Fatalf("delete rolled the Auto-Deploy-off service or left it mounted: %+v %v", after.Spec, after.Annotations)
	}

	// An explicit DEPLOY_ONLY link still deploys when the owner asked for it.
	group2, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "explicit"})
	if err != nil {
		t.Fatalf("create second group: %v", err)
	}
	if _, err := svc.LinkService(ctx, group2.ID, "off", DeployModeDeployOnly); err != nil {
		t.Fatalf("explicit deploy link: %v", err)
	}
	if len(rec.rows) != 1 {
		t.Fatalf("explicit DEPLOY_ONLY link should deploy once, got %d rows", len(rec.rows))
	}
}

// A suspended service deploys nothing (w4/m234): an owner's link waits for
// its next deploy, whatever its Auto-Deploy setting, and a create names it
// pending.
func TestALinkOnASuspendedServiceWaitsAndIsReportedPending(t *testing.T) {
	for name, app := range map[string]*appv1alpha1.App{
		"auto-deploy off": trackedRepoApp("asleep", false),
		"auto-deploy on":  trackedRepoApp("asleep", true),
		"image-backed":    managedApp("asleep"),
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testCtx()
			app.Spec.Suspended = true
			rec := &recordingDeploys{}
			svc := recordedService(rec, app, managedApp("awake"))
			started := rebuilds(svc)

			group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"asleep", "awake"}})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			if !slices.Equal(group.PendingServiceIDs, []string{"srv-asleep"}) {
				t.Fatalf("pendingServiceIds = %v, want only the suspended service", group.PendingServiceIDs)
			}
			if len(rec.rows) != 1 || rec.rows[0].AppID != "srv-awake" || len(*started) != 0 {
				t.Fatalf("rows %+v, builds %v; want one deploy, of the running service only", rec.rows, *started)
			}
			asleep := getApp(t, svc.Client, "asleep")
			if asleep.Annotations[appv1alpha1.AnnotationReleaseGeneration] != "" {
				t.Fatalf("the suspended service's link was stamped as a release: %v", asleep.Annotations)
			}
			if !mountsGroup(asleep, group.ID) {
				t.Fatal("the held link must still read as mounted")
			}
		})
	}
}

// Every surface shares the one link path. REST takes Render's default (no
// mode), GraphQL and MCP the mode a caller sends, and an omitted one the same
// default: on an Auto-Deploy-off service the link waits, and a create names
// it pending.
func TestEveryLinkSurfaceAppliesTheMode(t *testing.T) {
	for _, surface := range []struct {
		name string
		// deploys is whether the call should deploy the Auto-Deploy-off
		// service; pending is what a create reports.
		deploys bool
		link    func(t *testing.T, svc *Service, gid string) (pending []string)
	}{
		{"REST link", false, func(t *testing.T, svc *Service, gid string) []string {
			if rec := serveREST(svc, http.MethodPost, "/v1/env-groups/"+gid+"/services/off", ""); rec.Code != http.StatusOK {
				t.Fatalf("POST link = %d %s", rec.Code, rec.Body)
			}
			return []string{"srv-off"}
		}},
		{"REST create", false, func(t *testing.T, svc *Service, _ string) []string {
			rec := serveREST(svc, http.MethodPost, "/v1/env-groups", `{"name":"created","serviceIds":["off"]}`)
			if rec.Code != http.StatusCreated {
				t.Fatalf("POST create = %d %s", rec.Code, rec.Body)
			}
			var body struct {
				PendingServiceIDs []string `json:"pendingServiceIds"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			return body.PendingServiceIDs
		}},
		{"GraphQL link, no mode", false, func(t *testing.T, svc *Service, gid string) []string {
			gqlLink(t, svc, `linkEnvGroup(id: "`+gid+`", serviceId: "off")`)
			return []string{"srv-off"}
		}},
		{"GraphQL link, DEPLOY_ONLY", true, func(t *testing.T, svc *Service, gid string) []string {
			gqlLink(t, svc, `linkEnvGroup(id: "`+gid+`", serviceId: "off", deployMode: DEPLOY_ONLY)`)
			return nil
		}},
		{"MCP link, no mode", false, func(t *testing.T, svc *Service, gid string) []string {
			callTool(t, mcpSession(t, svc), "link_env_group", map[string]any{"id": gid, "serviceId": "off"}, nil)
			return []string{"srv-off"}
		}},
		{"MCP link, DEPLOY_ONLY", true, func(t *testing.T, svc *Service, gid string) []string {
			callTool(t, mcpSession(t, svc), "link_env_group", map[string]any{"id": gid, "serviceId": "off", "deployMode": "DEPLOY_ONLY"}, nil)
			return nil
		}},
		{"MCP create", false, func(t *testing.T, svc *Service, _ string) []string {
			var created EnvGroupView
			callTool(t, mcpSession(t, svc), "create_env_group", map[string]any{"name": "created", "serviceIds": []string{"off"}}, &created)
			return created.PendingServiceIDs
		}},
	} {
		t.Run(surface.name, func(t *testing.T) {
			rec := &recordingDeploys{}
			svc := recordedService(rec, trackedRepoApp("off", false))
			group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			pending := surface.link(t, svc, group.ID)
			a := getApp(t, svc.Client, "off")
			if surface.deploys {
				if len(rec.rows) != 1 || rec.rows[0].AppID != "srv-off" {
					t.Fatalf("rows %+v, want one deploy of srv-off", rec.rows)
				}
				wantRunsGroup(t, a, group.ID)
				return
			}
			if len(rec.rows) != 0 || len(a.Spec.EnvFromSecrets) != 0 || a.Annotations[appv1alpha1.AnnotationPendingGroupLinks] == "" {
				t.Fatalf("the link deployed instead of waiting: rows %+v, spec %+v %v", rec.rows, a.Spec, a.Annotations)
			}
			if !slices.Equal(pending, []string{"srv-off"}) {
				t.Fatalf("pendingServiceIds = %v, want the Auto-Deploy-off service", pending)
			}
		})
	}
}

// Every surface's unlink takes the mode too, and each refuses a mode Render
// does not have the way it refuses any bad argument.
func TestEveryUnlinkSurfaceAppliesTheModeAndRefusesAnUnknownOne(t *testing.T) {
	setup := func(t *testing.T) (*Service, *recordingDeploys, string) {
		t.Helper()
		rec := &recordingDeploys{}
		svc := recordedService(rec, trackedRepoApp("off", false))
		group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
		if err != nil {
			t.Fatalf("create group: %v", err)
		}
		if _, err := svc.LinkService(testCtx(), group.ID, "off", DeployModeDeployOnly); err != nil {
			t.Fatalf("link: %v", err)
		}
		rec.rows = nil
		return svc, rec, group.ID
	}
	t.Run("GraphQL DEPLOY_ONLY", func(t *testing.T) {
		svc, rec, gid := setup(t)
		gqlLink(t, svc, `unlinkEnvGroup(id: "`+gid+`", serviceId: "off", deployMode: DEPLOY_ONLY)`)
		if len(rec.rows) != 1 || mountsGroup(getApp(t, svc.Client, "off"), gid) {
			t.Fatalf("rows %+v: the unlink did not deploy", rec.rows)
		}
	})
	t.Run("MCP DEPLOY_ONLY", func(t *testing.T) {
		svc, rec, gid := setup(t)
		callTool(t, mcpSession(t, svc), "unlink_env_group", map[string]any{"id": gid, "serviceId": "off", "deployMode": "DEPLOY_ONLY"}, nil)
		if len(rec.rows) != 1 || mountsGroup(getApp(t, svc.Client, "off"), gid) {
			t.Fatalf("rows %+v: the unlink did not deploy", rec.rows)
		}
	})
	t.Run("REST waits on an Auto-Deploy-off service", func(t *testing.T) {
		svc, rec, gid := setup(t)
		if res := serveREST(svc, http.MethodDelete, "/v1/env-groups/"+gid+"/services/off", ""); res.Code != http.StatusOK {
			t.Fatalf("DELETE link = %d %s", res.Code, res.Body)
		}
		a := getApp(t, svc.Client, "off")
		if len(rec.rows) != 0 || !slices.Contains(a.Spec.EnvFromSecrets, envSecretName(gid)) || mountsGroup(a, gid) {
			t.Fatalf("rows %+v, spec %+v: the unlink should wait for the next deploy", rec.rows, a.Spec)
		}
	})
	t.Run("GraphQL refuses an unknown mode", func(t *testing.T) {
		svc, _, gid := setup(t)
		for _, field := range []string{"linkEnvGroup", "unlinkEnvGroup"} {
			res := graphql.Do(graphql.Params{
				Schema: *envGroupSchema(t, svc), Context: testCtx(),
				RequestString: `mutation { ` + field + `(id: "` + gid + `", serviceId: "off", deployMode: REBUILD) { deployId } }`,
			})
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "REBUILD") {
				t.Fatalf("%s took deployMode REBUILD: %v", field, res.Errors)
			}
		}
	})
	t.Run("MCP refuses an unknown mode", func(t *testing.T) {
		svc, rec, gid := setup(t)
		for _, tool := range []string{"link_env_group", "unlink_env_group"} {
			res, err := mcpSession(t, svc).CallTool(testCtx(), &mcp.CallToolParams{
				Name: tool, Arguments: map[string]any{"id": gid, "serviceId": "off", "deployMode": "deploy"},
			})
			if err == nil && (res == nil || !res.IsError) {
				t.Fatalf("%s took deployMode deploy", tool)
			}
		}
		if len(rec.rows) != 0 || !mountsGroup(getApp(t, svc.Client, "off"), gid) {
			t.Fatal("a refused call changed the link")
		}
	})
}

// A link and an unlink answer what they started, which the dashboard opens
// as Render's does (w4/773: Render's addEnvGroupToServiceV2 answers {build
// deploy envGroup} and its Environment page opens that deploy): the deploy a
// "Link and deploy" roll opened, the rebuild a "Link, rebuild, and deploy"
// started, and nothing for "Link only", a suspended service or a link already
// in place.
func TestALinkAnswersWhatItStarted(t *testing.T) {
	suspended := func() *appv1alpha1.App {
		a := trackedRepoApp("off", true)
		a.Spec.Suspended = true
		return a
	}
	for _, tc := range []struct {
		name string
		app  func() *appv1alpha1.App
		mode string
		// deployID is what the link answers; "" reads as null.
		deployID string
	}{
		{"link only", func() *appv1alpha1.App { return trackedRepoApp("off", false) }, "NO_DEPLOY", ""},
		{"link and deploy", func() *appv1alpha1.App { return trackedRepoApp("off", false) }, "DEPLOY_ONLY", "dep-test"},
		{"link, rebuild, and deploy", func() *appv1alpha1.App { return trackedRepoApp("off", false) }, "BUILD_AND_DEPLOY", "dep-rebuild-srv-off"},
		{"a static site's link and deploy", func() *appv1alpha1.App { return trackedStaticSite("off", false) }, "BUILD_AND_DEPLOY", "dep-rebuild-srv-off"},
		{"an image-backed service's link and deploy", func() *appv1alpha1.App { return managedApp("off") }, "DEPLOY_ONLY", "dep-test"},
		{"a suspended service deploys nothing", suspended, "NO_DEPLOY", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			svc := recordedService(&recordingDeploys{}, tc.app())
			rebuilds(svc)
			group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			link := `linkEnvGroup(id: "` + group.ID + `", serviceId: "off", deployMode: ` + tc.mode + `)`
			started := gqlLink(t, svc, link)
			if want := nullable(tc.deployID); started["deployId"] != want || started["buildId"] != nil {
				t.Fatalf("link answered %v, want deployId %v and no buildId", started, want)
			}
			// A link already in place starts nothing.
			if again := gqlLink(t, svc, link); again["deployId"] != nil || again["buildId"] != nil {
				t.Fatalf("a repeated link answered %v, want nothing started", again)
			}
		})
	}
	for _, tc := range []struct {
		mode     string
		deployID string
	}{
		{"NO_DEPLOY", ""},
		{"DEPLOY_ONLY", "dep-test"},
		{"BUILD_AND_DEPLOY", "dep-rebuild-srv-on"},
	} {
		t.Run("unlink "+tc.mode, func(t *testing.T) {
			svc := recordedService(&recordingDeploys{}, trackedRepoApp("on", true))
			rebuilds(svc)
			group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			if _, err := svc.LinkService(testCtx(), group.ID, "on", DeployModeDeployOnly); err != nil {
				t.Fatalf("link: %v", err)
			}
			unlink := `unlinkEnvGroup(id: "` + group.ID + `", serviceId: "on", deployMode: ` + tc.mode + `)`
			if started := gqlLink(t, svc, unlink); started["deployId"] != nullable(tc.deployID) || started["buildId"] != nil {
				t.Fatalf("unlink answered %v, want deployId %q", started, tc.deployID)
			}
			if again := gqlLink(t, svc, unlink); again["deployId"] != nil {
				t.Fatalf("a repeated unlink answered %v, want nothing started", again)
			}
		})
	}
	// A build source's build reaches GraphQL as buildId.
	schema, err := graphql.NewSchema(graphql.SchemaConfig{Query: graphql.NewObject(graphql.ObjectConfig{
		Name: "Query",
		Fields: graphql.Fields{"built": &graphql.Field{Type: envGroupLinkResultGQLType, Resolve: func(graphql.ResolveParams) (any, error) {
			return linkAnswer(LinkStarted{BuildID: "bld-1"}, nil)
		}}},
	})})
	if err != nil {
		t.Fatal(err)
	}
	res := graphql.Do(graphql.Params{Schema: schema, RequestString: `{ built { deployId buildId rolloutError } }`})
	built, _ := res.Data.(map[string]any)["built"].(map[string]any)
	if built["buildId"] != "bld-1" || built["deployId"] != nil || built["rolloutError"] != nil {
		t.Fatalf("answered %v (errors %v), want buildId bld-1 and nothing else", res.Data, res.Errors)
	}
}

// nullable is GraphQL's reading of an optional id: null for "".
func nullable(id string) any {
	if id == "" {
		return nil
	}
	return id
}

// gqlLink runs one link or unlink mutation, fails on any error, and returns
// what it answered it started: {deployId, buildId}.
func gqlLink(t *testing.T, svc *Service, field string) map[string]any {
	t.Helper()
	res := graphql.Do(graphql.Params{Schema: *envGroupSchema(t, svc), Context: testCtx(), RequestString: `mutation { started: ` + field + ` { deployId buildId } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("%s: %v", field, res.Errors)
	}
	started, _ := res.Data.(map[string]any)["started"].(map[string]any)
	return started
}

// getGroup reads group gid back, failing the test on an error.
func getGroup(t *testing.T, svc *Service, gid string) EnvGroupView {
	t.Helper()
	g, err := svc.GetEnvGroup(testCtx(), gid)
	if err != nil {
		t.Fatalf("get group %s: %v", gid, err)
	}
	return g
}

// A group deleted between a link's App write and its link commit leaves no
// link behind, and the undo rolls only a link that rolled: a staged link is
// unstaged without restarting the service. Both rolls record who linked: the
// owner, or the Blueprint sync (w34-routine/577).
func TestALinkRacedByAGroupDeleteUndoesInItsOwnMode(t *testing.T) {
	owner := func(mode DeployMode) func(context.Context, *Service, string) error {
		return func(ctx context.Context, svc *Service, gid string) error {
			_, err := svc.LinkService(ctx, gid, "on", mode)
			return err
		}
	}
	for name, tc := range map[string]struct {
		link     func(ctx context.Context, svc *Service, gid string) error
		triggers []string // the link's roll and, for a link that rolled, the undo's
	}{
		string(DeployModeNoDeploy):       {link: owner(DeployModeNoDeploy)},
		string(DeployModeBuildAndDeploy): {link: owner(DeployModeBuildAndDeploy)},
		string(DeployModeDeployOnly):     {link: owner(DeployModeDeployOnly), triggers: []string{store.TriggerConfigChange, store.TriggerConfigChange}},
		"a Blueprint sync": {
			link:     func(ctx context.Context, svc *Service, _ string) error { return svc.LinkEnvGroup(ctx, "shared", "on") },
			triggers: []string{store.TriggerBlueprintSync, store.TriggerBlueprintSync},
		},
	} {
		t.Run(name, func(t *testing.T) {
			ctx := testCtx()
			rec := &recordingDeploys{}
			svc := recordedService(rec, trackedRepoApp("on", true))
			started := rebuilds(svc)
			group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared"})
			if err != nil {
				t.Fatalf("create group: %v", err)
			}
			before := getApp(t, svc.Client, "on")
			svc.fakeGroups().UpdateErr = func(store.EnvGroup) error { return core.ErrNotFound }

			if err := tc.link(ctx, svc, group.ID); !errors.Is(err, core.ErrNotFound) {
				t.Fatalf("link = %v, want the group gone", err)
			}
			after := getApp(t, svc.Client, "on")
			if mountsGroup(after, group.ID) || after.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
				t.Fatalf("the undo left the group linked: %+v %v", after.Spec, after.Annotations)
			}
			var triggers []string
			for _, row := range rec.rows {
				triggers = append(triggers, row.Trigger)
			}
			if !slices.Equal(triggers, tc.triggers) || len(*started) != 0 {
				t.Fatalf("deploys %v, builds %v; want %v and no build", triggers, *started, tc.triggers)
			}
			if len(tc.triggers) == 0 && after.Spec.RestartedAt != before.Spec.RestartedAt {
				t.Fatal("undoing a staged link restarted the service")
			}
		})
	}
}
