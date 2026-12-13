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

package webshell

import (
	"context"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/backend/internal/agentsessions"
	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m1001: a cron job's Shell opens a temporary instance. Its ticket names
// the instance bex-api started; the gateway waits for it, attaches, and
// deletes it when the terminal closes, whether or not it ever ran.

const (
	cronService = "srv-abcdeabcdeabcdeabcde"
	cronShell   = "shl-abcdeabcdeabcdeabcde"
)

// instanceResolver answers "still starting" until it is told the pod runs.
type instanceResolver struct {
	mu        sync.Mutex
	pod       string
	usernames []string
	target    apps.SSHInstanceTarget
}

func (r *instanceResolver) run(pod string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.pod = pod
}

func (r *instanceResolver) ResolveSSHSession(_ context.Context, username string) (apps.SSHInstanceTarget, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.usernames = append(r.usernames, username)
	target := r.target
	target.ID, target.Ephemeral = username, true
	if r.pod == "" {
		return apps.SSHInstanceTarget{}, &apps.ShellStarting{Target: target}
	}
	target.PodName = r.pod
	return target, nil
}

type endedShells struct {
	mu    sync.Mutex
	ended []apps.SSHInstanceTarget
	done  chan struct{}
}

func (e *endedShells) EndEphemeralShell(_ context.Context, target apps.SSHInstanceTarget) error {
	e.mu.Lock()
	e.ended = append(e.ended, target)
	e.mu.Unlock()
	select {
	case e.done <- struct{}{}:
	default:
	}
	return nil
}

func (e *endedShells) wait(t *testing.T) apps.SSHInstanceTarget {
	t.Helper()
	select {
	case <-e.done:
	case <-time.After(3 * time.Second):
		t.Fatal("the temporary instance was never deleted")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(e.ended) != 1 {
		t.Fatalf("deleted %d instances, want 1", len(e.ended))
	}
	return e.ended[0]
}

func cronGateway(t *testing.T, resolver *instanceResolver, ends *endedShells, exec *gatewaytest.FakeExecutor) *httptest.Server {
	t.Helper()
	gw := newWSGateway(t, &gatewaytest.FakeStore{}, resolver, exec)
	gw.RevalidateInterval = -1
	gw.wakePollInterval = 5 * time.Millisecond
	gw.Shells = ends
	srv := httptest.NewServer(gw.Handler())
	t.Cleanup(srv.Close)
	return srv
}

func TestCronJobShellWaitsForTheInstanceAttachesAndDeletesItOnClose(t *testing.T) {
	resolver := &instanceResolver{target: apps.SSHInstanceTarget{ServiceID: cronService, Namespace: "tenant"}}
	ends := &endedShells{done: make(chan struct{}, 1)}
	exec := &gatewaytest.FakeExecutor{Block: true, Started: make(chan struct{}, 1), Stopped: make(chan error, 1)}
	srv := cronGateway(t, resolver, ends, exec)

	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	wantControl(t, conn, "starting")
	select {
	case <-exec.Started:
		t.Fatal("a shell ran before the instance did")
	case <-time.After(50 * time.Millisecond):
	}
	resolver.run(cronShell + "-pod")
	wantControl(t, conn, "ready")
	select {
	case <-exec.Started:
	case <-time.After(3 * time.Second):
		t.Fatal("the shell never attached")
	}
	if exec.Target.PodName != cronShell+"-pod" {
		t.Fatalf("attached to %+v, want the temporary instance's pod", exec.Target)
	}
	if resolver.usernames[0] != cronShell+"."+cronService {
		t.Fatalf("resolved %q, want <shellId>.<serviceId>", resolver.usernames[0])
	}

	_ = conn.WriteMessage(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""))
	_ = conn.Close()
	if got := ends.wait(t); got.ID != cronShell+"."+cronService || got.Namespace != "tenant" {
		t.Fatalf("deleted %+v, want the temporary instance", got)
	}
}

func TestCronJobShellLeavingWhileTheInstanceStartsStillDeletesIt(t *testing.T) {
	resolver := &instanceResolver{target: apps.SSHInstanceTarget{ServiceID: cronService, Namespace: "tenant"}}
	ends := &endedShells{done: make(chan struct{}, 1)}
	srv := cronGateway(t, resolver, ends, &gatewaytest.FakeExecutor{})

	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
	if err != nil {
		t.Fatal(err)
	}
	wantControl(t, conn, "starting")
	_ = conn.Close() // the tab closed before the instance ran
	if got := ends.wait(t); got.ID != cronShell+"."+cronService || got.Namespace != "tenant" {
		t.Fatalf("deleted %+v, want the instance that never ran", got)
	}
}

func TestCronJobShellRefusedByTheResolverDeletesNothingItCannotName(t *testing.T) {
	resolver := &gatewaytest.FakeResolver{Err: core.ErrForbidden}
	ends := &endedShells{done: make(chan struct{}, 1)}
	gw := newWSGateway(t, &gatewaytest.FakeStore{}, resolver, &gatewaytest.FakeExecutor{})
	gw.Shells = ends
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()
	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	readErrorFrame(t, conn)
	if resolver.Username != cronShell+"."+cronService {
		t.Fatalf("resolved %q", resolver.Username)
	}
	ends.mu.Lock()
	defer ends.mu.Unlock()
	if len(ends.ended) != 0 {
		t.Fatalf("deleted %+v for a refused resolution", ends.ended)
	}
}

func TestCronJobShellDefaultsTo90SecondStartupCeiling(t *testing.T) {
	gw := newWSGateway(t, &gatewaytest.FakeStore{}, &gatewaytest.FakeResolver{}, &gatewaytest.FakeExecutor{})
	gw.defaults()
	if gw.ShellStartTimeout != 90*time.Second {
		t.Fatalf("ShellStartTimeout = %s, want 90s", gw.ShellStartTimeout)
	}
	if gw.WakeTimeout != agentsessions.SSHWakeTimeout {
		t.Fatalf("WakeTimeout = %s, want %s", gw.WakeTimeout, agentsessions.SSHWakeTimeout)
	}
}

func TestCronJobShellTimeoutUsesShellStartTimeoutWithNonSandboxCopyAndDeletesJob(t *testing.T) {
	resolver := &instanceResolver{target: apps.SSHInstanceTarget{ServiceID: cronService, Namespace: "tenant"}}
	ends := &endedShells{done: make(chan struct{}, 1)}
	exec := &gatewaytest.FakeExecutor{Started: make(chan struct{}, 1)}
	gw := newWSGateway(t, &gatewaytest.FakeStore{}, resolver, exec)
	gw.RevalidateInterval = -1
	gw.wakePollInterval = 5 * time.Millisecond
	gw.WakeTimeout = 10 * time.Second
	gw.ShellStartTimeout = 40 * time.Millisecond
	gw.Shells = ends
	srv := httptest.NewServer(gw.Handler())
	defer srv.Close()

	started := time.Now()
	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	wantControl(t, conn, "starting")
	frame := wantControl(t, conn, "error")
	if elapsed := time.Since(started); elapsed > 2*time.Second {
		t.Fatalf("timed out in %s, expected ShellStartTimeout (40ms) rather than WakeTimeout (10s)", elapsed)
	}
	if frame.Reason != endStartTimeout || frame.Message == "" {
		t.Fatalf("error frame = %+v, want reason %q with message", frame, endStartTimeout)
	}
	if strings.Contains(strings.ToLower(frame.Message), "sandbox") || strings.Contains(strings.ToLower(frame.Reason), "sandbox") {
		t.Fatalf("cron shell timeout leaked sandbox wording: %+v", frame)
	}
	select {
	case <-exec.Started:
		t.Fatal("exec ran for a timed-out cron shell")
	default:
	}
	if got := ends.wait(t); got.ID != cronShell+"."+cronService || got.Namespace != "tenant" {
		t.Fatalf("deleted %+v, want the timed-out temporary instance", got)
	}
}

func TestCronJobShellStartupFailureDuringWaitAndAtConnectEmitsStartFailed(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	cronApp := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name:      "nightly",
			Namespace: "default",
			Labels:    map[string]string{core.LabelAppID: cronService, core.LabelTenant: "tea-workspace"},
		},
		Spec: appv1alpha1.AppSpec{
			Type: appv1alpha1.TypeCronJob,
			Tier: "starter",
		},
		Status: appv1alpha1.AppStatus{
			ActiveRevision: "nightly-rev-1",
			Image:          "example.com/nightly:v1",
		},
	}

	t.Run("fails during wait", func(t *testing.T) {
		job := &appv1alpha1.AppJob{
			ObjectMeta: metav1.ObjectMeta{Name: cronShell, Namespace: "default"},
			Spec:       appv1alpha1.AppJobSpec{AppName: "nightly", Kind: appv1alpha1.AppJobKindShell, Tier: "starter"},
			Status:     appv1alpha1.AppJobStatus{Phase: appv1alpha1.AppJobPending},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cronApp, job).WithStatusSubresource(job).Build()
		appsSvc := &apps.Service{Base: &core.Base{Client: cl, Namespace: "default"}}
		ends := &endedShells{done: make(chan struct{}, 1)}
		exec := &gatewaytest.FakeExecutor{Started: make(chan struct{}, 1)}
		gw := newWSGateway(t, &gatewaytest.FakeStore{}, appsSvc, exec)
		gw.RevalidateInterval = -1
		gw.wakePollInterval = 5 * time.Millisecond
		gw.Shells = ends
		srv := httptest.NewServer(gw.Handler())
		defer srv.Close()

		conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		wantControl(t, conn, "starting")

		job.Status.Phase = appv1alpha1.AppJobFailed
		job.Status.Reason = appv1alpha1.AppJobReasonImagePullFailed
		job.Status.Message = "image pull failed"
		if err := cl.Status().Update(context.Background(), job); err != nil {
			t.Fatal(err)
		}

		frame := wantControl(t, conn, "error")
		if frame.Reason != endStartFailed || frame.Message != endMessages[endStartFailed] {
			t.Fatalf("error frame = %+v, want %q / %q", frame, endStartFailed, endMessages[endStartFailed])
		}
		if strings.Contains(strings.ToLower(frame.Message), "sandbox") {
			t.Fatalf("error frame leaked sandbox wording: %+v", frame)
		}
		select {
		case <-exec.Started:
			t.Fatal("exec ran for a failed cron shell")
		default:
		}
		if got := ends.wait(t); got.ID != cronShell+"."+cronService || got.Namespace != "default" {
			t.Fatalf("deleted %+v, want the failed temporary instance", got)
		}
	})

	t.Run("already failed before connect", func(t *testing.T) {
		job := &appv1alpha1.AppJob{
			ObjectMeta: metav1.ObjectMeta{Name: cronShell, Namespace: "default"},
			Spec:       appv1alpha1.AppJobSpec{AppName: "nightly", Kind: appv1alpha1.AppJobKindShell, Tier: "starter"},
			Status: appv1alpha1.AppJobStatus{
				Phase:   appv1alpha1.AppJobFailed,
				Reason:  appv1alpha1.AppJobReasonImagePullFailed,
				Message: "image pull failed",
			},
		}
		cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(cronApp, job).Build()
		appsSvc := &apps.Service{Base: &core.Base{Client: cl, Namespace: "default"}}
		gw := newWSGateway(t, &gatewaytest.FakeStore{}, appsSvc, &gatewaytest.FakeExecutor{})
		srv := httptest.NewServer(gw.Handler())
		defer srv.Close()

		conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: cronService, ShellID: cronShell}))
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()

		frame := wantControl(t, conn, "error")
		if frame.Reason != endStartFailed || frame.Message != endMessages[endStartFailed] {
			t.Fatalf("error frame = %+v, want %q / %q", frame, endStartFailed, endMessages[endStartFailed])
		}
		if strings.Contains(strings.ToLower(frame.Message), "sandbox") {
			t.Fatalf("error frame leaked sandbox wording: %+v", frame)
		}
	})
}

func TestAgentSessionWakeTimeoutIsUnaffectedByShellStartTimeout(t *testing.T) {
	g := newTerminalGateway(t, func(s *Server) {
		s.ShellStartTimeout = 10 * time.Millisecond
		s.WakeTimeout = 80 * time.Millisecond
	})
	id := g.session(agentsessions.PhaseResuming, "")
	started := time.Now()
	conn := g.open(t, "alice", id)
	wantControl(t, conn, "starting")
	frame := wantControl(t, conn, "error")
	if elapsed := time.Since(started); elapsed < 60*time.Millisecond {
		t.Fatalf("agent session timed out after %s, expected WakeTimeout (80ms), not ShellStartTimeout (10ms)", elapsed)
	}
	if frame.Reason != endWakeTimeout || frame.Message != endMessages[endWakeTimeout] {
		t.Fatalf("agent session timeout frame = %+v, want %q / %q", frame, endWakeTimeout, endMessages[endWakeTimeout])
	}
}
