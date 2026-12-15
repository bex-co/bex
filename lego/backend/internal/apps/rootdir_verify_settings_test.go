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
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// countingPatchClient counts non-dry-run App Patch calls so tests can assert
// that a multi-field setRootDir or updateBuildSource lands as ONE write.
type countingPatchClient struct {
	client.Client
	patches int
}

func (c *countingPatchClient) Patch(ctx context.Context, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
	var po client.PatchOptions
	po.ApplyOptions(opts)
	if len(po.DryRun) == 0 {
		if _, ok := obj.(*appv1alpha1.App); ok {
			c.patches++
		}
	}
	return c.Client.Patch(ctx, obj, patch, opts...)
}

func TestGraphQLSetRootDirMultiFieldNativeServiceDeploysOnce(t *testing.T) {
	st := &recordingStore{}
	sink := &captureAuditSink{}
	app := managedRepoApp("web")
	app.Spec.Type = appv1alpha1.TypeWebService
	app.Spec.Runtime, app.Spec.Builder = "node", "native"
	app.Spec.BuildCommand = "npm install"
	app.Spec.StartCommand = "node index.js"
	svc, cl := newService(st, app)
	counter := &countingPatchClient{Client: cl}
	svc.Client = counter
	svc.Audit = sink

	res := execGQL(t, gqlSchema(t, svc), `mutation {
		setRootDir(
			id: "web",
			rootDir: "backend",
			buildCommand: "npm ci",
			startCommand: "node server.js"
		) { rootDir buildCommand startCommand }
	}`, nil)
	if len(res.Errors) > 0 {
		t.Fatalf("setRootDir errors: %v", res.Errors)
	}
	got := res.Data.(map[string]any)["setRootDir"].(map[string]any)
	if got["rootDir"] != "backend" || got["buildCommand"] != "npm ci" || got["startCommand"] != "node server.js" {
		t.Fatalf("setRootDir response = %v", got)
	}
	spec := getApp(t, cl, "web").Spec
	if spec.RootDir != "backend" || spec.BuildCommand != "npm ci" || spec.StartCommand != "node server.js" {
		t.Fatalf("persisted spec = %+v", spec)
	}
	if spec.RestartedAt == "" {
		t.Fatalf("expected RestartedAt bump on rootDir change")
	}
	if counter.patches != 1 {
		t.Fatalf("App patches = %d, want 1", counter.patches)
	}
	if len(st.deployCalls) != 1 || st.deployCalls[0].Trigger != store.TriggerSettingsChange {
		t.Fatalf("deployCalls = %+v, want 1 settings_change deploy", st.deployCalls)
	}
	var verbs []string
	for _, ev := range sink.events {
		verbs = append(verbs, ev.Verb)
	}
	if !slices.Contains(verbs, core.AuditVerbSetRootDir) || !slices.Contains(verbs, core.AuditVerbSetCommands) {
		t.Fatalf("audit verbs = %v, want %s and %s", verbs, core.AuditVerbSetRootDir, core.AuditVerbSetCommands)
	}
}

func TestGraphQLSetRootDirUnchangedCommandsRecordsOnlyRootDir(t *testing.T) {
	st := &recordingStore{}
	sink := &captureAuditSink{}
	app := managedRepoApp("web")
	app.Spec.Type = appv1alpha1.TypeWebService
	app.Spec.Runtime, app.Spec.Builder = "node", "native"
	app.Spec.BuildCommand = "npm ci"
	app.Spec.StartCommand = "node server.js"
	svc, cl := newService(st, app)
	svc.Audit = sink

	res := execGQL(t, gqlSchema(t, svc), `mutation {
		setRootDir(
			id: "web",
			rootDir: "services/web",
			buildCommand: "npm ci",
			startCommand: "node server.js"
		) { rootDir buildCommand startCommand }
	}`, nil)
	if len(res.Errors) > 0 {
		t.Fatalf("setRootDir errors: %v", res.Errors)
	}
	if len(st.deployCalls) != 1 {
		t.Fatalf("deployCalls = %d, want 1", len(st.deployCalls))
	}
	if got := getApp(t, cl, "web").Spec.RootDir; got != "services/web" {
		t.Fatalf("spec.RootDir = %q, want services/web", got)
	}
	for _, ev := range sink.events {
		if ev.Verb == core.AuditVerbSetCommands {
			t.Fatalf("unchanged commands recorded spurious %s event", core.AuditVerbSetCommands)
		}
	}
}

func TestGraphQLSetRootDirStaticSiteDeploysOnce(t *testing.T) {
	st := &recordingStore{}
	app := managedRepoApp("site")
	app.Spec.Type = appv1alpha1.TypeStaticSite
	app.Spec.Runtime, app.Spec.Builder = "", ""
	app.Spec.BuildCommand = "npm run build"
	app.Spec.PublishPath = "dist"
	svc, cl := newService(st, app)
	counter := &countingPatchClient{Client: cl}
	svc.Client = counter

	res := execGQL(t, gqlSchema(t, svc), `mutation {
		setRootDir(
			id: "site",
			rootDir: "apps/docs",
			buildCommand: "",
			publishPath: "public"
		) { rootDir buildCommand publishPath }
	}`, nil)
	if len(res.Errors) > 0 {
		t.Fatalf("setRootDir static site errors: %v", res.Errors)
	}
	spec := getApp(t, cl, "site").Spec
	if spec.RootDir != "apps/docs" || spec.BuildCommand != "" || spec.PublishPath != "public" {
		t.Fatalf("static spec = %+v", spec)
	}
	if counter.patches != 1 || len(st.deployCalls) != 1 {
		t.Fatalf("patches=%d deploys=%d, want 1 and 1", counter.patches, len(st.deployCalls))
	}
}

