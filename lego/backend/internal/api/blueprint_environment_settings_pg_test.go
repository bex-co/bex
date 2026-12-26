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
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	networkingv1 "k8s.io/api/networking/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// memberState is one thing an environment holds, during a sync that changes it
// and the environment's own settings.
type memberState struct {
	in, isolation string // environment names, by its labels
	value         string // which file's settings it has: before or after
	// open are the calls a Developer is answered, asked only of an environment
	// that must refuse them.
	open func() []string
}

// members are the service, the group, the Postgres and the Key Value of the
// test's environments.
func (m *moveSync) members() map[string]memberState {
	m.t.Helper()
	ctx := context.Background()
	service, group := m.look(), m.group()
	members := map[string]memberState{
		"service": {in: service.label, isolation: service.isolation, value: service.value, open: func() (open []string) {
			for surface, read := range map[string]string{"REST": service.rest, "GraphQL": service.graphql, "MCP": service.mcp} {
				if read != "" {
					open = append(open, surface)
				}
			}
			return open
		}},
		"group": {in: group.in, value: group.value, open: func() []string {
			if group.open == "" {
				return nil
			}
			return []string{group.open}
		}},
	}
	datastore := func(kind string, obj client.Object, rules []appv1alpha1.IPAllowEntry, path, mutation, tool, argument string) {
		labels, id := obj.GetLabels(), obj.GetName()
		members[kind] = memberState{
			in: m.environmentName(labels[core.LabelEnvironment]), isolation: m.environmentName(labels[core.LabelNetworkIsolation]), value: rules[0].Description,
			open: func() (open []string) {
				admin := m.role.admin
				m.role.admin = false
				defer func() { m.role.admin = admin }()
				const cidr = "198.51.100.0/24"
				refused := func(surface, answer string) {
					if !strings.Contains(answer, core.ProtectedPlacementCode) {
						open = append(open, surface)
					}
				}
				rec, mux := httptest.NewRecorder(), m.srv.restHandler(authRegistrar())
				mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, path+id, strings.NewReader(`{"ipAllowList":[{"cidrBlock":"`+cidr+`","description":"mine"}]}`)).WithContext(core.WithIdentity(ctx, m.id)))
				refused("REST", rec.Body.String())
				refused("GraphQL", fmt.Sprint(graphqlDo(m.t, m.srv, m.id, fmt.Sprintf(`mutation{%s(id:%q,cidrs:[%q]){id}}`, mutation, id, cidr))))
				refused("MCP", mcpText(mcpCall(m.t, m.srv, m.id, tool, map[string]any{argument: id, "ipAllowListCidrs": []string{cidr}})))
				return open
			},
		}
	}
	var databases appv1alpha1.DatabaseList
	var keyValues appv1alpha1.KeyValueList
	mine := client.MatchingLabels{core.LabelTenant: m.owner}
	if err := errors.Join(m.inner.List(ctx, &databases, mine), m.inner.List(ctx, &keyValues, mine)); err != nil || len(databases.Items) != 1 || len(keyValues.Items) != 1 {
		m.t.Fatalf("%d Postgres, %d Key Value, %v", len(databases.Items), len(keyValues.Items), err)
	}
	datastore("Postgres", &databases.Items[0], databases.Items[0].Spec.IPAllowList, "/v1/postgres/", "setDatabaseIpAllowList", "update_postgres", "postgresId")
	datastore("Key Value", &keyValues.Items[0], keyValues.Items[0].Spec.IPAllowList, "/v1/key-value/", "setKeyValueIpAllowList", "update_key_value", "keyValueId")
	return members
}

// isolated are the environments whose network isolation the workspace's
// policies enforce.
func (m *moveSync) isolated() (names []string) {
	m.t.Helper()
	var policies networkingv1.NetworkPolicyList
	if err := m.inner.List(context.Background(), &policies, client.InNamespace(store.WorkspaceNamespace(m.owner)), client.HasLabels{appv1alpha1.LabelIsolatedEnvironment}); err != nil {
		m.t.Fatal(err)
	}
	for _, np := range policies.Items {
		names = append(names, m.environmentName(np.Labels[appv1alpha1.LabelIsolatedEnvironment]))
	}
	return names
}

