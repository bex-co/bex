package apps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func blueprintIntentApp(managed bool) *appv1alpha1.App {
	labels := map[string]string{core.LabelTenant: "ws-own"}
	if managed {
		labels[store.LabelManagedBy] = store.ManagedByValue
		labels[core.LabelAppID] = ids.New(ids.Service)
	}
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "own-source", Namespace: "default", Generation: 7, Labels: labels},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeWebService, Repo: "https://github.com/bex-co/bex", Branch: "main",
			Runtime: "node", Tier: "free", Port: 3000, Replicas: 1, IdleTTLSeconds: 300,
		},
	}
}

// A Blueprint update writes each projector-owned field it changes onto the
// managed App row, so the projector's next resync keeps the declared state
// instead of restoring the old row and superseding the deploy (w8/m66).
func TestBlueprintUpdatePersistsProjectorOwnedIntent(t *testing.T) {
	for _, tc := range []struct {
		name   string
		mutate func(*appv1alpha1.AppSpec)
		check  func(t *testing.T, rec *recordingStore, appID string)
	}{
		{"source", func(s *appv1alpha1.AppSpec) {
			s.Repo, s.Branch = "https://github.com/expressjs/express", "master"
		}, func(t *testing.T, rec *recordingStore, appID string) {
			want := []struct{ id, repo, image, branch string }{{appID, "https://github.com/expressjs/express", "", "master"}}
			if len(rec.sourceWrites) != 1 || rec.sourceWrites[0] != want[0] {
				t.Errorf("source writes = %+v, want %+v", rec.sourceWrites, want)
			}
		}},
		{"plan", func(s *appv1alpha1.AppSpec) { s.Tier = "starter" }, func(t *testing.T, rec *recordingStore, appID string) {
			if len(rec.tierCalls) != 1 || rec.tierCalls[0].id != appID || rec.tierCalls[0].tier != "starter" {
				t.Errorf("tier writes = %+v, want starter", rec.tierCalls)
			}
		}},
		{"instances", func(s *appv1alpha1.AppSpec) { s.Replicas = 2 }, func(t *testing.T, rec *recordingStore, appID string) {
			if len(rec.replicasCalls) != 1 || rec.replicasCalls[0].id != appID || rec.replicasCalls[0].replicas != 2 {
				t.Errorf("replica writes = %+v, want 2", rec.replicasCalls)
			}
		}},
		{"disk", func(s *appv1alpha1.AppSpec) {
			s.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
		}, func(t *testing.T, rec *recordingStore, appID string) {
			rows, _ := rec.ListDisks(context.Background(), "ws-own", appID)
			if len(rows) != 1 || rows[0].Name != "data" || rows[0].MountPath != "/var/data" || rows[0].SizeGB != 10 {
				t.Errorf("disk rows = %+v, want the declared disk", rows)
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			existing := blueprintIntentApp(true)
			appID := existing.Labels[core.LabelAppID]
			cl := fakeClient(existing)
			rec := &recordingStore{}
			svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: rec}
			final := existing.DeepCopy()
			tc.mutate(&final.Spec)

			if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: existing.Name}, existing, final, stackChanges{specChanged: true}); err != nil {
				t.Fatal(err)
			}
			tc.check(t, rec, appID)
			if len(rec.deployCalls) != 1 {
				t.Errorf("deploy rows = %d, want the one Blueprint deploy", len(rec.deployCalls))
			}
			if tc.name != "source" && (rec.sourceCalls != 0) {
				t.Errorf("an unchanged source was rewritten %d times", rec.sourceCalls)
			}
		})
	}
}

