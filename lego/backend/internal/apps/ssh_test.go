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
	"strings"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/rendertest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const sshServiceID = "srv-d5t5d4v8g3c73f5m9peg"

type sshAuthzCall struct {
	relation string
	object   string
}

type sshAuthzRecorder struct {
	allow bool
	// freshDeny denies on the uncached path while the cached path still allows
	// — a member revoked on another replica whose positive is still warm here.
	freshDeny  bool
	calls      []sshAuthzCall
	freshCalls []sshAuthzCall
}

func (r *sshAuthzRecorder) Check(_ context.Context, _, relation, object string) (bool, error) {
	r.calls = append(r.calls, sshAuthzCall{relation: relation, object: object})
	return r.allow, nil
}

func (r *sshAuthzRecorder) CheckFresh(_ context.Context, _, relation, object string) (bool, error) {
	r.freshCalls = append(r.freshCalls, sshAuthzCall{relation: relation, object: object})
	if r.freshDeny {
		return false, nil
	}
	return r.allow, nil
}

func sshApp() *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Labels: map[string]string{
			core.LabelAppID: sshServiceID, core.LabelTenant: "tea-workspace",
		}},
		Spec:   appv1alpha1.AppSpec{Image: "example/web:v2", Type: appv1alpha1.TypeWebService, Tier: "starter", Replicas: 2},
		Status: appv1alpha1.AppStatus{Phase: appv1alpha1.PhaseRunning, Image: "example/web:v2", ActiveRevision: "rev-2"},
	}
}

func sshPod(name, image string, ready bool) *corev1.Pod {
	status := corev1.ConditionFalse
	if ready {
		status = corev1.ConditionTrue
	}
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Labels: map[string]string{
			core.PodLabelApp: "web", core.PodLabelRevision: "rev-2",
		}, CreationTimestamp: metav1.NewTime(time.Now().UTC())},
		Spec: corev1.PodSpec{Containers: []corev1.Container{{Name: core.AppContainer, Image: image}}},
		Status: corev1.PodStatus{Phase: corev1.PodRunning, Conditions: []corev1.PodCondition{{
			Type: corev1.PodReady, Status: status,
		}}},
	}
}

func TestSSHAddressInstancesAndSpecificResolution(t *testing.T) {
	app := sshApp()
	current := sshPod("web-rs-pod01", "example/web:v2", true)
	stale := sshPod("web-rs-old01", "example/web:v1", true)
	notReady := sshPod("web-rs-wait1", "example/web:v2", false)
	service := &Service{Base: &core.Base{Client: fakeClient(app, current, stale, notReady), Namespace: "default"}, SSHHost: "ssh.bex.co"}

	view, err := service.Get(context.Background(), sshServiceID)
	if err != nil {
		t.Fatal(err)
	}
	if view.SSHAddress != sshServiceID+"@ssh.bex.co" || toRenderService(view).ServiceDetails["sshAddress"] != view.SSHAddress {
		t.Fatalf("SSH address projection = %q / %+v", view.SSHAddress, toRenderService(view).ServiceDetails)
	}
	instances, err := service.ListInstances(context.Background(), sshServiceID)
	if err != nil || len(instances) != 3 {
		t.Fatalf("public instances = %+v, %v", instances, err)
	}
	currentID := ids.DeriveServiceInstance(sshServiceID, current.Name)
	target, err := service.ResolveSSHSession(context.Background(), currentID)
	if err != nil || target.PodName != current.Name || target.ServiceID != sshServiceID {
		t.Fatalf("specific target = %+v, %v", target, err)
	}
	for _, excludedID := range []string{
		ids.DeriveServiceInstance(sshServiceID, stale.Name),
		ids.DeriveServiceInstance(sshServiceID, notReady.Name),
	} {
		if _, err := service.ResolveSSHSession(context.Background(), excludedID); !errors.Is(err, core.ErrNotFound) {
			t.Fatalf("excluded instance %q resolved with %v", excludedID, err)
		}
	}
}

