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

package postgres

import (
	"context"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w22/072: a connection Secret's uri names the database's private host bare,
// as Render's `dpg-<id>-a`, which resolves only inside the workspace's
// namespace. bex-api dials from outside it, so that one host is qualified with
// the database's namespace; every other host is dialed as written.
func TestDialURIQualifiesOnlyTheDatabasesBarePrivateHost(t *testing.T) {
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-q", Namespace: "tea-q"}}
	for _, tc := range []struct{ uri, want string }{
		{"postgresql://u:p%40ss@dpg-q-a:5432/d", "postgresql://u:p%40ss@dpg-q-a.tea-q.svc:5432/d"},
		{"postgresql://u:p@dpg-q-a/d?sslmode=require", "postgresql://u:p@dpg-q-a.tea-q.svc/d?sslmode=require"},
		{"postgresql://u:p@dpg-q-rw.tea-q:5432/d", "postgresql://u:p@dpg-q-rw.tea-q:5432/d"},
		{"postgresql://u:p@dpg-other-a:5432/d", "postgresql://u:p@dpg-other-a:5432/d"},
		{"postgres://resolved/uri", "postgres://resolved/uri"},
		{"::not a uri", "::not a uri"},
	} {
		if got := dialURI(db, tc.uri); got != tc.want {
			t.Errorf("dialURI(%q) = %q, want %q", tc.uri, got, tc.want)
		}
	}
}

// The console, query_render_postgres and the insights dial through dialURI.
func TestQueryDialsTheBarePrivateHostInItsNamespace(t *testing.T) {
	svc, _ := newService()
	seedDatabaseAt(t, svc, "dpg-bare", "postgresql://owner:pw@dpg-bare-a:5432/app")
	var dialed []string
	svc.queryExecutor = func(_ context.Context, uri, _ string, _ queryLimits, _ bool) (QueryResult, error) {
		dialed = append(dialed, uri)
		return QueryResult{}, nil
	}
	svc.Authz = &queryAuthzChecker{allow: true}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "user-1", Method: "session"})
	if _, err := svc.ExecuteQuery(ctx, "dpg-bare", "SELECT 1", false); err != nil {
		t.Fatal(err)
	}
	var db appv1alpha1.Database
	if err := svc.Client.Get(ctx, client.ObjectKey{Namespace: "default", Name: "dpg-bare"}, &db); err != nil {
		t.Fatal(err)
	}
	uri, err := svc.databaseURI(ctx, &db)
	if err != nil {
		t.Fatal(err)
	}
	dialed = append(dialed, uri)
	for _, got := range dialed {
		if got != "postgresql://owner:pw@dpg-bare-a.default.svc:5432/app" {
			t.Fatalf("bex-api dialed %q, want the bare host qualified with the database's namespace", got)
		}
	}
}