func TestGraphQLSetRootDirDockerServiceRebasesAndUpdatesContextOnce(t *testing.T) {
	st := &recordingStore{}
	sink := &captureAuditSink{}
	app := managedRepoApp("api")
	app.Spec.Type = appv1alpha1.TypeWebService
	app.Spec.Runtime, app.Spec.Builder = "docker", "dockerfile"
	app.Spec.RootDir = "old"
	app.Spec.DockerfilePath = "Dockerfile"
	app.Spec.DockerContext = "old/ctx"
	app.Spec.StartCommand = "./old"
	svc, cl := newService(st, app)
	counter := &countingPatchClient{Client: cl}
	svc.Client = counter
	svc.Audit = sink

	// Keep dockerContext relative to the new root ("ctx") while updating
	// dockerfilePath and dockerCommand.
	res := execGQL(t, gqlSchema(t, svc), `mutation {
		setRootDir(
			id: "api",
			rootDir: "services/api",
			dockerfilePath: "Dockerfile.prod",
			dockerContext: "ctx",
			dockerCommand: "./server --port 8080"
		) { rootDir dockerfilePath dockerContext startCommand }
	}`, nil)
	if len(res.Errors) > 0 {
		t.Fatalf("setRootDir docker errors: %v", res.Errors)
	}
	got := res.Data.(map[string]any)["setRootDir"].(map[string]any)
	if got["rootDir"] != "services/api" || got["dockerfilePath"] != "Dockerfile.prod" ||
		got["dockerContext"] != "ctx" || got["startCommand"] != "./server --port 8080" {
		t.Fatalf("docker response = %v", got)
	}
	spec := getApp(t, cl, "api").Spec
	if spec.RootDir != "services/api" || spec.DockerfilePath != "Dockerfile.prod" ||
		spec.DockerContext != "services/api/ctx" || spec.StartCommand != "./server --port 8080" {
		t.Fatalf("docker spec = %+v", spec)
	}
	if counter.patches != 1 || len(st.deployCalls) != 1 {
		t.Fatalf("patches=%d deploys=%d, want 1 and 1", counter.patches, len(st.deployCalls))
	}
	for _, ev := range sink.events {
		if ev.Verb == core.AuditVerbSetDockerContext {
			t.Fatalf("kept relative dockerContext recorded spurious %s event", core.AuditVerbSetDockerContext)
		}
	}
}

func TestGraphQLSetRootDirCronJobsNativeAndDocker(t *testing.T) {
	t.Run("native cron", func(t *testing.T) {
		st := &recordingStore{}
		app := managedRepoApp("nightly")
		app.Spec.Type = appv1alpha1.TypeCronJob
		app.Spec.Schedule = "0 2 * * *"
		app.Spec.Runtime, app.Spec.Builder = "node", "native"
		app.Spec.BuildCommand = "npm ci"
		app.Spec.StartCommand = "node job.js"
		svc, cl := newService(st, app)
		counter := &countingPatchClient{Client: cl}
		svc.Client = counter

		res := execGQL(t, gqlSchema(t, svc), `mutation {
			setRootDir(
				id: "nightly",
				rootDir: "jobs",
				buildCommand: "npm run build",
				startCommand: "node run.js"
			) { rootDir buildCommand command startCommand }
		}`, nil)
		if len(res.Errors) > 0 {
			t.Fatalf("native cron setRootDir errors: %v", res.Errors)
		}
		spec := getApp(t, cl, "nightly").Spec
		if spec.RootDir != "jobs" || spec.BuildCommand != "npm run build" || spec.Command != "node run.js" {
			t.Fatalf("native cron spec = %+v", spec)
		}
		if counter.patches != 1 || len(st.deployCalls) != 1 {
			t.Fatalf("patches=%d deploys=%d, want 1 and 1", counter.patches, len(st.deployCalls))
		}
	})

	t.Run("docker cron", func(t *testing.T) {
		st := &recordingStore{}
		app := managedRepoApp("docker-cron")
		app.Spec.Type = appv1alpha1.TypeCronJob
		app.Spec.Schedule = "0 3 * * *"
		app.Spec.Runtime, app.Spec.Builder = "docker", "dockerfile"
		app.Spec.DockerfilePath = "Dockerfile"
		app.Spec.Command = "./old-cron"
		svc, cl := newService(st, app)
		counter := &countingPatchClient{Client: cl}
		svc.Client = counter

		res := execGQL(t, gqlSchema(t, svc), `mutation {
			setRootDir(
				id: "docker-cron",
				rootDir: "cron",
				dockerfilePath: "Dockerfile.cron",
				dockerContext: ".",
				dockerCommand: "./run-cron"
			) { rootDir dockerfilePath dockerContext command }
		}`, nil)
		if len(res.Errors) > 0 {
			t.Fatalf("docker cron setRootDir errors: %v", res.Errors)
		}
		spec := getApp(t, cl, "docker-cron").Spec
		if spec.RootDir != "cron" || spec.DockerfilePath != "Dockerfile.cron" ||
			spec.DockerContext != "" || spec.Command != "./run-cron" {
			t.Fatalf("docker cron spec = %+v", spec)
		}
		if counter.patches != 1 || len(st.deployCalls) != 1 {
			t.Fatalf("patches=%d deploys=%d, want 1 and 1", counter.patches, len(st.deployCalls))
		}
	})
}