// Native SSH reaches the same pods/exec sink as the Browser Web Shell, so it
// must enforce the same can_view_sensitive relation (codex round-4 #8). A
// contributor holds can_operate and can_manage_ssh_keys but NOT
// can_view_sensitive, so this pins the transport that could otherwise be used to
// walk around CreateShellSession's boundary.
func TestResolveSSHSessionAuthorizesCanViewSensitiveOnTargetWorkspace(t *testing.T) {
	app := sshApp()
	recorder := &sshAuthzRecorder{allow: true}
	service := &Service{Base: &core.Base{
		Client:    fakeClient(app, sshPod("web-rs-pod01", "example/web:v2", true)),
		Namespace: "default",
		Workspace: coretest.Members{"user-a": {"tea-home", "tea-workspace"}},
		Authz:     recorder,
	}}

	if _, err := service.ResolveSSHSession(ctxAs("user-a"), sshServiceID); err != nil {
		t.Fatal(err)
	}
	// Two uncached decisions, same relation, same workspace: the auditing
	// AuthorizeApp's (can_view_sensitive is decided fresh at every gate,
	// w22/m1213) and the round-7 F7 re-assert beside the sink.
	want := sshAuthzCall{relation: core.RelCanViewSensitive, object: core.WorkspaceObject("tea-workspace")}
	if len(recorder.calls) != 0 {
		t.Fatalf("SSH cached authorization calls = %+v, want none", recorder.calls)
	}
	if len(recorder.freshCalls) != 2 || recorder.freshCalls[0] != want || recorder.freshCalls[1] != want {
		t.Fatalf("SSH fresh authorization calls = %+v", recorder.freshCalls)
	}

	// A member who can see the target but lacks can_view_sensitive must fail
	// before a session target is returned. This is the viewer/contributor denial
	// the public matrix later repeats against real OpenFGA.
	recorder.allow = false
	recorder.calls = nil
	recorder.freshCalls = nil
	if _, err := service.ResolveSSHSession(ctxAs("user-a"), sshServiceID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("under-privileged resolution = %v, want forbidden", err)
	}
	if len(recorder.freshCalls) != 1 || recorder.freshCalls[0].relation != core.RelCanViewSensitive || len(recorder.calls) != 0 {
		t.Fatalf("under-privileged authorization calls = %+v fresh, %+v cached; want the gate's one fresh denial", recorder.freshCalls, recorder.calls)
	}
}

// TestResolveSSHSessionReassertsFreshAuthorization pins codex round-7 F7: the
// gateway's target resolution converts a verified SSH key or browser ticket
// into a NEW hours-long pods/exec session, so the relation is consulted
// uncached — a member revoked on another replica, whose cached positive is
// still warm on this gateway process, must not open one last shell.
func TestResolveSSHSessionReassertsFreshAuthorization(t *testing.T) {
	recorder := &sshAuthzRecorder{allow: true, freshDeny: true}
	service := &Service{Base: &core.Base{
		Client:    fakeClient(sshApp(), sshPod("web-rs-pod01", "example/web:v2", true)),
		Namespace: "default",
		Authz:     recorder,
	}}
	if _, err := service.ResolveSSHSession(ctxAs("user-a"), sshServiceID); !errors.Is(err, core.ErrForbidden) {
		t.Fatalf("stale-positive resolution = %v, want forbidden", err)
	}
}

func TestSSHEligibleServiceTypesResolve(t *testing.T) {
	for _, serviceType := range []string{
		appv1alpha1.TypeWebService,
		appv1alpha1.TypePrivateService,
		appv1alpha1.TypeBackgroundWorker,
	} {
		t.Run(string(serviceType), func(t *testing.T) {
			app := sshApp()
			app.Spec.Type = serviceType
			service := &Service{Base: &core.Base{Client: fakeClient(app, sshPod("web-rs-pod01", "example/web:v2", true)), Namespace: "default"}, SSHHost: "ssh.bex.co"}
			view, err := service.Get(context.Background(), sshServiceID)
			if err != nil || view.SSHAddress == "" {
				t.Fatalf("eligible %s address = %q, %v", serviceType, view.SSHAddress, err)
			}
			if _, err := service.ResolveSSHSession(context.Background(), sshServiceID); err != nil {
				t.Fatalf("eligible %s resolution = %v", serviceType, err)
			}
		})
	}
}

