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

package envgroups

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

func TestPatchEnvironmentStagesMixedOpaqueChangesAndDeploysOnce(t *testing.T) {
	ctx := testCtx()
	web, worker := sampleApp("web"), sampleApp("worker")
	svc := newService(newFakeStore(), web, worker)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:        "shared",
		EnvVars:     []CreateEnvVarInput{{Key: "KEEP", Value: "opaque"}, {Key: "RENAME", Value: "carry"}, {Key: "DELETE", Value: "gone"}},
		SecretFiles: []SecretFileView{{Name: "old.pem", Content: "file-opaque"}},
		ServiceIDs:  []string{"web", "worker"},
	})
	if err != nil {
		t.Fatal(err)
	}
	beforeWeb, beforeWorker := getApp(t, svc.Client, "web").Spec.RestartedAt, getApp(t, svc.Client, "worker").Spec.RestartedAt
	result, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision,
		SaveMode:         SaveModeOnly,
		EnvVars: []EnvVarPatch{
			{Key: "RENAMED", FromKey: "RENAME"},
			{Key: "DELETE", Delete: true},
			{Key: "GENERATED", GenerateValue: true},
		},
		SecretFiles: []SecretFilePatch{{Name: "new.pem", FromName: "old.pem"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.EnvVarKeys, []string{"GENERATED", "KEEP", "RENAMED"}) ||
		!slices.Equal(result.SecretFileNames, []string{"new.pem"}) || result.RolledOut || result.Revision == group.Revision {
		t.Fatalf("save-only result = %+v", result)
	}
	if got := getApp(t, svc.Client, "web").Spec.RestartedAt; got != beforeWeb {
		t.Fatalf("save_only rolled web: before=%q after=%q", beforeWeb, got)
	}
	if got := getApp(t, svc.Client, "worker").Spec.RestartedAt; got != beforeWorker {
		t.Fatalf("save_only rolled worker: before=%q after=%q", beforeWorker, got)
	}
	for key, want := range map[string]string{"KEEP": "opaque", "RENAMED": "carry"} {
		got, revealErr := svc.GetEnvGroupVar(ctx, group.ID, key)
		if revealErr != nil || got.Value != want {
			t.Fatalf("%s reveal = %+v err=%v", key, got, revealErr)
		}
	}
	generated, err := svc.GetEnvGroupVar(ctx, group.ID, "GENERATED")
	if err != nil || len(generated.Value) != 44 {
		t.Fatalf("generated reveal length=%d err=%v", len(generated.Value), err)
	}
	file, err := svc.GetEnvGroupFile(ctx, group.ID, "new.pem")
	if err != nil || file.Content != "file-opaque" {
		t.Fatalf("renamed file = %+v err=%v", file, err)
	}

	svc.Clock = func() time.Time { return time.Unix(2_000_000, 0).UTC() }
	deployed, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &result.Revision, SaveMode: SaveModeDeploy,
	})
	if err != nil || !deployed.RolledOut || len(deployed.FailedServiceIDs) != 0 {
		t.Fatalf("rollout-only retry = %+v err=%v", deployed, err)
	}
	if getApp(t, svc.Client, "web").Spec.RestartedAt == beforeWeb || getApp(t, svc.Client, "worker").Spec.RestartedAt == beforeWorker {
		t.Fatal("deploy did not roll each linked service")
	}
}