// Growing an existing disk updates its row rather than adding a second one.
func TestBlueprintUpdateGrowsTheDiskRow(t *testing.T) {
	existing := blueprintIntentApp(true)
	existing.Spec.Tier = "starter"
	existing.Spec.Disk = &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 10}
	appID := existing.Labels[core.LabelAppID]
	rec := &recordingStore{}
	if _, err := rec.CreateDisk(context.Background(), "ws-own", appID, "data", "/var/data", 10); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Base: &core.Base{Client: fakeClient(existing), Namespace: "default"}, Store: rec}
	final := existing.DeepCopy()
	final.Spec.Disk.SizeGB = 25
	if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: existing.Name}, existing, final, stackChanges{specChanged: true}); err != nil {
		t.Fatal(err)
	}
	rows, _ := rec.ListDisks(context.Background(), "ws-own", appID)
	if len(rows) != 1 || rows[0].SizeGB != 25 {
		t.Fatalf("disk rows = %+v, want the one row grown to 25GB", rows)
	}
}

// w36/018: a sync's own release runs the source it declares. A deploy requested
// between persistBlueprintIntent's marker and the sync's App write, and a
// resync that then copied the row and held it behind that deploy, must not
// leave the sync's release held with it.
func TestBlueprintReleaseIsNotHeldByAResyncThatCopiedItsRow(t *testing.T) {
	existing := blueprintIntentApp(true)
	svc, cl := newService(&recordingStore{}, existing)
	writes := observeAppWrites(svc, cl)
	final := existing.DeepCopy()
	final.Spec.Branch = "release"
	n := 0
	writes.beforePatch = func(ctx context.Context, inner client.WithWatch) error {
		if n++; n != 2 {
			return nil
		}
		live := &appv1alpha1.App{}
		if err := inner.Get(ctx, client.ObjectKeyFromObject(existing), live); err != nil {
			return err
		}
		live.Generation++
		resourcemeta.StampRelease(live, live.Generation, time.Now())
		requested := *live.Spec.DeepCopy()
		live.Spec.Branch = final.Spec.Branch
		if err := core.HoldForNextDeploy(live, requested); err != nil {
			return err
		}
		live.Generation++
		return inner.Update(ctx, live)
	}
	if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: existing.Name}, existing, final, stackChanges{specChanged: true}); err != nil {
		t.Fatal(err)
	}
	if n < 2 {
		t.Fatalf("the sync made %d App writes, so the deploy and resync before the second never ran", n)
	}
	stored := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(existing), stored); err != nil {
		t.Fatal(err)
	}
	pending, held := appv1alpha1.GenerationAnnotation(stored, appv1alpha1.AnnotationPendingSourceGeneration)
	if released, _ := appv1alpha1.GenerationAnnotation(stored, appv1alpha1.AnnotationReleaseGeneration); held && released < pending {
		t.Fatalf("the sync's release %d is held behind generation %d", released, pending)
	}
}

