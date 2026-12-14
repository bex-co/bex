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
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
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