// w34-routine/281: a list a group save has nothing for is [], never null, on
// REST and MCP, whose JSON is the result as marshaled.
func TestPatchEnvironmentAnswersEmptyListsAsArrays(t *testing.T) {
	for _, mode := range []SaveMode{SaveModeOnly, SaveModeDeploy} {
		for name, links := range map[string][]string{"unlinked": nil, "linked": {"web"}} {
			t.Run(string(mode)+"/"+name, func(t *testing.T) {
				svc := newService(newFakeStore(), sampleApp("web"))
				group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared", ServiceIDs: links})
				if err != nil {
					t.Fatal(err)
				}
				check := func(surface string, got map[string]any) {
					t.Helper()
					affected := make([]any, len(links))
					for i, id := range links {
						affected[i] = id
					}
					for key, want := range map[string][]any{
						"envVarKeys": {}, "secretFileNames": {}, "failedServiceIds": {}, "affectedServiceIds": affected,
					} {
						if !reflect.DeepEqual(got[key], any(want)) {
							t.Errorf("%s: %s = %#v, want %#v", surface, key, got[key], want)
						}
					}
				}
				rec := serveREST(svc, http.MethodPatch, "/v1/env-groups/"+group.ID+"/contents", `{"saveMode":"`+string(mode)+`"}`)
				if rec.Code != http.StatusOK {
					t.Fatalf("REST = %d %s", rec.Code, rec.Body)
				}
				var got map[string]any
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				check("REST", got)
				got = nil
				callTool(t, mcpSession(t, svc), "patch_env_group_environment", map[string]any{"id": group.ID, "saveMode": string(mode)}, &got)
				check("MCP", got)
			})
		}
	}
}

// w4/m195: on an unlinked group whose sorted DEST precedes SOURCE, deleting
// DEST and renaming SOURCE into it is one revision-checked save that advances
// the revision once and carries SOURCE's exact bytes.
func TestPatchEnvironmentRenameRefillsAnExplicitlyDeletedName(t *testing.T) {
	ctx := testCtx()
	svc := newService(newFakeStore())
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:        "refill",
		EnvVars:     []CreateEnvVarInput{{Key: "DEST", Value: "dest value"}, {Key: "SOURCE", Value: "source value\n"}},
		SecretFiles: []SecretFileView{{Name: "dest", Content: "dest-file"}, {Name: "source", Content: "source-file\n"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	result, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision,
		SaveMode:         SaveModeOnly,
		EnvVars:          []EnvVarPatch{{Key: "DEST", Delete: true}, {Key: "DEST", FromKey: "SOURCE"}},
		SecretFiles:      []SecretFilePatch{{Name: "dest", Delete: true}, {Name: "dest", FromName: "source"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(result.EnvVarKeys, []string{"DEST"}) || !slices.Equal(result.SecretFileNames, []string{"dest"}) ||
		result.RolledOut || len(result.AffectedServiceIDs) != 0 {
		t.Fatalf("result = %+v", result)
	}
	before, _ := decodeEnvGroupRevision(group.Revision)
	after, _ := decodeEnvGroupRevision(result.Revision)
	if after != before+1 {
		t.Fatalf("revision %d -> %d, want one advance", before, after)
	}
	if got, err := svc.GetEnvGroupVar(ctx, group.ID, "DEST"); err != nil || got.Value != "source value\n" {
		t.Fatalf("DEST = %+v err=%v", got, err)
	}
	if got, err := svc.GetEnvGroupFile(ctx, group.ID, "dest"); err != nil || got.Content != "source-file\n" {
		t.Fatalf("dest file = %+v err=%v", got, err)
	}
	if _, err := svc.GetEnvGroupVar(ctx, group.ID, "SOURCE"); !errors.Is(err, core.ErrNotFound) {
		t.Fatalf("SOURCE still readable: %v", err)
	}
	if refreshed, err := svc.GetEnvGroup(ctx, group.ID); err != nil || len(refreshed.ServiceLinks) != 0 {
		t.Fatalf("group = %+v err=%v, want no links", refreshed, err)
	}
}

// w4/234: the captured save — move the stored file away, upload a
// replacement at its old name plus two more files — is one Save only that
// advances the revision once and leaves exactly the named final map. A true
// conflict in the same shape is refused without a new revision.
func TestPatchEnvironmentWriteRefillsARenamedAwayName(t *testing.T) {
	ctx := testCtx()
	svc := newService(newFakeStore())
	original := "qa-a49 initial file\nopaque original snow 雪\n"
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name:        "move-and-refill",
		SecretFiles: []SecretFileView{{Name: "qa-a49-original.txt", Content: original}},
	})
	if err != nil {
		t.Fatal(err)
	}
	conflict := []SecretFilePatch{
		{Name: "qa-a49-renamed.txt", FromName: "qa-a49-original.txt"},
		{Name: "qa-a49-original.txt", Content: "one"},
		{Name: "qa-a49-original.txt", Content: "two"},
	}
	if _, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision, SaveMode: SaveModeOnly, SecretFiles: conflict,
	}); !errors.Is(err, core.ErrBadRequest) {
		t.Fatalf("double refill = %v, want 400", err)
	}
	if refreshed, err := svc.GetEnvGroup(ctx, group.ID); err != nil || refreshed.Revision != group.Revision {
		t.Fatalf("refused batch changed the group: %+v err=%v", refreshed, err)
	}

	want := map[string]string{
		"qa-a49-renamed.txt":  original,
		"qa-a49-original.txt": "qa-a49 uploaded replacement\r\nUnicode 雪\r\n\r\n",
		"qa-a49-empty.txt":    "",
		"qa-a49-unicode.txt":  "qa-a49 Unicode 雪, café and 🙂\nlast line without newline",
	}
	result, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision,
		SaveMode:         SaveModeOnly,
		SecretFiles: []SecretFilePatch{
			{Name: "qa-a49-renamed.txt", FromName: "qa-a49-original.txt"},
			{Name: "qa-a49-original.txt", Content: want["qa-a49-original.txt"]},
			{Name: "qa-a49-empty.txt", Content: "", ContentSet: true},
			{Name: "qa-a49-unicode.txt", Content: want["qa-a49-unicode.txt"]},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.SecretFileNames) != len(want) || result.RolledOut || len(result.AffectedServiceIDs) != 0 {
		t.Fatalf("result = %+v", result)
	}
	before, _ := decodeEnvGroupRevision(group.Revision)
	after, _ := decodeEnvGroupRevision(result.Revision)
	if after != before+1 {
		t.Fatalf("revision %d -> %d, want one advance", before, after)
	}
	for name, content := range want {
		if got, err := svc.GetEnvGroupFile(ctx, group.ID, name); err != nil || got.Content != content {
			t.Fatalf("%s = %+v err=%v, want %q", name, got, err, content)
		}
	}
}

