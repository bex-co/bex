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
	"fmt"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// failingKV is a memKV that refuses writes while down is set.
type failingKV struct {
	*memKV
	down bool
}

func (k *failingKV) PutCAS(ctx context.Context, path string, data map[string]string, expected uint64) (uint64, error) {
	if k.down {
		return 0, errors.New("the store is down")
	}
	return k.memKV.PutCAS(ctx, path, data, expected)
}

// copyMove is service api, which copies a value of a database in its own
// environment and moves from shop/staging to shop/production: only the copy
// changes with the place.
type copyMove struct {
	addedGroupStack
	kv         *failingKV
	from, to   string            // environment ids
	values     map[string]string // each environment's value
	writes     int               // of api's App since the last sync began
	refuse     int               // which of them the API server refuses
	onRefusal  func()
	afterFirst string
}

func newCopyMove(t *testing.T, from, to string) *copyMove {
	t.Helper()
	file := func(staging, production, source string) string {
		database := func(name string) string {
			return "  - {name: " + name + ", type: pserv, runtime: image, image: {url: mysql:8}, plan: starter, envVars: [{key: PASSWORD, generateValue: true}]}\n"
		}
		api := "  - name: api\n    type: web\n    runtime: image\n    image: {url: nginx:1}\n    plan: starter\n    envVars:\n" +
			"      - key: DB_PASSWORD\n        fromService: {type: pserv, name: " + source + ", envVarKey: PASSWORD}\n"
		if source == "one" {
			staging += "services:\n" + api + database("one")
			production += "services:\n" + database("two")
		} else {
			staging += "services:\n" + database("one")
			production += "services:\n" + api + database("two")
		}
		return shopFile(staging, production)
	}
	m := &copyMove{addedGroupStack: newAddedGroupStack(t), kv: &failingKV{memKV: newMemKV()}, afterFirst: file(from, to, "two")}
	m.env.Store = m.kv
	m.svc.Store = pushTestStore{m.st}
	m.svc.EnvironmentProtection = groupingProtection{m.st}
	m.sync(t, file(from, to, "one"))
	m.from, m.to = storageEnvID(t, m.st, "shop", "staging"), storageEnvID(t, m.st, "shop", "production")
	m.values = map[string]string{m.from: m.value(t, "one", "PASSWORD"), m.to: m.value(t, "two", "PASSWORD")}
	return m
}

func (m *copyMove) value(t *testing.T, service, key string) string {
	t.Helper()
	v, err := m.env.GetEnvVar(m.ctx, stackServiceRef(getTenantApp(t, m.base, "tea-a", service)), key)
	if err != nil {
		t.Fatal(err)
	}
	return v.Value
}

// at is api's row, its App's label, and the environment whose value its store holds.
func (m *copyMove) at(t *testing.T) (row, label, store string) {
	t.Helper()
	a := getTenantApp(t, m.base, "tea-a", "api")
	row, err := m.st.serviceEnvironment(m.ctx, managedAppID(a))
	if err != nil {
		t.Fatal(err)
	}
	for environment, value := range m.values {
		if m.value(t, "api", "DB_PASSWORD") == value {
			store = environment
		}
	}
	return row, a.Labels[core.LabelEnvironment], store
}

// move syncs the file that moves api, and calls check around each write of its
// App and its row.
func (m *copyMove) move(t *testing.T, check func(when string)) error {
	t.Helper()
	m.writes = 0
	m.svc.Client = interceptor.NewClient(m.base.(client.WithWatch), interceptor.Funcs{
		Patch: func(ctx context.Context, cl client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			if a, ok := obj.(*appv1alpha1.App); !ok || a.Labels[core.LabelServiceName] != "api" {
				return cl.Patch(ctx, obj, patch, opts...)
			}
			m.writes++
			check(fmt.Sprintf("before App write %d", m.writes))
			if m.writes == m.refuse {
				if m.onRefusal != nil {
					m.onRefusal()
				}
				return errors.New("the API server refused the patch")
			}
			defer check(fmt.Sprintf("after App write %d", m.writes))
			return cl.Patch(ctx, obj, patch, opts...)
		},
	})
	m.st.placing = func() error { check("before a row write"); return nil }
	defer func() { m.svc.Client, m.st.placing = m.base, nil }()
	_, err := m.svc.DeployStack(m.ctx, DeployRequest{OwnerID: "tea-a", Manifest: m.afterFirst})
	return err
}

