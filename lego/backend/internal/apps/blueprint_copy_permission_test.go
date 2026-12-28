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
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// applyGrants are the permissions a Blueprint apply asks of every scoped API
// key, whatever its file (api.blueprintApplyKey).
var applyGrants = []string{
	"blueprints:read_write", "services:read_write", "services_env:write", "postgres:read_write",
	"key_value:read_write", "env_groups:read_write", "env_group_values:write", "projects:read_write",
}

// deployAsKey applies manifest with a scoped API key that holds applyGrants and
// extra.
func (s *seedStack) deployAsKey(manifest string, extra ...string) error {
	return s.asKey(func(key context.Context) error {
		_, err := s.svc.DeployStack(key, DeployRequest{OwnerID: connOwner, Manifest: manifest})
		return err
	}, extra...)
}

// asKey runs apply as a scoped API key that holds applyGrants and extra.
func (s *seedStack) asKey(apply func(key context.Context) error, extra ...string) error {
	s.svc.KeyGrants = coretest.KeyGrants{"key-apply": core.KeyGrantFromEntries(append(slices.Clone(applyGrants), extra...))}
	defer func() { s.svc.KeyGrants = nil }()
	return apply(core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", ClientID: "key-apply", Method: core.MethodOAuth2}))
}

// state is every resource an apply writes, with its version, and every
// variable the env store holds.
func (s *seedStack) state(t *testing.T) string {
	t.Helper()
	var apps appv1alpha1.AppList
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	ctx := context.Background()
	if err := errors.Join(s.base.List(ctx, &apps), s.base.List(ctx, &databases), s.base.List(ctx, &keyValues)); err != nil {
		t.Fatal(err)
	}
	out, err := json.MarshalIndent([]any{apps.Items, databases.Items, keyValues.Items, s.kv.m}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}

// needsKeyAction fails unless err refuses a scoped API key for want of action
// alone.
func needsKeyAction(t *testing.T, err error, action core.KeyAction) {
	t.Helper()
	var coded *core.CodedError
	if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
		t.Fatalf("without %s: %v, want %s", action, err, core.KeyPermissionDeniedCode)
	}
	if got, _ := coded.Params["required"].([]string); !slices.Equal(got, []string{string(action)}) {
		t.Fatalf("required = %v, want [%s]", got, action)
	}
}

// runsWith is the value of the variable key in what the named service runs with.
func (s *seedStack) runsWith(t *testing.T, name, key string) string {
	t.Helper()
	return effectiveEnv(context.Background(), t, s.base, s.app(t, name))[key]
}

// A copy of an existing service's variable reads it, however the file declares
// that variable: a scoped API key needs services.env.view, and one without it
// is refused before the apply writes anything.
func TestABlueprintCopyOfAnExistingServicesVariableNeedsItsRead(t *testing.T) {
	const project = "projects:\n  - name: shop\n    environments:\n      - name: production\n"
	copies := copyOf("COPY", "source", "HELD")
	for declared, entry := range map[string]string{
		"generateValue":          "{key: HELD, generateValue: true}",
		"sync: false":            "{key: HELD, sync: false}",
		"sync: false with value": "{key: HELD, sync: false, value: other}",
		"not declared":           "",
	} {
		for _, consumerExists := range []bool{false, true} {
			name := declared + ", a new consumer"
			if consumerExists {
				name = declared + ", an existing consumer"
			}
			t.Run(name, func(t *testing.T) {
				s := newServiceSeedStack(t)
				groupings := s.svc.Store.(distinctIDStore).blueprintGroupingTestStore
				s.svc.BlueprintGroups = groupings
				s.sync(t, "services:\n"+namedWeb("source", "1"))
				if consumerExists {
					s.sync(t, "services:\n"+namedWeb("consumer", "1"))
				}
				if _, err := s.env.SetEnvVar(ownershipCtx(), stackServiceRef(s.app(t, "source")), "HELD", secrets.EnvVarWrite{Value: "held"}); err != nil {
					t.Fatal(err)
				}
				var entries []string
				if entry != "" {
					entries = append(entries, entry)
				}
				manifest := project + "services:\n" + namedWeb("source", "1", entries...) + namedWeb("consumer", "2", copies)
				writes := s.storeWrites("source") + s.storeWrites("consumer")
				s.reset()

				needsKeyAction(t, s.deployAsKey(manifest, "deploys_run:run"), core.KeyServicesEnv)
				if len(s.created)+len(s.releases)+len(s.st.deployCalls) != 0 || s.storeWrites("source")+s.storeWrites("consumer") != writes {
					t.Errorf("the refused apply created %v, released %v, opened %v", s.created, s.releases, s.triggers())
				}
				if len(groupings.projects) != 0 {
					t.Errorf("the refused apply created projects %v", groupings.projects)
				}

				if err := s.deployAsKey(manifest, "deploys_run:run", "services_env:read_write"); err != nil {
					t.Fatalf("with services.env.view: %v", err)
				}
				if got := s.runsWith(t, "consumer", "COPY"); got != "held" {
					t.Errorf("the consumer runs with COPY %q, want the source's", got)
				}
			})
		}
	}
}

// A variable the apply gives a service it creates is the apply's own: copying it
// reads nothing the workspace held, so a key needs no services.env.view for it.
func TestABlueprintCopyFromAServiceItCreatesNeedsNoRead(t *testing.T) {
	const generates, unanswered = "{key: OWN, generateValue: true}", "{key: OWN, sync: false}"
	for name, tc := range map[string]struct {
		entry          string
		consumerExists bool
		extra          []string
	}{
		"a generated value, both new":                  {entry: generates},
		"an unanswered variable, both new":             {entry: unanswered},
		"a generated value, an existing consumer":      {generates, true, []string{"deploys_run:run"}},
		"an unanswered variable, an existing consumer": {unanswered, true, []string{"deploys_run:run"}},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServiceSeedStack(t)
			if tc.consumerExists {
				s.sync(t, "services:\n"+namedWeb("consumer", "1"))
			}
			manifest := "services:\n" + namedWeb("consumer", "2", copyOf("COPY", "source", "OWN")) + namedWeb("source", "1", tc.entry)
			if err := s.deployAsKey(manifest, tc.extra...); err != nil {
				t.Fatal(err)
			}
			own, copied := s.runsWith(t, "source", "OWN"), s.runsWith(t, "consumer", "COPY")
			if copied != own || (own != "") != (tc.entry == generates) {
				t.Errorf("the source runs with %q and the consumer with %q", own, copied)
			}
			if got := s.runsWith(t, "consumer", "MARK"); got != "2" {
				t.Errorf("the consumer's MARK = %q, want the file's", got)
			}
		})
	}
}