func TestPatchEnvironmentRejectsStaleRevisionWithoutLostUpdate(t *testing.T) {
	ctx := testCtx()
	svc := newService(newFakeStore())
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	first, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision, SaveMode: SaveModeOnly,
		EnvVars: []EnvVarPatch{{Key: "TOKEN", Value: "winner"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision, SaveMode: SaveModeOnly,
		EnvVars: []EnvVarPatch{{Key: "TOKEN", Value: "loser-secret"}},
	})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "ENV_GROUP_REVISION_CONFLICT" || !errors.Is(err, core.ErrConflict) {
		t.Fatalf("stale patch = %v", err)
	}
	if got, _ := svc.GetEnvGroupVar(ctx, group.ID, "TOKEN"); got.Value != "winner" {
		t.Fatalf("winner overwritten: %+v", got)
	}
	if refreshed, _ := svc.GetEnvGroup(ctx, group.ID); refreshed.Revision != first.Revision {
		t.Fatalf("revision = %q, want %q", refreshed.Revision, first.Revision)
	}
}

func TestPatchEnvironmentConcurrentExpectedRevisionHasOneWinner(t *testing.T) {
	ctx := testCtx()
	store := newFakeStore()
	creator := newService(store)
	group, err := creator.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "before"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	services := []*Service{newService(store), newService(store)}
	start := make(chan struct{})
	type outcome struct {
		value  string
		result EnvironmentPatchResult
		err    error
	}
	outcomes := make(chan outcome, 2)
	for i, service := range services {
		value := []string{"one", "two"}[i]
		go func() {
			<-start
			result, patchErr := service.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
				ExpectedRevision: &group.Revision, SaveMode: SaveModeOnly,
				EnvVars: []EnvVarPatch{{Key: "TOKEN", Value: value}},
			})
			outcomes <- outcome{value: value, result: result, err: patchErr}
		}()
	}
	close(start)
	var successes, conflicts int
	var winner outcome
	for range services {
		got := <-outcomes
		if err := got.err; err == nil {
			successes++
			winner = got
		} else if errors.Is(err, core.ErrConflict) {
			conflicts++
		} else {
			t.Fatalf("patch error = %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("successes=%d conflicts=%d", successes, conflicts)
	}
	value, err := creator.GetEnvGroupVar(ctx, group.ID, "TOKEN")
	if err != nil || value.Value != winner.value {
		t.Fatalf("final value = %+v, err=%v; winning value=%q", value, err, winner.value)
	}
	current, err := creator.GetEnvGroup(ctx, group.ID)
	if err != nil || current.Revision != winner.result.Revision || current.Revision == group.Revision {
		t.Fatalf("final revision = %q, err=%v; winning revision=%q, original=%q", current.Revision, err, winner.result.Revision, group.Revision)
	}
}

// Groups expose a logical content revision, unlike the service map's physical
// CAS revision: a save-only no-op retains its token and does not roll services.
func TestPatchEnvironmentSaveOnlyNoopPreservesLogicalRevision(t *testing.T) {
	ctx := testCtx()
	store := newFakeStore()
	svc := newService(store, sampleApp("web"))
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "TOKEN", Value: "unchanged"}},
		ServiceIDs: []string{"web"},
	})
	if err != nil {
		t.Fatal(err)
	}
	before := getApp(t, svc.Client, "web").DeepCopy()
	svc.Clock = func() time.Time { return time.Unix(2_000_000, 0).UTC() }
	result, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision, SaveMode: SaveModeOnly,
		EnvVars: []EnvVarPatch{{Key: "TOKEN", Value: "unchanged"}},
	})
	if err != nil || result.Revision != group.Revision || result.RolledOut {
		t.Fatalf("no-op result = %+v, err=%v, original revision=%q", result, err, group.Revision)
	}
	current, err := svc.GetEnvGroup(ctx, group.ID)
	if err != nil || current.Revision != group.Revision {
		t.Fatalf("no-op persisted revision = %q, err=%v", current.Revision, err)
	}
	value, err := svc.GetEnvGroupVar(ctx, group.ID, "TOKEN")
	if err != nil || value.Value != "unchanged" {
		t.Fatalf("no-op value = %+v, err=%v", value, err)
	}
	if after := getApp(t, svc.Client, "web"); !reflect.DeepEqual(before, after) {
		t.Fatal("save-only no-op changed linked App")
	}
	// The unchanged logical token remains valid for a later content update.
	next, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &result.Revision, SaveMode: SaveModeOnly,
		EnvVars: []EnvVarPatch{{Key: "TOKEN", Value: "changed"}},
	})
	if err != nil || next.Revision == result.Revision {
		t.Fatalf("save after no-op = %+v, err=%v", next, err)
	}
}

