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
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	"github.com/bex-co/bex/lego/backend/internal/rollout"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// --- test harness -------------------------------------------------------------

func fakeClient(objs ...client.Object) client.Client {
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	_ = appv1alpha1.AddToScheme(scheme)
	return fake.NewClientBuilder().WithScheme(scheme).WithObjects(objs...).Build()
}

// sampleApp is a store-managed App (carries the bex.co/app-id label the
// reconciler stamps) unless storeID is empty, in which case it's hand-applied
// — the case with no deploy history at all.
func sampleApp(name, storeID string) *appv1alpha1.App {
	a := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Generation: 1},
		Spec:       appv1alpha1.AppSpec{Image: name + ":v1"},
	}
	if storeID != "" {
		a.Labels = map[string]string{store.LabelAppID: storeID}
	}
	return a
}

func fixedNow() time.Time { return time.Unix(1_700_000_000, 0).UTC() }

func newService(ds DeployStore, objs ...client.Object) (*Service, client.Client) {
	cl := fakeClient(objs...)
	return &Service{Base: &core.Base{Client: cl, Namespace: "default", Clock: fixedNow}, Store: ds}, cl
}

// recordLiveReleases plays the operator for the deploys svc's store holds: each
// release that went live left the record a rollback to it runs. It keeps a
// record that exists.
func recordLiveReleases(t *testing.T, svc *Service) {
	t.Helper()
	ctx := context.Background()
	var apps appv1alpha1.AppList
	if err := svc.Client.List(ctx, &apps); err != nil {
		t.Fatal(err)
	}
	for _, a := range apps.Items {
		if appStoreID(&a) == "" {
			continue
		}
		live, err := svc.Store.ListDeploys(ctx, appStoreID(&a), store.DeployFilter{Statuses: []string{store.DeployLive, store.DeployDeactivated}})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range live {
			rec := releaseRecord(a.Name, d.Generation, appv1alpha1.ReleaseRecordSpec{Version: 1, Runtime: &appv1alpha1.ReleaseRuntimeSettings{}})
			rec.Namespace = a.Namespace
			if err := svc.Client.Create(ctx, rec); err != nil && !apierrors.IsAlreadyExists(err) {
				t.Fatal(err)
			}
		}
	}
}

// releaseRecord is the record the operator keeps of app's release at generation.
func releaseRecord(app string, generation int64, spec appv1alpha1.ReleaseRecordSpec) *corev1.Secret {
	raw, _ := json.Marshal(spec)
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: "default", Name: appv1alpha1.ReleaseRecordName(app, generation), Labels: map[string]string{
			appv1alpha1.ReleaseSnapshotOfLabel:         appv1alpha1.ReleaseRecordOf(app),
			appv1alpha1.ReleaseSnapshotGenerationLabel: strconv.FormatInt(generation, 10),
		}},
		Data: map[string][]byte{appv1alpha1.ReleaseRecordSpecKey: raw},
	}
}

// fakeStore is an in-memory DeployStore, newest-first like PGStore/memStore.
type fakeStore struct {
	mu       sync.Mutex
	byApp    map[string][]store.Deploy
	nextID   int
	setImage map[string]string        // appID -> last SetAppImage call, for assertions
	resumed  []string                 // appIDs SetAppSuspended(false) was called for
	facts    []store.ServiceEventFact // InsertServiceEventFact calls, for assertions
	seenKeys map[string]bool          // source keys already inserted, for idempotency
	mintIDs  bool                     // mint real dep- ids instead of dep-N, for id-shape callers
	builds   map[string]string        // appID -> last SetAppBuildSourceImage call
	links    []store.App              // ListBuildSourceLinks rows (all carriers)
	// credentialNames are the registry credentials that exist, id to name, as
	// PGStore reads them when a release opens.
	credentialNames map[string]string
}

func (f *fakeStore) SetAppBuildSourceImage(_ context.Context, id, _, image string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.builds == nil {
		f.builds = map[string]string{}
	}
	f.builds[id] = image
	return nil
}

// SelectAppBuildSourceImage follows PGStore: it writes only a changed build.
func (f *fakeStore) SelectAppBuildSourceImage(_ context.Context, id, _, image string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	current, ok := f.builds[id]
	if !ok {
		for _, a := range f.links {
			if a.ID == id {
				current = a.BuildSourceImage
			}
		}
	}
	if current == image {
		return false, nil
	}
	if f.builds == nil {
		f.builds = map[string]string{}
	}
	f.builds[id] = image
	return true, nil
}

func (f *fakeStore) ListBuildSourceLinks(_ context.Context, carrierID string) ([]store.App, error) {
	var out []store.App
	for _, a := range f.links {
		if a.BuildSourceID == carrierID {
			out = append(out, a)
		}
	}
	return out, nil
}

func newFakeStore() *fakeStore { return &fakeStore{byApp: map[string][]store.Deploy{}} }

func (f *fakeStore) CreateDeploy(ctx context.Context, appID, trigger, image string, generation int64, commit store.CommitInfo, triggeredBy string, clearCache ...bool) (store.Deploy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	if awaitingID := store.AwaitingBuildDeployID(ctx); awaitingID != "" {
		idx := -1
		for i, existing := range f.byApp[appID] {
			if existing.ID == awaitingID {
				idx = i
				break
			}
		}
		if idx < 0 || !f.byApp[appID][idx].AwaitingBuild || f.byApp[appID][idx].Status != store.DeployCreated {
			return store.Deploy{}, store.ErrAwaitingBuildDeployGone
		}
		status := store.DeployCreated
		for _, existing := range f.byApp[appID] {
			if !existing.AwaitingBuild && store.IsOpenDeployStatus(existing.Status) && existing.Generation >= generation {
				status = store.DeployCanceled
				break
			}
		}
		if status == store.DeployCreated {
			for i, existing := range f.byApp[appID] {
				if existing.AwaitingBuild || existing.Status != store.DeployQueued || !existing.OverlapPending {
					continue
				}
				existing.Status = store.DeployCanceled
				existing.OverlapPending = false
				existing.UpdatedAt = now
				existing.FinishedAt = &now
				f.byApp[appID][i] = existing
			}
			for _, existing := range f.byApp[appID] {
				if !existing.AwaitingBuild && store.IsOpenDeployStatus(existing.Status) && !existing.OverlapPending {
					status = store.DeployQueued
					break
				}
			}
		}
		d := f.byApp[appID][idx]
		d.Image = image
		d.Generation = generation
		d.Commit = commit.Hash
		d.CommitMessage = commit.Message
		d.CommitAuthorAt = commit.AuthorAt
		if commit.BuildID != "" {
			d.BuildID = commit.BuildID
		}
		d.Status = status
		d.OverlapPending = status == store.DeployQueued
		d.AwaitingBuild = false
		d.UpdatedAt = now
		if status == store.DeployCanceled {
			d.FinishedAt = &now
		}
		f.byApp[appID][idx] = d
		return d, nil
	}
	status := store.DeployCreated
	for _, existing := range f.byApp[appID] {
		if !existing.AwaitingBuild && store.IsOpenDeployStatus(existing.Status) && existing.Generation >= generation {
			status = store.DeployCanceled
			break
		}
	}
	if status == store.DeployCreated {
		for i, existing := range f.byApp[appID] {
			if existing.AwaitingBuild || existing.Status != store.DeployQueued || !existing.OverlapPending {
				continue
			}
			existing.Status = store.DeployCanceled
			existing.OverlapPending = false
			existing.UpdatedAt = now
			existing.FinishedAt = &now
			f.byApp[appID][i] = existing
		}
		for _, existing := range f.byApp[appID] {
			if !existing.AwaitingBuild && store.IsOpenDeployStatus(existing.Status) && !existing.OverlapPending {
				status = store.DeployQueued
				break
			}
		}
	}
	f.nextID++
	id := fmt.Sprintf("dep-%d", f.nextID)
	if f.mintIDs {
		id = ids.New(ids.Deploy)
	}
	d := store.Deploy{ID: id, AppID: appID, Trigger: trigger, Image: image, Runtime: store.DeployRuntimeFrom(ctx), Generation: generation, Commit: commit.Hash, CommitMessage: commit.Message, CommitChosen: commit.Chosen, BuildID: commit.BuildID, BuildDeployScope: store.BuildDeployScopeFrom(ctx), TriggeredBy: triggeredBy, ClearCache: len(clearCache) > 0 && clearCache[0], Status: status, OverlapPending: status == store.DeployQueued, CreatedAt: now, UpdatedAt: now,
		FreePlanTransition: store.FreePlanTransition(ctx), Plan: store.ReleasePlan(ctx), RegistryCredentialName: f.credentialNames[store.ReleaseCredential(ctx)]}
	if status == store.DeployCanceled {
		d.FinishedAt = &now
	}
	f.byApp[appID] = append([]store.Deploy{d}, f.byApp[appID]...)
	return d, nil
}