func TestSSHEligibilityFailsClosed(t *testing.T) {
	for name, mutate := range map[string]func(*appv1alpha1.App){
		"free":         func(app *appv1alpha1.App) { app.Spec.Tier = "free" },
		"missing plan": func(app *appv1alpha1.App) { app.Spec.Tier = ""; rendertest.KubectlApplied(app) },
		"unknown plan": func(app *appv1alpha1.App) { app.Spec.Tier = "mystery" },
		"suspended":    func(app *appv1alpha1.App) { app.Spec.Suspended = true },
		"cron":         func(app *appv1alpha1.App) { app.Spec.Type = appv1alpha1.TypeCronJob },
		"static":       func(app *appv1alpha1.App) { app.Spec.Type = appv1alpha1.TypeStaticSite },
		"no revision":  func(app *appv1alpha1.App) { app.Status.ActiveRevision = "" },
		"no image":     func(app *appv1alpha1.App) { app.Status.Image = "" },
	} {
		t.Run(name, func(t *testing.T) {
			app := sshApp()
			mutate(app)
			service := &Service{Base: &core.Base{Client: fakeClient(app, sshPod("web-rs-pod01", "example/web:v2", true)), Namespace: "default"}, SSHHost: "ssh.bex.co"}
			view, err := service.Get(context.Background(), sshServiceID)
			if err != nil {
				t.Fatal(err)
			}
			unreleased := name == "no revision" || name == "no image"
			if unreleased && view.SSHAddress == "" {
				t.Fatal("configured eligible service should advertise address before it reaches Running")
			}
			if !unreleased && view.SSHAddress != "" {
				t.Fatalf("ineligible service advertised %q", view.SSHAddress)
			}
			_, err = service.ResolveSSHSession(context.Background(), sshServiceID)
			if !errors.Is(err, core.ErrConflict) {
				t.Fatalf("ResolveSSHSession = %v, want fail-closed conflict", err)
			}
			if unreleased && err.Error() != noLiveDeployRefusal {
				t.Fatalf("ResolveSSHSession = %v, want %q", err, noLiveDeployRefusal)
			}
		})
	}
}

func TestSSHAddressRejectsMalformedConfiguredHost(t *testing.T) {
	for _, host := range []string{
		"https://ssh.bex.co", "user@ssh.bex.co", "ssh.bex.co:22", "ssh.bex.co/path", "single-label",
	} {
		t.Run(host, func(t *testing.T) {
			service := &Service{Base: &core.Base{
				Client: fakeClient(sshApp()), Namespace: "default",
			}, SSHHost: host}
			view, err := service.Get(context.Background(), sshServiceID)
			if err != nil {
				t.Fatal(err)
			}
			if view.SSHAddress != "" {
				t.Fatalf("malformed host advertised as %q", view.SSHAddress)
			}
			if got := testutil.ToFloat64(service.SSHAddressGauge()); got != 0 {
				t.Fatalf("bex_api_ssh_address_advertised = %v for a malformed host, want 0", got)
			}
		})
	}

	service := &Service{Base: &core.Base{
		Client: fakeClient(sshApp()), Namespace: "default",
	}, SSHHost: "SSH.BEX.CO"}
	view, err := service.Get(context.Background(), sshServiceID)
	if err != nil || view.SSHAddress != sshServiceID+"@ssh.bex.co" {
		t.Fatalf("normalized host address = %q, %v", view.SSHAddress, err)
	}
	if got := testutil.ToFloat64(service.SSHAddressGauge()); got != 1 {
		t.Fatalf("bex_api_ssh_address_advertised = %v while the paid service carries an address, want 1", got)
	}
}

// TestSSHAddressGaugeIsZeroWithoutAHost pins w3-routine/252: production ran
// with BEX_SSH_HOST unset, so a paid, running service had no sshAddress, and
// the gauge SSHAddressNotAdvertised reads must say so.
func TestSSHAddressGaugeIsZeroWithoutAHost(t *testing.T) {
	service := &Service{Base: &core.Base{Client: fakeClient(sshApp()), Namespace: "default"}}
	view, err := service.Get(context.Background(), sshServiceID)
	if err != nil {
		t.Fatal(err)
	}
	if view.SSHAddress != "" {
		t.Fatalf("sshAddress = %q with no BEX_SSH_HOST", view.SSHAddress)
	}
	if got := testutil.ToFloat64(service.SSHAddressGauge()); got != 0 {
		t.Fatalf("bex_api_ssh_address_advertised = %v with no BEX_SSH_HOST, want 0", got)
	}
}