type failOneFilesPutStore struct {
	*fakeStore
	muFail sync.Mutex
	fail   bool
}

func (s *failOneFilesPutStore) Put(ctx context.Context, path string, data map[string]string) error {
	s.muFail.Lock()
	if s.fail && len(path) > len("/files") && path[len(path)-len("/files"):] == "/files" {
		s.fail = false
		s.muFail.Unlock()
		return errors.New("injected file write failure containing must-not-leak")
	}
	s.muFail.Unlock()
	return s.fakeStore.Put(ctx, path, data)
}

func TestPatchEnvironmentCompensatesMixedWriteFailure(t *testing.T) {
	ctx := testCtx()
	store := &failOneFilesPutStore{fakeStore: newFakeStore()}
	svc := newService(store)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "A", Value: "before-env"}},
		SecretFiles: []SecretFileView{{Name: "a.pem", Content: "before-file"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	store.fail = true
	_, err = svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision, SaveMode: SaveModeOnly,
		EnvVars:     []EnvVarPatch{{Key: "A", Value: "failed-env-secret"}},
		SecretFiles: []SecretFilePatch{{Name: "a.pem", Content: "failed-file-secret"}},
	})
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != "ENV_GROUP_UPDATE_RESTORED" {
		t.Fatalf("failure = %v", err)
	}
	if got, _ := svc.GetEnvGroupVar(ctx, group.ID, "A"); got.Value != "before-env" {
		t.Fatalf("env not restored: %+v", got)
	}
	if got, _ := svc.GetEnvGroupFile(ctx, group.ID, "a.pem"); got.Content != "before-file" {
		t.Fatalf("file not restored: %+v", got)
	}
	view, err := svc.GetEnvGroup(ctx, group.ID)
	if err != nil || view.Revision != group.Revision {
		t.Fatalf("logical revision changed after restoration: %+v err=%v", view, err)
	}
}

