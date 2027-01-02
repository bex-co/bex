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

package rollout

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	jsonpatch "github.com/evanphx/json-patch/v5"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Stage holds one App's writes in memory so a request that changes several of
// its settings publishes them as ONE operator-visible configuration (w8/m56).
//
// A compound PATCH /v1/services/{id} applies each field through its own setter,
// and each setter used to commit its own App patch. The operator reconciles
// every stored generation, so a patch clearing the health check and the
// pre-deploy command together first published "health cleared, old pre-deploy
// command" — a release that ran the command the same request removed.
//
// Stage is a client.Client: reads of the staged App answer the staged copy, and
// writes to it are applied to that copy instead of the API server. Every other
// object, every dry-run, and every status write passes straight through, so
// each setter keeps its own validation, audit and store effects unchanged.
// Publish then writes the accumulated change once.
type Stage struct {
	client.Client

	mu       sync.Mutex
	key      client.ObjectKey
	original *appv1alpha1.App
	staged   *appv1alpha1.App
	// pendingSave reports that a write since the last publish saved its change
	// for the next deploy (AnnotationPendingSourceGeneration), so the publish
	// names its own generation in that marker. Comparing the annotations cannot
	// tell: a source save's marker is on the live App before the publish
	// (stageOrWrite), so original and staged both carry it (w34-routine/508).
	pendingSave bool
}

// NewStage stages writes to a (as read) on top of cl.
func NewStage(cl client.Client, a *appv1alpha1.App) *Stage {
	return &Stage{
		Client:   cl,
		key:      client.ObjectKeyFromObject(a),
		original: a.DeepCopy(),
		staged:   a.DeepCopy(),
	}
}

// StoredSpec is the spec a's stored App has: a's own, or, when cl is the Stage
// that holds a, the one without the changes still staged on it. A write that
// records the spec a deploy was requested with (core.HoldForNextDeploy) before
// the publish records this one.
func StoredSpec(cl client.Client, a *appv1alpha1.App) appv1alpha1.AppSpec {
	if st, ok := cl.(*Stage); ok && client.ObjectKeyFromObject(a) == st.key {
		st.mu.Lock()
		defer st.mu.Unlock()
		return *st.original.Spec.DeepCopy()
	}
	return a.Spec
}

func (s *Stage) holds(obj client.Object) (*appv1alpha1.App, bool) {
	a, ok := obj.(*appv1alpha1.App)
	return a, ok && client.ObjectKeyFromObject(a) == s.key
}

// Get answers the staged App for its key.
func (s *Stage) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	if a, ok := obj.(*appv1alpha1.App); ok && key == s.key {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.staged.DeepCopyInto(a)
		return nil
	}
	return s.Client.Get(ctx, key, obj, opts...)
}

// List answers the API server's list with the staged App in place of the live one.
func (s *Stage) List(ctx context.Context, list client.ObjectList, opts ...client.ListOption) error {
	if err := s.Client.List(ctx, list, opts...); err != nil {
		return err
	}
	apps, ok := list.(*appv1alpha1.AppList)
	if !ok {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range apps.Items {
		if client.ObjectKeyFromObject(&apps.Items[i]) == s.key {
			s.staged.DeepCopyInto(&apps.Items[i])
		}
	}
	return nil
}

// Patch applies a write to the staged App to the staged copy and answers obj
// with the result, as the API server would. Dry-runs go to the API server, and
// so does a write that leaves the spec alone: it moves nothing the operator
// releases, and a setter may need it durable before its store write — the
// source row's pending-source marker must reach the App before the projector
// can see the new source row (SetSourceAndRegistryCredential).
func (s *Stage) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	a, ok := s.holds(obj)
	if !ok || isDryRun(opts) {
		return s.Client.Patch(ctx, obj, patch, opts...)
	}
	data, err := patch.Data(obj)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next, err := applyPatch(s.staged, patch.Type(), data)
	if err != nil {
		return err
	}
	return s.stageOrWrite(ctx, next, a, func() error { return s.Client.Patch(ctx, obj, patch, opts...) })
}

// stageOrWrite stages next unless it leaves the spec alone, in which case write
// sends it to the API server and the stage rebases onto the App it answered —
// so the publish neither repeats that write nor loses its lock to it.
func (s *Stage) stageOrWrite(ctx context.Context, next, a *appv1alpha1.App, write func() error) error {
	// A setter's marker names the generation after the one it read here.
	pending, marked := appv1alpha1.GenerationAnnotation(next, appv1alpha1.AnnotationPendingSourceGeneration)
	pendingSave := s.pendingSave || (marked && pending > s.staged.Generation)
	if !apiequality.Semantic.DeepEqual(next.Spec, s.staged.Spec) {
		s.staged, s.pendingSave = next, pendingSave
		next.DeepCopyInto(a)
		return nil
	}
	if err := write(); err != nil {
		if !apierrors.IsConflict(err) {
			return err
		}
		// A locked write reads the App again from the stage, so its next try
		// can only win on a stage that has caught up with the live App.
		live := s.original.DeepCopy()
		if rereadErr := core.RereadApp(ctx, s.Client, live); rereadErr != nil {
			return rereadErr
		}
		if rebaseErr := s.rebaseOnto(live); rebaseErr != nil {
			return rebaseErr
		}
		return err
	}
	s.pendingSave = pendingSave
	if err := s.rebaseOnto(a.DeepCopy()); err != nil {
		return err
	}
	s.staged.DeepCopyInto(a)
	return nil
}

