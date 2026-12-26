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

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w34-routine/648: servingImage names the image a service runs, on every
// surface, and a Blueprint's plan the one its sync replaces: the live deploy's,
// never that of a deploy that is still rolling out, was canceled or failed.
// Before, both named the image the newest deploy selected, however it ended.
func TestPGServingImageNamesWhatRuns(t *testing.T) {
	f := newBuildSourcePG(t)
	const saved, repository = "docker.io/library/nginx:1.27", "docker.io/library/nginx"
	digest := func(n int) string { return repository + "@sha256:" + strings.Repeat(fmt.Sprint(n), 64) }
	tag := func(n int) string { return fmt.Sprintf("%s:1.2%d", repository, n) }

	var created struct {
		Service struct {
			ID string `json:"id"`
		} `json:"service"`
	}
	f.rest(t, http.MethodPost, "/v1/services", fmt.Sprintf(`{"ownerId":%q,"name":"web","type":"web_service","image":{"ownerId":%q,"imagePath":%q},"serviceDetails":{"plan":"free","runtime":"image"}}`,
		f.owner, f.owner, saved), http.StatusCreated, &created)
	s := &saveTable{groupDeployPG: groupDeployPG{f, created.Service.ID}}
	// serves is the operator taking d live on image, which it resolved from
	// source, and answering whether the saved image is another one.
	serves := func(t *testing.T, d store.Deploy, image, source string) store.Deploy {
		t.Helper()
		a := s.app(t, s.id)
		a.Status.VerifiedImage = &appv1alpha1.VerifiedImageStatus{Image: image, Source: source}
		a.Status.UndeployedChanges = !store.SameImageRef(source, a.Spec.Image)
		if err := f.cl.Update(f.ctx, a); err != nil {
			t.Fatal(err)
		}
		s.live(t, d, image)
		return s.deploy(t, d.ID)
	}
	newest := func(t *testing.T) store.Deploy { return s.deploys(t)[0] }
	deploy := func(t *testing.T, image string) {
		t.Helper()
		args := map[string]any{"serviceId": s.id}
		if image != "" {
			args["imageUrl"] = image
		}
		callTool[any](t, f.session, "trigger_deploy", args)
	}
	rollback := func(t *testing.T, to store.Deploy) {
		t.Helper()
		callTool[any](t, f.session, "rollback_deploy", map[string]any{"serviceId": s.id, "deployId": to.ID})
	}

	// reads checks the image each surface says runs.
	reads := func(t *testing.T, when, runs string) {
		t.Helper()
		type read struct {
			ServingImage string `json:"servingImage"`
		}
		var one read
		var page []struct {
			Service read `json:"service"`
		}
		f.rest(t, http.MethodGet, "/v1/services/"+s.id, "", http.StatusOK, &one)
		f.rest(t, http.MethodGet, "/v1/services?ownerId="+f.owner, "", http.StatusOK, &page)
		service, _ := gql(t, f.h, fmt.Sprintf(`{ service(id:%q) { servingImage } }`, s.id))["service"].(map[string]any)["servingImage"].(string)
		server, _ := gql(t, f.h, fmt.Sprintf(`{ server(id:%q) { servingImage } }`, s.id))["server"].(map[string]any)["servingImage"].(string)
		for on, got := range map[string]string{
			"REST": one.ServingImage, "the REST list": page[0].Service.ServingImage, "GraphQL service": service, "GraphQL server": server,
			"MCP": callTool[read](t, f.session, "get_service", map[string]any{"serviceId": s.id}).ServingImage,
		} {
			if got != runs {
				t.Errorf("%s: %s says that it runs %q, want %q", when, on, got, runs)
			}
		}
	}
	// names checks that too, and the image the plan of a changed shutdown
	// delay says its sync replaces.
	names := func(t *testing.T, when, runs, replaces string, rolling bool) {
		t.Helper()
		reads(t, when, runs)
		body, _ := json.Marshal(map[string]string{"ownerId": f.owner, "bexYaml": "services:\n- type: web\n  name: web\n  plan: free\n  runtime: image\n  image: {url: " + saved + "}\n  maxShutdownDelaySeconds: 77\n"})
		var checked struct {
			Plan apps.BlueprintPlan `json:"plan"`
		}
		f.rest(t, http.MethodPost, "/v1/blueprints/validate", string(body), http.StatusOK, &checked)
		action := checked.Plan.Actions[0]
		message, from := "", ""
		switch {
		case replaces != "" && rolling:
			message = fmt.Sprintf("replaces the image %s, which is still rolling out, with the declared %s", replaces, saved)
		case replaces != "":
			message = fmt.Sprintf("replaces the running image %s with the declared %s", replaces, saved)
		}
		if i := slices.IndexFunc(action.ChangedFields, func(c apps.BlueprintFieldChange) bool { return c.Path == "image" }); i >= 0 {
			from = action.ChangedFields[i].From
		}
		if action.Operation != apps.BlueprintPlanUpdate || action.Message != message || from != replaces {
			t.Errorf("%s: the plan is %q, from image %q; want %q, from %q", when, action.Message, from, message, replaces)
		}
	}

	serves(t, newest(t), digest(7), saved)
	deploy(t, tag(5))
	older := serves(t, newest(t), digest(5), tag(5))

	befores := []struct {
		name, runs string
		start      func(t *testing.T)
	}{
		{"the saved image", "", func(t *testing.T) {}},
		{"a Restart of the saved image", "", func(t *testing.T) {
			callTool[any](t, f.session, "restart_service", map[string]any{"serviceId": s.id})
			serves(t, newest(t), digest(7), saved)
		}},
		{"an image deploy", tag(8), func(t *testing.T) {
			deploy(t, tag(8))
			serves(t, newest(t), digest(8), tag(8))
		}},
		{"a setting saved after an image deploy", digest(8), func(t *testing.T) {
			deploy(t, tag(8))
			serves(t, newest(t), digest(8), tag(8))
			seconds := 31
			if delay := s.app(t, s.id).Spec.MaxShutdownDelaySeconds; delay != nil && *delay == 31 {
				seconds = 32
			}
			gql(t, f.h, fmt.Sprintf(`mutation { setMaxShutdownDelay(id:%q, seconds:%d) { id } }`, s.id, seconds))
			serves(t, newest(t), digest(8), tag(8))
		}},
		{"a rollback", digest(5), func(t *testing.T) {
			rollback(t, older)
			serves(t, newest(t), digest(5), tag(5))
		}},
	}
	aheads := []struct {
		name, runs, image, source string
		start                     func(t *testing.T)
	}{
		{"an image deploy", tag(9), digest(9), tag(9), func(t *testing.T) { deploy(t, tag(9)) }},
		{"a rollback", digest(5), digest(5), tag(5), func(t *testing.T) { rollback(t, older) }},
		{"a standard deploy", "", digest(7), saved, func(t *testing.T) { deploy(t, "") }},
	}
	for _, before := range befores {
		for _, ahead := range aheads {
			if before.name == ahead.name {
				continue // it would start what runs
			}
			for _, end := range []string{store.DeployLive, store.DeployCanceled, store.DeployUpdateFailed} {
				t.Run(fmt.Sprintf("%s over %s, %s", ahead.name, before.name, end), func(t *testing.T) {
					deploy(t, "")
					serves(t, newest(t), digest(7), saved)
					before.start(t)
					names(t, "before it", before.runs, before.runs, false)

					ahead.start(t)
					names(t, "when it is requested", before.runs, ahead.runs, true)
					d := s.start(t)
					names(t, "while it rolls out", before.runs, ahead.runs, true)
					runs := before.runs
					switch end {
					case store.DeployLive:
						serves(t, d, ahead.image, ahead.source)
						runs = ahead.runs
					case store.DeployCanceled:
						callTool[any](t, f.session, "cancel_deploy", map[string]any{"serviceId": s.id, "deployId": d.ID})
						names(t, "once the cancel answered", before.runs, before.runs, false)
						s.settleCanceled(t)
					default:
						s.reportRelease(t, appv1alpha1.PhaseFailed, d.Generation, "False")
					}
					if got := s.deploy(t, d.ID); got.Status != end {
						t.Fatalf("the deploy is %s (%s), want it %s", got.Status, got.CancelReason, end)
					}
					names(t, "once it ended", runs, runs, false)
				})
			}
		}
	}

	// A rollback to an earlier pull of the saved tag runs the saved image, so no
	// surface names another, but the sync pulls the tag again (w34-routine/651).
	deploy(t, "")
	pulled := serves(t, newest(t), digest(7), saved)
	deploy(t, "")
	serves(t, newest(t), digest(6), saved)
	names(t, "after the tag was pulled again", "", "", false)
	rollback(t, pulled)
	names(t, "when a rollback to its earlier pull is requested", "", digest(7), true)
	serves(t, s.start(t), digest(7), saved)
	names(t, "once that rollback is live", "", digest(7), false)
	callTool[any](t, f.session, "restart_service", map[string]any{"serviceId": s.id})
	names(t, "while a Restart of it rolls out", "", digest(7), true)
	serves(t, s.start(t), digest(7), saved)
	names(t, "after a Restart of it", "", digest(7), false)
	deploy(t, "")
	names(t, "behind a deploy that ends it", "", "", false)
	serves(t, s.start(t), digest(6), saved)
	names(t, "after that deploy", "", "", false)

	// So does the answer of a write, here over a canceled image deploy.
	deploy(t, tag(8))
	serves(t, newest(t), digest(8), tag(8))
	deploy(t, tag(9))
	callTool[any](t, f.session, "cancel_deploy", map[string]any{"serviceId": s.id, "deployId": s.start(t).ID})
	if got := gql(t, f.h, fmt.Sprintf(`mutation { setDisplayName(id:%q, displayName:"Web") { servingImage } }`, s.id))["setDisplayName"].(map[string]any)["servingImage"]; got != tag(8) {
		t.Errorf("a mutation answers that it runs %q, want %q", got, tag(8))
	}

	// An image saved for the next deploy is not the one that runs either.
	deploy(t, "")
	serves(t, newest(t), digest(7), saved)
	var answer any
	f.rest(t, http.MethodPatch, "/v1/services/"+s.id, fmt.Sprintf(`{"image":{"ownerId":%q,"imagePath":%q}}`, f.owner, tag(8)), http.StatusOK, &answer)
	reads(t, "over an image saved since", saved)
}
