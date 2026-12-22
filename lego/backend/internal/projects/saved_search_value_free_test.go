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

package projects

import (
	"errors"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/savedsearch"
)

// A view write refuses a type, or a document value, by the field and what it
// accepts, never by the value sent (w34-routine/438, w22/m1214).
func TestViewWriteRefusalsDoNotRepeatTheValue(t *testing.T) {
	const marker = "SECRET-MARKER-7f3a"
	st := newViewStore(ownProject)
	svc := &Service{Base: &core.Base{Authz: allowChecker{}}, Store: st}
	ctx := ctxAs("editor")
	logs := "svs-prj-own-" + savedsearch.TypeApplicationLogs
	for label, err := range map[string]error{
		"create type":   second(svc.CreateSavedSearch(ctx, ownProject.ID, marker, "Runs", nil)),
		"list type":     second(svc.SavedSearches(ctx, ownProject.ID, marker)),
		"type change":   second(svc.UpdateSavedSearch(ctx, logs, SavedSearchEdit{Type: marker})),
		"document type": second(svc.UpdateSavedSearch(ctx, logs, SavedSearchEdit{Filters: map[string]any{"version": 1, "filters": []any{}, "timeRange": map[string]any{"relative": marker}}})),
	} {
		if !errors.Is(err, core.ErrBadRequest) {
			t.Errorf("%s: %v, want a bad request", label, err)
			continue
		}
		if strings.Contains(err.Error(), marker) {
			t.Errorf("%s: %q repeats the value", label, err.Error())
		}
	}
	if err := second(svc.UpdateSavedSearch(ctx, logs, SavedSearchEdit{Type: marker})); !strings.Contains(err.Error(), "type must be one of APPLICATION_LOGS|METRICS|REQUEST_LOGS") {
		t.Errorf("type change to an unknown type = %v, want the types bex serves", err)
	}
}

// An environment outside the project is refused without repeating either id:
// on a store that lists a project's environments, the one sent may be
// anything (w22/m1214).
func TestEnvironmentOutsideProjectDoesNotRepeatTheID(t *testing.T) {
	const marker = "SECRET-MARKER-7f3a"
	w := newScopeWorld()
	for name, tc := range map[string]struct {
		svc *Service
		env string
	}{
		"lister, unknown environment": {w.lister, marker},
		"getter, another project's":   {w.getter, w.pubB},
	} {
		_, _, err := tc.svc.ProjectScopeResources(ctxAs("member"), ownProject.ID, tc.env)
		if !errors.Is(err, core.ErrBadRequest) || err.Error() != "bad request: environment does not belong to the project" {
			t.Errorf("%s: %v, want the environment's 400", name, err)
		}
	}
}