func TestGraphQLSetRootDirInvalidFieldRefusesWholeWrite(t *testing.T) {
	cases := []struct {
		name  string
		setup func(*appv1alpha1.App)
		query string
		want  string
	}{
		{
			name: "native blank startCommand refuses whole write",
			setup: func(a *appv1alpha1.App) {
				a.Spec.Type = appv1alpha1.TypeWebService
				a.Spec.Runtime, a.Spec.Builder = "node", "native"
				a.Spec.BuildCommand = "npm ci"
				a.Spec.StartCommand = "node index.js"
			},
			query: `mutation { setRootDir(id: "svc", rootDir: "backend", buildCommand: "npm run build", startCommand: "") { id } }`,
			want:  "requires startCommand",
		},
		{
			name: "native traversal rootDir refuses whole write",
			setup: func(a *appv1alpha1.App) {
				a.Spec.Type = appv1alpha1.TypeWebService
				a.Spec.Runtime, a.Spec.Builder = "node", "native"
				a.Spec.BuildCommand = "npm ci"
				a.Spec.StartCommand = "node index.js"
			},
			query: `mutation { setRootDir(id: "svc", rootDir: "../escape", buildCommand: "npm run build", startCommand: "node app.js") { id } }`,
			want:  "..",
		},
		{
			name: "native dockerCommand refused",
			setup: func(a *appv1alpha1.App) {
				a.Spec.Type = appv1alpha1.TypeWebService
				a.Spec.Runtime, a.Spec.Builder = "node", "native"
				a.Spec.BuildCommand = "npm ci"
				a.Spec.StartCommand = "node index.js"
			},
			query: `mutation { setRootDir(id: "svc", rootDir: "backend", dockerCommand: "./run") { id } }`,
			want:  "dockerCommand is only supported for docker",
		},
		{
			name: "static blank publishPath refuses whole write",
			setup: func(a *appv1alpha1.App) {
				a.Spec.Type = appv1alpha1.TypeStaticSite
				a.Spec.Runtime, a.Spec.Builder = "", ""
				a.Spec.BuildCommand = "npm run build"
				a.Spec.PublishPath = "dist"
			},
			query: `mutation { setRootDir(id: "svc", rootDir: "docs", buildCommand: "npm run docs", publishPath: "") { id } }`,
			want:  "publishPath",
		},
		{
			name: "docker traversal dockerfilePath refuses whole write",
			setup: func(a *appv1alpha1.App) {
				a.Spec.Type = appv1alpha1.TypeWebService
				a.Spec.Runtime, a.Spec.Builder = "docker", "dockerfile"
				a.Spec.DockerfilePath = "Dockerfile"
			},
			query: `mutation { setRootDir(id: "svc", rootDir: "api", dockerfilePath: "../Dockerfile", dockerContext: ".") { id } }`,
			want:  "dockerfilePath",
		},
		{
			name: "docker absolute dockerContext refuses whole write",
			setup: func(a *appv1alpha1.App) {
				a.Spec.Type = appv1alpha1.TypeWebService
				a.Spec.Runtime, a.Spec.Builder = "docker", "dockerfile"
				a.Spec.DockerfilePath = "Dockerfile"
			},
			query: `mutation { setRootDir(id: "svc", rootDir: "api", dockerfilePath: "Dockerfile.prod", dockerContext: "/etc") { id } }`,
			want:  "dockerContext",
		},
		{
			name: "docker buildCommand refused",
			setup: func(a *appv1alpha1.App) {
				a.Spec.Type = appv1alpha1.TypeWebService
				a.Spec.Runtime, a.Spec.Builder = "docker", "dockerfile"
				a.Spec.DockerfilePath = "Dockerfile"
			},
			query: `mutation { setRootDir(id: "svc", rootDir: "api", buildCommand: "make") { id } }`,
			want:  "buildCommand only applies to a native runtime",
		},
		{
			name: "conflicting startCommand and dockerCommand refused",
			setup: func(a *appv1alpha1.App) {
				a.Spec.Type = appv1alpha1.TypeWebService
				a.Spec.Runtime, a.Spec.Builder = "docker", "dockerfile"
			},
			query: `mutation { setRootDir(id: "svc", rootDir: "api", startCommand: "a", dockerCommand: "b") { id } }`,
			want:  "cannot combine startCommand, command, and dockerCommand",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := &recordingStore{}
			app := managedRepoApp("svc")
			tc.setup(app)
			svc, cl := newService(st, app)
			counter := &countingPatchClient{Client: cl}
			svc.Client = counter
			before := getApp(t, cl, "svc").Spec

			res := execGQL(t, gqlSchema(t, svc), tc.query, nil)
			if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, tc.want) {
				t.Fatalf("errors = %v, want substring %q", res.Errors, tc.want)
			}
			if counter.patches != 0 {
				t.Fatalf("rejected setRootDir patched App %d times", counter.patches)
			}
			if len(st.deployCalls) != 0 {
				t.Fatalf("rejected setRootDir opened %d deploys", len(st.deployCalls))
			}
			if after := getApp(t, cl, "svc").Spec; !reflect.DeepEqual(before, after) {
				t.Fatalf("rejected setRootDir mutated spec: got %+v, want %+v", after, before)
			}
		})
	}
}

