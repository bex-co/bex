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
	"strings"
	"testing"

	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/resourcemeta"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestCreateMintsCronPrefixOnlyForCronJobs pins that new cron jobs mint
// Render's crn- prefix on store-less creates while every other service type
// keeps srv- and existing srv- cron jobs keep their id.
func TestCreateMintsCronPrefixOnlyForCronJobs(t *testing.T) {
	svc, _ := newService(nil)
	svc.Metadata = resourcemeta.Config{DashboardBaseURL: "https://dashboard.bex.co"}
	ctx := context.Background()

	cron, err := svc.Create(ctx, CreateRequest{
		Name:     "nightly",
		Type:     appv1alpha1.TypeCronJob,
		Image:    "busybox:1.37",
		Schedule: "0 * * * *",
		Command:  "echo ok",
	})
	if err != nil {
		t.Fatalf("create cron: %v", err)
	}
	if !ids.Is(ids.CronJob, cron.ID) {
		t.Fatalf("new cron id = %q, want valid crn-<xid>", cron.ID)
	}
	if !strings.HasSuffix(cron.DashboardURL, "/cron/"+cron.ID) {
		t.Errorf("cron dashboardUrl = %q, want suffix /cron/%s", cron.DashboardURL, cron.ID)
	}

	for _, svcType := range []string{
		appv1alpha1.TypeWebService,
		appv1alpha1.TypePrivateService,
		appv1alpha1.TypeBackgroundWorker,
		appv1alpha1.TypeStaticSite,
	} {
		req := CreateRequest{Name: "svc-" + strings.ReplaceAll(svcType, "_", "-"), Type: svcType, Image: "nginx:1"}
		if svcType == appv1alpha1.TypeStaticSite {
			req.Image = ""
			req.Repo = "https://github.com/acme/site"
			req.PublishPath = "dist"
			req.BuildCommand = "npm run build"
		}
		v, err := svc.Create(ctx, req)
		if err != nil {
			t.Fatalf("create %s: %v", svcType, err)
		}
		if !ids.Is(ids.Service, v.ID) {
			t.Errorf("new %s id = %q, want valid srv-<xid>", svcType, v.ID)
		}
	}

	// Legacy srv- cron job keeps its srv- id and keeps resolving.
	legacyID := ids.New(ids.Service)
	legacy := managedApp("legacy-cron", legacyID)
	legacy.Spec.Type = appv1alpha1.TypeCronJob
	legacy.Spec.Schedule = "0 * * * *"
	legacy.Spec.Command = "echo legacy"
	if err := svc.Client.Create(ctx, legacy); err != nil {
		t.Fatal(err)
	}
	got, err := svc.Get(ctx, legacyID)
	if err != nil || got.ID != legacyID {
		t.Fatalf("Get(legacy srv- cron) = %q, %v; want %q", got.ID, err, legacyID)
	}
}

func TestParseSSHAndShellUsernameAcceptsCronJobIDs(t *testing.T) {
	const (
		srvID   = "srv-c185th5c2rvvnhbfiltg"
		crnID   = "crn-d0ibji4funbc73fd4h30"
		shellID = "shl-c185th5c2rvvnhbfiltg"
	)
	for _, id := range []string{srvID, crnID} {
		gotSvc, gotInst, err := parseSSHUsername(id)
		if err != nil || gotSvc != id || gotInst != "" {
			t.Errorf("parseSSHUsername(%q) = %q, %q, %v; want %q, \"\", nil", id, gotSvc, gotInst, err, id)
		}
		gotShell, gotTarget, ok := parseShellUsername(EphemeralShellUsername(shellID, id))
		if !ok || gotShell != shellID || gotTarget != id {
			t.Errorf("parseShellUsername(%s.%s) = %q, %q, %v", shellID, id, gotShell, gotTarget, ok)
		}
	}
	for _, bad := range []string{"", "crn-short", "dpg-c185th5c2rvvnhbfiltg", "crr-c185th5c2rvvnhbfiltg", "not-an-id"} {
		if _, _, err := parseSSHUsername(bad); err == nil {
			t.Errorf("parseSSHUsername(%q) succeeded, want error", bad)
		}
		if _, _, ok := parseShellUsername(EphemeralShellUsername(shellID, bad)); ok {
			t.Errorf("parseShellUsername(%s.%s) succeeded, want false", shellID, bad)
		}
	}
}