// rebaseOnto moves the stage onto live, the staged change kept.
func (s *Stage) rebaseOnto(live *appv1alpha1.App) error {
	rebased, err := s.rebase(live)
	if err != nil {
		return err
	}
	s.original, s.staged = live, rebased
	return nil
}

func applyPatch(a *appv1alpha1.App, patchType types.PatchType, data []byte) (*appv1alpha1.App, error) {
	current, err := json.Marshal(a)
	if err != nil {
		return nil, err
	}
	var patched []byte
	switch patchType {
	case types.MergePatchType:
		patched, err = jsonpatch.MergePatch(current, data)
	case types.JSONPatchType:
		var p jsonpatch.Patch
		if p, err = jsonpatch.DecodePatch(data); err == nil {
			patched, err = p.Apply(current)
		}
	default:
		return nil, fmt.Errorf("rollout: cannot stage a %s patch to service %q", patchType, a.Name)
	}
	if err != nil {
		return nil, err
	}
	next := &appv1alpha1.App{}
	if err := json.Unmarshal(patched, next); err != nil {
		return nil, err
	}
	next.ResourceVersion, next.Generation, next.UID = a.ResourceVersion, a.Generation, a.UID
	return next, nil
}

// Update is Patch for a whole-object write.
func (s *Stage) Update(ctx context.Context, obj client.Object, opts ...client.UpdateOption) error {
	a, ok := s.holds(obj)
	if !ok || isDryRunUpdate(opts) {
		return s.Client.Update(ctx, obj, opts...)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	next := a.DeepCopy()
	next.ResourceVersion, next.Generation, next.UID = s.staged.ResourceVersion, s.staged.Generation, s.staged.UID
	next.Status = s.staged.Status
	return s.stageOrWrite(ctx, next, a, func() error { return s.Client.Update(ctx, obj, opts...) })
}

func isDryRun(opts []client.PatchOption) bool {
	var po client.PatchOptions
	po.ApplyOptions(opts)
	return len(po.DryRun) > 0
}

func isDryRunUpdate(opts []client.UpdateOption) bool {
	var uo client.UpdateOptions
	uo.ApplyOptions(opts)
	return len(uo.DryRun) > 0
}

// Publish writes the staged App in one patch under an optimistic lock. It
// answers nil when nothing was staged.
//
// A lost race re-reads the live App and re-applies this request's own change on
// top of it — the same field-level outcome the setters' individual merge
// patches had — re-stamping the pending-source marker against the new read.
// Publish is safe to call more than once; later calls publish what was staged
// since the last.
//
// judge, when not nil, may refuse the change from the live spec to the one each
// attempt would write, which a setter judged on the App as it was read.
func (s *Stage) Publish(ctx context.Context, judge func(ctx context.Context, from, to appv1alpha1.AppSpec) error) (*appv1alpha1.App, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if apiequality.Semantic.DeepEqual(s.original.ObjectMeta, s.staged.ObjectMeta) &&
		apiequality.Semantic.DeepEqual(s.original.Spec, s.staged.Spec) {
		return nil, nil
	}
	next := s.original.DeepCopy()
	if err := PatchAppLocked(ctx, s.Client, next, func(a *appv1alpha1.App) error {
		rebased, err := s.rebase(a.DeepCopy())
		if err != nil {
			return err
		}
		if judge != nil {
			if err := judge(ctx, a.Spec, rebased.Spec); err != nil {
				return err
			}
		}
		*a = *rebased
		return nil
	}); err != nil {
		return nil, err
	}
	s.original, s.staged, s.pendingSave = next.DeepCopy(), next.DeepCopy(), false
	return next, nil
}

// rebase re-applies the staged change on top of live — on the first attempt
// live is original, so the result is exactly the staged App. The pending-source
// marker a setter stamps names "the generation my write produces", which after
// a lost race is live's next one, not original's. The record of the spec a
// release ahead was requested with is decided against live too
// (core.HoldForNextDeploy): live's own record of the release it stamps is
// kept, a release stamped since gets live's spec, which this change has not
// touched, and a release adopted since gets none. Every staged write is
// save-only (ApplyServicePatch, rollout.WithSaveOnly, PatchHeld), so none
// stamps a release or selects a release image for rebase to carry; a change
// that deploys (PatchChange) stamps its release on the App rebase answers.
//
// A deploy requested since the change was read may have pinned a commit and
// minted a clone token on live. A change that leaves that deploy's source
// drops both, as it drops the ones it read (w5/138): neither may reach the
// repository or branch it moves to.
func (s *Stage) rebase(live *appv1alpha1.App) (*appv1alpha1.App, error) {
	original, err := json.Marshal(s.original)
	if err != nil {
		return nil, err
	}
	staged, err := json.Marshal(s.staged)
	if err != nil {
		return nil, err
	}
	current, err := json.Marshal(live)
	if err != nil {
		return nil, err
	}
	diff, err := jsonpatch.CreateMergePatch(original, staged)
	if err != nil {
		return nil, err
	}
	merged, err := jsonpatch.MergePatch(current, diff)
	if err != nil {
		return nil, err
	}
	next := &appv1alpha1.App{}
	if err := json.Unmarshal(merged, next); err != nil {
		return nil, err
	}
	from, to := &s.original.Spec, &s.staged.Spec
	if !apiequality.Semantic.DeepEqual(from.Env, live.Spec.Env) {
		next.Spec.Env = rebaseEnv(from.Env, to.Env, live.Spec.Env)
	}
	if to.Repo != from.Repo && to.CloneSecret == "" {
		next.Spec.CloneSecret = ""
	}
	if (to.Repo != from.Repo || to.Branch != from.Branch) && to.BuildCommit == "" {
		next.Spec.BuildCommit = ""
	}
	if !s.pendingSave {
		return next, nil
	}
	requested := appv1alpha1.AnnotationRequestedRelease
	delete(next.Annotations, requested)
	if rec, ok := live.Annotations[requested]; ok {
		metav1.SetMetaDataAnnotation(&next.ObjectMeta, requested, rec)
	}
	if err := core.HoldForNextDeploy(next, live.Spec); err != nil {
		return nil, err
	}
	return next, nil
}

// rebaseEnv applies the change from one spec.env to another to live's, one
// variable at a time. A merge patch replaces the whole list, which would put
// back a variable another write moved to the env store since, and spec.env
// wins over that store (w36/033).
func rebaseEnv(from, to, live []appv1alpha1.EnvVar) []appv1alpha1.EnvVar {
	named := func(name string) func(appv1alpha1.EnvVar) bool {
		return func(v appv1alpha1.EnvVar) bool { return v.Name == name }
	}
	next := slices.Clone(live)
	for _, v := range from {
		if !slices.ContainsFunc(to, named(v.Name)) {
			next = slices.DeleteFunc(next, named(v.Name))
		}
	}
	for _, v := range to {
		if i := slices.IndexFunc(from, named(v.Name)); i >= 0 && apiequality.Semantic.DeepEqual(from[i], v) {
			continue
		}
		if i := slices.IndexFunc(next, named(v.Name)); i >= 0 {
			next[i] = v
		} else {
			next = append(next, v)
		}
	}
	return next
}

// PatchChange writes the change from read to changed onto the live App, under
// its lock: only what the change touches, so whatever landed since read stays
// (w36/033). settle completes each attempt on the App about to be stored, given
// the live spec from before the change: it stamps the release that runs the
// change, or holds the change for the next deploy. It runs again when the write
// loses a race, as PatchAppLocked's mutate does. a is the App as last read, and
// ends as the App stored.
func PatchChange(ctx context.Context, cl client.Client, a, read, changed *appv1alpha1.App, settle func(next *appv1alpha1.App, before appv1alpha1.AppSpec) error) error {
	change := &Stage{original: read, staged: changed}
	return PatchAppLocked(ctx, cl, a, func(a *appv1alpha1.App) error {
		next, err := change.rebase(a)
		if err != nil {
			return err
		}
		if err := settle(next, a.Spec); err != nil {
			return err
		}
		*a = *next
		return nil
	})
}

// PatchHeld applies mutate to a and writes it as one change held for the next
// deploy, decided against the live App: a deploy requested, adopted or ended
// by a suspend since a was read neither runs the change nor loses the spec it
// was requested with (w36/018). A source save makes its spec write through it,
// behind the marker that is on the App before the save's row. When cl is the
// Stage that holds a, the change joins that stage and its Publish decides.
func PatchHeld(ctx context.Context, cl client.Client, a *appv1alpha1.App, mutate func(*appv1alpha1.App)) error {
	stage, joined := cl.(*Stage)
	joined = joined && stage.key == client.ObjectKeyFromObject(a)
	if !joined {
		stage = NewStage(cl, a)
	}
	base := client.MergeFrom(a.DeepCopy())
	before := StoredSpec(stage, a)
	mutate(a)
	if err := core.HoldForNextDeploy(a, before); err != nil {
		return err
	}
	if err := stage.Patch(ctx, a, base); err != nil || joined {
		return err
	}
	published, err := stage.Publish(ctx, nil)
	if published != nil {
		*a = *published
	}
	return err
}