func TestGraphQLSetRootDirSuspendedAndNoOpOpenNoDeploy(t *testing.T) {
	t.Run("suspended saves in one write with zero deploys", func(t *testing.T) {
		st := &recordingStore{}
		app := managedRepoApp("web")
		app.Spec.Type = appv1alpha1.TypeWebService
		app.Spec.Runtime, app.Spec.Builder = "node", "native"
		app.Spec.BuildCommand = "npm ci"
		app.Spec.StartCommand = "node index.js"
		app.Spec.Suspended = true
		svc, cl := newService(st, app)
		counter := &countingPatchClient{Client: cl}
		svc.Client = counter

		res := execGQL(t, gqlSchema(t, svc), `mutation {
			setRootDir(id: "web", rootDir: "backend", buildCommand: "npm run build", startCommand: "node server.js") {
				rootDir buildCommand startCommand
			}
		}`, nil)
		if len(res.Errors) > 0 {
			t.Fatalf("suspended setRootDir errors: %v", res.Errors)
		}
		if counter.patches != 1 || len(st.deployCalls) != 0 {
			t.Fatalf("patches=%d deploys=%d, want 1 and 0", counter.patches, len(st.deployCalls))
		}
		spec := getApp(t, cl, "web").Spec
		if spec.RootDir != "backend" || spec.BuildCommand != "npm run build" || spec.StartCommand != "node server.js" {
			t.Fatalf("suspended spec = %+v", spec)
		}
	})

	t.Run("unchanged values are a no-op", func(t *testing.T) {
		st := &recordingStore{}
		app := managedRepoApp("web")
		app.Spec.Type = appv1alpha1.TypeWebService
		app.Spec.Runtime, app.Spec.Builder = "node", "native"
		app.Spec.RootDir = "backend"
		app.Spec.BuildCommand = "npm ci"
		app.Spec.StartCommand = "node index.js"
		svc, cl := newService(st, app)
		counter := &countingPatchClient{Client: cl}
		svc.Client = counter

		res := execGQL(t, gqlSchema(t, svc), `mutation {
			setRootDir(id: "web", rootDir: "backend", buildCommand: "npm ci", startCommand: "node index.js") {
				rootDir
			}
		}`, nil)
		if len(res.Errors) > 0 {
			t.Fatalf("no-op setRootDir errors: %v", res.Errors)
		}
		if counter.patches != 0 || len(st.deployCalls) != 0 {
			t.Fatalf("no-op patches=%d deploys=%d, want 0 and 0", counter.patches, len(st.deployCalls))
		}
	})
}

func TestGraphQLUpdateBuildSourceRootDirAndDependentFieldsAtomic(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)
	cl := svc.Client
	schema := gqlSchema(t, svc)

	native, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a",
		Name:    "mono-native",
		Git: &BuildSourceGit{
			RepoURL: "https://github.com/acme/mono", Branch: "main",
			Runtime: "node", BuildCommand: "npm ci",
		},
	})
	if err != nil {
		t.Fatalf("create native build source: %v", err)
	}
	docker, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a",
		Name:    "mono-docker",
		Git: &BuildSourceGit{
			RepoURL: "https://github.com/acme/mono", Branch: "main",
			Runtime: "docker", DockerfilePath: "Dockerfile", DockerContext: ".",
		},
	})
	if err != nil {
		t.Fatalf("create docker build source: %v", err)
	}

	gqlCtx := func(query string, vars map[string]any) *graphql.Result {
		return graphql.Do(graphql.Params{
			Schema:         schema,
			Context:        ctx,
			RequestString:  query,
			VariableValues: vars,
		})
	}

	// Native build source: rootDir + buildCommand in one write.
	res := gqlCtx(`mutation($id: String!) {
		updateBuildSource(id: $id, git: { rootDir: "packages/api", buildCommand: "pnpm build" }) {
			git { rootDir buildCommand }
		}
	}`, map[string]any{"id": native.ID})
	if len(res.Errors) > 0 {
		t.Fatalf("native updateBuildSource errors: %v", res.Errors)
	}
	gotNative := getTenantApp(t, cl, "tea-a", native.ID).Spec
	if gotNative.RootDir != "packages/api" || gotNative.BuildCommand != "pnpm build" {
		t.Fatalf("native carrier spec = %+v", gotNative)
	}

	// Native build source: invalid dockerContext refuses whole write.
	beforeNative := gotNative
	res = gqlCtx(`mutation($id: String!) {
		updateBuildSource(id: $id, git: { rootDir: "packages/other", dockerContext: "ctx" }) { id }
	}`, map[string]any{"id": native.ID})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "git.dockerContext is only valid for the docker runtime") {
		t.Fatalf("native dockerContext errors = %v, want docker-only refusal", res.Errors)
	}
	if after := getTenantApp(t, cl, "tea-a", native.ID).Spec; !reflect.DeepEqual(beforeNative, after) {
		t.Fatalf("refused native build source write mutated spec: got %+v, want %+v", after, beforeNative)
	}

	// Docker build source: rootDir + dockerfilePath + dockerContext in one write.
	res = gqlCtx(`mutation($id: String!) {
		updateBuildSource(id: $id, git: { rootDir: "services/worker", dockerfilePath: "Dockerfile.worker", dockerContext: "ctx" }) {
			git { rootDir dockerfilePath dockerContext }
		}
	}`, map[string]any{"id": docker.ID})
	if len(res.Errors) > 0 {
		t.Fatalf("docker updateBuildSource errors: %v", res.Errors)
	}
	gotDocker := getTenantApp(t, cl, "tea-a", docker.ID).Spec
	if gotDocker.RootDir != "services/worker" || gotDocker.DockerfilePath != "Dockerfile.worker" || gotDocker.DockerContext != "services/worker/ctx" {
		t.Fatalf("docker carrier spec = %+v", gotDocker)
	}

	// Docker build source: invalid dockerfilePath refuses whole write and leaves rootDir untouched.
	beforeDocker := gotDocker
	res = gqlCtx(`mutation($id: String!) {
		updateBuildSource(id: $id, git: { rootDir: "services/other", dockerfilePath: "../Dockerfile", dockerContext: "." }) { id }
	}`, map[string]any{"id": docker.ID})
	if len(res.Errors) == 0 || !strings.Contains(res.Errors[0].Message, "git.dockerfilePath") {
		t.Fatalf("docker invalid dockerfilePath errors = %v", res.Errors)
	}
	if after := getTenantApp(t, cl, "tea-a", docker.ID).Spec; !reflect.DeepEqual(beforeDocker, after) {
		t.Fatalf("refused docker build source write mutated spec: got %+v, want %+v", after, beforeDocker)
	}
}

