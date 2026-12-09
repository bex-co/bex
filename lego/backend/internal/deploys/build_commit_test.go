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

package deploys

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w2/m862: Render's Build a specific commit builds a chosen commit of a git
// Build Source once and deploys it to the linked services the dialog picks.

const olderCommit = "5cbf2d39423f0a1b2c3d4e5f60718293a4b5c6d7"

func carrierSpec(t *testing.T, svc *Service, id string) appv1alpha1.App {
	t.Helper()
	var a appv1alpha1.App
	if err := svc.Client.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: id}, &a); err != nil {
		t.Fatal(err)
	}
	return a
}

func TestTriggerBuildBuildsTheChosenCommitForTheChosenServices(t *testing.T) {
	svc, ds, bdsID, autoID, manualID, _, _ := buildSourceScopeFixture(t)
	resolver := &fakeResolver{commit: store.CommitInfo{Hash: olderCommit, Message: "fix: an older commit"}, ok: true}
	svc.Commits = resolver
	autoBuildBefore := carrierSpec(t, svc, bdsID).Spec.AutoDeploy

	ids := []string{manualID}
	res, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{
		CommitID: " 5cbf2d3 ",
		Deploy:   &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &ids},
	})
	if err != nil {
		t.Fatalf("TriggerBuild: %v", err)
	}
	if resolver.gotRef != "5cbf2d3" {
		t.Errorf("resolved ref = %q, want the trimmed commit the caller chose", resolver.gotRef)
	}
	carrier := carrierSpec(t, svc, bdsID)
	if carrier.Spec.BuildCommit != olderCommit {
		t.Errorf("carrier spec.buildCommit = %q, want the chosen commit's full SHA %s", carrier.Spec.BuildCommit, olderCommit)
	}
	if carrier.Spec.AutoDeploy != autoBuildBefore {
		t.Errorf("a commit build changed the source's auto-build to %v", carrier.Spec.AutoDeploy)
	}
	if res.BuildRun == nil || res.BuildRun.CommitID != olderCommit {
		t.Fatalf("build run = %+v, want commit %s", res.BuildRun, olderCommit)
	}
	if !strings.HasSuffix(res.BuildRun.CommitURL, "/commit/"+olderCommit) {
		t.Errorf("build commit URL = %q", res.BuildRun.CommitURL)
	}
	if len(res.Deploys) != 1 || res.Deploys[0].ServiceID != manualID {
		t.Fatalf("deploys = %+v, want only %s", res.Deploys, manualID)
	}
	planned, err := ds.GetDeploy(context.Background(), manualID, res.Deploys[0].DeployID)
	if err != nil || planned.Commit != olderCommit || planned.CommitMessage != "fix: an older commit" {
		t.Fatalf("planned deploy = %+v, %v; want it to carry %s", planned, err, olderCommit)
	}
	if n := len(ds.byApp[autoID]); n != 0 {
		t.Errorf("the service the dialog left out got %d deploys, want 0", n)
	}

	// The next build without a commit builds the branch head again.
	resolver.commit = store.CommitInfo{Hash: "ffffffffffffffffffffffffffffffffffffffff"}
	if _, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{Deploy: &BuildDeployScope{ServiceScope: BuildDeployScopeNone}}); err != nil {
		t.Fatal(err)
	}
	if resolver.gotRef != appv1alpha1.DefaultBranch && resolver.gotRef != carrier.Spec.Branch {
		t.Errorf("a build without a commit resolved %q, want the branch", resolver.gotRef)
	}
}

func TestTriggerBuildRefusesAnUnknownCommitBeforeAnyWrite(t *testing.T) {
	svc, ds, bdsID, _, manualID, _, _ := buildSourceScopeFixture(t)
	svc.Commits = &fakeResolver{err: store.ErrCommitNotFound}

	ids := []string{manualID}
	_, err := svc.TriggerBuild(context.Background(), bdsID, BuildRequest{
		CommitID: "deadbee",
		Deploy:   &BuildDeployScope{ServiceScope: BuildDeployScopeCustom, ServiceIDs: &ids},
	})
	var coded *core.CodedError
	if !errors.Is(err, core.ErrNotFound) || !errors.As(err, &coded) || coded.Code != commitNotFoundCode {
		t.Fatalf("TriggerBuild = %v, want a coded 404 %s", err, commitNotFoundCode)
	}
	if want := `commit "deadbee" was not found in the build source's repository`; err.Error() != want {
		t.Errorf("refusal = %q, want %q", err, want)
	}
	if n := len(ds.byApp[bdsID]) + len(ds.byApp[manualID]); n != 0 {
		t.Errorf("a refused commit build wrote %d deploy rows", n)
	}
	if got := carrierSpec(t, svc, bdsID).Spec.BuildCommit; got != "" {
		t.Errorf("a refused commit build wrote spec.buildCommit %q", got)
	}
}

