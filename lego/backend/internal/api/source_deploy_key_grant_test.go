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
	"slices"
	"strings"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/deploys"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// TestSetImageAndSetRepoDeployRequireDeploysRun pins w34-routine/079:
// GraphQL Mutation.setImage(deploy: true) and Mutation.setRepo(deploy: true)
// must require core.KeyDeploysRun (deploys.run) BEFORE mutating the service
// source or starting a manual deploy, while deploy: false / omitted continue to
// work with services:read_write alone, and deploys.Service.TriggerManual /
// Trigger enforce core.KeyDeploysRun as defense-in-depth.
func TestSetImageAndSetRepoDeployRequireDeploysRun(t *testing.T) {
	h := newEnvDeployGrantHarness(t)

	svcOnly := keyOf("key-svc-only-079")
	h.grants.set(svcOnly.Subject, grantOf("services:read_write"))
	svcAndDeploy := keyOf("key-svc-deploy-079")
	h.grants.set(svcAndDeploy.Subject, grantOf("services:read_write", "deploys_run:run"))
	allKey := keyOf("key-all-079")
	h.grants.set(allKey.Subject, core.AllKeyGrant())
	human := core.Identity{Subject: "human-079", Method: core.MethodSession}

	wantDeploy := []string{"deploys.run"}

	assertDeniedDeploysRun := func(t *testing.T, label string, out map[string]any) {
		t.Helper()
		if got := graphqlCode(out); got != core.KeyPermissionDeniedCode {
			t.Fatalf("%s code = %q, want %q (out=%v)", label, got, core.KeyPermissionDeniedCode, out)
		}
		if got := graphqlRequiredGrants(out); !slices.Equal(got, wantDeploy) {
			t.Fatalf("%s required = %v, want %v (out=%v)", label, got, wantDeploy, out)
		}
		if msg := graphqlMessage(out); !strings.Contains(msg, "Trigger and cancel deploys") {
			t.Fatalf("%s message = %q, want 'Trigger and cancel deploys'", label, msg)
		}
	}

	t.Run("services:read_write only succeeds on setImage and setRepo without deploy", func(t *testing.T) {
		beforeImgDeploys := h.deployCount(h.imgSrvID)
		for _, tc := range []struct {
			name  string
			image string
			args  string
		}{
			{"setImage deploy:false", "docker.io/traefik/whoami:v1.11", `, deploy: false`},
			{"setImage deploy omitted", "docker.io/traefik/whoami:v1.12", ``},
		} {
			q := `mutation { setImage(id: "` + h.imgSrvID + `", image: "` + tc.image + `"` + tc.args + `) { id imagePath latestDeployId } }`
			out := graphqlDo(t, h.srv, svcOnly, q)
			if out["errors"] != nil {
				t.Fatalf("%s unexpected errors: %v", tc.name, out)
			}
			if got := h.app(t, h.imgSrvID).Spec.Image; got != tc.image {
				t.Fatalf("%s spec.image = %q, want %q", tc.name, got, tc.image)
			}
		}
		if got := h.deployCount(h.imgSrvID); got != beforeImgDeploys {
			t.Fatalf("setImage without deploy created deploys: %d -> %d", beforeImgDeploys, got)
		}

		beforeRepoDeploys := h.deployCount(h.repoSrvID)
		for _, tc := range []struct {
			name string
			repo string
			args string
		}{
			{"setRepo deploy:false", "https://github.com/acme/web-v2", `, deploy: false`},
			{"setRepo deploy omitted", "https://github.com/acme/web-v3", ``},
		} {
			q := `mutation { setRepo(id: "` + h.repoSrvID + `", repo: "` + tc.repo + `"` + tc.args + `) { id repo latestDeployId } }`
			out := graphqlDo(t, h.srv, svcOnly, q)
			if out["errors"] != nil {
				t.Fatalf("%s unexpected errors: %v", tc.name, out)
			}
			if got := h.app(t, h.repoSrvID).Spec.Repo; got != tc.repo {
				t.Fatalf("%s spec.repo = %q, want %q", tc.name, got, tc.repo)
			}
		}
		if got := h.deployCount(h.repoSrvID); got != beforeRepoDeploys {
			t.Fatalf("setRepo without deploy created deploys: %d -> %d", beforeRepoDeploys, got)
		}
	})

	t.Run("services:read_write only refused on setImage(deploy:true) without mutating or deploying", func(t *testing.T) {
		origImage := h.app(t, h.imgSrvID).Spec.Image
		beforeDeploys := h.deployCount(h.imgSrvID)

		for _, tc := range []struct {
			name  string
			image string
		}{
			{"no-op same image (079 live repro)", origImage},
			{"new image", "docker.io/traefik/whoami:v1.99"},
		} {
			q := `mutation { setImage(id: "` + h.imgSrvID + `", image: "` + tc.image + `", deploy: true) { id latestDeployId } }`
			out := graphqlDo(t, h.srv, svcOnly, q)
			assertDeniedDeploysRun(t, tc.name, out)
			if got := h.app(t, h.imgSrvID).Spec.Image; got != origImage {
				t.Fatalf("%s mutated spec.image to %q despite refusal", tc.name, got)
			}
			if got := h.deployCount(h.imgSrvID); got != beforeDeploys {
				t.Fatalf("%s created deploy (%d -> %d) despite refusal", tc.name, beforeDeploys, got)
			}
		}
	})

	t.Run("services:read_write only refused on setRepo(deploy:true) without mutating or deploying", func(t *testing.T) {
		origRepo := h.app(t, h.repoSrvID).Spec.Repo
		origBuildCmd := h.app(t, h.repoSrvID).Spec.BuildCommand
		beforeDeploys := h.deployCount(h.repoSrvID)

		for _, tc := range []struct {
			name  string
			query string
		}{
			{
				name:  "SetSourceAndRegistryCredential path",
				query: `mutation { setRepo(id: "` + h.repoSrvID + `", repo: "https://github.com/acme/evil", deploy: true) { id latestDeployId } }`,
			},
			{
				name:  "ApplyServicePatch path",
				query: `mutation { setRepo(id: "` + h.repoSrvID + `", repo: "https://github.com/acme/evil", buildCommand: "echo pwn", deploy: true) { id latestDeployId } }`,
			},
		} {
			out := graphqlDo(t, h.srv, svcOnly, tc.query)
			assertDeniedDeploysRun(t, tc.name, out)
			got := h.app(t, h.repoSrvID)
			if got.Spec.Repo != origRepo || got.Spec.BuildCommand != origBuildCmd {
				t.Fatalf("%s mutated app spec (%q, %q) despite refusal", tc.name, got.Spec.Repo, got.Spec.BuildCommand)
			}
			if n := h.deployCount(h.repoSrvID); n != beforeDeploys {
				t.Fatalf("%s created deploy (%d -> %d) despite refusal", tc.name, beforeDeploys, n)
			}
		}
	})

	t.Run("services:read_write + deploys_run:run succeeds on setImage(deploy:true) and setRepo(deploy:true)", func(t *testing.T) {
		beforeImg := h.deployCount(h.imgSrvID)
		const nextImg = "docker.io/traefik/whoami:v1.13"
		out := graphqlDo(t, h.srv, svcAndDeploy, `mutation { setImage(id: "`+h.imgSrvID+`", image: "`+nextImg+`", deploy: true) { id imagePath latestDeployId } }`)
		if out["errors"] != nil {
			t.Fatalf("setImage(deploy:true) with deploys_run failed: %v", out)
		}
		data := out["data"].(map[string]any)["setImage"].(map[string]any)
		depID, _ := data["latestDeployId"].(string)
		if depID == "" {
			t.Fatalf("setImage(deploy:true) latestDeployId empty: %v", data)
		}
		if got := h.app(t, h.imgSrvID).Spec.Image; got != nextImg {
			t.Fatalf("spec.image = %q, want %q", got, nextImg)
		}
		if got := h.deployCount(h.imgSrvID); got != beforeImg+1 {
			t.Fatalf("img deploys = %d, want %d", got, beforeImg+1)
		}
		h.deployStore.mu.Lock()
		gotTrigger := h.deployStore.byApp[h.imgSrvID][0].Trigger
		h.deployStore.mu.Unlock()
		if gotTrigger != store.TriggerManual {
			t.Fatalf("setImage deploy trigger = %q, want %q", gotTrigger, store.TriggerManual)
		}

		beforeRepo := h.deployCount(h.repoSrvID)
		const nextRepo = "https://github.com/acme/web-v4"
		out = graphqlDo(t, h.srv, svcAndDeploy, `mutation { setRepo(id: "`+h.repoSrvID+`", repo: "`+nextRepo+`", deploy: true) { id repo latestDeployId } }`)
		if out["errors"] != nil {
			t.Fatalf("setRepo(deploy:true) with deploys_run failed: %v", out)
		}
		data = out["data"].(map[string]any)["setRepo"].(map[string]any)
		depID, _ = data["latestDeployId"].(string)
		if depID == "" {
			t.Fatalf("setRepo(deploy:true) latestDeployId empty: %v", data)
		}
		if got := h.app(t, h.repoSrvID).Spec.Repo; got != nextRepo {
			t.Fatalf("spec.repo = %q, want %q", got, nextRepo)
		}
		if got := h.deployCount(h.repoSrvID); got != beforeRepo+1 {
			t.Fatalf("repo deploys = %d, want %d", got, beforeRepo+1)
		}
	})

	t.Run("human session and All key remain unaffected on setImage/setRepo deploy:true", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			id   core.Identity
			img  string
			repo string
		}{
			{"human session", human, "docker.io/traefik/whoami:v1.14", "https://github.com/acme/web-v5"},
			{"All key", allKey, "docker.io/traefik/whoami:v1.15", "https://github.com/acme/web-v6"},
		} {
			if out := graphqlDo(t, h.srv, tc.id, `mutation { setImage(id: "`+h.imgSrvID+`", image: "`+tc.img+`", deploy: true) { latestDeployId } }`); out["errors"] != nil {
				t.Fatalf("%s setImage(deploy:true) failed: %v", tc.name, out)
			}
			if out := graphqlDo(t, h.srv, tc.id, `mutation { setRepo(id: "`+h.repoSrvID+`", repo: "`+tc.repo+`", deploy: true) { latestDeployId } }`); out["errors"] != nil {
				t.Fatalf("%s setRepo(deploy:true) failed: %v", tc.name, out)
			}
		}
	})

	t.Run("defense-in-depth deploys.Service.TriggerManual and Trigger require deploys.run", func(t *testing.T) {
		ctxSvcOnly := core.WithWorkspace(core.WithIdentity(context.Background(), svcOnly), "tea-a")
		before := h.deployCount(h.imgSrvID)

		for _, tc := range []struct {
			name string
			fn   func() error
		}{
			{"TriggerManual", func() error {
				_, err := h.srv.Deploys.TriggerManual(ctxSvcOnly, h.imgSrvID, deploys.TriggerParams{})
				return err
			}},
			{"Trigger", func() error {
				_, err := h.srv.Deploys.Trigger(ctxSvcOnly, h.imgSrvID, deploys.TriggerParams{})
				return err
			}},
		} {
			err := tc.fn()
			var coded *core.CodedError
			if !errors.As(err, &coded) || coded.Code != core.KeyPermissionDeniedCode {
				t.Fatalf("%s err = %v, want %s", tc.name, err, core.KeyPermissionDeniedCode)
			}
			if !strings.Contains(err.Error(), "Trigger and cancel deploys") {
				t.Fatalf("%s err = %q, want 'Trigger and cancel deploys'", tc.name, err.Error())
			}
		}
		if got := h.deployCount(h.imgSrvID); got != before {
			t.Fatalf("refused direct triggers created deploys (%d -> %d)", before, got)
		}

		ctxWithDeploy := core.WithWorkspace(core.WithIdentity(context.Background(), svcAndDeploy), "tea-a")
		if _, err := h.srv.Deploys.TriggerManual(ctxWithDeploy, h.imgSrvID, deploys.TriggerParams{}); err != nil {
			t.Fatalf("TriggerManual with deploys_run failed: %v", err)
		}
		if got := h.deployCount(h.imgSrvID); got != before+1 {
			t.Fatalf("TriggerManual with deploys_run deploys = %d, want %d", got, before+1)
		}
	})

	t.Run("grant store outage fails closed without mutating or deploying", func(t *testing.T) {
		h.grants.mu.Lock()
		h.grants.err = errors.New("grant store down")
		h.grants.mu.Unlock()
		defer func() {
			h.grants.mu.Lock()
			h.grants.err = nil
			h.grants.mu.Unlock()
		}()

		origImg := h.app(t, h.imgSrvID).Spec.Image
		beforeImg := h.deployCount(h.imgSrvID)
		out := graphqlDo(t, h.srv, svcAndDeploy, `mutation { setImage(id: "`+h.imgSrvID+`", image: "docker.io/traefik/whoami:v9.99", deploy: true) { id } }`)
		if out["errors"] == nil {
			t.Fatalf("setImage(deploy:true) succeeded during grant-store outage: %v", out)
		}
		if got := h.app(t, h.imgSrvID).Spec.Image; got != origImg || h.deployCount(h.imgSrvID) != beforeImg {
			t.Fatalf("setImage mutated or deployed during grant-store outage")
		}
	})
}