// TestABlueprintSyncThatDeploysKeepsWhatLandsBesideIt is w36/033: a sync that
// deploys marks a source change, writes its rows and may wait for a deploy
// ahead before it writes the App. A setting, a suspend or a deploy that lands
// before either App write keeps its effect. The sync's release is a new one,
// built from what the live App then says, and its deploy row names it. On a
// service suspended meanwhile the change waits for the next deploy, as any
// change to a suspended service does.
func TestABlueprintSyncThatDeploysKeepsWhatLandsBesideIt(t *testing.T) {
	const groupUnlinked, groupLinked = "evg-dbr60a95t55c738j9nmg", "evg-dbr61inoj40s73fktaig"
	dropEnv := func(spec *appv1alpha1.AppSpec, name string) {
		spec.Env = slices.DeleteFunc(spec.Env, func(v appv1alpha1.EnvVar) bool { return v.Name == name })
	}
	save := func(a *appv1alpha1.App, change func(spec *appv1alpha1.AppSpec)) {
		before := *a.Spec.DeepCopy()
		change(&a.Spec)
		if err := core.HoldForNextDeploy(a, before); err != nil {
			t.Fatal(err)
		}
		a.Generation++
	}
	suspend := func(a *appv1alpha1.App) {
		a.Generation++
		a.Spec.Suspended = true
	}
	deploy := func(a *appv1alpha1.App) {
		a.Generation++
		resourcemeta.StampRelease(a, a.Generation, time.Now())
		a.Spec.RestartedAt = "2026-12-23T18:30:00Z"
		a.Spec.BuildCommit = "main-pushed"
	}
	races := map[string]struct {
		race func(a *appv1alpha1.App, tips map[string]string)
		// held is the generation the change is held at, "" when the sync
		// deploys, and recorded the release a record is then kept for.
		held     string
		recorded int64
		// ships is what the race left for the sync's release to put in the spec.
		ships func(spec *appv1alpha1.AppSpec)
	}{
		"nothing": {race: func(*appv1alpha1.App, map[string]string) {}},
		"settings saved": {race: func(a *appv1alpha1.App, _ map[string]string) {
			save(a, func(spec *appv1alpha1.AppSpec) {
				spec.HealthCheckPath = "/livez"
				spec.IPAllowList = []string{"203.0.113.0/24"}
			})
		}},
		// A sync that leaves the source alone builds the saved one. One that
		// changes it declares the whole source, as its row does.
		"a source saved": {race: func(a *appv1alpha1.App, _ map[string]string) {
			save(a, func(spec *appv1alpha1.AppSpec) {
				spec.Repo, spec.Branch, spec.BuildCommit, spec.CloneSecret = "https://github.com/bex-co/other", "next", "", ""
			})
		}},
		// The dashboard's environment save moves a variable the file gave to
		// the env store: left on the spec, the old value would win over it.
		"a variable saved": {race: func(a *appv1alpha1.App, _ map[string]string) {
			save(a, func(spec *appv1alpha1.AppSpec) {
				spec.EnvFromSecret = "own-source-env"
				dropEnv(spec, "SAVED")
			})
		}},
		// A group link or unlink that waits for a deploy waits for this one.
		"group links staged": {race: func(a *appv1alpha1.App, _ map[string]string) {
			rollout.StageGroupLink(a, groupUnlinked+"-env", groupUnlinked+"-files", false)
			rollout.StageGroupLink(a, groupLinked+"-env", groupLinked+"-files", true)
		}, ships: func(spec *appv1alpha1.AppSpec) {
			spec.EnvFromSecrets, spec.FilesFromSecrets = []string{groupLinked + "-env"}, []string{groupLinked + "-files"}
		}},
		"suspended": {race: func(a *appv1alpha1.App, _ map[string]string) { suspend(a) }, held: "9"},
		"suspended, and a Resume's deploy requested": {race: func(a *appv1alpha1.App, _ map[string]string) {
			suspend(a)
			deploy(a)
			a.Annotations[appv1alpha1.AnnotationResumeReleaseGeneration] = strconv.FormatInt(a.Generation, 10)
		}, held: "10", recorded: 9},
		"a push deployed": {race: func(a *appv1alpha1.App, tips map[string]string) {
			tips["main"] = "main-pushed"
			deploy(a)
		}},
		"a push deployed and adopted": {race: func(a *appv1alpha1.App, tips map[string]string) {
			tips["main"] = "main-pushed"
			deploy(a)
			a.Status.ReleaseGeneration = a.Generation
		}},
	}
	syncs := map[string]struct {
		writes int // a source change marks the App before its row
		change func(spec *appv1alpha1.AppSpec)
	}{
		"a setting": {writes: 1, change: func(spec *appv1alpha1.AppSpec) { spec.StartCommand = "node new.js" }},
		"a plan":    {writes: 1, change: func(spec *appv1alpha1.AppSpec) { spec.Tier = "starter" }},
		"variables": {writes: 1, change: func(spec *appv1alpha1.AppSpec) {
			dropEnv(spec, "DROPPED")
			spec.Env = mergeBlueprintEnv(spec.Env, []appv1alpha1.EnvVar{{Name: "DECLARED", Value: "new"}, {Name: "ADDED", Value: "1"}})
		}},
		"a branch": {writes: 2, change: func(spec *appv1alpha1.AppSpec) { spec.Repo, spec.Branch = "https://github.com/bex-co/bex", "release" }},
		"a repository": {writes: 2, change: func(spec *appv1alpha1.AppSpec) {
			spec.Repo, spec.Branch = "https://github.com/expressjs/express", "main"
		}},
	}
	for syncName, sync := range syncs {
		for raceName, tc := range races {
			for write := 1; write <= sync.writes; write++ {
				t.Run(fmt.Sprintf("%s/%s/before write %d", syncName, raceName, write), func(t *testing.T) {
					app := blueprintIntentApp(true)
					app.Spec.BuildCommit, app.Spec.CloneSecret = "main-old", "own-source-clone"
					app.Spec.Env = []appv1alpha1.EnvVar{{Name: "SAVED", Value: "old"}, {Name: "DROPPED", Value: "old"}, {Name: "DECLARED", Value: "old"}}
					app.Spec.EnvFromSecrets, app.Spec.FilesFromSecrets = []string{groupUnlinked + "-env"}, []string{groupUnlinked + "-files"}
					resourcemeta.StampRelease(app, 7, time.Now())
					app.Status.ReleaseGeneration = 7
					st := &recordingStore{}
					svc, cl := newService(st, app)
					commits := &commitsByRef{tips: map[string]string{"main": "main-tip", "next": "next-tip", "release": "release-tip"}}
					clones := &fakeCloneTokens{token: "fresh", ok: true}
					svc.Commits, svc.GitHub = commits, clones
					key := client.ObjectKeyFromObject(app)
					var landed, stored appv1alpha1.App
					writes := observeAppWrites(svc, cl)
					n := 0
					writes.beforePatch = func(ctx context.Context, inner client.WithWatch) error {
						if n++; n != write {
							return nil
						}
						if err := inner.Get(ctx, key, &landed); err != nil {
							return err
						}
						tc.race(&landed, commits.tips)
						return inner.Update(ctx, landed.DeepCopy())
					}
					existing := getApp(t, cl, app.Name)
					final := existing.DeepCopy()
					sync.change(&final.Spec)
					if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: app.Name}, existing, final, stackChanges{specChanged: true}); err != nil {
						t.Fatal(err)
					}
					if n < sync.writes {
						t.Fatalf("App writes %d, want at least %d", n, sync.writes)
					}
					if err := cl.Get(context.Background(), key, &stored); err != nil {
						t.Fatal(err)
					}
					want := *landed.Spec.DeepCopy()
					sync.change(&want)
					movedRepo := want.Repo != landed.Spec.Repo
					release, _ := appv1alpha1.GenerationAnnotation(&landed, appv1alpha1.AnnotationReleaseGeneration)
					if tc.held != "" {
						if movedRepo {
							want.CloneSecret = ""
						}
						if movedRepo || want.Branch != landed.Spec.Branch {
							want.BuildCommit = ""
						}
					} else {
						release = landed.Generation + 1
						want.BuildCommit, want.CloneSecret = commits.tips[want.Branch], appv1alpha1.CloneSecretName(app.Name)
						if stored.Spec.RestartedAt == landed.Spec.RestartedAt {
							t.Errorf("restartedAt = %q, the one it found: the sync's release needs its own", stored.Spec.RestartedAt)
						}
						want.RestartedAt = stored.Spec.RestartedAt
						if tc.ships != nil {
							tc.ships(&want)
						}
						if left := stored.Annotations[appv1alpha1.AnnotationPendingGroupLinks]; left != "" {
							t.Errorf("the release left group links staged: %s", left)
						}
						if clones.lastRepo != want.Repo {
							t.Errorf("clone token minted for %q, want the repository the release builds, %q", clones.lastRepo, want.Repo)
						}
					}
					if !apiequality.Semantic.DeepEqual(stored.Spec, want) {
						t.Errorf("spec = %+v\nwant the sync's own change on the live one: %+v", stored.Spec, want)
					}
					if !apiequality.Semantic.DeepEqual(existing.Spec, stored.Spec) {
						t.Errorf("the apply goes on with %+v, want the App it wrote %+v", existing.Spec, stored.Spec)
					}
					if got, _ := appv1alpha1.GenerationAnnotation(&stored, appv1alpha1.AnnotationReleaseGeneration); got != release {
						t.Errorf("release = %d, want %d", got, release)
					}
					if got := stored.Annotations[appv1alpha1.AnnotationPendingSourceGeneration]; got != tc.held {
						t.Errorf("pending generation = %q, want %q", got, tc.held)
					}
					if tc.held != "" {
						if len(st.deployCalls) != 0 {
							t.Errorf("deploy rows = %+v, want none: a suspended service deploys nothing", st.deployCalls)
						}
						rec, err := appv1alpha1.RequestedReleaseOf(&stored)
						if err != nil {
							t.Fatal(err)
						}
						if tc.recorded == 0 {
							if rec != nil {
								t.Errorf("record %+v, want none", rec)
							}
						} else if rec == nil || rec.Generation != tc.recorded || !apiequality.Semantic.DeepEqual(rec.Spec, landed.Spec) {
							t.Errorf("record %+v; want release %d with the spec it was requested with %+v", rec, tc.recorded, landed.Spec)
						}
						return
					}
					if len(st.deployCalls) != 1 || st.deployCalls[0].Generation != release || st.deployCalls[0].Commit != want.BuildCommit {
						t.Errorf("deploy rows = %+v, want one for release %d building %q", st.deployCalls, release, want.BuildCommit)
					}
				})
			}
		}
	}
}

