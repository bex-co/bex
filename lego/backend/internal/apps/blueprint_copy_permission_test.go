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
	"slices"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
	"github.com/bex-co/bex/lego/backend/internal/secrets"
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
	s.svc.KeyGrants = coretest.KeyGrants{"key-apply": core.KeyGrantFromEntries(append(slices.Clone(applyGrants), extra...))}
	defer func() { s.svc.KeyGrants = nil }()
	key := core.WithIdentity(context.Background(), core.Identity{Subject: "id-a", ClientID: "key-apply", Method: core.MethodOAuth2})
	_, err := s.svc.DeployStack(key, DeployRequest{OwnerID: connOwner, Manifest: manifest})
	return err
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

				err := s.deployAsKey(manifest, "deploys_run:run")
				var coded *core.CodedError
				if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
					t.Fatalf("without services.env.view: %v, want %s", err, core.KeyPermissionDeniedCode)
				}
				if got, _ := coded.Params["required"].([]string); !slices.Equal(got, []string{string(core.KeyServicesEnv)}) {
					t.Errorf("required = %v, want [%s]", got, core.KeyServicesEnv)
				}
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