// A service whose store the sync writes with its move has a protected
// environment's value only while its row is in that environment, and its App
// gets its new place in the release that has the new value. A refused write
// takes the value and the row back, and the next sync finishes the move.
func TestASyncMovesAServiceWithTheValuesInItsStore(t *testing.T) {
	const protected = "permissions: {protection: enabled}\n"
	for name, tc := range map[string]struct{ from, to string }{
		"out of a protected environment": {from: protected},
		"into a protected environment":   {to: protected},
	} {
		t.Run(name, func(t *testing.T) {
			for refused, writes := 0, 0; refused <= writes; refused++ {
				m := newCopyMove(t, tc.from, tc.to)
				released := getTenantApp(t, m.base, "tea-a", "api").Spec.RestartedAt
				check := func(when string) {
					t.Helper()
					row, label, store := m.at(t)
					if tc.from != "" && store == m.from && row != m.from || tc.to != "" && store == m.to && row != m.to {
						t.Errorf("refusing write %d: %s, the store holds the value of %q with the row in %q", refused, when, store, row)
					}
					if again := getTenantApp(t, m.base, "tea-a", "api").Spec.RestartedAt; (label == m.to) != (again != released) {
						t.Errorf("refusing write %d: %s, the App is in %q, released %q and then %q", refused, when, label, released, again)
					}
				}
				m.refuse = refused
				if err := m.move(t, check); (err != nil) != (refused > 0) {
					t.Fatalf("refusing write %d: sync = %v", refused, err)
				}
				if refused == 0 {
					writes = m.writes
				} else if row, label, store := m.at(t); row != m.from || label != m.from || store != m.from {
					t.Errorf("refusing write %d leaves the row in %q, the App in %q and the value of %q, want all in %q", refused, row, label, store, m.from)
				}
				m.refuse = 0
				if err := m.move(t, func(string) {}); err != nil {
					t.Fatalf("refusing write %d: the next sync = %v", refused, err)
				}
				if row, label, store := m.at(t); row != m.to || label != m.to || store != m.to {
					t.Errorf("refusing write %d: the next sync leaves the row in %q, the App in %q and the value of %q, want all in %q", refused, row, label, store, m.to)
				}
			}
		})
	}
}

// A service that was given values of a protected environment which cannot be
// taken back stays judged by it, and one that another call moved meanwhile
// stays where that call put it.
func TestARefusedMoveIsTakenBackOnlyWhole(t *testing.T) {
	for name, tc := range map[string]struct {
		meanwhile func(t *testing.T, m *copyMove)
		want      func(m *copyMove) string
	}{
		"its variables stay": {
			meanwhile: func(_ *testing.T, m *copyMove) { m.kv.down = true },
			want:      func(m *copyMove) string { return m.to },
		},
		"another call moved it": {
			meanwhile: func(t *testing.T, m *copyMove) {
				id := managedAppID(getTenantApp(t, m.base, "tea-a", "api"))
				m.st.placements[id] = [2]string{"", ""}
			},
			want: func(*copyMove) string { return "" },
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := newCopyMove(t, "", "permissions: {protection: enabled}\n")
			if err := m.move(t, func(string) {}); err != nil {
				t.Fatal(err)
			}
			last := m.writes
			m = newCopyMove(t, "", "permissions: {protection: enabled}\n")
			m.refuse, m.onRefusal = last, func() { tc.meanwhile(t, m) }
			if err := m.move(t, func(string) {}); err == nil || strings.Contains(err.Error(), "moved") {
				t.Fatalf("sync = %v, want the refusal", err)
			}
			if row, _, _ := m.at(t); row != tc.want(m) {
				t.Errorf("the row is in %q, want %q", row, tc.want(m))
			}
		})
	}
}
