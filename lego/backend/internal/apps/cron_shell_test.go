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
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/m1001: a cron job's Shell page starts a temporary instance and opens a
// terminal on it; SSH to a cron job stays unsupported.

func cronShellApp() *appv1alpha1.App {
	app := sshApp()
	app.Spec.Type = appv1alpha1.TypeCronJob
	app.Spec.Replicas = 0
	return app
}

func cronShellService(app *appv1alpha1.App, started *int) *Service {
	svc := &Service{
		Base:              shellCallers(&core.Base{Client: fakeClient(app), Namespace: "default"}),
		SSHHost:           "ssh.bex.co",
		ShellTicketSecret: []byte("web-shell-secret"),
		ShellWSURL:        "wss://ssh.bex.co/shell",
	}
	svc.StartCronShell = func(_ context.Context, a *appv1alpha1.App) (string, error) {
		*started++
		if a.Name != app.Name {
			return "", errors.New("started on the wrong service")
		}
		return shellID, nil
	}
	return svc
}

func TestCronJobShellSessionStartsATemporaryInstanceAndNamesItInTheTicket(t *testing.T) {
	started := 0
	svc := cronShellService(cronShellApp(), &started)
	view, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if started != 1 {
		t.Fatalf("started %d instances, want 1", started)
	}
	claims, err := shellticket.Verify(svc.ShellTicketSecret, view.Ticket, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if claims.ShellID != shellID || claims.ServiceID != sshServiceID || claims.InstanceID != "" || claims.Username() != shellID+"."+sshServiceID {
		t.Fatalf("claims = %+v, want the temporary instance on the cron job", claims)
	}
}

func TestCronJobShellSessionRefusalsStartNothing(t *testing.T) {
	for name, edit := range map[string]func(*appv1alpha1.App){
		"suspended":      func(a *appv1alpha1.App) { a.Spec.Suspended = true },
		"free plan":      func(a *appv1alpha1.App) { a.Spec.Tier = "free" },
		"no live deploy": func(a *appv1alpha1.App) { a.Status.ActiveRevision, a.Status.Image = "", "" },
	} {
		t.Run(name, func(t *testing.T) {
			app := cronShellApp()
			edit(app)
			started := 0
			_, err := cronShellService(app, &started).CreateShellSession(operatorCtx(), sshServiceID, "", nil)
			if !errors.Is(err, core.ErrConflict) {
				t.Fatalf("err = %v, want a conflict", err)
			}
			if name == "no live deploy" && err.Error() != noLiveDeployRefusal {
				t.Fatalf("err = %v, want %q", err, noLiveDeployRefusal)
			}
			if started != 0 {
				t.Fatalf("started %d instances for a refused session", started)
			}
		})
	}
	started := 0
	svc := cronShellService(cronShellApp(), &started)
	if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, sshServiceID+"-pod", nil); !errors.Is(err, core.ErrBadRequest) || started != 0 {
		t.Fatalf("a pinned instance on a cron job = %v (started %d), want a bad request", err, started)
	}
}

func TestStaticSiteShellSessionIsStillRefused(t *testing.T) {
	app := sshApp()
	app.Spec.Type = appv1alpha1.TypeStaticSite
	started := 0
	svc := cronShellService(app, &started)
	if _, err := svc.CreateShellSession(operatorCtx(), sshServiceID, "", nil); !errors.Is(err, core.ErrConflict) || started != 0 {
		t.Fatalf("err = %v (started %d), want a conflict", err, started)
	}
}

func TestCronJobsTemporaryInstanceIsTheWebShellsAlone(t *testing.T) {
	app := cronShellApp()
	running := shellJob(shellID, "web", appv1alpha1.AppJobRunning, shellID+"-x7k2p")
	svc := &Service{Base: &core.Base{Client: fakeClient(app, running), Namespace: "default"}, SSHHost: "ssh.bex.co"}
	user := shellID + "." + sshServiceID

	// The Web Shell's resolution reaches the pod.
	web := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: core.MethodShell})
	target, err := svc.ResolveSSHSession(web, user)
	if err != nil || target.PodName != shellID+"-x7k2p" || !target.Ephemeral {
		t.Fatalf("web shell resolved %+v, %v, want the temporary instance's pod", target, err)
	}
	// SSH to a cron job stays unsupported, whatever shell id it names, and a
	// cron job's own id never resolves.
	native := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: core.MethodSSH})
	if _, err := svc.ResolveSSHSession(native, user); !errors.Is(err, core.ErrConflict) {
		t.Fatalf("ssh to a cron job's temporary instance = %v, want a refusal", err)
	}
	for _, name := range []string{sshServiceID, sshServiceID + "-pod"} {
		if _, err := svc.ResolveSSHSession(native, name); !errors.Is(err, core.ErrConflict) {
			t.Fatalf("ssh to %q = %v, want a refusal", name, err)
		}
	}
}

