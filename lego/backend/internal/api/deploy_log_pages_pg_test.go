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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	ids "github.com/bex-co/bex/lego/backend/internal/id"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// deployPagesService is a web service in a workspace of its own, and an API that
// reads its log from st and a log store that holds no line.
func deployPagesService(t *testing.T, st *store.PGStore, app store.App) (http.Handler, store.App) {
	t.Helper()
	tenant, err := st.CreateWorkspace(t.Context(), "deploy-pages-"+uniqueRunSuffix(), store.PlanPro, "user-x")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.DeleteTenant(context.Background(), tenant.ID) })
	app.TenantID, app.Name, app.Type = tenant.ID, "web-"+uniqueRunSuffix(), appv1alpha1.TypeWebService
	app.Branch, app.Port, app.Replicas, app.Tier = "main", 80, 1, "starter"
	if app, err = st.CreateApp(t.Context(), app); err != nil {
		t.Fatal(err)
	}
	loki := httptest.NewServer(stubLoki{})
	t.Cleanup(loki.Close)
	cr := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "default", Labels: map[string]string{core.LabelTenant: tenant.ID, store.LabelAppID: app.ID}},
		Spec:       appv1alpha1.AppSpec{Type: appv1alpha1.TypeWebService, Image: app.Image, Repo: app.Repo, Branch: "main"},
	}
	base := &core.Base{Client: fakeClient(cr), Namespace: "default", Authz: &fakeChecker{allow: true}}
	h, _ := serverWith(t, base, Deps{DeployStore: st, LogHistory: logs.NewLokiSource(loki.URL, loki.Client()),
		LogLabelValues: logs.NewLokiLabelValuesSource(loki.URL, loki.Client())})
	return h, app
}

// TestPGEveryDeploysLinesAreFoundOnEveryPage pages the log of a service with
// 150 deploys (w3-routine/345). Pages of any size, either way, searched or not,
// hold each deploy's lines once, in one order. A tenth of the deploys crashed,
// whose verdict is placed at the first exit, minutes before the close, and one
// deploy stayed open while 100 newer ones came and went.
func TestPGEveryDeploysLinesAreFoundOnEveryPage(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	h, app := deployPagesService(t, st, store.App{Image: "nginx:1"})

	const deploys, slow, slowLasts = 150, 20, 110
	const apart = 20 * time.Minute
	first := settledHour().Add(-deploys * apart)
	end := settledHour()
	want := map[string]int{} // each deploy's lines
	for i := range deploys {
		id := ids.New(ids.Deploy)
		created := first.Add(time.Duration(i) * apart).Add(time.Duration(i) * time.Microsecond)
		started, status, port := created.Add(time.Second), store.DeployDeactivated, 10000
		finished := created.Add(40 * time.Second)
		var firstExit *time.Time
		var exitCode *int32
		// Starting service..., live, and the port line with its docs line.
		want[id] = 4
		switch {
		case i == slow:
			finished = created.Add(slowLasts*apart + 7*time.Minute)
		case i%10 == 3:
			at, code := created.Add(20*time.Second).Truncate(time.Second), int32(1)
			status, port, firstExit, exitCode = store.DeployUpdateFailed, 0, &at, &code
			finished = created.Add(12 * time.Minute)
			// Starting service..., Exited with status 1 and the troubleshooting line.
			want[id] = 3
		}
		if _, err := pool.Exec(ctx, `
			INSERT INTO deploys (id, app_id, trigger, image, generation, status, detected_http_port, created_at, updated_at, started_at,
			                     rollout_started_at, finished_at, rollout_first_exit_at, rollout_first_exit_code, end_exit_code)
			VALUES ($1, $2, 'manual', 'nginx:1', $3, $4, $5, $6, $7::timestamptz + interval '1 hour', $8::timestamptz, $8::timestamptz + interval '1 second', $7::timestamptz, $9, $10, $10)`,
			id, app.ID, i+1, status, port, created, finished, started, firstExit, exitCode); err != nil {
			t.Fatal(err)
		}
	}

	read := func(direction string, limit int, text string) []runLogLine {
		t.Helper()
		q := url.Values{"ownerId": {app.TenantID}, "resource": {app.ID}, "type": {logs.LogTypeApp}, "direction": {direction},
			"limit": {fmt.Sprint(limit)}, "startTime": {first.Format(time.RFC3339)}, "endTime": {end.Format(time.RFC3339)}}
		if text != "" {
			q.Set("text", text)
		}
		return readRunLog(t, h, q)
	}

	all := read(logs.DirectionBackward, 100, "")
	got := map[string]int{}
	for _, l := range all {
		id, _, _ := strings.Cut(strings.TrimPrefix(l.ID, "dep-"), "-")
		got["dep-"+id]++
	}
	for id, lines := range want {
		if got[id] != lines {
			t.Errorf("deploy %s has %d lines, want %d", id, got[id], lines)
		}
	}
	if len(got) != deploys {
		t.Fatalf("the log holds the lines of %d deploys, want %d", len(got), deploys)
	}

	for _, c := range []struct {
		text   string
		limits []int
	}{
		{"", []int{5, 20, 100}},
		{"live", []int{5, 20, 100}},
		{"Exited with status", []int{1, 20, 100}},
		{"no deploy says this", []int{20, 100}},
	} {
		holds := regexp.MustCompile(regexp.QuoteMeta(c.text))
		var lines []runLogLine
		for _, l := range all {
			if holds.MatchString(l.Message) {
				lines = append(lines, l)
			}
		}
		for _, direction := range []string{logs.DirectionBackward, logs.DirectionForward} {
			for _, limit := range c.limits {
				if got := read(direction, limit, c.text); !slices.Equal(got, lines) {
					t.Errorf("%s, a search for %q, %d at a time finds %d lines, want the %d of the whole log", direction, c.text, limit, len(got), len(lines))
				}
			}
		}
	}
}