func TestReadyCurrentAppPodRejectsTerminatingAndWrongContainer(t *testing.T) {
	now := metav1.Now()
	terminating := sshPod("web-rs-term1", "example/web:v2", true)
	terminating.DeletionTimestamp = &now
	wrongContainer := sshPod("web-rs-other", "example/web:v2", true)
	wrongContainer.Spec.Containers[0].Name = "sidecar"
	wrongRevision := sshPod("web-rs-oldrev", "example/web:v2", true)
	wrongRevision.Labels[core.PodLabelRevision] = "rev-1"
	for name, pod := range map[string]*corev1.Pod{
		"terminating":     terminating,
		"wrong container": wrongContainer,
		"wrong revision":  wrongRevision,
	} {
		t.Run(name, func(t *testing.T) {
			if readyCurrentAppPod(pod, "example/web:v2", "rev-2") {
				t.Fatal("pod unexpectedly eligible for SSH")
			}
		})
	}
}

func TestSSHInstanceIDNeverLeaksRawPodNames(t *testing.T) {
	app := sshApp()
	pod := sshPod("raw-pod-name", "example/web:v2", true)
	service := &Service{Base: &core.Base{
		Client: fakeClient(app, pod), Namespace: "default",
	}}
	instances, err := service.ListInstances(context.Background(), sshServiceID)
	if err != nil {
		t.Fatal(err)
	}
	if len(instances) != 1 || strings.Contains(instances[0].ID, pod.Name) {
		t.Fatalf("pod name leaked through instance id: %+v", instances)
	}
	if _, err := service.ResolveSSHSession(context.Background(), instances[0].ID); err != nil {
		t.Fatalf("derived instance id did not resolve: %v", err)
	}
}

// TestSSHResolvesBexBuiltImages pins the w4/m236 regression: the view shows a
// bex-built image without its in-cluster registry host, but the pod runs the
// full reference. Comparing the two left every git-built service with "no
// Ready instance", so native SSH and the Web Shell refused it.
func TestSSHResolvesBexBuiltImages(t *testing.T) {
	const built = "zot.bex-registry.svc:5000/tea-workspace/web:gen-2@sha256:9a74b270ac7a1765e700f4c27e082223639738f4e8b6ee9dc3b180dfce12f8a9"
	app := sshApp()
	app.Spec.Image = ""
	app.Spec.Repo = "https://github.com/example/web"
	app.Status.Image = built
	pod := sshPod("web-rs-pod01", built, true)
	service := &Service{Base: &core.Base{Client: fakeClient(app, pod), Namespace: "default"}}
	if got := service.view(app).Image; got == built {
		t.Fatalf("precondition: the view should hide the registry host, got %q", got)
	}
	target, err := service.ResolveSSHSession(context.Background(), sshServiceID)
	if err != nil {
		t.Fatalf("bex-built service did not resolve: %v", err)
	}
	if target.PodName != pod.Name {
		t.Fatalf("resolved %q, want %q", target.PodName, pod.Name)
	}
}

func TestSSHInstanceIDCollisionFailsClosed(t *testing.T) {
	app := sshApp()
	first := sshPod("web-rs1-a1b2c", "example/web:v2", true)
	second := sshPod("web-rs2-a1b2c", "example/web:v2", true)
	first.UID = types.UID("same-pod-identity")
	second.UID = types.UID("same-pod-identity")
	service := &Service{Base: &core.Base{
		Client: fakeClient(app, first, second), Namespace: "default",
	}}
	targets, err := service.readySSHInstances(context.Background(), app, service.view(app))
	if err != nil {
		t.Fatal(err)
	}
	// Name-derived public ids differ, so both remain listed; the legacy
	// UID-derived selector is what must fail closed on ambiguity.
	if len(targets) != 2 {
		t.Fatalf("expected both name-distinct targets, got %+v", targets)
	}
	ambiguousID := ids.LegacyServiceInstanceID(sshServiceID, string(first.UID))
	if _, err := service.ResolveSSHSession(context.Background(), ambiguousID); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("ambiguous instance resolved with %v", err)
	}
}