// AppWaitsForActiveDeploy mirrors the store's read under Render's Wait policy:
// a deploy of the app waits when one of its rows is executing and is neither
// the overlap slot nor an awaiting-build row.
func (f *fakeStore) AppWaitsForActiveDeploy(_ context.Context, appID string) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.byApp[appID] {
		if !d.OverlapPending && !d.AwaitingBuild && store.IsOpenDeployStatus(d.Status) {
			return true, nil
		}
	}
	return false, nil
}

func (f *fakeStore) CreateAwaitingBuildDeploy(_ context.Context, appID, trigger, buildID string, commit store.CommitInfo, triggeredBy string) (store.Deploy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	f.nextID++
	id := fmt.Sprintf("dep-%d", f.nextID)
	if f.mintIDs {
		id = ids.New(ids.Deploy)
	}
	d := store.Deploy{
		ID: id, AppID: appID, Trigger: trigger, Commit: commit.Hash, CommitMessage: commit.Message,
		CommitAuthorAt: commit.AuthorAt, BuildID: buildID, TriggeredBy: triggeredBy,
		Status: store.DeployCreated, AwaitingBuild: true, CreatedAt: now, UpdatedAt: now,
	}
	f.byApp[appID] = append([]store.Deploy{d}, f.byApp[appID]...)
	return d, nil
}

