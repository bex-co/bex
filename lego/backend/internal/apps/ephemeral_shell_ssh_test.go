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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m1000 t003: the gateway resolves `<shellId>.<srv-id>`, the username the
// pinned CLI's `ssh --ephemeral` dials, to the ephemeral instance's pod.

const (
	shellID      = "shl-d5t5d4v8g3c73f5m9peg"
	otherShellID = "shl-d5t5d4v8g3c73f5m9pe0"
)

func shellJob(id, appName string, phase appv1alpha1.AppJobPhase, pod string) *appv1alpha1.AppJob {
	return &appv1alpha1.AppJob{
		ObjectMeta: metav1.ObjectMeta{Name: id, Namespace: "default"},
		Spec:       appv1alpha1.AppJobSpec{AppName: appName, Kind: appv1alpha1.AppJobKindShell, Tier: "starter"},
		Status:     appv1alpha1.AppJobStatus{Phase: phase, PodName: pod},
	}
}

func TestResolveSSHSessionReachesAnEphemeralShellsPod(t *testing.T) {
	app := sshApp()
	running := shellJob(shellID, "web", appv1alpha1.AppJobRunning, shellID+"-x7k2p")
	service := &Service{Base: &core.Base{Client: fakeClient(app, running), Namespace: "default"}, SSHHost: "ssh.bex.co"}

	target, err := service.ResolveSSHSession(context.Background(), shellID+"."+sshServiceID)
	if err != nil {
		t.Fatal(err)
	}
	if target.PodName != shellID+"-x7k2p" || target.Namespace != "default" || target.ServiceID != sshServiceID ||
		target.Container != core.AppContainer || !target.Ephemeral || target.ID != shellID+"."+sshServiceID {
		t.Fatalf("target = %+v, want the shell's pod, marked ephemeral, keyed by the username that selects it", target)
	}
	// The target's id is the username, so the gateway's reauthorization,
	// which resolves the sticky id, reaches the same instance again.
	again, err := service.ResolveSSHSession(context.Background(), target.ID)
	if err != nil || again.PodName != target.PodName {
		t.Fatalf("re-resolving %q = %+v, %v", target.ID, again, err)
	}
}

func TestResolveSSHSessionRefusesTheWrongEphemeralShell(t *testing.T) {
	app := sshApp()
	other := sshApp()
	other.Name = "other"
	other.Labels = map[string]string{core.LabelAppID: "srv-d5t5d4v8g3c73f5m9pe1", core.LabelTenant: "tea-workspace"}
	service := &Service{Base: &core.Base{Client: fakeClient(app, other,
		shellJob(shellID, "other", appv1alpha1.AppJobRunning, "pod-a"), // another service's
		shellJob(otherShellID, "web", appv1alpha1.AppJobSucceeded, "pod-b"),
		&appv1alpha1.AppJob{
			ObjectMeta: metav1.ObjectMeta{Name: "shl-d5t5d4v8g3c73f5m9pe2", Namespace: "default"},
			Spec:       appv1alpha1.AppJobSpec{AppName: "web", Kind: appv1alpha1.AppJobKindCommand, Command: "x", Tier: "starter"},
			Status:     appv1alpha1.AppJobStatus{Phase: appv1alpha1.AppJobRunning, PodName: "pod-c"},
		},
		shellJob("shl-d5t5d4v8g3c73f5m9pe3", "web", appv1alpha1.AppJobPending, ""),
	), Namespace: "default"}, SSHHost: "ssh.bex.co"}

	for name, user := range map[string]string{
		"another service's shell": shellID + "." + sshServiceID,
		"an ended shell":          otherShellID + "." + sshServiceID,
		"no such shell":           "shl-d5t5d4v8g3c73f5m9pe9." + sshServiceID,
		"not a shell":             "shl-d5t5d4v8g3c73f5m9pe2." + sshServiceID,
	} {
		_, err := service.ResolveSSHSession(context.Background(), user)
		var refusal *ShellRefusal
		if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &refusal) {
			t.Errorf("%s: %q resolved with %v, want a not-found refusal", name, user, err)
		}
	}
	// One still starting is a conflict, told apart from one that is gone.
	if _, err := service.ResolveSSHSession(context.Background(), "shl-d5t5d4v8g3c73f5m9pe3."+sshServiceID); !errors.Is(err, core.ErrConflict) {
		t.Errorf("a starting shell resolved with %v, want a conflict", err)
	}
	// A shell id cannot stand in for a bare service id or an instance id.
	for _, user := range []string{shellID, "." + sshServiceID, shellID + ".", "srv-d5t5d4v8g3c73f5m9peg.srv-d5t5d4v8g3c73f5m9peg"} {
		if _, err := service.ResolveSSHSession(context.Background(), user); err == nil {
			t.Errorf("%q resolved", user)
		}
	}
}

func TestResolveSSHSessionAuthorizesAnEphemeralShellLikeTheService(t *testing.T) {
	app := sshApp()
	recorder := &sshAuthzRecorder{allow: false}
	service := &Service{Base: &core.Base{Client: fakeClient(app, shellJob(shellID, "web", appv1alpha1.AppJobRunning, "pod")), Namespace: "default", Authz: recorder}, SSHHost: "ssh.bex.co"}
	if _, err := service.ResolveSSHSession(core.WithIdentity(context.Background(), core.Identity{Subject: "user-1"}), shellID+"."+sshServiceID); err == nil {
		t.Fatal("an unauthorized caller reached the shell")
	}
	if len(recorder.freshCalls) == 0 || recorder.freshCalls[0].relation != core.RelCanViewSensitive {
		t.Fatalf("authz calls = %+v, want can_view_sensitive on the service, as its own instances", recorder.freshCalls)
	}
}

func TestEndEphemeralShellDeletesItsInstanceOnly(t *testing.T) {
	app := sshApp()
	shell := shellJob(shellID, "web", appv1alpha1.AppJobRunning, "pod")
	cl := fakeClient(app, shell)
	service := &EphemeralShells{Client: cl}
	target, err := (&Service{Base: &core.Base{Client: cl, Namespace: "default"}}).ResolveSSHSession(context.Background(), shellID+"."+sshServiceID)
	if err != nil {
		t.Fatal(err)
	}
	// A service instance's target deletes nothing.
	if err := service.EndEphemeralShell(context.Background(), SSHInstanceTarget{ID: sshServiceID + "-pod01", Namespace: "default"}); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(shell), &appv1alpha1.AppJob{}); err != nil {
		t.Fatalf("a service instance's end deleted the shell: %v", err)
	}
	if err := service.EndEphemeralShell(context.Background(), target); err != nil {
		t.Fatal(err)
	}
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(shell), &appv1alpha1.AppJob{}); err == nil {
		t.Fatal("the shell's instance outlived its connection")
	}
	// Ending it again is not an error.
	if err := service.EndEphemeralShell(context.Background(), target); err != nil {
		t.Fatalf("ending a gone instance: %v", err)
	}
}