// TestResolveSSHSessionByInstanceSlug pins Render's documented form (w4/m733,
// render.com/docs/ssh § Connecting to a specific instance): `srv-…-<slug>`
// reaches the one running instance whose id begins with the slug a log row
// and the metrics menu show. Since w4/m736 the 5-character slug is the id the
// listing gives, and every longer prefix of the 20-character id bex issued
// before keeps resolving. A form that begins no running instance's id, or two
// of them, refuses and never falls through to another replica.
func TestResolveSSHSessionByInstanceSlug(t *testing.T) {
	app := sshApp()
	first := sshPod("web-rs-pod01", "example/web:v2", true)
	second := sshPod("web-rs-pod02", "example/web:v2", true)
	stopped := sshPod("web-rs-old01", "example/web:v1", true)
	service := &Service{Base: &core.Base{Client: fakeClient(app, first, second, stopped), Namespace: "default"}, SSHHost: "ssh.bex.co"}
	firstID := ids.ServiceInstanceID(sshServiceID, first.Name)
	secondID := ids.ServiceInstanceID(sshServiceID, second.Name)
	if firstID == secondID {
		t.Fatal("precondition: the two pods' ids must differ")
	}
	prefixOf := func(pod string, n int) string {
		return ids.LegacyNameInstanceID(sshServiceID, pod)[:len(sshServiceID)+1+n]
	}

	listed, err := service.ListInstances(context.Background(), sshServiceID)
	if err != nil {
		t.Fatal(err)
	}
	listedIDs := map[string]bool{}
	for _, inst := range listed {
		listedIDs[inst.ID] = true
	}
	for _, pod := range []*corev1.Pod{first, second} {
		id := ids.ServiceInstanceID(sshServiceID, pod.Name)
		if !listedIDs[id] {
			t.Fatalf("listing %+v does not give %s the 5-character id %q", listed, pod.Name, id)
		}
		for _, sel := range []string{id, prefixOf(pod.Name, 12), ids.LegacyNameInstanceID(sshServiceID, pod.Name)} {
			target, err := service.ResolveSSHSession(context.Background(), sel)
			if err != nil || target.PodName != pod.Name || target.ID != id {
				t.Fatalf("selector %q = %+v, %v; want %s as %s", sel, target, err, pod.Name, id)
			}
		}
	}

	// The legacy UID-derived id keeps resolving.
	first.UID = types.UID("pod-01-uid")
	legacyService := &Service{Base: &core.Base{Client: fakeClient(app, first, second), Namespace: "default"}, SSHHost: "ssh.bex.co"}
	if target, err := legacyService.ResolveSSHSession(context.Background(), ids.LegacyServiceInstanceID(sshServiceID, string(first.UID))); err != nil || target.PodName != first.Name {
		t.Fatalf("legacy id = %+v, %v", target, err)
	}

	// The id of an instance that is not running, and a slug of no instance at
	// all, are Render's "no longer running" refusal.
	for _, slug := range []string{
		ids.ServiceInstanceID(sshServiceID, stopped.Name),
		sshServiceID + "-" + unusedSlug(firstID, secondID),
	} {
		_, err := service.ResolveSSHSession(context.Background(), slug)
		var refusal *ShellRefusal
		if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &refusal) || refusal.Reason != ShellRefusalInstanceGone {
			t.Fatalf("slug %q resolved with %v, want an instance_gone not-found", slug, err)
		}
	}
	// Four characters are not a slug, so they name nothing.
	if _, err := service.ResolveSSHSession(context.Background(), prefixOf(first.Name, ids.InstanceSlugLen-1)); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("4-character slug resolved with %v", err)
	}
}

// TestResolveSSHSessionCollidingInstancesStayReachable finds two pod names
// whose 5-character ids collide (w4/m736). Both stay listed and both stay SSH
// targets, each under the lengthened id the listing gives it, which reaches
// its own pod. The shared 5-character form names both, so it refuses and
// never falls through to either; each pod's 20-character legacy id still
// reaches its own pod.
func TestResolveSSHSessionCollidingInstancesStayReachable(t *testing.T) {
	seen := map[string]string{}
	var a, b string
	for i := 0; a == ""; i++ {
		name := fmt.Sprintf("web-rs-%05d", i)
		slug := ids.ServiceInstanceID(sshServiceID, name)
		if prev, ok := seen[slug]; ok {
			a, b = prev, name
		}
		seen[slug] = name
	}
	app := sshApp()
	service := &Service{Base: &core.Base{Client: fakeClient(app, sshPod(a, "example/web:v2", true), sshPod(b, "example/web:v2", true)), Namespace: "default"}, SSHHost: "ssh.bex.co"}

	listed, err := service.ListInstances(context.Background(), sshServiceID)
	if err != nil || len(listed) != 2 || listed[0].ID == listed[1].ID {
		t.Fatalf("listing = %+v, %v; want both pods under distinct ids", listed, err)
	}
	targets, err := service.readySSHInstances(context.Background(), app, service.view(app))
	if err != nil || len(targets) != 2 {
		t.Fatalf("targets = %+v, %v; want both pods", targets, err)
	}
	byPod := map[string]string{}
	for _, target := range targets {
		byPod[target.PodName] = target.ID
	}
	for _, inst := range listed {
		target, err := service.ResolveSSHSession(context.Background(), inst.ID)
		if err != nil || target.ID != inst.ID || byPod[target.PodName] != inst.ID {
			t.Fatalf("listed id %q = %+v, %v", inst.ID, target, err)
		}
		if len(inst.ID) <= len(sshServiceID)+1+ids.InstanceSlugLen {
			t.Fatalf("colliding pod listed as %q, want a lengthened id", inst.ID)
		}
	}

	shared := ids.ServiceInstanceID(sshServiceID, a)
	_, err = service.ResolveSSHSession(context.Background(), shared)
	var refusal *ShellRefusal
	if !errors.Is(err, core.ErrNotFound) || errors.As(err, &refusal) {
		t.Fatalf("ambiguous id %q resolved with %v, want a bare not-found", shared, err)
	}
	for _, pod := range []string{a, b} {
		if target, err := service.ResolveSSHSession(context.Background(), ids.LegacyNameInstanceID(sshServiceID, pod)); err != nil || target.PodName != pod {
			t.Fatalf("legacy id of %s = %+v, %v", pod, target, err)
		}
	}
}

