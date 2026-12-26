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
	"fmt"
	"net/http"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/642: after a rollback, a setting saved in the dashboard keeps the
// code the rollback brought back. A native service's start command reruns the
// live build, and a setting that has to build builds the live deploy's commit,
// which the deploy names on every surface. Before, both built the commit the
// rollback undid, and the deploy named the other.
func TestPGASettingSavedAfterARollbackKeepsItsCommit(t *testing.T) {
	f := newBuildSourcePG(t)
	older := store.CommitInfo{Hash: strings.Repeat("c", 40), Message: "older"}
	newest := store.CommitInfo{Hash: strings.Repeat("0", 40), Message: "newest"}

	for _, service := range []struct{ name, body string }{
		{"native", `"type":"web_service","serviceDetails":{"plan":"free","runtime":"node","envSpecificDetails":{"buildCommand":"npm install","startCommand":"node app.js"}}`},
		{"static", `"type":"static_site","serviceDetails":{"buildCommand":"npm run build","publishPath":"dist"}`},
	} {
		t.Run(service.name, func(t *testing.T) {
			name := "rolled-back-" + service.name
			image := func(n int) string {
				return fmt.Sprintf("zot.bex-registry.svc:5000/%s/%s:gen-%d@sha256:%s", f.owner, name, n, strings.Repeat(fmt.Sprint(n), 64))
			}
			deployAt := func(commit store.CommitInfo) {
				f.srv.Apps.Commits = fixedCommitResolver{commit: commit}
				f.srv.Deploys.Commits = fixedCommitResolver{commit: commit}
			}
			var id string
			// live takes the newest deploy live on image and answers it. A
			// static site's operator records where the release published.
			live := func(image string) store.Deploy {
				t.Helper()
				a := f.app(t, id)
				if service.name == "static" {
					rec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: appv1alpha1.StaticPublicationRecordName(a.Name, a.Generation), Namespace: a.Namespace,
						OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: a.Name, UID: a.UID, Controller: new(true)}}},
						Data: map[string][]byte{appv1alpha1.StaticPublicationPrefixKey: fmt.Appendf(nil, "%s/%s/rev-%d/", f.owner, a.Name, a.Generation)}}
					if err := f.cl.Create(f.ctx, rec); err != nil {
						t.Fatal(err)
					}
				}
				f.serve(t, id, image)
				rows, err := f.st.ListDeploys(f.ctx, id, store.DeployFilter{})
				if err != nil || len(rows) == 0 || rows[0].Status != store.DeployLive {
					t.Fatalf("deploys = %+v, %v; want the newest live", rows, err)
				}
				return rows[0]
			}
			// expect checks the release the newest deploy opened: the image it
			// reruns ("" when it builds) and the commit it checks out.
			expect := func(what, reruns, builds string) {
				t.Helper()
				a := f.app(t, id)
				selected := ""
				if ref := a.ActiveReleaseConfig(); ref != nil {
					selected = ref.Image
				}
				if selected != reruns || (reruns == "" && a.Spec.BuildCommit != builds) {
					t.Errorf("%s: the release selects %q and checks out %q, want %q and %q", what, selected, a.Spec.BuildCommit, reruns, builds)
				}
			}
			save := func(field, value string) {
				t.Helper()
				gql(t, f.h, fmt.Sprintf(`mutation { %s(id:%q, command:%q) { id } }`, field, id, value))
			}
			var answer map[string]any
			rollback := func(to store.Deploy) store.Deploy {
				t.Helper()
				f.rest(t, http.MethodPost, "/v1/services/"+id+"/rollback", fmt.Sprintf(`{"deployId":%q}`, to.ID), http.StatusCreated, &answer)
				return live(to.ResolvedImage)
			}

			deployAt(older)
			var created struct {
				Service struct {
					ID string `json:"id"`
				} `json:"service"`
			}
			f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"repo":"https://github.com/acme/web","branch":"main","autoDeploy":"no",%s}`,
				f.owner, name, service.body), http.StatusCreated, &created)
			id = created.Service.ID
			first := live(image(1))
			deployAt(newest)
			f.rest(t, http.MethodPost, "/v1/services/"+id+"/deploys", `{}`, http.StatusCreated, &answer)
			undone := live(image(2))

			ran := map[string]string{first.ID: older.Hash, undone.ID: newest.Hash, rollback(first).ID: older.Hash}
			if service.name == "native" {
				gql(t, f.h, fmt.Sprintf(`mutation { setMaxShutdownDelay(id:%q, seconds:60) { id } }`, id))
				expect("a shutdown delay", "", newest.Hash) // it builds nothing, so the pin is not read
				ran[live(image(1)).ID] = older.Hash
				save("setStartCommand", "node ./app.js")
				expect("a start command", image(1), "")
				ran[live(image(1)).ID] = older.Hash
				save("setStartCommand", "node ./app.js --again")
				expect("a second start command", image(1), "")
				ran[live(image(1)).ID] = older.Hash
			}
			save("setBuildCommand", "npm ci")
			expect("a build command", "", older.Hash)
			ran[live(image(3)).ID] = older.Hash
			// The rollback stands until a standard deploy, which builds the
			// branch again.
			save("setBuildCommand", "npm ci --omit=dev")
			expect("a second build command", "", older.Hash)
			ran[live(image(4)).ID] = older.Hash
			f.rest(t, http.MethodPost, "/v1/services/"+id+"/deploys", `{}`, http.StatusCreated, &answer)
			expect("a standard deploy", "", newest.Hash)
			ran[live(image(5)).ID] = newest.Hash
			save("setBuildCommand", "npm install")
			expect("a build command after it", "", newest.Hash)
			ran[live(image(6)).ID] = newest.Hash

			for on, byID := range f.shippedDeploys(t, id) {
				if len(byID) != len(ran) {
					t.Errorf("%s lists %d deploys, want %d", on, len(byID), len(ran))
				}
				for deploy, commit := range ran {
					if got := byID[deploy].Commit; got != commit {
						t.Errorf("%s says %s runs %q, want %q", on, deploy, got, commit)
					}
				}
			}
		})
	}
}