func TestResolvingAStartingTemporaryInstanceNamesItToTheGateway(t *testing.T) {
	app := cronShellApp()
	svc := &Service{Base: &core.Base{Client: fakeClient(app, shellJob(shellID, "web", appv1alpha1.AppJobPending, "")), Namespace: "default"}}
	web := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: core.MethodShell})
	_, err := svc.ResolveSSHSession(web, shellID+"."+sshServiceID)
	var starting *ShellStarting
	if !errors.Is(err, core.ErrConflict) || !errors.As(err, &starting) || starting.Target.ID != shellID+"."+sshServiceID || starting.Target.Namespace != "default" {
		t.Fatalf("err = %v, want the starting instance, named", err)
	}
}

func TestResolveEphemeralShellDistinguishesStartupFailureFromInstanceGone(t *testing.T) {
	now := metav1.Now()
	web := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: core.MethodShell})

	for name, tc := range map[string]struct {
		job        *appv1alpha1.AppJob
		wantReason string
	}{
		"failed before starting (ImagePullFailed)": {
			job: &appv1alpha1.AppJob{
				ObjectMeta: metav1.ObjectMeta{Name: shellID, Namespace: "default"},
				Spec:       appv1alpha1.AppJobSpec{AppName: "web", Kind: appv1alpha1.AppJobKindShell, Tier: "starter"},
				Status: appv1alpha1.AppJobStatus{
					Phase:   appv1alpha1.AppJobFailed,
					Reason:  appv1alpha1.AppJobReasonImagePullFailed,
					Message: "image not found",
				},
			},
			wantReason: ShellRefusalStartFailed,
		},
		"failed before running pod observed": {
			job: &appv1alpha1.AppJob{
				ObjectMeta: metav1.ObjectMeta{Name: shellID, Namespace: "default"},
				Spec:       appv1alpha1.AppJobSpec{AppName: "web", Kind: appv1alpha1.AppJobKindShell, Tier: "starter"},
				Status: appv1alpha1.AppJobStatus{
					Phase:     appv1alpha1.AppJobFailed,
					StartedAt: &now,
				},
			},
			wantReason: ShellRefusalStartFailed,
		},
		"failed after running": {
			job: &appv1alpha1.AppJob{
				ObjectMeta: metav1.ObjectMeta{Name: shellID, Namespace: "default"},
				Spec:       appv1alpha1.AppJobSpec{AppName: "web", Kind: appv1alpha1.AppJobKindShell, Tier: "starter"},
				Status: appv1alpha1.AppJobStatus{
					Phase:     appv1alpha1.AppJobFailed,
					PodName:   shellID + "-x7k2p",
					StartedAt: &now,
				},
			},
			wantReason: ShellRefusalInstanceGone,
		},
		"succeeded after running": {
			job:        shellJob(shellID, "web", appv1alpha1.AppJobSucceeded, shellID+"-x7k2p"),
			wantReason: ShellRefusalInstanceGone,
		},
		"canceled": {
			job:        shellJob(shellID, "web", appv1alpha1.AppJobCanceled, ""),
			wantReason: ShellRefusalInstanceGone,
		},
		"missing": {
			job:        nil,
			wantReason: ShellRefusalInstanceGone,
		},
	} {
		t.Run(name, func(t *testing.T) {
			app := cronShellApp()
			var cl = fakeClient(app)
			if tc.job != nil {
				cl = fakeClient(app, tc.job)
			}
			svc := &Service{Base: &core.Base{Client: cl, Namespace: "default"}}
			_, err := svc.ResolveSSHSession(web, shellID+"."+sshServiceID)
			var refusal *ShellRefusal
			if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &refusal) || refusal.Reason != tc.wantReason {
				t.Fatalf("err = %v (refusal=%+v), want ErrNotFound with reason %q", err, refusal, tc.wantReason)
			}
		})
	}
}