// unusedSlug returns a 5-character slug that begins none of ids' suffixes.
func unusedSlug(instanceIDs ...string) string {
	for _, c := range "0123456789abcdefghijklmnopqrstuv" {
		slug := strings.Repeat(string(c), ids.InstanceSlugLen)
		used := false
		for _, id := range instanceIDs {
			used = used || strings.HasPrefix(id[len(sshServiceID)+1:], slug)
		}
		if !used {
			return slug
		}
	}
	panic("unreachable")
}

// w4/m352: a deploy in progress leaves the serving release reachable. With the
// App in Building or Deploying, a bare service id resolves to the Ready pod of
// ActiveRevision, and neither the new revision's pod nor the deploy's
// pre-deploy pod is ever a target, by any selector.
func TestResolveSSHSessionDuringDeployTargetsTheServingRelease(t *testing.T) {
	for _, phase := range []appv1alpha1.AppPhase{appv1alpha1.PhaseBuilding, appv1alpha1.PhaseDeploying} {
		t.Run(string(phase), func(t *testing.T) {
			app := sshApp()
			app.Status.Phase = phase
			serving := sshPod("web-rs-pod01", "example/web:v2", true)
			newRevision := sshPod("web-rs-new01", "example/web:v3", true)
			newRevision.Labels[core.PodLabelRevision] = "rev-3"
			preDeploy := sshPod("web-predeploy-x1", "example/web:v3", true)
			delete(preDeploy.Labels, core.PodLabelRevision)
			service := &Service{Base: &core.Base{Client: fakeClient(app, serving, newRevision, preDeploy), Namespace: "default"}, SSHHost: "ssh.bex.co"}

			for range 8 {
				target, err := service.ResolveSSHSession(context.Background(), sshServiceID)
				if err != nil || target.PodName != serving.Name {
					t.Fatalf("bare id during %s = %+v, %v; want the serving pod", phase, target, err)
				}
			}
			for _, pod := range []*corev1.Pod{newRevision, preDeploy} {
				_, err := service.ResolveSSHSession(context.Background(), ids.DeriveServiceInstance(sshServiceID, pod.Name))
				var refusal *ShellRefusal
				if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &refusal) || refusal.Reason != ShellRefusalInstanceGone {
					t.Fatalf("%s resolved with %v, want an instance_gone not-found", pod.Name, err)
				}
			}
		})
	}
}