// A Blueprint sync that changes an environment's own settings, and what the
// environment holds, keeps each thing under the settings of the file it is
// from. After every write, and after a projector pass there, what has the
// settings of a protected environment is an Admin's on every surface, and what
// has those of an isolated one is isolated. The same holds for a sync whose
// write is refused and for one that is stopped anywhere, and the next one
// finishes it.
func TestASyncChangesAnEnvironmentWithWhatItHoldsPG(t *testing.T) {
	_, pool, _ := ownerGuardPG(t)
	const (
		protected   = "        permissions: {protection: enabled}\n"
		unprotected = "        permissions: {protection: disabled}\n"
		isolated    = "        networking: {isolation: enabled}\n"
		open        = "        networking: {isolation: disabled}\n"
	)
	holding := func(value string) string {
		rule := "ipAllowList: [{source: 192.0.2.0/24, description: " + value + "}]"
		return "        services:\n" +
			"          - {type: web, name: api, runtime: image, image: {url: docker.io/library/nginx:alpine}, envVars: [{key: DB_URL, value: " + value + "}, {fromGroup: shared}]}\n" +
			"          - {type: keyvalue, name: cache, plan: starter, " + rule + "}\n" +
			"        databases: [{name: orders, plan: basic-256mb, " + rule + "}]\n" +
			"        envVarGroups: [{name: shared, envVars: [{key: KEY, value: " + value + "}]}]\n"
	}
	type file struct{ staging, production string }
	manifest := func(f file) string {
		return "projects:\n  - name: shop\n    environments:\n      - name: staging\n" + f.staging + "      - name: production\n" + f.production
	}
	for name, tc := range map[string]struct {
		first, after file
		// The rules of what has the first file's settings, and the second's.
		rules [2]string
		in    string
	}{
		"no longer isolated": {in: "production", rules: [2]string{isolated, open},
			first: file{production: isolated + holding("before")},
			after: file{production: open + holding("after")}},
		"protected and isolated": {in: "production", rules: [2]string{"", protected + isolated},
			first: file{production: holding("before")},
			after: file{production: protected + isolated + holding("after")}},
		"isolated instead of protected": {in: "production", rules: [2]string{protected, unprotected + isolated},
			first: file{production: protected + holding("before")},
			after: file{production: unprotected + isolated + holding("after")}},
		"left for a protected one": {in: "production", rules: [2]string{protected + isolated, protected + isolated},
			first: file{staging: protected + isolated + holding("before"), production: protected + isolated},
			after: file{staging: unprotected + open, production: protected + isolated + holding("after")}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			first, second := manifest(tc.first), manifest(tc.after)
			start := func(t *testing.T) (m *moveSync, holds func(t *testing.T, when string)) {
				t.Helper()
				m = newMoveSync(t, pool)
				policies := store.NewNamespaceReconciler(m.inner, m.st)
				m.srv.Apps.EnsureNamespaces, m.srv.Apps.EnforceIsolation = policies.EnsureWorkspace, policies.EnsureEnvironmentIsolation
				holds = func(t *testing.T, when string) {
					t.Helper()
					onWrite, landed := m.onWrite, m.landed
					m.onWrite, m.landed = nil, nil
					defer func() { m.onWrite, m.landed = onWrite, landed }()
					enforced := m.isolated()
					for kind, s := range m.members() {
						rules := tc.rules[map[string]int{"before": 0, "after": 1}[s.value]]
						if strings.Contains(rules, "protection: enabled") {
							if open := s.open(); len(open) > 0 {
								t.Errorf("%s: the %s in %s has the settings from %s and answers a Developer on %v", when, kind, s.in, s.value, open)
							}
						}
						// A datastore that stays gets the label of a new isolation after
						// its own write, and the policies hold before it.
						labelled := s.isolation == s.in || s.isolation == "" && kind != "service" && !strings.Contains(tc.rules[0], "isolation: enabled")
						if strings.Contains(rules, "isolation: enabled") && kind != "group" && (!labelled || !slices.Contains(enforced, s.in)) {
							t.Errorf("%s: the %s in %s has the settings from %s and is isolated with %q (enforced: %v)", when, kind, s.in, s.value, s.isolation, enforced)
						}
					}
				}
				if err := m.sync(first); err != nil {
					t.Fatal(err)
				}
				m.project()
				holds(t, "at first")
				return m, holds
			}
			finish := func(t *testing.T, m *moveSync, holds func(*testing.T, string)) {
				t.Helper()
				m.onWrite, m.landed = nil, nil
				if err := m.sync(second); err != nil {
					t.Fatalf("the next sync = %v", err)
				}
				holds(t, "after the next sync")
				if s := m.look(); s.row != tc.in {
					t.Errorf("the next sync leaves the service's row in %q", s.row)
				}
				for kind, s := range m.members() {
					if s.in != tc.in || s.value != "after" || (s.isolation != "") != (kind != "group" && strings.Contains(tc.rules[1], "isolation: enabled")) {
						t.Errorf("the next sync leaves the %s in %q with the settings from %s, isolated with %q", kind, s.in, s.value, s.isolation)
					}
				}
				environments, err := m.st.ListWorkspaceEnvironments(context.Background(), m.owner)
				if err != nil {
					t.Fatal(err)
				}
				for _, e := range environments {
					rules := map[string]string{"staging": tc.after.staging, "production": tc.after.production}[e.Name]
					if want := strings.Contains(rules, "protection: enabled"); want != (e.ProtectedStatus == core.ProtectedStatusProtected) {
						t.Errorf("the next sync leaves %s %s", e.Name, e.ProtectedStatus)
					}
					if want, enforced := strings.Contains(rules, "isolation: enabled"), slices.Contains(m.isolated(), e.Name); want != e.NetworkIsolationEnabled || want != enforced {
						t.Errorf("the next sync leaves %s isolated: %v, and enforces %v", e.Name, e.NetworkIsolationEnabled, enforced)
					}
				}
			}

			var writes []string
			t.Run("every write lands", func(t *testing.T) {
				m, holds := start(t)
				m.onWrite = func(kind string) error { writes = append(writes, kind); return nil }
				m.landed = func(kind string) {
					if m.groups.saving {
						return // every read of the group waits for the save
					}
					when := fmt.Sprintf("write %d (%s)", len(writes), kind)
					holds(t, when)
					m.project()
					holds(t, when+" and a projector pass")
				}
				if err := m.sync(second); err != nil {
					t.Fatal(err)
				}
				finish(t, m, holds)
			})
			for _, kind := range []string{"settings", "variables", "App", "Postgres", "Key Value"} {
				if !slices.Contains(writes, kind) {
					t.Fatalf("the sync wrote %v, want %s among them", writes, kind)
				}
			}
			for n, kind := range writes {
				at := func(m *moveSync, do func() error) {
					write := 0
					m.onWrite = func(string) error {
						if write++; write == n+1 {
							return do()
						}
						return nil
					}
				}
				t.Run(fmt.Sprintf("write %d (%s) refused", n+1, kind), func(t *testing.T) {
					t.Parallel()
					m, holds := start(t)
					at(m, func() error { return errors.New("refused") })
					if err := m.sync(second); err == nil && kind != "App" {
						t.Fatal("the sync succeeded")
					}
					m.onWrite = nil
					holds(t, "then")
					m.project()
					holds(t, "after a projector pass")
					finish(t, m, holds)
				})
				if kind == "variables" {
					continue // envgroups' recovery tests stop a save halfway
				}
				t.Run(fmt.Sprintf("stopped at write %d (%s)", n+1, kind), func(t *testing.T) {
					t.Parallel()
					m, holds := start(t)
					at(m, func() error { panic("the process stopped") })
					if !m.syncStopped(second) {
						t.Fatal("the sync went on")
					}
					m.onWrite = nil
					holds(t, "then")
					m.project()
					holds(t, "after a projector pass")
					finish(t, m, holds)
				})
			}
		})
	}
}