func TestGraphQLSetRootDirAuthorizesBeforeValidatingConflictingCommands(t *testing.T) {
	st := &recordingStore{}
	app := managedRepoApp("web")
	app.Spec.Type = appv1alpha1.TypeWebService
	app.Spec.Runtime, app.Spec.Builder = "docker", "dockerfile"
	svc, cl := newService(st, app)
	svc.Authz = &fakeChecker{allow: false}
	sink := &captureAuditSink{}
	svc.Audit = sink
	counter := &countingPatchClient{Client: cl}
	svc.Client = counter

	res := graphql.Do(graphql.Params{
		Schema:  gqlSchema(t, svc),
		Context: ctxAs("user-1"),
		RequestString: `mutation {
			setRootDir(id: "web", rootDir: "api", startCommand: "a", dockerCommand: "b") { id }
		}`,
	})
	if len(res.Errors) == 0 || !strings.Contains(strings.ToLower(res.Errors[0].Message), "forbidden") {
		t.Fatalf("unauthorized conflicting setRootDir errors = %v, want forbidden", res.Errors)
	}
	if counter.patches != 0 || len(st.deployCalls) != 0 {
		t.Fatalf("unauthorized call patched=%d deploys=%d, want 0 and 0", counter.patches, len(st.deployCalls))
	}
	if len(sink.events) != 1 || sink.events[0].Verb != core.AuditVerbSetRootDir || sink.events[0].Outcome != core.AuditDenied {
		t.Fatalf("audit events = %+v, want one denied %s", sink.events, core.AuditVerbSetRootDir)
	}
}