func TestPatchEnvironmentReportsPartialRebuildForRolloutOnlyRetry(t *testing.T) {
	ctx := testCtx()
	svc := newService(newFakeStore(), repoApp("web", true), repoApp("worker", true))
	svc.RebuildService = rebuildStub(svc.Client)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"web", "worker"}})
	if err != nil {
		t.Fatal(err)
	}
	var calls []string
	svc.RebuildService = func(_ context.Context, serviceID string) (string, error) {
		calls = append(calls, serviceID)
		if serviceID == "worker" {
			return "", errors.New("rebuild unavailable")
		}
		return "", nil
	}
	result, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision, SaveMode: SaveModeRebuild,
		EnvVars: []EnvVarPatch{{Key: "A", Value: "secret"}},
	})
	if err != nil || result.RolledOut || !slices.Equal(result.FailedServiceIDs, []string{"worker"}) ||
		!slices.Equal(calls, []string{"web", "worker"}) {
		t.Fatalf("partial rebuild result=%+v calls=%v err=%v", result, calls, err)
	}
	calls = nil
	svc.RebuildService = func(_ context.Context, serviceID string) (string, error) {
		calls = append(calls, serviceID)
		return "", nil
	}
	retry, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &result.Revision, SaveMode: SaveModeRebuild,
	})
	if err != nil || !retry.RolledOut || !slices.Equal(calls, []string{"web", "worker"}) {
		t.Fatalf("retry=%+v calls=%v err=%v", retry, calls, err)
	}
}