// Storing a copied value in an existing service deploys it, so a scoped API key
// needs deploys.run. One without it is refused before the apply writes anything,
// and applies every file that stores none: a copy of a variable nobody has
// answered, one that a service the apply creates takes with its first write, and
// a literal's or a platform variable's, which the file gives.
func TestABlueprintCopyIntoAnExistingServiceNeedsDeploysRun(t *testing.T) {
	const generates, unanswered, answered = "{key: OWN, generateValue: true}", "{key: OWN, sync: false}", "{key: OWN, sync: false, value: once}"
	copies := copyOf("COPY", "source", "OWN")
	source := func(entries ...string) string { return namedWeb("source", "1", entries...) }
	for name, tc := range map[string]struct {
		workspace, file string
		refused         bool
	}{
		"a generated value":                           {source(generates) + namedWeb("consumer", "1"), source(generates) + namedWeb("consumer", "2", copies), true},
		"a value the service already has":             {source(generates) + namedWeb("consumer", "1", copies), source(generates) + namedWeb("consumer", "1", copies), true},
		"a variable of a service the file leaves out": {source(generates) + namedWeb("consumer", "1"), namedWeb("consumer", "2", copies), true},
		"a value a new service generates":             {namedWeb("consumer", "1"), source(generates) + namedWeb("consumer", "2", copies), true},
		"an answer the file gives a new service":      {namedWeb("consumer", "1"), source(answered) + namedWeb("consumer", "2", copies), true},
		"an answer the file gives an existing one":    {source() + namedWeb("consumer", "1"), source(answered) + namedWeb("consumer", "2", copies), true},
		"an answer the source holds":                  {source(answered) + namedWeb("consumer", "1"), source(unanswered) + namedWeb("consumer", "2", copies), true},
		"no answer, a new source":                     {namedWeb("consumer", "1"), source(unanswered) + namedWeb("consumer", "2", copies), false},
		"no answer, an existing source":               {source() + namedWeb("consumer", "1"), source(unanswered) + namedWeb("consumer", "2", copies), false},
		"a literal":                                   {source() + namedWeb("consumer", "1"), source() + namedWeb("consumer", "2", copyOf("COPY", "source", "MARK")), false},
		"a platform variable":                         {source() + namedWeb("consumer", "1"), source() + namedWeb("consumer", "2", copyOf("COPY", "source", "RENDER_EXTERNAL_HOSTNAME")), false},
		"into a new service":                          {source(generates), source(generates) + namedWeb("consumer", "1", copies), false},
		"a value a new service copies on its create":  {source(), source(generates) + namedWeb("consumer", "1", copies), false},
		"between new services":                        {"", source(generates) + namedWeb("consumer", "1", copies), false},
		"no copy, a generated value of its own":       {namedWeb("consumer", "1"), namedWeb("consumer", "2", generates), false},
	} {
		t.Run(name, func(t *testing.T) {
			s := newServiceSeedStack(t)
			if tc.workspace != "" {
				s.sync(t, "services:\n"+tc.workspace)
			}
			// The Postgres and the other service would be written first.
			file := "databases:\n  - {name: orders, plan: basic-256mb, ipAllowList: []}\nservices:\n" + tc.file + namedWeb("other", "1")
			before := s.state(t)
			s.reset()

			err := s.deployAsKey(file, "services_env:read_write")
			if !tc.refused {
				if err != nil {
					t.Fatalf("without deploys.run: %v, want applied", err)
				}
				return
			}
			needsKeyAction(t, err, core.KeyDeploysRun)
			if !strings.Contains(err.Error(), `"consumer"`) {
				t.Errorf("the refusal %q does not name the service", err)
			}
			if after := s.state(t); after != before || len(s.triggers()) != 0 {
				t.Errorf("the refused apply opened %v and wrote:\n--- before\n%s\n--- after\n%s", s.triggers(), before, after)
			}
			if err := s.deployAsKey(file, "services_env:read_write", "deploys_run:run"); err != nil {
				t.Fatalf("with deploys.run: %v", err)
			}
			if s.runsWith(t, "consumer", "COPY") == "" {
				t.Error("the consumer runs without the copy")
			}
		})
	}
}