// A failed row write leaves the CR and the deploy history untouched, and a
// source change stays marked pending so a resync cannot roll it unrecorded.
func TestBlueprintUpdateRowFailureOpensNoDeploy(t *testing.T) {
	existing := blueprintIntentApp(true)
	cl := fakeClient(existing)
	rec := &recordingStore{err: errors.New("row write failed")}
	svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}, Store: rec}
	final := existing.DeepCopy()
	final.Spec.Repo, final.Spec.Branch = "https://github.com/expressjs/express", "master"
	if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: existing.Name}, existing, final, stackChanges{specChanged: true}); err == nil {
		t.Fatal("want the row failure returned")
	}
	if len(rec.deployCalls) != 0 {
		t.Errorf("deploy rows = %d, want none after a failed row write", len(rec.deployCalls))
	}
	stored := &appv1alpha1.App{}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(existing), stored); err != nil {
		t.Fatal(err)
	}
	if stored.Spec.Repo != "https://github.com/bex-co/bex" || stored.Spec.Branch != "main" {
		t.Errorf("CR source = %s@%s, want the old source kept", stored.Spec.Repo, stored.Spec.Branch)
	}
	if stored.Annotations[appv1alpha1.AnnotationPendingSourceGeneration] != "8" {
		t.Errorf("pending source generation = %q, want 8", stored.Annotations[appv1alpha1.AnnotationPendingSourceGeneration])
	}
}

// An unmanaged (bare-CR) App has no row: the update patches the CR only.
func TestBlueprintUpdateOfUnmanagedAppWritesNoRow(t *testing.T) {
	existing := blueprintIntentApp(false)
	rec := &recordingStore{}
	svc := &Service{Base: &core.Base{Client: fakeClient(existing), Namespace: "default"}, Store: rec}
	final := existing.DeepCopy()
	final.Spec.Repo, final.Spec.Tier, final.Spec.Replicas = "https://github.com/expressjs/express", "starter", 2
	if _, err := svc.patchChangedStackService(context.Background(), CreateRequest{Name: existing.Name}, existing, final, stackChanges{specChanged: true}); err != nil {
		t.Fatal(err)
	}
	if rec.sourceCalls+len(rec.tierCalls)+len(rec.replicasCalls) != 0 {
		t.Errorf("unmanaged App wrote rows: source %d tier %d replicas %d", rec.sourceCalls, len(rec.tierCalls), len(rec.replicasCalls))
	}
}