// A group save whose deploy a linked service refused stands, and REST,
// GraphQL and MCP answer why beside failedServiceIds, as Render's group save
// warns "We weren't able to trigger one or more deploys. <reason>" (w4/801).
// The reason is the first refusal with a public message: an internal failure
// fails its service without one, as a service's own rebuild save does.
func TestAGroupSaveAnswersWhyADeployDidNotStart(t *testing.T) {
	const body = `{"envVars":[{"key":"MESSAGE","value":"v2"}],"saveMode":"rebuild"}`
	surfaces := []struct {
		name string
		// save answers the save as a JSON object, so an omitted reason reads nil.
		save func(t *testing.T, svc *Service, gid string) map[string]any
	}{
		{"REST", func(t *testing.T, svc *Service, gid string) map[string]any {
			rec := serveREST(svc, http.MethodPatch, "/v1/env-groups/"+gid+"/contents", body)
			if rec.Code != http.StatusOK {
				t.Fatalf("PATCH contents = %d %s", rec.Code, rec.Body)
			}
			var res map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
				t.Fatal(err)
			}
			return res
		}},
		{"GraphQL", func(t *testing.T, svc *Service, gid string) map[string]any {
			res := graphql.Do(graphql.Params{
				Schema: *envGroupSchema(t, svc), Context: testCtx(),
				RequestString: `mutation { patchEnvGroupEnvironment(id: "` + gid + `",
					envVars: [{key: "MESSAGE", value: "v2"}], saveMode: "rebuild") {
					envVarKeys failedServiceIds rolledOut rolloutError } }`,
			})
			if len(res.Errors) > 0 {
				t.Fatalf("mutation: %v", res.Errors)
			}
			return res.Data.(map[string]any)["patchEnvGroupEnvironment"].(map[string]any)
		}},
		{"MCP", func(t *testing.T, svc *Service, gid string) map[string]any {
			var res map[string]any
			callTool(t, mcpSession(t, svc), "patch_env_group_environment", map[string]any{
				"id": gid, "envVars": []map[string]any{{"key": "MESSAGE", "value": "v2"}}, "saveMode": "rebuild",
			}, &res)
			return res
		}},
	}
	refusal := core.NewBillingEnforcedError()
	internal := errors.New("dial tcp: connection refused")
	for _, tc := range []struct {
		name         string
		web, worker  error
		failed       []string
		rolledOut    bool
		rolloutError any
	}{
		{"a public refusal is the reason", internal, refusal, []string{"web", "worker"}, false, refusal.Error()},
		{"an internal failure alone gives none", internal, nil, []string{"web"}, false, nil},
		{"every deploy started", nil, nil, nil, true, nil},
	} {
		for _, surface := range surfaces {
			t.Run(tc.name+"/"+surface.name, func(t *testing.T) {
				svc := newService(newFakeStore(), repoApp("web", true), repoApp("worker", true))
				svc.RebuildService = rebuildStub(svc.Client)
				group, err := svc.CreateEnvGroup(testCtx(), CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"web", "worker"}})
				if err != nil {
					t.Fatal(err)
				}
				refusals := map[string]error{"web": tc.web, "worker": tc.worker}
				svc.RebuildService = func(_ context.Context, id string) (string, error) { return "", refusals[id] }

				got := surface.save(t, svc, group.ID)
				var failed []string
				ids, _ := got["failedServiceIds"].([]any)
				for _, id := range ids {
					failed = append(failed, id.(string))
				}
				slices.Sort(failed)
				if !slices.Equal(failed, tc.failed) || got["rolledOut"] != tc.rolledOut || got["rolloutError"] != tc.rolloutError {
					t.Fatalf("answered %v, want failedServiceIds %v, rolledOut %v and rolloutError %v",
						got, tc.failed, tc.rolledOut, tc.rolloutError)
				}
				if keys, _ := got["envVarKeys"].([]any); !slices.Contains(keys, any("MESSAGE")) {
					t.Fatalf("the save must stand: envVarKeys %v", got["envVarKeys"])
				}
			})
		}
	}
}

// A service deleted while still linked to a group must not pin a permanent,
// un-retryable failure on the group's future save-and-deploy/rebuild results
// (w6/m108): the deleted service is neither failed nor affected, the surviving
// services roll out clean, and the group self-heals its stale link.
func TestPatchEnvironmentTolerantOfSinceDeletedLinkedService(t *testing.T) {
	ctx := testCtx()
	for _, mode := range []SaveMode{SaveModeDeploy, SaveModeRebuild} {
		t.Run(string(mode), func(t *testing.T) {
			svc := newService(newFakeStore(), sampleApp("web"), sampleApp("worker"))
			if mode == SaveModeRebuild {
				svc.RebuildService = rebuildStub(svc.Client)
			}
			group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"web", "worker"}})
			if err != nil {
				t.Fatal(err)
			}
			// worker is deleted out from under the group (its own Settings > Delete
			// Service), leaving a dangling link the group never learned about.
			if err := svc.Client.Delete(ctx, sampleApp("worker")); err != nil {
				t.Fatalf("delete worker: %v", err)
			}
			result, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
				ExpectedRevision: &group.Revision, SaveMode: mode,
				EnvVars: []EnvVarPatch{{Key: "A", Value: "secret"}},
			})
			if err != nil {
				t.Fatalf("patch: %v", err)
			}
			if !result.RolledOut || len(result.FailedServiceIDs) != 0 ||
				!slices.Equal(result.AffectedServiceIDs, []string{"web"}) {
				t.Fatalf("stale-link result = %+v, want RolledOut with only web affected and no failures", result)
			}
			// Self-heal: the persisted link set no longer cites the deleted service.
			got, err := svc.GetEnvGroup(ctx, group.ID)
			if err != nil || !slices.Equal(got.ServiceLinks, []string{"web"}) {
				t.Fatalf("serviceLinks after prune = %+v err=%v, want [web]", got.ServiceLinks, err)
			}
			if mode == SaveModeDeploy && getApp(t, svc.Client, "web").Spec.RestartedAt == "" {
				t.Fatal("surviving service was not rolled")
			}
		})
	}
}