// CreateAwaitingDeploysOnOpenBuild follows PGStore: the deploys are planned
// only while the carrier's build row is open.
func (f *fakeStore) CreateAwaitingDeploysOnOpenBuild(ctx context.Context, carrierID, buildID string, appIDs []string, trigger string, commit store.CommitInfo, triggeredBy string) ([]store.Deploy, error) {
	deployID, _ := buildDeployID(buildID)
	if d, err := f.GetDeploy(ctx, carrierID, deployID); err != nil || !store.IsOpenDeployStatus(d.Status) {
		return nil, store.ErrBuildClosed
	}
	var out []store.Deploy
	for _, appID := range appIDs {
		d, err := f.CreateAwaitingBuildDeploy(ctx, appID, trigger, buildID, commit, triggeredBy)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

func (f *fakeStore) ListBuildAwaitingDeploys(_ context.Context, buildID string) ([]store.Deploy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.Deploy
	for _, list := range f.byApp {
		for _, d := range list {
			if d.BuildID == buildID && d.AwaitingBuild && d.Status == store.DeployCreated {
				out = append(out, d)
			}
		}
	}
	return out, nil
}

// ListBuildDeploys follows PGStore: the deploys naming one of buildIDs,
// newest first, each with its service's shown name and type from f.links.
func (f *fakeStore) ListBuildDeploys(_ context.Context, _ string, buildIDs []string) ([]store.BuildDeploy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []store.BuildDeploy
	for appID, list := range f.byApp {
		for _, d := range list {
			if d.BuildID == "" || !slices.Contains(buildIDs, d.BuildID) {
				continue
			}
			row := store.BuildDeploy{Deploy: d, ServiceName: appID}
			for _, a := range f.links {
				if a.ID == appID {
					row.ServiceName, row.ServiceType = store.ShownServiceName(a.DisplayName, a.Name), a.Type
				}
			}
			out = append(out, row)
		}
	}
	slices.SortFunc(out, func(a, b store.BuildDeploy) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return out, nil
}

func (f *fakeStore) CancelAwaitingBuildDeploy(_ context.Context, id, reason string, by store.DeployCanceler) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	for appID, list := range f.byApp {
		for i, d := range list {
			if d.ID == id && d.AwaitingBuild && d.Status == store.DeployCreated {
				d.Status = store.DeployCanceled
				d.AwaitingBuild = false
				d.CancelReason = reason
				d.CanceledBy = by
				d.FinishedAt = &now
				d.UpdatedAt = now
				f.byApp[appID][i] = d
				return true, nil
			}
		}
	}
	return false, nil
}

func (f *fakeStore) CheckAwaitingBuildDeploy(_ context.Context, id, appID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.byApp[appID] {
		if d.ID == id && d.AwaitingBuild && d.Status == store.DeployCreated {
			return nil
		}
	}
	return store.ErrAwaitingBuildDeployGone
}

func (f *fakeStore) DeferAwaitingBuildDeploy(_ context.Context, _, _ string, _ store.DeferredRequest) (store.Deploy, bool, error) {
	return store.Deploy{}, false, nil
}

func (f *fakeStore) LatestDeployCommit(_ context.Context, appID string) (store.CommitInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.byApp[appID] {
		if d.Commit != "" {
			return store.CommitInfo{Hash: d.Commit, Message: d.CommitMessage, AuthorAt: d.CommitAuthorAt}, nil
		}
	}
	return store.CommitInfo{}, nil
}

func (f *fakeStore) CreateRestartDeploy(ctx context.Context, appID, image string, generation int64, commit store.CommitInfo, triggeredBy string) (store.Deploy, error) {
	return f.CreateDeploy(ctx, appID, store.TriggerAPI, image, generation, commit, triggeredBy)
}

func (f *fakeStore) CreateRollbackDeploy(ctx context.Context, appID, image, resolved, rollbackOf string, generation int64, commit store.CommitInfo, triggeredBy string) (store.Deploy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := time.Now()
	status := store.DeployCreated
	for _, existing := range f.byApp[appID] {
		if store.IsOpenDeployStatus(existing.Status) && existing.Generation >= generation {
			status = store.DeployCanceled
			break
		}
	}
	if status == store.DeployCreated {
		for i, existing := range f.byApp[appID] {
			if existing.Status != store.DeployQueued || !existing.OverlapPending {
				continue
			}
			existing.Status = store.DeployCanceled
			existing.OverlapPending = false
			existing.UpdatedAt = now
			existing.FinishedAt = &now
			f.byApp[appID][i] = existing
		}
		for _, existing := range f.byApp[appID] {
			if store.IsOpenDeployStatus(existing.Status) && !existing.OverlapPending {
				status = store.DeployQueued
				break
			}
		}
	}
	f.nextID++
	d := store.Deploy{
		ID: fmt.Sprintf("dep-%d", f.nextID), AppID: appID, Trigger: "rollback", Image: image, ResolvedImage: resolved,
		RollbackOf: rollbackOf, Generation: generation, Commit: commit.Hash, CommitMessage: commit.Message, BuildID: commit.BuildID, TriggeredBy: triggeredBy, Status: status, OverlapPending: status == store.DeployQueued, CreatedAt: now, UpdatedAt: now,
		FreePlanTransition: store.FreePlanTransition(ctx), Plan: store.ReleasePlan(ctx), RegistryCredentialName: f.credentialNames[store.ReleaseCredential(ctx)],
	}
	if status == store.DeployCanceled {
		d.FinishedAt = &now
	}
	f.byApp[appID] = append([]store.Deploy{d}, f.byApp[appID]...)
	return d, nil
}

// ListDeploys mirrors PGStore's filter semantics (w2/m31) — status set,
// exclusive created_at bounds, keyset cursor off the cursor row's own
// (CreatedAt, ID), clamped limit — so adapter tests exercise the same paging
// behavior the real store has. f.byApp is already newest-first.
func (f *fakeStore) ListDeploys(_ context.Context, appID string, filter store.DeployFilter) ([]store.Deploy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var cursorRow *store.Deploy
	for _, d := range f.byApp[appID] {
		if d.ID == filter.Cursor {
			cursorRow = &d
			break
		}
	}
	if !filter.After.At.IsZero() {
		cursorRow, filter.Cursor = &store.Deploy{CreatedAt: filter.After.At, ID: filter.After.Key}, filter.After.Key
	}
	var out []store.Deploy
	for _, d := range f.byApp[appID] {
		if len(filter.Statuses) > 0 && !slices.Contains(filter.Statuses, d.Status) {
			continue
		}
		if !filter.CreatedAfter.IsZero() && !d.CreatedAt.After(filter.CreatedAfter) {
			continue
		}
		if !filter.CreatedBefore.IsZero() && !d.CreatedAt.Before(filter.CreatedBefore) {
			continue
		}
		if !filter.UpdatedAfter.IsZero() && !d.UpdatedAt.After(filter.UpdatedAfter) {
			continue
		}
		if !filter.UpdatedBefore.IsZero() && !d.UpdatedAt.Before(filter.UpdatedBefore) {
			continue
		}
		if !filter.FinishedAfter.IsZero() && (d.FinishedAt == nil || !d.FinishedAt.After(filter.FinishedAfter)) {
			continue
		}
		if !filter.FinishedBefore.IsZero() && (d.FinishedAt == nil || !d.FinishedAt.Before(filter.FinishedBefore)) {
			continue
		}
		if filter.Cursor != "" && (cursorRow == nil || d.CreatedAt.After(cursorRow.CreatedAt) ||
			(d.CreatedAt.Equal(cursorRow.CreatedAt) && d.ID >= cursorRow.ID)) {
			continue
		}
		out = append(out, d)
	}
	if limit := core.ZeroFirstThousand.PageLimit(filter.Limit); filter.Limit > 0 && len(out) > limit { // store.clampHistoryLimit
		out = out[:limit]
	}
	return out, nil
}

// BuildOrigins follows PGStore: in creation order, the first row running each
// digest gives its FirstDeployedAt and Plan, and the first that recorded a
// runtime its Runtime.
func (f *fakeStore) BuildOrigins(_ context.Context, appID string, digests []string) (map[string]store.BuildOrigin, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := slices.Clone(f.byApp[appID])
	slices.Reverse(rows) // newest first as stored; ties stay in creation order
	slices.SortStableFunc(rows, func(a, b store.Deploy) int { return a.CreatedAt.Compare(b.CreatedAt) })
	out := map[string]store.BuildOrigin{}
	for _, d := range rows {
		_, pinned, _ := strings.Cut(d.ResolvedImage, "@")
		for _, digest := range []string{d.ImageSHA, pinned} {
			if digest == "" || !slices.Contains(digests, digest) {
				continue
			}
			origin, seen := out[digest]
			if !seen {
				origin.FirstDeployedAt, origin.Plan = d.CreatedAt, d.Plan
			}
			if origin.Runtime == "" {
				origin.Runtime = d.Runtime
			}
			out[digest] = origin
		}
	}
	return out, nil
}

func (f *fakeStore) GetDeploy(_ context.Context, appID, deployID string) (store.Deploy, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.byApp[appID] {
		if d.ID == deployID {
			return d, nil
		}
	}
	return store.Deploy{}, store.ErrNotFound
}

// DeployIDByGeneration mirrors PGStore: the newest row at generation, or "".
func (f *fakeStore) DeployIDByGeneration(_ context.Context, appID string, generation int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, d := range f.byApp[appID] {
		if d.Generation == generation {
			return d.ID, nil
		}
	}
	return "", nil
}

// CloseDeploy mirrors store.PGStore's CAS guard (WHERE finished_at IS NULL)
// so the fake exercises the same race-safety Cancel and the reconciler's
// write-back both rely on.
func (f *fakeStore) CloseDeploy(_ context.Context, id, status, resolvedImage string) (bool, error) {
	return f.closeDeploy(id, status, resolvedImage, store.DeployCanceler{})
}

// CancelDeploy is CloseDeploy's cancel, recording who asked only when it wins.
func (f *fakeStore) CancelDeploy(_ context.Context, id string, by store.DeployCanceler) (bool, error) {
	return f.closeDeploy(id, store.DeployCanceled, "", by)
}

func (f *fakeStore) closeDeploy(id, status, resolvedImage string, by store.DeployCanceler) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for appID, deploys := range f.byApp {
		for i, d := range deploys {
			if d.ID != id {
				continue
			}
			if !store.IsTerminalDeployStatus(status) || status == store.DeployDeactivated || !store.CanTransitionDeploy(d.Status, status) {
				return false, nil
			}
			now := time.Now()
			d.Status = status
			d.OverlapPending = false
			d.UpdatedAt = now
			d.CanceledBy = by
			if resolvedImage != "" {
				d.ResolvedImage = resolvedImage
			}
			if status != store.DeployCanceled && d.StartedAt == nil {
				d.StartedAt = &now
			}
			d.FinishedAt = &now
			f.byApp[appID][i] = d
			if status == store.DeployLive {
				for j, other := range f.byApp[appID] {
					if j != i && other.Status == store.DeployLive {
						other.Status = store.DeployDeactivated
						other.UpdatedAt = now
						f.byApp[appID][j] = other
					}
				}
			} else if buildID, ok := ids.Rekind(ids.Build, id); ok {
				targetStatus := store.DeployBuildFailed
				if status == store.DeployCanceled {
					targetStatus = store.DeployCanceled
				}
				for aID, list := range f.byApp {
					for j, wd := range list {
						if wd.BuildID == buildID && wd.AwaitingBuild && wd.Status == store.DeployCreated {
							wd.Status = targetStatus
							wd.AwaitingBuild = false
							wd.FinishedAt = &now
							wd.UpdatedAt = now
							f.byApp[aID][j] = wd
						}
					}
				}
			}
			return true, nil
		}
	}
	return false, nil
}

// SetAppImage records the image write-through for assertion — the fake has
// no backing apps table, so it just remembers the last call per app id.
func (f *fakeStore) SetAppImage(_ context.Context, id string, image string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.setImage == nil {
		f.setImage = map[string]string{}
	}
	f.setImage[id] = image
	return nil
}

func (f *fakeStore) SetAppSuspended(_ context.Context, id string, suspended bool) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !suspended {
		f.resumed = append(f.resumed, id)
	}
	return nil
}

// InsertServiceEventFact mirrors PGStore's idempotent-by-source-key insert
// (ON CONFLICT (source_key) DO NOTHING) so a test asserting Cancel's fact
// emission also exercises the same no-duplicate guarantee the real store
// gives every producer.
func (f *fakeStore) InsertServiceEventFact(_ context.Context, fact store.ServiceEventFact) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.seenKeys == nil {
		f.seenKeys = map[string]bool{}
	}
	if f.seenKeys[fact.SourceKey] {
		return false, nil
	}
	f.seenKeys[fact.SourceKey] = true
	f.facts = append(f.facts, fact)
	return true, nil
}