// w35/m1117: default dockerfilePath ("./Dockerfile") projection across GraphQL,
// REST, and MCP for repo-backed Docker services and Docker build sources, with
// empty read-back for non-Docker, prebuilt-image, and unlinked build-source specs.
func TestDefaultDockerfilePathReadBackAcrossSurfaces(t *testing.T) {
	svc, _, ctx := newBuildSourceService(t)

	dockerWeb, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "docker-default", Type: appv1alpha1.TypeWebService,
		Repo: "https://github.com/acme/docker", Runtime: "docker",
	})
	if err != nil {
		t.Fatal(err)
	}
	dockerCustom, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "docker-custom", Type: appv1alpha1.TypeWebService,
		Repo: "https://github.com/acme/docker", Runtime: "docker", DockerfilePath: "deploy/Dockerfile.prod",
	})
	if err != nil {
		t.Fatal(err)
	}
	nativeWeb, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "native-web", Type: appv1alpha1.TypeWebService,
		Repo: "https://github.com/acme/node", Runtime: "node", StartCommand: "node server.js",
	})
	if err != nil {
		t.Fatal(err)
	}
	staticSite, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "static-site", Type: appv1alpha1.TypeStaticSite,
		Repo: "https://github.com/acme/site", PublishPath: "dist",
	})
	if err != nil {
		t.Fatal(err)
	}
	imageWeb, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "image-web", Type: appv1alpha1.TypeWebService,
		Image: "nginx:1.27",
	})
	if err != nil {
		t.Fatal(err)
	}
	// Simulate a retained dockerfilePath on a prebuilt-image service switched from git.
	imgApp := getTenantApp(t, svc.Client, "tea-a", imageWeb.Name)
	imgApp.Spec.DockerfilePath = "retained/Dockerfile"
	if err := svc.Client.Update(ctx, imgApp); err != nil {
		t.Fatal(err)
	}

	dockerSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "DockerDefaultSrc",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/docker", Branch: "main", Runtime: "docker"},
	})
	if err != nil {
		t.Fatal(err)
	}
	nativeSrc, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
		OwnerID: "tea-a", Name: "NativeSrc",
		Git: &BuildSourceGit{RepoURL: "https://github.com/acme/node", Branch: "main", Runtime: "node", BuildCommand: "npm ci"},
	})
	if err != nil {
		t.Fatal(err)
	}
	linkedDocker, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "linked-docker", Type: appv1alpha1.TypeWebService,
		BuildSourceID: dockerSrc.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	linkedNative, err := svc.Create(ctx, CreateRequest{
		OwnerID: "tea-a", Name: "linked-native", Type: appv1alpha1.TypeWebService,
		BuildSourceID: nativeSrc.ID, StartCommand: "node index.js",
	})
	if err != nil {
		t.Fatal(err)
	}

	// Raw viewDockerfilePath on a build-source-linked service's own spec stays "".
	linkedApp := getTenantApp(t, svc.Client, "tea-a", linkedDocker.Name)
	if got := viewDockerfilePath(linkedApp.Spec); got != "" {
		t.Fatalf("raw viewDockerfilePath(linkedDocker.Spec) = %q, want empty", got)
	}
	// Unset repo-backed Docker build source projects "./Dockerfile" and ".".
	if dockerSrc.Git == nil || dockerSrc.Git.DockerfilePath != "./Dockerfile" || dockerSrc.Git.DockerContext != "." {
		t.Fatalf("CreateBuildSource(docker default).Git = %+v, want ./Dockerfile and .", dockerSrc.Git)
	}
	if nativeSrc.Git == nil || nativeSrc.Git.DockerfilePath != "" || nativeSrc.Git.DockerContext != "" {
		t.Fatalf("CreateBuildSource(native).Git = %+v, want empty docker fields", nativeSrc.Git)
	}

	schema := gqlSchema(t, svc)
	doGQL := func(q string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx, RequestString: q})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: %v", q, res.Errors)
		}
		return res.Data.(map[string]any)
	}

	mux := http.NewServeMux()
	svc.RegisterREST(mux)
	restServiceDetails := func(name string) map[string]any {
		t.Helper()
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/services/"+name, nil).WithContext(ctx))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET /v1/services/%s = %d %s", name, rec.Code, rec.Body.String())
		}
		var out map[string]any
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			t.Fatal(err)
		}
		return out["serviceDetails"].(map[string]any)
	}

	mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "m1117-parity", Version: "0"}, nil)
	svc.RegisterMCP(mcpSrv)
	t1, t2 := mcp.NewInMemoryTransports()
	if _, err := mcpSrv.Connect(ctx, t1, nil); err != nil {
		t.Fatal(err)
	}
	mcpCli, err := mcp.NewClient(&mcp.Implementation{Name: "m1117-parity", Version: "0"}, nil).Connect(context.Background(), t2, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = mcpCli.Close() })
	mcpServiceDetails := func(name string) map[string]any {
		t.Helper()
		res, err := mcpCli.CallTool(context.Background(), &mcp.CallToolParams{Name: "get_service", Arguments: map[string]any{"serviceId": name}})
		if err != nil || res.IsError {
			t.Fatalf("get_service(%s): err=%v res=%+v", name, err, res)
		}
		raw, _ := json.Marshal(res.StructuredContent)
		var out map[string]any
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
		return out["serviceDetails"].(map[string]any)
	}

	// GraphQL BuildSourceGit.dockerfilePath matches REST & MCP.
	gqlDockerSrc := doGQL(`{ buildSource(id:"` + dockerSrc.ID + `") { git { dockerfilePath dockerContext } } }`)["buildSource"].(map[string]any)["git"].(map[string]any)
	if gqlDockerSrc["dockerfilePath"] != "./Dockerfile" || gqlDockerSrc["dockerContext"] != "." {
		t.Fatalf("GraphQL docker buildSource.git = %+v, want ./Dockerfile and .", gqlDockerSrc)
	}
	gqlNativeSrc := doGQL(`{ buildSource(id:"` + nativeSrc.ID + `") { git { dockerfilePath dockerContext } } }`)["buildSource"].(map[string]any)["git"].(map[string]any)
	if gqlNativeSrc["dockerfilePath"] != nil || gqlNativeSrc["dockerContext"] != nil {
		t.Fatalf("GraphQL native buildSource.git = %+v, want nil docker fields", gqlNativeSrc)
	}

	// Cross-surface service checks: GraphQL service/server, REST, and MCP agree.
	for _, tc := range []struct {
		name           string
		wantPath       string
		wantContext    string
		checkEnvDetail bool
	}{
		{dockerWeb.Name, "./Dockerfile", ".", true},
		{dockerCustom.Name, "deploy/Dockerfile.prod", ".", true},
		{nativeWeb.Name, "", "", false},
		{staticSite.Name, "", "", false},
		{imageWeb.Name, "", "", true},
		{linkedDocker.Name, "./Dockerfile", ".", true},
		{linkedNative.Name, "", "", false},
	} {
		for _, field := range []string{"service", "server"} {
			got := doGQL(`{ ` + field + `(id:"` + tc.name + `") { dockerfilePath dockerContext } }`)[field].(map[string]any)
			if got["dockerfilePath"] != tc.wantPath || got["dockerContext"] != tc.wantContext {
				t.Errorf("GraphQL %s(%s) = %+v, want dockerfilePath=%q dockerContext=%q", field, tc.name, got, tc.wantPath, tc.wantContext)
			}
		}
		if tc.checkEnvDetail {
			for surface, details := range map[string]map[string]any{
				"REST": restServiceDetails(tc.name),
				"MCP":  mcpServiceDetails(tc.name),
			} {
				esd, _ := details["envSpecificDetails"].(map[string]any)
				if esd["dockerfilePath"] != tc.wantPath || esd["dockerContext"] != tc.wantContext {
					t.Errorf("%s %s envSpecificDetails = %+v, want dockerfilePath=%q dockerContext=%q", surface, tc.name, esd, tc.wantPath, tc.wantContext)
				}
			}
		}
	}
}