// The tolerance above must not swallow a genuine rollout failure on a service
// that still exists: a deleted service is pruned, while a real failure on a
// standing service stays in FailedServiceIDs and retryable (w6/m108).
func TestPatchEnvironmentDistinguishesDeletedServiceFromGenuineFailure(t *testing.T) {
	ctx := testCtx()
	svc := newService(newFakeStore(), repoApp("web", true), repoApp("worker", true))
	svc.RebuildService = rebuildStub(svc.Client)
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{Name: "shared", ServiceIDs: []string{"web", "worker"}})
	if err != nil {
		t.Fatal(err)
	}
	// web still exists but its rebuild genuinely fails; worker was deleted, so its
	// rebuild surfaces core.ErrNotFound through the faithful client-consulting stub.
	rebuild := rebuildStub(svc.Client)
	svc.RebuildService = func(ctx context.Context, serviceID string) (string, error) {
		if serviceID == "web" {
			return "", errors.New("rebuild unavailable")
		}
		return rebuild(ctx, serviceID)
	}
	if err := svc.Client.Delete(ctx, sampleApp("worker")); err != nil {
		t.Fatalf("delete worker: %v", err)
	}
	result, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		ExpectedRevision: &group.Revision, SaveMode: SaveModeRebuild,
		EnvVars: []EnvVarPatch{{Key: "A", Value: "secret"}},
	})
	if err != nil {
		t.Fatalf("patch: %v", err)
	}
	if result.RolledOut || !slices.Equal(result.FailedServiceIDs, []string{"web"}) ||
		!slices.Equal(result.AffectedServiceIDs, []string{"web"}) {
		t.Fatalf("mixed result = %+v, want web failed+affected, worker pruned", result)
	}
	// worker (deleted) is pruned; web (real failure) is kept so a later retry can succeed.
	got, _ := svc.GetEnvGroup(ctx, group.ID)
	if !slices.Equal(got.ServiceLinks, []string{"web"}) {
		t.Fatalf("serviceLinks = %+v, want [web] (worker pruned, web retained)", got.ServiceLinks)
	}
}

// A save that changes nothing claims nothing — no operation, no busy window, no
// new revision — and still rolls the linked services, which is what an empty
// "retry the rollout" patch is for.
func TestNoOpSaveSkipsTheClaimAndStillRolls(t *testing.T) {
	ctx := testCtx()
	svc := newService(newFakeStore(), sampleApp("web"))
	group, err := svc.CreateEnvGroup(ctx, CreateEnvGroupRequest{
		Name: "shared", EnvVars: []CreateEnvVarInput{{Key: "A", Value: "1"}}, ServiceIDs: []string{"web"},
	})
	if err != nil {
		t.Fatal(err)
	}
	before := getApp(t, svc.Client, "web").Spec.RestartedAt
	svc.fakeGroups().OnRelease = func(string) { t.Error("a no-op save claimed and released the group") }
	svc.Base.Clock = func() time.Time { return time.Unix(2_000_000, 0).UTC() }
	result, err := svc.PatchEnvironment(ctx, group.ID, EnvironmentPatch{
		EnvVars: []EnvVarPatch{{Key: "A", Value: "1", ValueSet: true}}, SaveMode: SaveModeDeploy, ExpectedRevision: &group.Revision,
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.Revision != group.Revision || !result.RolledOut || len(result.AffectedServiceIDs) != 1 {
		t.Fatalf("no-op save = %+v; want the same revision and one rolled service", result)
	}
	if after := getApp(t, svc.Client, "web").Spec.RestartedAt; after == before {
		t.Fatal("a no-op save did not roll the linked service")
	}
}
