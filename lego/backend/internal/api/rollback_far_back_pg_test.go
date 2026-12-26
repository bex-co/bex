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
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/653: a rollback runs its target's command, variables and secret
// files however many releases lie between, as Render's does while the target's
// build can be retrieved, and one whose settings are no longer stored is
// refused on every surface and opens no deploy. It used to run the target's
// image with today's settings 20 releases back, and read as live.
func TestPGARollbackFarBackRunsItsTargetsSettingsOrIsRefused(t *testing.T) {
	for _, service := range []struct {
		name, body string
		// image is what release n runs.
		image func(owner, name string, n int) string
	}{
		{"docker", `"repo":"https://github.com/acme/web","branch":"main","serviceDetails":{"plan":"starter","runtime":"docker","envSpecificDetails":{"dockerCommand":"serve-v1"}}`,
			func(owner, name string, n int) string {
				return fmt.Sprintf("zot.bex-registry.svc:5000/%s/%s:gen-%d@sha256:%064d", owner, name, n, n)
			}},
		{"image", `"image":{"ownerId":"%[1]s","imagePath":"docker.io/acme/web:v1"},"serviceDetails":{"plan":"starter","runtime":"image","envSpecificDetails":{"dockerCommand":"serve-v1"}}`,
			func(_, _ string, n int) string { return fmt.Sprintf("docker.io/acme/web@sha256:%064d", n) }},
	} {
		t.Run(service.name, func(t *testing.T) {
			f := newBuildSourcePG(t, func(d *Deps) { d.Secrets = newMemSecretStore() })
			f.srv.Apps.Commits = fixedCommitResolver{commit: store.CommitInfo{Hash: strings.Repeat("c", 40)}}
			f.srv.Deploys.Commits = f.srv.Apps.Commits
			name := "far-back-" + service.name
			body := service.body
			if strings.Contains(body, "%[1]s") {
				body = fmt.Sprintf(body, f.owner)
			}
			var created struct {
				Service struct {
					ID string `json:"id"`
				} `json:"service"`
			}
			f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":%q,"type":"web_service","autoDeploy":"no",%s}`, f.owner, name, body), http.StatusCreated, &created)
			id := created.Service.ID
			var ignored any
			rows := func() []store.Deploy {
				t.Helper()
				out, err := f.st.ListDeploys(f.ctx, id, store.DeployFilter{})
				if err != nil {
					t.Fatal(err)
				}
				return out
			}
			// release saves version n's command, variable and secret file, and
			// takes the deploy that ships them live.
			release := func(n int) store.Deploy {
				t.Helper()
				if n > 1 {
					f.rest(t, http.MethodPatch, "/v1/services/"+id, fmt.Sprintf(`{"serviceDetails":{"envSpecificDetails":{"dockerCommand":"serve-v%d"}}}`, n), http.StatusOK, &ignored)
				}
				f.rest(t, http.MethodPut, "/v1/services/"+id+"/env-vars/QA_M", fmt.Sprintf(`{"value":"v%d"}`, n), http.StatusOK, &ignored)
				f.rest(t, http.MethodPut, "/v1/services/"+id+"/secret-files/settings.json", fmt.Sprintf(`{"content":"v%d"}`, n), http.StatusOK, &ignored)
				f.rest(t, http.MethodPost, "/v1/services/"+id+"/deploys", `{}`, http.StatusCreated, &ignored)
				f.serve(t, id, service.image(f.owner, name, n))
				newest := rows()[0]
				if newest.Status != store.DeployLive {
					t.Fatalf("release %d = %+v, want it live", n, newest)
				}
				return newest
			}
			f.serve(t, id, service.image(f.owner, name, 1))
			const newest = 42
			deploys := map[int]store.Deploy{}
			for n := 1; n <= newest; n++ {
				deploys[n] = release(n)
			}

			// runs is what the release opened last runs, from the record it
			// selects: its command, variable and secret file.
			runs := func() (int64, []string) {
				t.Helper()
				a := f.app(t, id)
				ref := a.ActiveReleaseConfig()
				if ref == nil {
					t.Fatal("the rollback selects no release")
				}
				read := func(name string) map[string][]byte {
					t.Helper()
					s := &corev1.Secret{}
					if err := f.cl.Get(f.ctx, client.ObjectKey{Namespace: a.Namespace, Name: name}, s); err != nil {
						t.Fatal(err)
					}
					return s.Data
				}
				var spec appv1alpha1.ReleaseRecordSpec
				if err := json.Unmarshal(read(appv1alpha1.ReleaseRecordName(a.Name, ref.SourceGeneration))[appv1alpha1.ReleaseRecordSpecKey], &spec); err != nil {
					t.Fatal(err)
				}
				env := read(appv1alpha1.AppReleaseSnapshotName(a.Name, spec.EnvFromSecret, ref.SourceGeneration))
				files := read(appv1alpha1.AppReleaseSnapshotName(a.Name, spec.FilesFromSecrets[0], ref.SourceGeneration))
				return ref.SourceGeneration, []string{ref.Image, spec.StartCommand, string(env["QA_M"]), string(files["settings.json"])}
			}
			surfaces := map[string]func(t *testing.T, target string) (bool, string){
				"REST": func(t *testing.T, target string) (bool, string) {
					got := do(t, f.h, http.MethodPost, "/v1/services/"+id+"/rollback", testToken, fmt.Sprintf(`{"deployId":%q}`, target))
					if got.Code != http.StatusCreated && got.Code != http.StatusConflict {
						t.Fatalf("rollback = %d %s, want 201 or 409", got.Code, got.Body)
					}
					return got.Code == http.StatusCreated, got.Body.String()
				},
				"GraphQL": func(t *testing.T, target string) (bool, string) {
					body, _ := json.Marshal(map[string]string{"query": fmt.Sprintf(`mutation{rollbackService(serviceId:%q,deployId:%q){id}}`, id, target)})
					var out map[string]any
					if err := json.Unmarshal(do(t, f.h, http.MethodPost, "/graphql", testToken, string(body)).Body.Bytes(), &out); err != nil {
						t.Fatal(err)
					}
					messages := graphqlErrorMessages(out)
					return len(messages) == 0, strings.Join(messages, "\n")
				},
				"MCP": func(t *testing.T, target string) (bool, string) {
					res, err := f.session.CallTool(f.ctx, &mcp.CallToolParams{Name: "rollback_deploy", Arguments: map[string]any{"serviceId": id, "deployId": target}})
					if err != nil {
						t.Fatal(err)
					}
					return !res.IsError, mcpText(res)
				},
			}
			// available is the GraphQL settingsAvailable of deploy n.
			available := func(n int) any {
				t.Helper()
				return gql(t, f.h, fmt.Sprintf(`{deploy(serviceId:%q,deployId:%q){settingsAvailable}}`, id, deploys[n].ID))["deploy"].(map[string]any)["settingsAvailable"]
			}

			for on, roll := range surfaces {
				for _, back := range []int{25, 40} {
					n := newest - back
					if got := available(n); got != true {
						t.Errorf("deploy %d, %d releases back: settingsAvailable = %v, want true", n, back, got)
					}
					if accepted, answer := roll(t, deploys[n].ID); !accepted {
						t.Fatalf("%s: the rollback %d releases back is refused: %s", on, back, answer)
					}
					version := fmt.Sprintf("v%d", n)
					image := service.image(f.owner, name, n)
					generation, got := runs()
					if want := []string{image, "serve-" + version, version, version}; generation != deploys[n].Generation || !slices.Equal(got, want) {
						t.Errorf("%s: the rollback %d releases back runs release %d's %v, want release %d's %v", on, back, generation, got, deploys[n].Generation, want)
					}
					f.serve(t, id, image)
				}
			}

			// The operator lets release 5's settings go.
			a := f.app(t, id)
			if err := f.cl.Delete(f.ctx, &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: a.Namespace, Name: appv1alpha1.ReleaseRecordName(a.Name, deploys[5].Generation)}}); err != nil {
				t.Fatal(err)
			}
			if got := available(5); got != false {
				t.Errorf("settingsAvailable = %v for a deploy whose settings are gone, want false", got)
			}
			before, generation := rows(), f.app(t, id).Generation
			for on, roll := range surfaces {
				accepted, answer := roll(t, deploys[5].ID)
				if accepted || !strings.Contains(answer, "no longer stored, so a rollback cannot bring them back") {
					t.Errorf("%s: a rollback to settings that are gone: accepted %v, %q; want it refused by name", on, accepted, answer)
				}
			}
			if after := rows(); len(after) != len(before) || after[0].ID != before[0].ID || f.app(t, id).Generation != generation {
				t.Errorf("the refused rollbacks left %d deploys at generation %d, want %d at %d", len(after), f.app(t, id).Generation, len(before), generation)
			}
		})
	}
}