// --- List / Get -----------------------------------------------------------

func TestListEmptyForHandAppliedApp(t *testing.T) {
	ds := newFakeStore()
	ds.byApp["srv-other"] = []store.Deploy{{ID: "dep-1", AppID: "srv-other", Status: store.DeployLive}}
	svc, _ := newService(ds, sampleApp("manual", ""))

	got, err := svc.List(context.Background(), "manual", ListFilter{})
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("hand-applied App must have empty history, got %+v", got)
	}
}

// TestDeployRecordSurfacesPreDeployStatus covers w1/m33: a deploy that failed
// its migration carries pre_deploy_status "failed" through DeployView and onto
// the REST JSON — the field that tells it apart from a health-check failure.
func TestDeployRecordSurfacesPreDeployStatus(t *testing.T) {
	ds := newFakeStore()
	ds.byApp["srv-1"] = []store.Deploy{{
		ID: "dep-1", AppID: "srv-1", Status: store.DeployUpdateFailed,
		PreDeployStatus: store.PreDeployFailed,
	}}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))

	got, err := svc.List(context.Background(), "web", ListFilter{})
	if err != nil || len(got) != 1 {
		t.Fatalf("List = %+v (err %v), want one deploy", got, err)
	}
	if got[0].PreDeployStatus != store.PreDeployFailed {
		t.Errorf("DeployView.PreDeployStatus = %q, want failed", got[0].PreDeployStatus)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/v1/services/web/deploys", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("list deploys => 200, got %d: %s", rec.Code, rec.Body)
	}
	var out []struct {
		Deploy struct {
			Status          string `json:"status"`
			PreDeployStatus string `json:"preDeployStatus"`
		} `json:"deploy"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil || len(out) != 1 {
		t.Fatalf("decode = %v, body %s", err, rec.Body)
	}
	if out[0].Deploy.Status != store.DeployUpdateFailed || out[0].Deploy.PreDeployStatus != store.PreDeployFailed {
		t.Errorf("REST deploy = %+v, want update_failed with preDeployStatus failed", out[0].Deploy)
	}
}

func TestListGetTriggerLifecycle(t *testing.T) {
	ds := newFakeStore()
	first, _ := ds.CreateDeploy(context.Background(), "srv-1", "create", "web:v1", 1, store.CommitInfo{}, "")
	svc, cl := newService(ds, sampleApp("web", "srv-1"))

	list, err := svc.List(context.Background(), "web", ListFilter{})
	if err != nil || len(list) != 1 || list[0].ID != first.ID || list[0].Trigger != "create" {
		t.Fatalf("List = %+v (err %v)", list, err)
	}

	triggered, err := svc.Trigger(context.Background(), "web", TriggerParams{})
	if err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if triggered.Trigger != "api" || triggered.Status != store.DeployQueued {
		t.Errorf("triggered deploy = %+v", triggered)
	}
	app := getApp(t, cl, "web")
	if app.Spec.RestartedAt == "" {
		t.Error("Trigger must bump spec.restartedAt (a re-pull/restart now)")
	}
	if got := app.Annotations[appv1alpha1.AnnotationReleaseGeneration]; got != "2" {
		t.Errorf("release-generation annotation = %q, want 2", got)
	}
	if got := ds.byApp["srv-1"][0].Generation; got != 2 {
		t.Errorf("deploy generation = %d, want annotated release generation 2", got)
	}

	list, err = svc.List(context.Background(), "web", ListFilter{})
	if err != nil || len(list) != 2 || list[0].ID != triggered.ID {
		t.Fatalf("List after trigger (want newest first) = %+v (err %v)", list, err)
	}

	got, err := svc.Get(context.Background(), "web", triggered.ID)
	if err != nil || got.ID != triggered.ID {
		t.Fatalf("Get: %+v (err %v)", got, err)
	}
	if _, err := svc.Get(context.Background(), "web", "dep-doesnotexist"); !errors.Is(err, core.ErrNotFound) {
		t.Errorf("unknown deploy: want core.ErrNotFound, got %v", err)
	} else if err.Error() != "deploy not found" {
		// The service exists; the message must name what is missing (w8/021).
		t.Errorf("unknown deploy message = %q, want %q", err.Error(), "deploy not found")
	}
}

func getApp(t *testing.T, cl client.Client, name string) *appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: name}, &a); err != nil {
		t.Fatalf("get app %s: %v", name, err)
	}
	return &a
}

// --- Trigger refusals -------------------------------------------------------

func TestTriggerRefusesSuspendedService(t *testing.T) {
	ds := newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Suspended = true
	svc, _ := newService(ds, app)

	if _, err := svc.Trigger(context.Background(), "web", TriggerParams{}); !errors.Is(err, core.ErrConflict) {
		t.Errorf("suspended trigger: want core.ErrConflict, got %v", err)
	}
}

// w6/m609: a paid plan saved through Render's Update Service on a service the
// Free instance hours suspended applies with "the first successful deploy after
// you update it" (render.com/docs/compute-plans), and Render lifts that
// suspension once the service moves "to any paid compute plan"
// (render.com/docs/free). So the deploy runs: it lifts the suspension in the
// store and on the App in the write that stamps its release. Rollback still
// refuses the suspended service, and so does a deploy with nothing paid saved.
func TestTriggerAppliesASavedPaidPlanOverTheFreeHoursSuspension(t *testing.T) {
	capped := func(name, id, saved string) *appv1alpha1.App {
		a := sampleApp(name, id)
		a.Spec.Tier, a.Spec.Suspended = saved, true
		a.Annotations = map[string]string{core.AnnotFreeHoursSuspended: "2026-11"}
		a.Status.ServedTier = "free"
		return a
	}
	ds := newFakeStore()
	svc, cl := newService(ds, capped("upgraded", "srv-up", "starter"), capped("still", "srv-free", "free"))
	ctx := context.Background()
	if _, err := svc.Trigger(ctx, "upgraded", TriggerParams{}); err != nil {
		t.Fatalf("deploy of the saved paid plan: %v", err)
	}
	got := getApp(t, cl, "upgraded")
	if got.Spec.Suspended || got.Annotations[core.AnnotFreeHoursSuspended] != "" || got.Annotations[appv1alpha1.AnnotationReleaseGeneration] == "" {
		t.Fatalf("suspended %v annotations %v; want the suspension lifted with the release", got.Spec.Suspended, got.Annotations)
	}
	if len(ds.resumed) != 1 || ds.resumed[0] != "srv-up" {
		t.Fatalf("store resumes = %v, want srv-up", ds.resumed)
	}
	// w5/m776: the lift is one billing suspender_removed.
	var lifts []store.ServiceEventFact
	for _, f := range ds.facts {
		if f.Type == store.EventFactSuspenderRemoved || f.Type == store.EventFactSuspenderAdded {
			lifts = append(lifts, f)
		}
	}
	if len(lifts) != 1 || lifts[0].Type != store.EventFactSuspenderRemoved || lifts[0].ReasonCode != core.SuspenderBilling || lifts[0].AppID != "srv-up" {
		t.Fatalf("suspender facts = %+v, want one billing suspender_removed", lifts)
	}
	if _, err := svc.Trigger(ctx, "still", TriggerParams{}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("deploy of a service still saved on Free: want core.ErrConflict, got %v", err)
	}
	if !getApp(t, cl, "still").Spec.Suspended || len(ds.resumed) != 1 {
		t.Fatal("a refused deploy must leave the suspension alone")
	}
	// w5/m776: a deploy lifts no user's hold, so a service its user also
	// suspended stays suspended and refuses the deploy.
	held := capped("held", "srv-held", "starter")
	held.Annotations[core.AnnotUserSuspended] = "2026-11-30T00:00:00Z"
	if err := cl.Create(ctx, held); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Trigger(ctx, "held", TriggerParams{}); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("deploy of a service its user also suspended: want core.ErrConflict, got %v", err)
	}
	if !getApp(t, cl, "held").Spec.Suspended || len(ds.resumed) != 1 {
		t.Fatal("the deploy lifted a suspension its user holds")
	}
	// w5/m777: a Free web service's high egress is a Free plan's hold too,
	// alone or beside the spent hours, and the same deploy lifts it.
	for _, holds := range []map[string]string{
		{core.AnnotHighEgressSuspended: "2026-12-05T10:00:00Z"},
		{core.AnnotHighEgressSuspended: "2026-12-05T10:00:00Z", core.AnnotFreeHoursSuspended: "2026-12"},
	} {
		chatty := capped("chatty", "srv-chatty", "starter")
		chatty.Annotations = holds
		if err := cl.Create(ctx, chatty); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Trigger(ctx, "chatty", TriggerParams{}); err != nil {
			t.Fatalf("deploy of the saved paid plan over %v: %v", holds, err)
		}
		got := getApp(t, cl, "chatty")
		if got.Spec.Suspended || got.Annotations[core.AnnotHighEgressSuspended] != "" || got.Annotations[core.AnnotFreeHoursSuspended] != "" {
			t.Fatalf("the deploy over %v left %v / %v", holds, got.Spec.Suspended, got.Annotations)
		}
		if err := cl.Delete(ctx, got); err != nil {
			t.Fatal(err)
		}
	}
}

func TestTriggerRequiresStoreManagedApp(t *testing.T) {
	ds := newFakeStore()
	svc, _ := newService(ds, sampleApp("manual", ""))

	if _, err := svc.Trigger(context.Background(), "manual", TriggerParams{}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("hand-applied trigger: want core.ErrBadRequest, got %v", err)
	}
}

// --- commitId checkout override (t009) ----------------------------------------

func TestTriggerSetsCommitIDInSpec(t *testing.T) {
	ds := newFakeStore()
	svc, cl := newService(ds, repoApp("web", "srv-1", "main"))

	_, err := svc.Trigger(context.Background(), "web", TriggerParams{CommitID: "abc123"})
	if err != nil {
		t.Fatalf("Trigger with commitId: %v", err)
	}
	app := getApp(t, cl, "web")
	if app.Spec.BuildCommit != "abc123" {
		t.Errorf("spec.buildCommit = %q, want %q", app.Spec.BuildCommit, "abc123")
	}
}

// TestTriggerShipsStagedGroupLinks (w4/m239): env-group links an Auto-Deploy-off
// service was waiting on ride the owner's next deploy.
func TestTriggerShipsStagedGroupLinks(t *testing.T) {
	ds := newFakeStore()
	app := repoApp("web", "srv-1", "main")
	rollout.StageGroupLink(app, "evg-1-env", "evg-1-files", true)
	svc, cl := newService(ds, app)

	if _, err := svc.Trigger(context.Background(), "web", TriggerParams{}); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	got := getApp(t, cl, "web")
	if len(got.Spec.EnvFromSecrets) != 1 || len(got.Spec.FilesFromSecrets) != 1 || got.Annotations[appv1alpha1.AnnotationPendingGroupLinks] != "" {
		t.Fatalf("deploy did not fold the staged link: %+v %v", got.Spec, got.Annotations)
	}
}

// Between two linked groups the most recently created one wins (w4/m355). A
// service linked before that rule, in link order, adopts creation order at the
// owner's next deploy. olderGroup was created before newerGroup (xids sort by
// creation second).
const (
	olderGroup = "evg-dbr60a95t55c738j9nmg"
	newerGroup = "evg-dbr61inoj40s73fktaig"
)

func TestTriggerPutsLegacyGroupRefsInCreationOrder(t *testing.T) {
	ds := newFakeStore()
	app := repoApp("web", "srv-1", "main")
	app.Spec.EnvFromSecrets = []string{newerGroup + "-env", olderGroup + "-env"}
	app.Spec.FilesFromSecrets = []string{"web-files", newerGroup + "-files", olderGroup + "-files"}
	svc, cl := newService(ds, app)

	if _, err := svc.Trigger(context.Background(), "web", TriggerParams{}); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	got := getApp(t, cl, "web")
	if want := []string{olderGroup + "-env", newerGroup + "-env"}; !slices.Equal(got.Spec.EnvFromSecrets, want) {
		t.Fatalf("envFromSecrets = %v, want %v", got.Spec.EnvFromSecrets, want)
	}
	if want := []string{"web-files", olderGroup + "-files", newerGroup + "-files"}; !slices.Equal(got.Spec.FilesFromSecrets, want) {
		t.Fatalf("filesFromSecrets = %v, want %v", got.Spec.FilesFromSecrets, want)
	}
}

func TestTriggerResetsCommitIDWhenOmitted(t *testing.T) {
	ds := newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.BuildCommit = "stale-commit" // was set by a previous pinned deploy
	svc, cl := newService(ds, app)

	_, err := svc.Trigger(context.Background(), "web", TriggerParams{})
	if err != nil {
		t.Fatalf("Trigger without commitId: %v", err)
	}
	got := getApp(t, cl, "web")
	if got.Spec.BuildCommit != "" {
		t.Errorf("spec.buildCommit should be reset to empty on a non-commitId trigger; got %q", got.Spec.BuildCommit)
	}
}

func TestTriggerAfterRepoRollbackClearsImageOverride(t *testing.T) {
	ds := newFakeStore()
	app := sampleApp("web", "srv-1")
	app.Spec.Repo = "https://github.com/bex-co/web.git"
	app.Spec.Image = "zot.test/web:gen-4" // exact-image override left by Rollback
	svc, cl := newService(ds, app)

	deploy, err := svc.Trigger(context.Background(), "web", TriggerParams{})
	if err != nil {
		t.Fatalf("Trigger after rollback: %v", err)
	}
	if got := ds.setImage["srv-1"]; got != "" {
		t.Errorf("stored image override = %q, want cleared", got)
	}
	if got := getApp(t, cl, "web").Spec.Image; got != "" {
		t.Errorf("spec.image after source trigger = %q, want cleared", got)
	}
	if deploy.Image != "" {
		t.Errorf("source deploy row image = %q, want empty until the build resolves", deploy.Image)
	}
}

func TestTriggerRejectsCommitIDForCronJob(t *testing.T) {
	ds := newFakeStore()
	app := repoApp("cron", "srv-2", "main")
	app.Spec.Type = appv1alpha1.TypeCronJob
	svc, _ := newService(ds, app)

	_, err := svc.Trigger(context.Background(), "cron", TriggerParams{CommitID: "abc123"})
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "commitId is not supported for cron_job") {
		t.Errorf("commitId for cron_job: want core.ErrBadRequest, got %v", err)
	}
}

// TestTriggerValidatesCommitIDAsGitRef is the codex-security 2026-08 F5
// regression: commitId is the second caller field that becomes a git ref
// (spec.buildCommit → the clone phase's `git fetch origin "$REF"` argv), so it
// must pass the same validator Branch passes. An option-shaped value cannot
// resolve to a commit, which means the resolver-failure branch writes it RAW —
// the exact path that put attacker-chosen git options into the
// credential-holding clone container.
func TestTriggerValidatesCommitIDAsGitRef(t *testing.T) {
	for name, commitID := range map[string]string{
		"upload-pack option":  "--upload-pack=/bin/sh",
		"exec option":         "--exec=evil",
		"leading dash":        "-d",
		"shell metacharacter": "main; rm -rf /",
		"newline":             "main\n--upload-pack=x",
	} {
		t.Run(name, func(t *testing.T) {
			ds := newFakeStore()
			svc, _ := newService(ds, repoApp("svc", "srv-ref", "main"))
			_, err := svc.Trigger(context.Background(), "svc", TriggerParams{CommitID: commitID})
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "commitId must be a git ref") {
				t.Fatalf("commitId %q: want core.ErrBadRequest, got %v", commitID, err)
			}
		})
	}
	// A well-formed ref (SHA or branch) still passes.
	ds := newFakeStore()
	svc, _ := newService(ds, repoApp("svc", "srv-ref-ok", "main"))
	if _, err := svc.Trigger(context.Background(), "svc", TriggerParams{CommitID: "abcdef1234567890abcdef1234567890abcdef12"}); err != nil {
		t.Fatalf("valid SHA commitId rejected: %v", err)
	}
}

// --- clearCache enum validation (w3/m46) --------------------------------------

func TestTriggerRejectsUnknownClearCache(t *testing.T) {
	ds := newFakeStore()
	svc, _ := newService(ds, sampleApp("svc", "srv-cc"))

	_, err := svc.Trigger(context.Background(), "svc", TriggerParams{ClearCache: "purge"})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("unknown clearCache: want core.ErrBadRequest, got %v", err)
	}
}

func TestTriggerAcceptsClearCacheEnum(t *testing.T) {
	// "clear" stamps a release-scoped reset; do_not_clear and omission do not.
	ds := newFakeStore()
	svc, cl := newService(ds, sampleApp("svc", "srv-cc"))
	if _, err := svc.Trigger(context.Background(), "svc", TriggerParams{ClearCache: "clear"}); err != nil {
		t.Fatalf("clear: %v", err)
	}
	var app appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "svc"}, &app); err != nil {
		t.Fatal(err)
	}
	if got := app.Annotations[appv1alpha1.AnnotationClearCacheReleaseGeneration]; got != "2" {
		t.Fatalf("clear annotation = %q, want 2", got)
	}
	if _, err := svc.Trigger(context.Background(), "svc", TriggerParams{ClearCache: "do_not_clear"}); err != nil {
		t.Fatalf("do_not_clear: %v", err)
	}
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "svc"}, &app); err != nil {
		t.Fatal(err)
	}
	if _, sticky := app.Annotations[appv1alpha1.AnnotationClearCacheReleaseGeneration]; sticky {
		t.Fatal("do_not_clear must clear the reset marker")
	}
	if _, err := svc.Trigger(context.Background(), "svc", TriggerParams{}); err != nil {
		t.Fatalf("omitted: %v", err)
	}
}

// --- deployMode reject/accept paths (t009) ------------------------------------

func TestTriggerDeployOnlyAcceptsImageBacked(t *testing.T) {
	ds := newFakeStore()
	svc, _ := newService(ds, sampleApp("svc", "srv-4"))
	// sampleApp uses Image: "svc:v1" (image-backed), so deploy_only is fine.

	_, err := svc.Trigger(context.Background(), "svc", TriggerParams{DeployMode: "deploy_only"})
	if err != nil {
		t.Errorf("deploy_only for image-backed: want nil, got %v", err)
	}
}

type fakePullSecretPreparer struct {
	calls int
	name  string
	// credentials maps each credential that still exists to its pull Secret.
	credentials map[string]string
	// replaced maps a replaced credential to the one its Secret holds now.
	replaced  map[string]string
	refreshed []string
	// images is the image each refresh was for.
	images []string
}

func (f *fakePullSecretPreparer) EnsurePullSecret(_ context.Context, _ *appv1alpha1.App) (string, error) {
	f.calls++
	return f.name, nil
}

func (f *fakePullSecretPreparer) EnsureCredentialPullSecret(_ context.Context, _ *appv1alpha1.App, image, credentialID string) (appv1alpha1.ReleaseRegistryBinding, error) {
	f.refreshed = append(f.refreshed, credentialID)
	f.images = append(f.images, image)
	secret, ok := f.credentials[credentialID]
	if !ok {
		return appv1alpha1.ReleaseRegistryBinding{}, nil
	}
	return appv1alpha1.ReleaseRegistryBinding{CredentialID: cmp.Or(f.replaced[credentialID], credentialID), PullSecret: secret}, nil
}

func TestTriggerMaterializesPendingSourcePullSecret(t *testing.T) {
	ds := newFakeStore()
	app := sampleApp("svc", "srv-pull")
	app.Spec.ExternalRegistryPullSecret = "active-release-pull"
	svc, cl := newService(ds, app)
	preparer := &fakePullSecretPreparer{name: "svc-registry-pull"}
	svc.PullSecrets = preparer

	if _, err := svc.Trigger(context.Background(), "svc", TriggerParams{}); err != nil {
		t.Fatalf("Trigger: %v", err)
	}
	if preparer.calls != 1 {
		t.Fatalf("pull-secret preparations = %d, want 1", preparer.calls)
	}
	var got appv1alpha1.App
	if err := cl.Get(context.Background(), client.ObjectKey{Namespace: app.Namespace, Name: app.Name}, &got); err != nil {
		t.Fatalf("get App: %v", err)
	}
	if got.Spec.ExternalRegistryPullSecret != "svc-registry-pull" {
		t.Fatalf("deploy pull secret = %q, want svc-registry-pull", got.Spec.ExternalRegistryPullSecret)
	}
}

// --- imageUrl accept/reject paths (w2/m44) ------------------------------------

func TestTriggerImageURLRejectsRepoBacked(t *testing.T) {
	ds := newFakeStore()
	app := sampleApp("svc", "srv-10")
	app.Spec.Image = ""
	app.Spec.Repo = "https://github.com/bex-co/hello.git"
	svc, _ := newService(ds, app)

	_, err := svc.Trigger(context.Background(), "svc", TriggerParams{ImageURL: "nginx:1.27"})
	if !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("imageUrl for repo-backed: want core.ErrBadRequest, got %v", err)
	}
	if img, wrote := ds.setImage["srv-10"]; wrote {
		t.Errorf("refused trigger wrote row image %q", img)
	}
}

func TestTriggerImageURLAcceptsImageBacked(t *testing.T) {
	ds := newFakeStore()
	app := sampleApp("svc", "srv-11")
	app.Spec.Image = "docker.io/library/nginx:1.26"
	svc, cl := newService(ds, app)

	_, err := svc.Trigger(context.Background(), "svc", TriggerParams{ImageURL: "nginx:1.27"})
	if err != nil {
		t.Fatalf("imageUrl for image-backed: want nil, got %v", err)
	}
	got := getApp(t, cl, "svc")
	selected := got.ActiveReleaseConfig()
	if got.Spec.Image != "docker.io/library/nginx:1.26" || selected == nil || selected.Image != "nginx:1.27" || selected.SourceGeneration != 0 {
		t.Fatalf("saved image %q / runtime selection %+v", got.Spec.Image, selected)
	}
}

// TestTriggerImageURLMustKeepConfiguredRepository pins Render's imageUrl
// contract (w8/042): host, repository and image name must match the saved
// image; only the tag or digest may change. The refusal opens no deploy.
func TestTriggerImageURLMustKeepConfiguredRepository(t *testing.T) {
	for _, tc := range []struct {
		saved, requested string
		ok               bool
	}{
		{"docker.io/traefik/whoami:v1.10", "docker.io/traefik/whoami:v1.11.0", true},
		{"docker.io/traefik/whoami:v1.10", "traefik/whoami@sha256:" + strings.Repeat("b", 64), true},
		{"nginx:1.26", "docker.io/library/nginx:1.27", true},
		{"ghcr.io/acme/web", "ghcr.io/acme/web:v2", true},
		{"docker.io/traefik/whoami:v1.10", "docker.io/library/nginx:1.27", false},
		{"docker.io/traefik/whoami:v1.10", "ghcr.io/traefik/whoami:v1.10", false},
		{"ghcr.io/acme/web:v1", "ghcr.io/acme/api:v1", false},
		{"ghcr.io/acme/web:v1", "ghcr.io/other/web:v1", false},
	} {
		t.Run(tc.saved+" -> "+tc.requested, func(t *testing.T) {
			ds := newFakeStore()
			app := sampleApp("svc", "srv-12")
			app.Spec.Image = tc.saved
			svc, _ := newService(ds, app)
			_, err := svc.Trigger(context.Background(), "svc", TriggerParams{ImageURL: tc.requested})
			if tc.ok {
				if err != nil {
					t.Fatalf("same-repository deploy refused: %v", err)
				}
				return
			}
			if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "configured image") {
				t.Fatalf("cross-repository deploy = %v, want named 400", err)
			}
			if ds.nextID != 0 {
				t.Fatal("refused trigger opened a deploy row")
			}
		})
	}
}

// The saved row and its projected spec remain unchanged. A release-scoped
// selection survives projection, but expires for the next standard deploy.
func TestTriggerImageOverrideSurvivesProjectionWithoutChangingSavedImage(t *testing.T) {
	for _, status := range []string{store.DeployLive, store.DeployUpdateFailed} {
		t.Run(status, func(t *testing.T) {
			ctx := context.Background()
			ds := newFakeStore()
			app := sampleApp("svc", "srv-11")
			app.Spec.Image = "nginx:1.26"
			svc, cl := newService(ds, app)
			d, err := svc.Trigger(ctx, "svc", TriggerParams{ImageURL: "nginx:1.27"})
			if err != nil {
				t.Fatal(err)
			}
			if d.Image != "nginx:1.27" {
				t.Fatalf("deploy image = %q", d.Image)
			}
			if len(ds.setImage) != 0 {
				t.Fatal("override changed saved row image")
			}
			projected := getApp(t, cl, "svc")
			projected.Spec.Image = "nginx:1.26"
			if err := cl.Update(ctx, projected); err != nil {
				t.Fatal(err)
			}
			if got := getApp(t, cl, "svc").ActiveReleaseConfig(); got == nil || got.Image != "nginx:1.27" {
				t.Fatalf("projection lost override: %+v", got)
			}
			if won, err := ds.CloseDeploy(ctx, d.ID, status, "nginx:1.27"); err != nil || !won {
				t.Fatalf("complete override as %s: changed %v, error %v", status, won, err)
			}
			next, err := svc.Trigger(ctx, "svc", TriggerParams{})
			if err != nil {
				t.Fatal(err)
			}
			if next.Image != "nginx:1.26" || getApp(t, cl, "svc").Spec.ReleaseConfig != nil {
				t.Fatalf("standard deploy did not use saved settings: %+v", next)
			}
			if len(ds.setImage) != 0 {
				t.Fatal("deploy completion changed saved row image")
			}
		})
	}
}

// --- Restart opens a deploy row (t009) -----------------------------------------

func TestRestartOpensDeploy(t *testing.T) {
	ds := newFakeStore()
	svc, cl := newService(ds, sampleApp("web", "srv-5"))

	d, err := svc.Trigger(context.Background(), "web", TriggerParams{})
	if err != nil {
		t.Fatalf("Trigger (restart): %v", err)
	}
	if d.Trigger != "api" || d.Status != store.DeployCreated {
		t.Errorf("Restart deploy = %+v, want trigger=api, status=created", d)
	}
	// RestartedAt must be bumped so the operator rolls the pods.
	app := getApp(t, cl, "web")
	if app.Spec.RestartedAt == "" {
		t.Error("Restart must bump spec.restartedAt")
	}
	// BuildCommit must remain empty (Restart is not a commitId-pinned deploy).
	if app.Spec.BuildCommit != "" {
		t.Errorf("Restart must not set spec.buildCommit; got %q", app.Spec.BuildCommit)
	}
}

// --- Store-off 503 ----------------------------------------------------------

func TestVerbsUnavailableWithoutStore(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web", "srv-1"))
	ctx := context.Background()

	if _, err := svc.List(ctx, "web", ListFilter{}); !errors.Is(err, core.ErrDeploysUnavailable) {
		t.Errorf("List: want ErrDeploysUnavailable, got %v", err)
	}
	if _, err := svc.Get(ctx, "web", "dep-1"); !errors.Is(err, core.ErrDeploysUnavailable) {
		t.Errorf("Get: want ErrDeploysUnavailable, got %v", err)
	}
	if _, err := svc.Trigger(ctx, "web", TriggerParams{}); !errors.Is(err, core.ErrDeploysUnavailable) {
		t.Errorf("Trigger: want ErrDeploysUnavailable, got %v", err)
	}
}

// --- REST fragment ------------------------------------------------------------

func TestRESTListGetTrigger(t *testing.T) {
	ds := newFakeStore()
	first, _ := ds.CreateDeploy(context.Background(), "srv-1", "create", "web:v1", 1, store.CommitInfo{}, "")
	// Live, so the trigger below starts at once (201); one behind an open
	// deploy waits and answers 202 (w8/378).
	if won, err := ds.CloseDeploy(context.Background(), first.ID, store.DeployLive, "web:v1"); err != nil || !won {
		t.Fatalf("close first live: won=%v err=%v", won, err)
	}
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	do := newRESTHarness(t, svc)

	rec := do("GET", "/v1/services/web/deploys")
	if rec.Code != http.StatusOK {
		t.Fatalf("list: code=%d body=%s", rec.Code, rec.Body)
	}
	if list := decodeList(t, rec); len(list) != 1 || list[0].Deploy.ID != first.ID {
		t.Fatalf("list envelope = %s", rec.Body)
	}

	rec = do("POST", "/v1/services/web/deploys")
	if rec.Code != http.StatusCreated {
		t.Fatalf("trigger: code=%d body=%s", rec.Code, rec.Body)
	}
	var created renderDeploy
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.Trigger != "api" {
		t.Fatalf("trigger body = %s (err %v)", rec.Body, err)
	}

	rec = do("GET", "/v1/services/web/deploys/"+created.ID)
	if rec.Code != http.StatusOK {
		t.Fatalf("get: code=%d body=%s", rec.Code, rec.Body)
	}
	rec = do("GET", "/v1/services/web/deploys/dep-nope")
	if rec.Code != http.StatusNotFound {
		t.Errorf("get unknown: code=%d, want 404", rec.Code)
	}
}

func TestRESTTriggerWithCommitID(t *testing.T) {
	ds := newFakeStore()
	svc, cl := newService(ds, repoApp("web", "srv-1", "main"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	req := httptest.NewRequest("POST", "/v1/services/web/deploys", strings.NewReader(`{"commitId":"deadbeef"}`))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("trigger with commitId: code=%d body=%s", rec.Code, rec.Body)
	}
	app := getApp(t, cl, "web")
	if app.Spec.BuildCommit != "deadbeef" {
		t.Errorf("spec.buildCommit = %q, want %q", app.Spec.BuildCommit, "deadbeef")
	}
}

// TestRESTTriggerClearCacheEnum pins Render's real wire type for clearCache:
// the string enum "clear"/"do_not_clear" (cli/pkg/client/types_gen.go), not a
// bool — the official CLI always sends one of these two values on every
// deploys-create call. bex builds are already always cache-free, so both
// recognized values are accepted as no-ops; only an unrecognized value 400s.
func TestRESTTriggerClearCacheEnum(t *testing.T) {
	ds := newFakeStore()
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	mux := http.NewServeMux()
	svc.RegisterREST(mux)

	trigger := func(body string) int {
		req := httptest.NewRequest("POST", "/v1/services/web/deploys", strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec.Code
	}

	if code := trigger(`{"clearCache":"do_not_clear"}`); code != http.StatusCreated {
		t.Errorf(`clearCache="do_not_clear": want 201, got %d`, code)
	}
	if code := trigger(`{"clearCache":"clear"}`); code != http.StatusCreated {
		t.Errorf(`clearCache="clear": want 201, got %d`, code)
	}
	if code := trigger(`{}`); code != http.StatusCreated {
		t.Errorf("omitted clearCache: want 201, got %d", code)
	}
	if code := trigger(`{"clearCache":"purge_everything"}`); code != http.StatusBadRequest {
		t.Errorf("unknown clearCache value: want 400, got %d", code)
	}
	if code := trigger(`{"clearCache":true}`); code != http.StatusBadRequest {
		t.Errorf("bool clearCache (the old, wrong wire type): want 400 (JSON decode failure), got %d", code)
	}
}

func TestREST503WithoutStore(t *testing.T) {
	svc, _ := newService(nil, sampleApp("web", "srv-1"))
	do := newRESTHarness(t, svc)

	if rec := do("GET", "/v1/services/web/deploys"); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("code=%d, want 503", rec.Code)
	}
}

// --- MCP parity ---------------------------------------------------------------

// TestMCPMatchesREST drives list_deploys/get_deploy over an in-memory MCP
// session and asserts the structured results are identical to what List/Get
// (the same Service the REST fragment calls) return — three-adapter parity,
// not a second implementation.
func TestMCPMatchesREST(t *testing.T) {
	ds := newFakeStore()
	first, _ := ds.CreateDeploy(context.Background(), "srv-1", "create", "web:v1", 1, store.CommitInfo{}, "")
	svc, _ := newService(ds, sampleApp("web", "srv-1"))
	ctx := context.Background()
	cs := newMCPSession(t, svc)

	tools, err := cs.ListTools(ctx, nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	have := map[string]bool{}
	for _, tl := range tools.Tools {
		have[tl.Name] = true
	}
	for _, want := range []string{"list_deploys", "get_deploy"} {
		if !have[want] {
			t.Errorf("tool %q not registered", want)
		}
	}

	res, err := cs.CallTool(ctx, &mcp.CallToolParams{Name: "list_deploys", Arguments: map[string]any{"serviceId": "web"}})
	if err != nil || res.IsError {
		t.Fatalf("list_deploys: %v isErr=%v", err, res.IsError)
	}
	var got listDeploysPage
	got.Cursor = rendertest.DecodeMCPListWithCursor(t, res, &got.Deploys)
	restList, err := svc.List(ctx, "web", ListFilter{})
	if err != nil || len(got.Deploys) != len(restList) || got.Deploys[0].ID != first.ID {
		t.Fatalf("list_deploys = %+v, want to match List() = %+v (err %v)", got, restList, err)
	}

	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_deploy", Arguments: map[string]any{"serviceId": "web", "deployId": first.ID}})
	if err != nil || res.IsError {
		t.Fatalf("get_deploy: %v isErr=%v", err, res.IsError)
	}
	rendertest.AssertRenderMCPResult(t, "get_deploy", res)
	var oneGot renderDeploy
	if err := decodeStructured(res.StructuredContent, &oneGot); err != nil {
		t.Fatalf("decode get_deploy result: %v", err)
	}
	if oneGot.ID != first.ID || oneGot.Status != store.DeployCreated {
		t.Errorf("get_deploy = %+v", oneGot)
	}

	// An unknown deploy id is a tool error, not a silent empty result.
	res, err = cs.CallTool(ctx, &mcp.CallToolParams{Name: "get_deploy", Arguments: map[string]any{"serviceId": "web", "deployId": "dep-nope"}})
	if err != nil {
		t.Fatalf("get_deploy unknown transport error: %v", err)
	}
	if !res.IsError {
		t.Errorf("get_deploy with unknown id: want a tool error, got %+v", res)
	}
}

func decodeStructured(v any, out any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, out)
}

// TestMCPTriggerClearCacheAcceptsRendersBoolean is w5/m145: Render's MCP
// server types trigger_deploy's clearCache as a boolean, so an agent written
// against it sends true/false. bex accepts that and keeps the REST strings;
// true stamps the release-scoped reset exactly as REST's "clear" does.
func TestMCPTriggerClearCacheAcceptsRendersBoolean(t *testing.T) {
	ds := newFakeStore()
	svc, cl := newService(ds, sampleApp("svc", "srv-cc"))
	call := func(v any) *mcp.CallToolResult {
		t.Helper()
		res, err := newMCPSession(t, svc).CallTool(context.Background(), &mcp.CallToolParams{
			Name: "trigger_deploy", Arguments: map[string]any{"serviceId": "svc", "clearCache": v},
		})
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	marker := func() (string, bool) {
		var app appv1alpha1.App
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "svc"}, &app); err != nil {
			t.Fatal(err)
		}
		v, ok := app.Annotations[appv1alpha1.AnnotationClearCacheReleaseGeneration]
		return v, ok
	}
	if res := call(true); res.IsError {
		t.Fatalf("clearCache:true refused: %+v", res.Content)
	} else {
		rendertest.AssertRenderMCPResult(t, "trigger_deploy", res)
	}
	if _, ok := marker(); !ok {
		t.Fatal("clearCache:true did not stamp the cache reset")
	}
	if res := call(false); res.IsError {
		t.Fatalf("clearCache:false refused: %+v", res.Content)
	}
	if _, ok := marker(); ok {
		t.Fatal("clearCache:false must clear the reset marker, as do_not_clear does")
	}
	if res := call("clear"); res.IsError {
		t.Fatalf("the REST string still works: %+v", res.Content)
	}
	if res := call(3); !res.IsError {
		t.Fatal("a number clearCache should be refused")
	}
}

// TestTriggerCausesAreRecordedAsFired is w4/413: the REST/API path records
// "api", the dashboard path records "manual", and a clearCache=clear deploy
// keeps the flag on its row for the events feed.
func TestTriggerCausesAreRecordedAsFired(t *testing.T) {
	ds := newFakeStore()
	svc, _ := newService(ds, sampleApp("svc", "srv-cause"))

	apiView, err := svc.Trigger(context.Background(), "svc", TriggerParams{})
	if err != nil {
		t.Fatalf("API trigger: %v", err)
	}
	if apiView.Trigger != store.TriggerAPI {
		t.Errorf("API deploy trigger = %q, want %q", apiView.Trigger, store.TriggerAPI)
	}

	manualView, err := svc.TriggerManual(context.Background(), "svc", TriggerParams{ClearCache: "clear"})
	if err != nil {
		t.Fatalf("manual trigger: %v", err)
	}
	if manualView.Trigger != store.TriggerManual {
		t.Errorf("manual deploy trigger = %q, want %q", manualView.Trigger, store.TriggerManual)
	}
	row, err := ds.GetDeploy(context.Background(), "srv-cause", manualView.ID)
	if err != nil {
		t.Fatal(err)
	}
	if row.Trigger != store.TriggerManual || !row.ClearCache {
		t.Errorf("stored row = trigger %q clearCache %v, want manual/true", row.Trigger, row.ClearCache)
	}
}