// w35/m1117: echoing the read-back default "./Dockerfile" or "" on an already-
// default Docker service or Docker build source is a no-op (zero CR patches,
// zero deploys, zero audit events); resetting a custom path back to default via
// either "" or "./Dockerfile" still works; non-Docker services still refuse
// "./Dockerfile".
func TestDefaultDockerfilePathNoOpRoundTripsAndResets(t *testing.T) {
	t.Run("service no-op echoes and custom path resets", func(t *testing.T) {
		st := &recordingStore{}
		sink := &captureAuditSink{}
		app := managedRepoApp("api")
		app.Spec.Type = appv1alpha1.TypeWebService
		app.Spec.Runtime, app.Spec.Builder = "docker", "dockerfile"
		svc, cl := newService(st, app)
		counter := &countingPatchClient{Client: cl}
		svc.Client = counter
		svc.Audit = sink
		schema := gqlSchema(t, svc)

		// 1. Echoing "./Dockerfile" or "" via setDockerfilePath is a no-op.
		for _, echo := range []string{"./Dockerfile", ""} {
			res := execGQL(t, schema, `mutation($p: String!) { setDockerfilePath(id: "api", dockerfilePath: $p) { dockerfilePath } }`, map[string]any{"p": echo})
			if len(res.Errors) > 0 {
				t.Fatalf("setDockerfilePath(%q) errors: %v", echo, res.Errors)
			}
			got := res.Data.(map[string]any)["setDockerfilePath"].(map[string]any)
			if got["dockerfilePath"] != "./Dockerfile" {
				t.Fatalf("setDockerfilePath(%q) read back %q, want ./Dockerfile", echo, got["dockerfilePath"])
			}
		}
		// 2. Echoing "./Dockerfile" and "." via setRootDir without moving rootDir is a no-op.
		res := execGQL(t, schema, `mutation { setRootDir(id: "api", rootDir: "", dockerfilePath: "./Dockerfile", dockerContext: ".") { rootDir dockerfilePath dockerContext } }`, nil)
		if len(res.Errors) > 0 {
			t.Fatalf("noop setRootDir errors: %v", res.Errors)
		}
		// 3. Echoing "./Dockerfile" via REST PATCH is a no-op.
		mux := http.NewServeMux()
		svc.RegisterREST(mux)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodPatch, "/v1/services/api",
			strings.NewReader(`{"serviceDetails":{"envSpecificDetails":{"dockerfilePath":"./Dockerfile","dockerContext":"."}}}`)))
		if rec.Code != http.StatusOK {
			t.Fatalf("REST echo PATCH = %d %s", rec.Code, rec.Body.String())
		}
		if counter.patches != 0 || len(st.deployCalls) != 0 || len(sink.events) != 0 {
			t.Fatalf("default echoes wrote patches=%d deploys=%d audits=%d, want all 0", counter.patches, len(st.deployCalls), len(sink.events))
		}
		if spec := getApp(t, cl, "api").Spec; spec.DockerfilePath != "" {
			t.Fatalf("default echo mutated spec.DockerfilePath to %q", spec.DockerfilePath)
		}

		// 4. Moving rootDir while echoing default "./Dockerfile" and "." patches once and does NOT record SetDockerfilePath.
		res = execGQL(t, schema, `mutation { setRootDir(id: "api", rootDir: "services/api", dockerfilePath: "./Dockerfile", dockerContext: ".") { rootDir dockerfilePath dockerContext } }`, nil)
		if len(res.Errors) > 0 {
			t.Fatalf("setRootDir moving rootDir with default docker fields: %v", res.Errors)
		}
		if counter.patches != 1 || len(st.deployCalls) != 1 {
			t.Fatalf("patches=%d deploys=%d, want 1 and 1", counter.patches, len(st.deployCalls))
		}
		if spec := getApp(t, cl, "api").Spec; spec.RootDir != "services/api" || spec.DockerfilePath != "" || spec.DockerContext != "" {
			t.Fatalf("spec after rootDir move = %+v, want rootDir=services/api and empty default docker fields", spec)
		}
		for _, ev := range sink.events {
			if ev.Verb == core.AuditVerbSetDockerfilePath || ev.Verb == core.AuditVerbSetDockerContext {
				t.Fatalf("default echo during setRootDir recorded spurious %s event", ev.Verb)
			}
		}

		// 5. Setting a custom path then resetting back to default via "" and via "./Dockerfile" both trigger updates,
		//    and subsequent echoes of either "" or "./Dockerfile" remain no-ops.
		if _, err := svc.SetDockerfilePath(context.Background(), "api", "docker/Dockerfile.prod"); err != nil {
			t.Fatalf("set custom: %v", err)
		}
		if v, err := svc.SetDockerfilePath(context.Background(), "api", ""); err != nil || v.DockerfilePath != "./Dockerfile" {
			t.Fatalf("reset custom via empty = %+v err=%v, want ./Dockerfile", v, err)
		}
		if _, err := svc.SetDockerfilePath(context.Background(), "api", "docker/Dockerfile.prod"); err != nil {
			t.Fatalf("set custom again: %v", err)
		}
		patchesBeforeReset := counter.patches
		if v, err := svc.SetDockerfilePath(context.Background(), "api", "./Dockerfile"); err != nil || v.DockerfilePath != "./Dockerfile" {
			t.Fatalf("reset custom via ./Dockerfile = %+v err=%v, want ./Dockerfile", v, err)
		}
		if counter.patches != patchesBeforeReset+1 {
			t.Fatalf("reset custom via ./Dockerfile patches=%d, want %d", counter.patches, patchesBeforeReset+1)
		}
		// Now echoing either "./Dockerfile" or "" is a no-op.
		patchesAfterReset := counter.patches
		for _, echo := range []string{"./Dockerfile", ""} {
			if _, err := svc.SetDockerfilePath(context.Background(), "api", echo); err != nil {
				t.Fatalf("echo %q after reset: %v", echo, err)
			}
		}
		if counter.patches != patchesAfterReset {
			t.Fatalf("echo after reset patched CR (%d -> %d)", patchesAfterReset, counter.patches)
		}
	})

	t.Run("build source no-op echoes, custom reset, and docker-to-native switch", func(t *testing.T) {
		svc, _, ctx := newBuildSourceService(t)
		src, err := svc.CreateBuildSource(ctx, CreateBuildSourceRequest{
			OwnerID: "tea-a", Name: "DockerDefault",
			Git: &BuildSourceGit{RepoURL: "https://github.com/acme/mono", Branch: "main", Runtime: "docker"},
		})
		if err != nil {
			t.Fatal(err)
		}
		counter := &countingPatchClient{Client: svc.Client}
		svc.Client = counter
		schema := gqlSchema(t, svc)

		// Echoing default "./Dockerfile" and "." on an unset Docker build source is a no-op.
		for _, path := range []string{"./Dockerfile", ""} {
			res := graphql.Do(graphql.Params{
				Schema: schema, Context: ctx,
				RequestString: `mutation($id: String!, $p: String!) {
					updateBuildSource(id: $id, git: { dockerfilePath: $p, dockerContext: "." }) {
						git { dockerfilePath dockerContext }
					}
				}`,
				VariableValues: map[string]any{"id": src.ID, "p": path},
			})
			if len(res.Errors) > 0 {
				t.Fatalf("echo %q errors: %v", path, res.Errors)
			}
			git := res.Data.(map[string]any)["updateBuildSource"].(map[string]any)["git"].(map[string]any)
			if git["dockerfilePath"] != "./Dockerfile" || git["dockerContext"] != "." {
				t.Fatalf("echo %q git = %+v, want ./Dockerfile and .", path, git)
			}
		}
		if counter.patches != 0 {
			t.Fatalf("default echoes on build source patched=%d, want 0", counter.patches)
		}

		// Set custom path, reset via "./Dockerfile", then switch off Docker with explicit dockerfilePath: "".
		custom, defaultPath, empty, goRuntime, goBuild := "docker/Dockerfile.prod", "./Dockerfile", "", "go", "go build ."
		if _, err := svc.UpdateBuildSource(ctx, src.ID, UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{DockerfilePath: &custom}}); err != nil {
			t.Fatal(err)
		}
		if v, err := svc.UpdateBuildSource(ctx, src.ID, UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{DockerfilePath: &defaultPath}}); err != nil || v.Git.DockerfilePath != "./Dockerfile" {
			t.Fatalf("reset build source via ./Dockerfile = %+v err=%v", v.Git, err)
		}
		if v, err := svc.UpdateBuildSource(ctx, src.ID, UpdateBuildSourceRequest{Git: &BuildSourceGitPatch{Runtime: &goRuntime, BuildCommand: &goBuild, DockerfilePath: &empty}}); err != nil {
			t.Fatalf("switch off docker with empty dockerfilePath: %v", err)
		} else if v.Git.DockerfilePath != "" || v.Git.DockerContext != "" {
			t.Fatalf("after switch to go = %+v, want empty docker fields", v.Git)
		}
		if carrier := getTenantApp(t, svc.Client, "tea-a", src.ID); carrier.Spec.DockerfilePath != "" {
			t.Fatalf("carrier kept spec.DockerfilePath = %q after switch to go", carrier.Spec.DockerfilePath)
		}
	})

	t.Run("non-Docker services still refuse ./Dockerfile and accept empty echo", func(t *testing.T) {
		native := repoApp("native", "https://github.com/x/native", "main")
		native.Spec.Runtime, native.Spec.Builder = "node", "native"
		static := repoApp("static", "https://github.com/x/static", "main")
		static.Spec.Type = appv1alpha1.TypeStaticSite
		img := sampleApp("img")
		img.Spec.DockerfilePath = "retained/Dockerfile"
		svc, cl := newService(nil, native, static, img)
		counter := &countingPatchClient{Client: cl}
		svc.Client = counter

		for _, name := range []string{"native", "static", "img"} {
			if _, err := svc.SetDockerfilePath(context.Background(), name, "./Dockerfile"); !errors.Is(err, core.ErrBadRequest) {
				t.Errorf("SetDockerfilePath(%q, ./Dockerfile) = %v, want ErrBadRequest", name, err)
			}
			if v, err := svc.SetDockerfilePath(context.Background(), name, ""); err != nil || v.DockerfilePath != "" {
				t.Errorf("SetDockerfilePath(%q, empty) = %q, %v; want empty no-op", name, v.DockerfilePath, err)
			}
		}
		if counter.patches != 0 {
			t.Fatalf("non-docker echoes/refusals patched=%d, want 0", counter.patches)
		}
		if got := getApp(t, cl, "img").Spec.DockerfilePath; got != "retained/Dockerfile" {
			t.Fatalf("image retained DockerfilePath mutated to %q", got)
		}
	})
}