// The same refusal of a create records no Blueprint, and of a Manual sync leaves
// the Blueprint and its file as they were.
func TestACreateOrSyncRefusedForItsCopyRecordsNothing(t *testing.T) {
	const generates = "{key: OWN, generateValue: true}"
	reviewed := "services:\n" + namedWeb("source", "1", generates) + namedWeb("consumer", "1")
	copying := "services:\n" + namedWeb("source", "2", generates) + namedWeb("consumer", "2", copyOf("COPY", "source", "OWN"))
	s := newServiceSeedStack(t)
	s.sync(t, reviewed)
	blueprints := s.svc.Blueprints.(*fakeBlueprintStore)
	serve := func(file string) {
		s.svc.GitFetcher = multiPathFetcher{byPath: map[string]string{pathSite: file}}
	}
	create := func(ctx context.Context) error {
		_, err := s.svc.CreateBlueprint(ctx, connOwner, CreateBlueprintRequest{Repo: repoBex, Branch: "main", Path: pathSite, Name: "site"})
		return err
	}
	refused := func(what string, apply func(context.Context) error) {
		t.Helper()
		rows, before := blueprints.recorded(), s.state(t)
		needsKeyAction(t, s.asKey(apply, "services_env:read_write"), core.KeyDeploysRun)
		if after := blueprints.recorded(); !reflect.DeepEqual(after, rows) {
			t.Errorf("the refused %s left the Blueprints %+v, want %+v", what, after, rows)
		}
		if after := s.state(t); after != before {
			t.Errorf("the refused %s wrote:\n--- before\n%s\n--- after\n%s", what, before, after)
		}
	}

	serve(copying)
	refused("create", create)

	serve(reviewed)
	if err := create(ownershipCtx()); err != nil {
		t.Fatal(err)
	}
	var id string
	for id = range blueprints.blueprints {
	}
	serve(copying)
	sync := func(ctx context.Context) error {
		_, err := s.svc.SyncBlueprint(ctx, id, connOwner, "", "", nil)
		return err
	}
	refused("sync", sync)
	if err := s.asKey(sync, "services_env:read_write", "deploys_run:run"); err != nil {
		t.Fatalf("with deploys.run: %v", err)
	}
	if stored := blueprints.blueprints[id].Manifest; stored != copying {
		t.Errorf("the applied sync stored %q", stored)
	}
}