// TestPGAnOldBuildIsListedAndFound: the builds of 120 deploys that failed them
// are the values of a window's build label, and the oldest one's filter reads
// its verdict (w3-routine/345).
func TestPGAnOldBuildIsListedAndFound(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	h, app := deployPagesService(t, st, store.App{Repo: "https://github.com/x/y"})
	const deploys = 120
	first := settledHour().Add(-deploys * time.Minute)
	var builds []string
	for i := range deploys {
		id, created := ids.New(ids.Deploy), first.Add(time.Duration(i)*time.Minute)
		builds = append(builds, store.DeployBuildID(id))
		if _, err := pool.Exec(ctx, `
			INSERT INTO deploys (id, app_id, trigger, repo, branch, generation, status, created_at, started_at, finished_at)
			VALUES ($1, $2, 'manual', 'https://github.com/x/y', 'main', $3, 'build_failed', $4, $4, $4::timestamptz + interval '20 seconds')`,
			id, app.ID, i+1, created); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO service_event_facts (source_key, app_id, fact_type, at, deploy_id)
			VALUES ('deploy:' || $1::text || ':build_started', $2, 'build_started', $3, $1)`, id, app.ID, created); err != nil {
			t.Fatal(err)
		}
	}
	window := func(q url.Values) url.Values {
		q.Set("ownerId", app.TenantID)
		q.Set("resource", app.ID)
		q.Set("startTime", first.Format(time.RFC3339))
		q.Set("endTime", settledHour().Format(time.RFC3339))
		return q
	}

	res := do(t, h, http.MethodGet, "/v1/logs/values?"+window(url.Values{"label": {logs.LabelBuild}}).Encode(), testToken, "")
	var listed []string
	if err := json.Unmarshal(res.Body.Bytes(), &listed); res.Code != http.StatusOK || err != nil {
		t.Fatalf("GET /v1/logs/values = %d %s", res.Code, res.Body.String())
	}
	slices.Sort(listed)
	slices.Sort(builds)
	if !slices.Equal(listed, builds) {
		t.Errorf("the window lists %d builds, want all %d", len(listed), len(builds))
	}

	var oldest string
	if err := pool.QueryRow(ctx, `SELECT id FROM deploys WHERE app_id = $1 ORDER BY created_at LIMIT 1`, app.ID).Scan(&oldest); err != nil {
		t.Fatal(err)
	}
	lines := readRunLog(t, h, window(url.Values{"build": {store.DeployBuildID(oldest)}, "direction": {logs.DirectionForward}}))
	if len(lines) == 0 || !strings.Contains(lines[len(lines)-1].Message, "Build failed") {
		t.Errorf("the oldest build reads %v, want its verdict last", lines)
	}
	for _, l := range lines {
		if !strings.HasPrefix(l.ID, oldest+"-") {
			t.Errorf("the oldest build's filter reads line %s of another", l.ID)
		}
	}
}

// w3-routine/371: the log of a deploy with no open port says so a minute into
// the scan, though a replica's late pass recorded an older reading of the App
// after the one that started it.
func TestPGDeployLogKeepsItsPortScanLinesAfterALatePass(t *testing.T) {
	ctx, pool, st := ownerGuardPG(t)
	h, app := deployPagesService(t, st, store.App{Image: "nginx:1"})
	if ok, err := st.TransitionDeploy(ctx, app.FirstDeployID, store.DeployUpdateInProgress, store.RanImage{}, "", "", "", nil); err != nil || !ok {
		t.Fatalf("start rollout = (%v, %v)", ok, err)
	}
	waiting := appv1alpha1.ProbeStallReason("startup", true, "", "10000", 0)
	noOpenPort := waiting + appv1alpha1.FormatDeployReason(appv1alpha1.DeployReasonHintNoOpenPort, appv1alpha1.DeployReasonParam{Name: "port", Value: "10000"})
	read := time.Now()
	for _, stall := range []struct {
		reason string
		readAt time.Time
	}{{noOpenPort, read}, {waiting, read.Add(-time.Second)}, {noOpenPort, read.Add(time.Second)}} {
		if err := st.SetDeployStallReason(ctx, app.FirstDeployID, stall.reason, stall.readAt); err != nil {
			t.Fatal(err)
		}
	}
	// The first line is due a minute after the scan began: put the deploy 90 s back.
	if _, err := pool.Exec(ctx, `UPDATE deploys SET created_at = created_at - interval '90 seconds', started_at = started_at - interval '90 seconds',
		port_scan_since = port_scan_since - interval '90 seconds', port_scan_until = port_scan_until - interval '90 seconds' WHERE id = $1`, app.FirstDeployID); err != nil {
		t.Fatal(err)
	}

	var got []string
	for _, l := range readRunLog(t, h, url.Values{"ownerId": {app.TenantID}, "resource": {app.ID}, "direction": {logs.DirectionForward}, "text": {"port"}}) {
		got = append(got, l.Message)
	}
	want := []string{"==> No open ports detected, continuing to scan...", "==> Docs on specifying a port: https://bex.co/docs/platform/web-services#port-rules"}
	if !slices.Equal(got, want) {
		t.Fatalf("the log's port lines = %q, want %q", got, want)
	}
}
