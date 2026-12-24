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
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logs"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8-routine/m988: the composition root hands the narration what each static
// deploy row records its publish left out, so that row's log names each file
// before its live line, and a row with no record names none.
func TestDeployProgressReadsWhatEachPublishLeftOut(t *testing.T) {
	const repo = "https://github.com/bex-co/site"
	base := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	at := func(sec int) *time.Time { ts := base.Add(time.Duration(sec) * time.Second); return &ts }
	row := func(id string, sec int, left *store.DeployUnpublished) store.Deploy {
		return store.Deploy{ID: id, AppID: "site", Status: store.DeployDeactivated, Repo: repo, Branch: "main",
			CreatedAt: *at(sec), StartedAt: at(sec + 2), FinishedAt: at(sec + 20), Unpublished: left}
	}
	skipped := row("dep-skipped0000000000000", 0, &store.DeployUnpublished{More: 4, Files: []store.DeployUnpublishedFile{
		{Path: `caf\xe9-l1.txt`, Reason: appv1alpha1.UnpublishedNotUTF8},
	}})
	clean := row("dep-clean000000000000000", 30, nil)
	ds := &builtConformDeployStore{
		conformDeployStore: conformDeployStore{byApp: map[string][]store.Deploy{"site": {clean, skipped}}},
		built:              map[string]bool{skipped.ID: true, clean.ID: true},
	}
	app := sampleApp("site")
	app.Spec.Type, app.Spec.Image, app.Spec.Repo = appv1alpha1.TypeStaticSite, "", repo
	server := NewServer(&core.Base{Client: fakeClient(app), Namespace: "default"}, Deps{
		DeployStore: ds,
		LogHistory:  func(context.Context, string, logs.LogQuery) ([]logs.LogEntry, error) { return nil, nil },
	})
	entries, err := server.Logs.QueryLogs(context.Background(), logs.LogQuery{
		App: "site", Types: []string{logs.LogTypeBuild}, Since: base.Add(-time.Minute), End: base.Add(2 * time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	// A deploy's build lines carry its build's bld- id (w6/m1167).
	byBuild := map[string][]string{}
	for _, e := range entries {
		byBuild[e.Labels[logs.LabelBuild]] = append(byBuild[e.Labels[logs.LabelBuild]], e.Message)
	}
	live := "==> Your site is live 🎉"
	want := []string{`==> Skipping caf\xe9-l1.txt: its name is not UTF-8, so it cannot be published`,
		"==> Skipping 4 more files that cannot be published", live}
	if got := byBuild[store.DeployBuildID(skipped.ID)]; len(got) < 3 || !slices.Equal(got[len(got)-3:], want) {
		t.Errorf("%s's log ends %q, want %q", skipped.ID, got, want)
	}
	if got := byBuild[store.DeployBuildID(clean.ID)]; len(got) == 0 || got[len(got)-1] != live || slices.ContainsFunc(got, func(m string) bool { return strings.HasPrefix(m, "==> Skipping") }) {
		t.Errorf("%s's log = %q, want no skip line before its live line", clean.ID, got)
	}
}