// w1/m691: the Shell page opens on an instance serviceInstances says accepts a
// shell, so the two answer the same rule. During a rollout the newest pods are
// Ready, and "running", before their release serves: offered first, each would
// be refused in turn.
func TestAcceptsShellIsWhatTheResolverOpens(t *testing.T) {
	app := sshApp()
	app.Status.Phase = appv1alpha1.PhaseDeploying
	serving := sshPod("web-rs-pod01", "example/web:v2", true)
	notReady := sshPod("web-rs-wait1", "example/web:v2", false)
	otherImage := sshPod("web-rs-img01", "example/web:v1", true)
	newRevision := sshPod("web-rs-new01", "example/web:v3", true)
	newRevision.Labels[core.PodLabelRevision] = "rev-3"
	pods := []*corev1.Pod{serving, notReady, otherImage, newRevision}
	service := &Service{Base: &core.Base{Client: fakeClient(app, serving, notReady, otherImage, newRevision), Namespace: "default"}}

	instances, err := service.ListInstanceDeploys(context.Background(), sshServiceID)
	if err != nil || len(instances) != len(pods) {
		t.Fatalf("instances = %+v, %v; want %d", instances, err, len(pods))
	}
	byID := map[string]ServiceInstanceDeployView{}
	for _, instance := range instances {
		byID[instance.ID] = instance
	}
	for _, pod := range pods {
		instance := byID[ids.ServiceInstanceID(sshServiceID, pod.Name)]
		_, err := service.ResolveSSHSession(context.Background(), instance.ID)
		if instance.AcceptsShell != (err == nil) {
			t.Errorf("%s: acceptsShell = %v, but the resolver answers %v", pod.Name, instance.AcceptsShell, err)
		}
		if want := pod == serving; instance.AcceptsShell != want {
			t.Errorf("%s: acceptsShell = %v, want %v", pod.Name, instance.AcceptsShell, want)
		}
	}
	if status := byID[ids.ServiceInstanceID(sshServiceID, newRevision.Name)].Status; status != "running" {
		t.Errorf("the new release's Ready pod is %q; acceptsShell must not change what the Scaling fact counts", status)
	}
}

// With no Ready pod of the serving release left — the instance stopped — the
// resolver refuses as instance_gone, which is what ends a live session.
func TestResolveSSHSessionWithoutAReadyServingPodIsInstanceGone(t *testing.T) {
	app := sshApp()
	app.Status.Phase = appv1alpha1.PhaseDeploying
	service := &Service{Base: &core.Base{Client: fakeClient(app, sshPod("web-rs-wait1", "example/web:v2", false)), Namespace: "default"}, SSHHost: "ssh.bex.co"}
	_, err := service.ResolveSSHSession(context.Background(), sshServiceID)
	var refusal *ShellRefusal
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &refusal) || refusal.Reason != ShellRefusalInstanceGone {
		t.Fatalf("ResolveSSHSession = %v, want an instance_gone conflict", err)
	}
}

// w5/m928: the SSH gateway follows the plan the instances run, as the shell
// ticket does. A Free-running service with Starter saved for its next deploy
// (w6/m609) is refused with the deploy that applies it and advertises no
// address; a Starter-running service with Free saved keeps SSH until the
// deploy that applies Free.
func TestResolveSSHSessionFollowsTheRunningPlan(t *testing.T) {
	pod := sshPod("web-rs-pod01", "example/web:v2", true)

	upgrading := sshApp()
	upgrading.Status.ServedTier = "free"
	service := &Service{Base: &core.Base{Client: fakeClient(upgrading, pod), Namespace: "default"}, SSHHost: "ssh.bex.co"}
	_, err := service.ResolveSSHSession(context.Background(), sshServiceID)
	var refusal *ShellRefusal
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &refusal) || refusal.Reason != ShellRefusalIneligible ||
		!strings.Contains(err.Error(), "deploy the saved starter plan first") {
		t.Fatalf("Free running, Starter saved: ResolveSSHSession = %v, want an ineligible conflict naming the saved plan's deploy", err)
	}
	if view, err := service.Get(context.Background(), sshServiceID); err != nil || view.SSHAddress != "" {
		t.Fatalf("Free running, Starter saved: sshAddress = %q (%v), want none", view.SSHAddress, err)
	}

	downgrading := sshApp()
	downgrading.Spec.Tier = "free"
	downgrading.Status.ServedTier = "starter"
	service = &Service{Base: &core.Base{Client: fakeClient(downgrading, pod), Namespace: "default"}, SSHHost: "ssh.bex.co"}
	if target, err := service.ResolveSSHSession(context.Background(), sshServiceID); err != nil || target.PodName != pod.Name {
		t.Fatalf("Starter running, Free saved: ResolveSSHSession = %+v, %v; want %s", target, err, pod.Name)
	}
	if view, err := service.Get(context.Background(), sshServiceID); err != nil || view.SSHAddress != sshServiceID+"@ssh.bex.co" {
		t.Fatalf("Starter running, Free saved: sshAddress = %q (%v), want the gateway address", view.SSHAddress, err)
	}
}