func TestTriggerBuildRefusesACommitItCannotBuild(t *testing.T) {
	ds := newFakeStore()
	ds.mintIDs = true
	svc, _ := newService(ds, sampleBuildSource("bds-git", "https://github.com/acme/web"), sampleBuildSource("bds-img", ""))
	svc.Commits = &fakeResolver{commit: store.CommitInfo{Hash: olderCommit}, ok: true}
	ctx := context.Background()

	_, err := svc.TriggerBuild(ctx, "bds-img", BuildRequest{CommitID: "5cbf2d3"})
	if !errors.Is(err, core.ErrBadRequest) || !strings.Contains(err.Error(), "image-backed") {
		t.Errorf("commit build of an image source = %v, want its image-backed refusal", err)
	}
	if _, err := svc.TriggerBuild(ctx, "bds-git", BuildRequest{CommitID: "--upload-pack=touch /tmp/x"}); !errors.Is(err, core.ErrBadRequest) {
		t.Errorf("commit build of an option-shaped ref = %v, want ErrBadRequest", err)
	}
	if n := len(ds.byApp["bds-git"]) + len(ds.byApp["bds-img"]); n != 0 {
		t.Errorf("refused commit builds wrote %d deploy rows", n)
	}
}

// GraphQL takes the commit as Render's dashboard sends it; REST keeps
// Render's clearCache / deploy body, which has no commit: a REST build builds
// the branch head.
func TestTriggerBuildCommitOnGraphQLNotREST(t *testing.T) {
	svc, _, bdsID, _, manualID, _, _ := buildSourceScopeFixture(t)
	resolver := &fakeResolver{commit: store.CommitInfo{Hash: olderCommit}, ok: true}
	svc.Commits = resolver
	schema, err := graphql.NewSchema(graphql.SchemaConfig{
		Query:    graphql.NewObject(graphql.ObjectConfig{Name: "Query", Fields: svc.GraphQLQuery()}),
		Mutation: graphql.NewObject(graphql.ObjectConfig{Name: "Mutation", Fields: svc.GraphQLMutation()}),
	})
	if err != nil {
		t.Fatal(err)
	}
	gql := graphql.Do(graphql.Params{
		Schema:  schema,
		Context: context.Background(),
		RequestString: `mutation { triggerBuild(buildSourceId: "` + bdsID + `", commitId: "5cbf2d3", deploy: { serviceScope: "custom", serviceIds: ["` + manualID + `"] }) {
			buildRun { commitId } deploys { serviceId deployId }
		} }`,
	})
	if len(gql.Errors) > 0 {
		t.Fatalf("GraphQL triggerBuild errors = %v", gql.Errors)
	}
	raw, _ := json.Marshal(gql.Data)
	if resolver.gotRef != "5cbf2d3" || !strings.Contains(string(raw), `"commitId":"`+olderCommit+`"`) || !strings.Contains(string(raw), manualID) {
		t.Fatalf("GraphQL triggerBuild = %s (resolved %q), want commit %s deployed to %s", raw, resolver.gotRef, olderCommit, manualID)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/v1/build-sources/"+bdsID+"/builds",
		strings.NewReader(`{"clearCache":"do_not_clear","deploy":{"serviceScope":"none"},"commitId":"5cbf2d3"}`)))
	if rec.Code != http.StatusCreated {
		t.Fatalf("REST trigger = %d %s", rec.Code, rec.Body.String())
	}
	if resolver.gotRef == "5cbf2d3" {
		t.Errorf("REST built the commitId its body may not carry; want the branch head")
	}
}
