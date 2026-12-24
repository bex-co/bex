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
	"reflect"
	"slices"
	"strings"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestSpecFromCreateRejectsIgnoredPrebuiltImageInputs(t *testing.T) {
	trueValue := true
	for _, tc := range []struct {
		name  string
		input CreateRequest
		field string
	}{
		{name: "repo", input: CreateRequest{Repo: "https://github.com/bex-co/api"}, field: "repo"},
		{name: "branch", input: CreateRequest{Branch: "main"}, field: "branch"},
		{name: "root directory", input: CreateRequest{RootDir: "cmd/api"}, field: "rootDir"},
		{name: "build filter", input: CreateRequest{BuildFilter: &BuildFilterView{}}, field: "buildFilter"},
		{name: "build command", input: CreateRequest{BuildCommand: "go build ./cmd/api"}, field: "buildCommand"},
		{name: "dockerfile path", input: CreateRequest{DockerfilePath: "Dockerfile"}, field: "dockerfilePath"},
		{name: "auto deploy", input: CreateRequest{AutoDeploy: &trueValue}, field: "autoDeploy"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.input.Name = "api"
			tc.input.Image = "nginx:1.27"
			if _, err := specFromCreate(tc.input); err == nil || !strings.Contains(err.Error(), " "+tc.field+"; remove ") {
				t.Fatalf("specFromCreate(%+v) = %v, want %s incompatibility", tc.input, err, tc.field)
			}
		})
	}
}

func TestSpecFromCreateAcceptsDisabledImageAutoDeploy(t *testing.T) {
	disabled := false
	for _, kind := range []string{"web_service", "private_service", "background_worker", "cron_job"} {
		for _, setting := range []*bool{nil, &disabled} {
			req := CreateRequest{Name: "image", Image: "nginx:1.27", Type: kind, AutoDeploy: setting}
			if kind == "cron_job" {
				req.Schedule = "* * * * *"
				req.Command = "echo ok"
			}
			spec, err := specFromCreate(req)
			if err != nil {
				t.Fatalf("%s/%v: %v", kind, setting, err)
			}
			if spec.AutoDeploy || spec.Image != req.Image {
				t.Fatalf("unexpected image spec: %+v", spec)
			}
		}
	}
}

func TestApplyBlueprintServiceSpecOmissionAndExplicitValues(t *testing.T) {
	t.Parallel()
	cpu := int32(70)
	initial := appv1alpha1.AppSpec{
		Repo:       "https://example.test/old.git",
		Branch:     "release",
		Tier:       "pro",
		Replicas:   4,
		AutoDeploy: true,
		Host:       "old.example.test",
		Hosts:      []string{"also-old.example.test"},
		BuildFilter: &appv1alpha1.BuildFilterSpec{
			Paths: []string{"old/**"},
		},
		Env: []appv1alpha1.EnvVar{{Name: "DECLARED", Value: "old"}, {Name: "DASHBOARD", Value: "keep"}},
		Autoscaling: &appv1alpha1.AutoscalingSpec{
			Enabled: true, MinReplicas: 1, MaxReplicas: 3, TargetCPUPercent: &cpu,
		},
	}

	t.Run("omitted service fields preserve current values except build filter", func(t *testing.T) {
		got := *initial.DeepCopy()
		changed, err := ApplyBlueprintServiceSpec(&got, appv1alpha1.AppSpec{}, nil)
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
		if !changed {
			t.Fatal("buildFilter omission must be a change when a filter exists")
		}
		if got.BuildFilter != nil {
			t.Fatalf("omitted buildFilter = %#v, want nil", got.BuildFilter)
		}
		want := *initial.DeepCopy()
		want.BuildFilter = nil
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("omission changed a field other than buildFilter:\n got: %#v\nwant: %#v", got, want)
		}
	})

	t.Run("explicit empty values apply only to their own field families", func(t *testing.T) {
		got := *initial.DeepCopy()
		want := appv1alpha1.AppSpec{
			Tier:       "starter",
			AutoDeploy: false,
			Env:        []appv1alpha1.EnvVar{{Name: "DECLARED", Value: "new"}},
		}
		fields := map[string]BlueprintField{
			"plan":        {},
			"domains":     {},
			"ipAllowList": {},
			"autoDeploy":  {},
			"envVars":     {},
		}
		if _, err := ApplyBlueprintServiceSpec(&got, want, fields); err != nil {
			t.Fatalf("apply: %v", err)
		}
		if got.Tier != "starter" || got.AutoDeploy || got.Host != "" || len(got.Hosts) != 0 {
			t.Fatalf("declared plan/autoDeploy/domains not applied: %#v", got)
		}
		if len(got.Env) != 2 || got.Env[0].Name != "DECLARED" || got.Env[0].Value != "new" || got.Env[1].Name != "DASHBOARD" {
			t.Fatalf("envVars should upsert declared values and retain dashboard values: %#v", got.Env)
		}
		if got.Replicas != 4 || got.Autoscaling == nil {
			t.Fatalf("omitted manual/autoscaling fields reset scaling state: %#v", got)
		}
	})
}

func TestApplyBlueprintServiceSpecScalingOwnership(t *testing.T) {
	t.Parallel()
	cpu := int32(60)
	initial := appv1alpha1.AppSpec{
		Replicas: 2,
		Autoscaling: &appv1alpha1.AutoscalingSpec{
			Enabled: true, MinReplicas: 1, MaxReplicas: 4, TargetCPUPercent: &cpu,
		},
	}

	// Render: numInstances "has no effect for services with autoscaling
	// enabled", and a service "retains any existing autoscaling settings
	// unless you add the scaling field" (w4/m694).
	t.Run("numInstances stores the manual count and leaves autoscaling on", func(t *testing.T) {
		got := *initial.DeepCopy()
		changed, err := ApplyBlueprintServiceSpec(&got, appv1alpha1.AppSpec{Replicas: 5}, map[string]BlueprintField{"numInstances": {}})
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
		if !changed || got.Replicas != 5 || !reflect.DeepEqual(got.Autoscaling, initial.Autoscaling) {
			t.Fatalf("changed %v, spec %#v; want the manual count 5 stored and autoscaling %#v as it was", changed, got, initial.Autoscaling)
		}
	})

	t.Run("numInstances is the running count of a service with autoscaling off", func(t *testing.T) {
		got := *initial.DeepCopy()
		got.Autoscaling.Enabled = false // kept by a disable (w4/597)
		kept := got.Autoscaling.DeepCopy()
		if _, err := ApplyBlueprintServiceSpec(&got, appv1alpha1.AppSpec{Replicas: 5}, map[string]BlueprintField{"numInstances": {}}); err != nil {
			t.Fatalf("apply: %v", err)
		}
		if got.Replicas != 5 || !reflect.DeepEqual(got.Autoscaling, kept) {
			t.Fatalf("spec %#v; want replicas 5 beside the kept, turned-off settings %#v", got, kept)
		}
	})

	t.Run("numInstances beside a scaling block is not applied", func(t *testing.T) {
		got := *initial.DeepCopy()
		next := &appv1alpha1.AutoscalingSpec{Enabled: true, MinReplicas: 2, MaxReplicas: 6, TargetCPUPercent: &cpu}
		if _, err := ApplyBlueprintServiceSpec(&got, appv1alpha1.AppSpec{Replicas: 5, Autoscaling: next},
			map[string]BlueprintField{"numInstances": {}, "scaling": {}}); err != nil {
			t.Fatalf("apply: %v", err)
		}
		if got.Replicas != 2 || !reflect.DeepEqual(got.Autoscaling, next) {
			t.Fatalf("spec %#v; want the declared scaling %#v and the manual count 2 kept", got, next)
		}
	})

	t.Run("a manual count already in force is no change beside kept settings", func(t *testing.T) {
		got := *initial.DeepCopy()
		got.Autoscaling.Enabled = false
		changed, err := ApplyBlueprintServiceSpec(&got, appv1alpha1.AppSpec{Replicas: 2}, map[string]BlueprintField{"numInstances": {}})
		if err != nil {
			t.Fatalf("apply: %v", err)
		}
		if changed || got.Autoscaling == nil || got.Autoscaling.MaxReplicas != 4 {
			t.Fatalf("changed %v, spec %#v; want no change and the kept settings", changed, got)
		}
	})

	t.Run("scaling block owns autoscaling without changing omitted manual count", func(t *testing.T) {
		got := *initial.DeepCopy()
		memory := int32(75)
		ApplyBlueprintServiceSpec(&got, appv1alpha1.AppSpec{Autoscaling: &appv1alpha1.AutoscalingSpec{
			Enabled: true, MinReplicas: 2, MaxReplicas: 8, TargetMemoryPercent: &memory,
		}}, map[string]BlueprintField{"scaling": {}})
		if got.Autoscaling == nil || got.Autoscaling.MaxReplicas != 8 || got.Replicas != 2 {
			t.Fatalf("autoscaling block was not applied independently: %#v", got)
		}
	})
}

func TestBlueprintServiceFieldPoliciesHaveKnownOmission(t *testing.T) {
	t.Parallel()
	for _, policy := range BlueprintServiceFieldPolicies {
		if policy.Name == "" || (policy.Omission != BlueprintPreserveOnOmission && policy.Omission != BlueprintClearOnOmission) {
			t.Fatalf("invalid policy: %#v", policy)
		}
	}
}

func TestApplyBlueprintDatabaseSpecPresenceAndConstraints(t *testing.T) {
	t.Parallel()
	initial := appv1alpha1.DatabaseSpec{
		Name:            "orders",
		DatabaseName:    "orders_db",
		DatabaseUser:    "orders_user",
		Plan:            "basic-256mb",
		Version:         "16",
		StorageGB:       10,
		DiskAutoscaling: true,
		Pooler:          true,
		Public:          true,
		IPAllowList:     []appv1alpha1.IPAllowEntry{{CIDR: "10.0.0.0/8"}},
	}

	t.Run("omission leaves an existing database unchanged", func(t *testing.T) {
		got := *initial.DeepCopy()
		changed, err := applyBlueprintDatabaseSpecForTest(&got, appv1alpha1.DatabaseSpec{}, nil)
		if err != nil || changed || !reflect.DeepEqual(got, initial) {
			t.Fatalf("omission = changed %v err %v spec %#v, want unchanged", changed, err, got)
		}
	})

	t.Run("declared empty list disables external access", func(t *testing.T) {
		got := *initial.DeepCopy()
		changed, err := applyBlueprintDatabaseSpecForTest(&got, appv1alpha1.DatabaseSpec{}, map[string]BlueprintField{"ipAllowList": {}})
		if err != nil || !changed || got.IPAllowList != nil || got.Public || got.Plan != initial.Plan {
			t.Fatalf("explicit empty allow list = changed %v err %v spec %#v", changed, err, got)
		}
	})

	t.Run("declared false and none disable database features", func(t *testing.T) {
		got := *initial.DeepCopy()
		changed, err := applyBlueprintDatabaseSpecForTest(&got, appv1alpha1.DatabaseSpec{}, map[string]BlueprintField{
			"storageAutoscalingEnabled": {}, "connectionPool": {},
		})
		if err != nil || !changed || got.DiskAutoscaling || got.Pooler {
			t.Fatalf("explicit disables = changed %v err %v spec %#v", changed, err, got)
		}
	})

	t.Run("immutable and shrink transitions name the offending field", func(t *testing.T) {
		got := *initial.DeepCopy()
		_, err := applyBlueprintDatabaseSpecForTest(&got, appv1alpha1.DatabaseSpec{DatabaseName: "other"}, map[string]BlueprintField{"databaseName": {}})
		if conflict, ok := err.(*BlueprintFieldConflictError); !ok || conflict.Path != "databaseName" {
			t.Fatalf("immutable databaseName error = %v", err)
		}
		_, err = applyBlueprintDatabaseSpecForTest(&got, appv1alpha1.DatabaseSpec{StorageGB: 5}, map[string]BlueprintField{"diskSizeGB": {}})
		if conflict, ok := err.(*BlueprintFieldConflictError); !ok || conflict.Path != "diskSizeGB" {
			t.Fatalf("shrink error = %v", err)
		}
		_, err = applyBlueprintDatabaseSpecForTest(&got, appv1alpha1.DatabaseSpec{}, map[string]BlueprintField{"diskSizeGB": {}})
		if conflict, ok := err.(*BlueprintFieldConflictError); !ok || conflict.Path != "diskSizeGB" {
			t.Fatalf("explicit zero disk error = %v", err)
		}
	})
}

// A refused database sync names the manifest field that caused it. The
// admission underneath reports its own field vocabulary (enableDiskAutoscaling
// for the manifest's storageAutoscalingEnabled), and a refusal can be caused
// by a field the file never declared: a plan change that strands kept
// autoscaling, pooling, or replicas. The conflict remaps the admission's
// field onto the manifest's, and falls back to a declared plan when the
// cause is undeclared — so the path always names something the file did,
// and the remedy beside it fits what the request did.
func TestBlueprintDatabaseConflictNamesTheDeclaringField(t *testing.T) {
	t.Parallel()
	paid := appv1alpha1.DatabaseSpec{
		Name: "orders", DatabaseName: "orders_db", DatabaseUser: "orders_user",
		Plan: "basic-256mb", Version: "16", StorageGB: 10,
		DiskAutoscaling: true, Pooler: true,
	}
	free := appv1alpha1.DatabaseSpec{
		Name: "orders", Plan: "free", Version: "16", StorageGB: 1,
	}
	withReplica := appv1alpha1.DatabaseSpec{
		Name: "orders", DatabaseName: "orders_db", DatabaseUser: "orders_user",
		Plan: "basic-1gb", Version: "16", StorageGB: 10,
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "ro"}},
	}
	for _, tc := range []struct {
		name   string
		live   appv1alpha1.DatabaseSpec
		want   appv1alpha1.DatabaseSpec
		fields map[string]BlueprintField
		path   string
	}{
		{"a plan change stranding kept autoscaling", paid, appv1alpha1.DatabaseSpec{Plan: "free"}, map[string]BlueprintField{"plan": {}}, "plan"},
		{"a plan change stranding a replica", withReplica, appv1alpha1.DatabaseSpec{Plan: "basic-256mb"}, map[string]BlueprintField{"plan": {}}, "plan"},
		{"a step-violating growth", paid, appv1alpha1.DatabaseSpec{StorageGB: 12}, map[string]BlueprintField{"diskSizeGB": {}}, "diskSizeGB"},
		{"declared autoscaling on the free plan", free, appv1alpha1.DatabaseSpec{DiskAutoscaling: true}, map[string]BlueprintField{"storageAutoscalingEnabled": {}}, "storageAutoscalingEnabled"},
		{"declared pooling on the free plan", free, appv1alpha1.DatabaseSpec{Pooler: true}, map[string]BlueprintField{"connectionPool": {}}, "connectionPool"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := *tc.live.DeepCopy()
			_, err := applyBlueprintDatabaseSpecForTest(&got, tc.want, tc.fields)
			conflict, ok := err.(*BlueprintFieldConflictError)
			if !ok || conflict.Path != tc.path {
				t.Fatalf("conflict = %v, want a conflict on %q", err, tc.path)
			}
		})
	}
}

func TestParseBlueprintDatabaseMapsAutoscalingAndPooler(t *testing.T) {
	t.Parallel()
	enabled := true
	parsed, err := parseDatabase(bexDatabase{
		Name: "orders", StorageAutoscalingEnabled: &enabled, ConnectionPool: "pgbouncer",
	})
	if err != nil {
		t.Fatalf("parseDatabase: %v", err)
	}
	if parsed.spec.Plan != "basic-256mb" || !parsed.spec.DiskAutoscaling || !parsed.spec.Pooler {
		t.Fatalf("database mapping = %#v", parsed.spec)
	}
	parsed, err = parseDatabase(bexDatabase{Name: "orders", ConnectionPool: "none"})
	if err != nil || parsed.spec.Pooler {
		t.Fatalf("connectionPool none = %#v, err %v", parsed.spec, err)
	}
}

func TestApplyBlueprintKeyValueSpecPresence(t *testing.T) {
	t.Parallel()
	initial := appv1alpha1.KeyValueSpec{
		Plan:            "starter",
		MaxmemoryPolicy: "allkeys-lru",
		PersistenceMode: "journal-snapshot",
		Public:          true,
		IPAllowList:     []appv1alpha1.IPAllowEntry{{CIDR: "192.0.2.0/24"}},
	}
	got := *initial.DeepCopy()
	if changed := ApplyBlueprintKeyValueSpec(&got, appv1alpha1.KeyValueSpec{}, nil); changed || !reflect.DeepEqual(got, initial) {
		t.Fatalf("omitted Key Value fields changed spec: %#v", got)
	}
	if changed := ApplyBlueprintKeyValueSpec(&got, appv1alpha1.KeyValueSpec{PersistenceMode: "off"}, map[string]BlueprintField{"persistenceMode": {}}); !changed || got.PersistenceMode != "off" || got.Plan != "starter" {
		t.Fatalf("declared persistence mode did not apply narrowly: %#v", got)
	}
}

func TestParseBlueprintServiceMapsDockerAndStaticFields(t *testing.T) {
	t.Parallel()
	docker, _, err := parseService(blueprintParseOverrides{}, bexService{
		Name: "api", Type: "web", Runtime: "docker", Repo: "https://example.test/api.git", DockerCommand: "./serve",
	})
	if err != nil || docker.StartCommand != "./serve" {
		t.Fatalf("docker command = %#v, err %v", docker, err)
	}
	static, _, err := parseService(blueprintParseOverrides{}, bexService{
		Name: "site", Type: "web", Runtime: "static", Repo: "https://example.test/site.git", StaticPublishPath: "dist",
		Domains:               []string{"site.example.test"},
		RenderSubdomainPolicy: "disabled",
		Routes:                []StaticRouteView{{Type: "rewrite", Source: "/*", Destination: "/index.html"}},
		Headers:               []StaticHeaderView{{Path: "/*", Name: "X-Frame-Options", Value: "DENY"}},
	})
	if err != nil || static.SubdomainPolicy != "disabled" || len(static.Hosts) != 1 || len(static.Routes) != 1 || len(static.Headers) != 1 {
		t.Fatalf("static fields = %#v, err %v", static, err)
	}
	// w5/080: a prebuilt image's command is a container command too.
	image, _, err := parseService(blueprintParseOverrides{}, bexService{Name: "api", Type: "web", Runtime: "image", Image: &bexImage{URL: "nginx:1"}, DockerCommand: "nginx -g 'daemon off;'"})
	if err != nil || image.StartCommand != "nginx -g 'daemon off;'" {
		t.Fatalf("image dockerCommand = %#v, err %v", image, err)
	}
	if _, _, err := parseService(blueprintParseOverrides{}, bexService{Name: "api", Type: "web", Runtime: "node", Repo: "https://example.test/api.git", DockerCommand: "npm start"}); err == nil {
		t.Fatal("dockerCommand on a native runtime was accepted")
	}
	if _, _, err := parseService(blueprintParseOverrides{}, bexService{Name: "worker", Type: "worker", Runtime: "image", Image: &bexImage{URL: "nginx:1"}, IPAllowList: []bexIPEntry{{Source: "192.0.2.0/24"}}}); err == nil {
		t.Fatal("worker ipAllowList was accepted even though it has no ingress")
	}
	// w4/m695: Render's scaling fields apply to background workers too.
	cpu := int32(60)
	worker, _, err := parseService(blueprintParseOverrides{}, bexService{Name: "worker", Type: "worker", Runtime: "image", Image: &bexImage{URL: "nginx:1"}, Scaling: &bexScaling{MinInstances: 1, MaxInstances: 2, TargetCPUPercent: &cpu}})
	if err != nil || worker.Autoscaling == nil || worker.Autoscaling.MaxInstances != 2 {
		t.Fatalf("worker scaling = %#v, err %v; want the declared range", worker.Autoscaling, err)
	}
}

func TestParseBlueprintServiceRejectsUnsupportedFieldsAndUsesXBexBuilder(t *testing.T) {
	t.Parallel()
	parsed, _, err := parseService(blueprintParseOverrides{}, bexService{
		Name: "api", Type: "web", Runtime: "docker", Repo: "https://example.test/api.git",
		XBex: &bexExtension{Builder: "dockerfile"},
	})
	if err != nil || parsed.Builder != "dockerfile" {
		t.Fatalf("x-bex.builder = %q, err %v", parsed.Builder, err)
	}
	if _, _, err := parseService(blueprintParseOverrides{}, bexService{
		Name: "api", Type: "web", Runtime: "docker", Repo: "https://example.test/api.git", Builder: "dockerfile",
	}); err == nil {
		t.Fatal("unnamespaced builder was accepted")
	}
	checked, _, err := parseService(blueprintParseOverrides{}, bexService{
		Name: "api", Type: "web", Runtime: "docker", Repo: "https://example.test/api.git", AutoDeployTrigger: "checksPass",
	})
	if err != nil || deref(checked.AutoDeploy) != true || deref(checked.AutoDeployChecksPass) != true {
		t.Fatalf("checksPass = autoDeploy %v checksPass %v, err %v; want the checks-gated trigger (w1/m181)", deref(checked.AutoDeploy), deref(checked.AutoDeployChecksPass), err)
	}
}

func TestParseBlueprintServiceTranslatesDeprecatedDomain(t *testing.T) {
	t.Parallel()
	parsed, _, err := parseService(blueprintParseOverrides{}, bexService{
		Name: "api", Type: "web", Runtime: "docker", Repo: "https://example.test/api.git", Domain: "api.example.test",
	})
	if err != nil || !reflect.DeepEqual(parsed.Hosts, []string{"api.example.test"}) {
		t.Fatalf("domain translation = %#v, err %v", parsed.Hosts, err)
	}
}

// w5/m265: a fromDatabase reference reads the database's current default
// credential, so a sync after a rotation re-points it at the new default.
func TestResolveDatabaseReferenceFollowsTheDefaultCredential(t *testing.T) {
	t.Parallel()
	rotated := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders"}}
	rotated.Spec.Users = []appv1alpha1.DatabaseUser{{Name: "rotated", SecretName: "s"}}
	for _, tc := range []struct {
		db   *appv1alpha1.Database
		want string
	}{
		{&appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-orders"}}, "dpg-orders-app"},
		// Rotated but not yet applied by the operator: still CNPG's Secret.
		{func() *appv1alpha1.Database { d := rotated.DeepCopy(); d.Spec.DefaultUser = "rotated"; return d }(), "dpg-orders-app"},
		{func() *appv1alpha1.Database {
			d := rotated.DeepCopy()
			d.Spec.DefaultUser = "rotated"
			d.Status.SecretName = "dpg-orders-default-app"
			return d
		}(), "dpg-orders-default-app"},
	} {
		value, err := resolveDatabaseRef(bexEnvVar{Key: "DATABASE_URL", FromDatabase: &bexFromRef{
			Name: "orders", Property: "connectionString",
		}}, map[string]databaseRef{"orders": databaseRefOf(tc.db)})
		if err != nil {
			t.Fatalf("resolveDatabaseRef: %v", err)
		}
		if got := value.ValueFrom.SecretKeyRef; got.Name != tc.want || got.Key != "uri" {
			t.Errorf("reference = %#v, want %s uri", got, tc.want)
		}
	}
}

func TestResolveDatabasePoolerReferenceStaysSecretBacked(t *testing.T) {
	t.Parallel()
	value, err := resolveDatabaseRef(bexEnvVar{Key: "DATABASE_POOL_URL", FromDatabase: &bexFromRef{
		Name: "orders", Property: "connectionPoolString",
	}}, map[string]databaseRef{"orders": {id: "dpg-orders", secret: "dpg-orders-default-app"}})
	if err != nil {
		t.Fatalf("resolveDatabaseRef: %v", err)
	}
	if value.ValueFrom == nil || value.ValueFrom.SecretKeyRef == nil || value.ValueFrom.SecretKeyRef.Name != "dpg-orders-pooler-app" || value.ValueFrom.SecretKeyRef.Key != "uri" {
		t.Fatalf("pooled reference = %#v, want pooler Secret uri ref", value)
	}
	// w8-routine/440: each credential has its own pooled Secret too, so a
	// rotation re-points a pooled reference on the next sync.
	value, err = resolveDatabaseRef(bexEnvVar{Key: "DATABASE_POOL_URL", FromDatabase: &bexFromRef{
		Name: "orders", Property: "connectionPoolString",
	}}, map[string]databaseRef{"orders": {id: "dpg-orders", secret: appv1alpha1.CredentialConnectionSecretName("dpg-orders", "dpg-orders-user-rot")}})
	if err != nil || value.ValueFrom.SecretKeyRef.Name != "dpg-orders-pooler-rot-app" {
		t.Fatalf("pooled reference of a rotated credential = %#v, %v; want dpg-orders-pooler-rot-app", value, err)
	}

	_, err = parseStack(DeployRequest{Manifest: `
databases:
  - name: orders
services:
  - name: api
    image: {url: nginx}
    envVars:
      - key: DATABASE_POOL_URL
        fromDatabase: {name: orders, property: connectionPoolString}
`})
	if err == nil {
		t.Fatal("connectionPoolString without pgbouncer was accepted")
	}
}

func applyBlueprintDatabaseSpecForTest(dst *appv1alpha1.DatabaseSpec, want appv1alpha1.DatabaseSpec, fields map[string]BlueprintField) (bool, error) {
	db := &appv1alpha1.Database{Spec: *dst.DeepCopy()}
	changed, err := ApplyBlueprintDatabaseSpec(db, want, fields, blueprintTestNow)
	*dst = db.Spec
	return changed, err
}

// A replica restarted on its own carries a restart stamp the Blueprint cannot
// name (w5/m1055). Declaring the same replicas again changes nothing, and a
// changed set keeps the stamp of every replica it keeps, so a sync never
// restarts a replica it leaves in place.
func TestBlueprintReadReplicasKeepTheirRestartStamps(t *testing.T) {
	const stamp = "2026-12-21T10:00:00.5Z"
	fields := map[string]BlueprintField{"readReplicas": {}}
	dst := appv1alpha1.DatabaseSpec{
		Plan:         "basic-1gb",
		StorageGB:    10,
		RestartedAt:  "2026-12-20T10:00:00Z",
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a", RestartedAt: stamp}, {Name: "b"}},
	}
	changed, err := applyBlueprintDatabaseSpecForTest(&dst, appv1alpha1.DatabaseSpec{
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "b"}},
	}, fields)
	if err != nil || changed {
		t.Fatalf("re-declaring the same replicas = changed %t, %v; want no change", changed, err)
	}
	if got := dst.ReadReplicas[0].RestartedAt; got != stamp {
		t.Fatalf("replica a's restart stamp = %q, want %q", got, stamp)
	}

	changed, err = applyBlueprintDatabaseSpecForTest(&dst, appv1alpha1.DatabaseSpec{
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "a"}, {Name: "c"}},
	}, fields)
	if err != nil || !changed {
		t.Fatalf("replacing replica b = changed %t, %v; want a change", changed, err)
	}
	want := []appv1alpha1.DatabaseReadReplica{{Name: "a", RestartedAt: stamp}, {Name: "c"}}
	if !slices.Equal(dst.ReadReplicas, want) {
		t.Fatalf("replicas = %+v, want %+v", dst.ReadReplicas, want)
	}
}

// A Blueprint matches replicas by name, as Render's does (w6/m1160): naming a
// renamed replica's new name keeps it under its key, and naming its former
// name removes it and adds a new replica with a key of its own.
func TestBlueprintReadReplicasKeepTheirKeys(t *testing.T) {
	fields := map[string]BlueprintField{"readReplicas": {}}
	dst := appv1alpha1.DatabaseSpec{Plan: "basic-1gb", StorageGB: 10,
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "reports", Key: "east"}}}
	changed, err := applyBlueprintDatabaseSpecForTest(&dst, appv1alpha1.DatabaseSpec{
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "reports"}},
	}, fields)
	if err != nil || changed || dst.ReadReplicas[0].Key != "east" {
		t.Fatalf("declaring the new name = %+v, changed %t, %v; want it kept under its key", dst.ReadReplicas, changed, err)
	}
	changed, err = applyBlueprintDatabaseSpecForTest(&dst, appv1alpha1.DatabaseSpec{
		ReadReplicas: []appv1alpha1.DatabaseReadReplica{{Name: "east"}},
	}, fields)
	if err != nil || !changed {
		t.Fatalf("declaring the former name = changed %t, %v; want a change", changed, err)
	}
	if want := []appv1alpha1.DatabaseReadReplica{{Name: "east", Key: "east-2"}}; !slices.Equal(dst.ReadReplicas, want) {
		t.Fatalf("replicas = %+v, want a new replica with a key of its own %+v", dst.ReadReplicas, want)
	}
}

// A Dockerfile-built service switched to the buildpack spelling (runtime
// docker beside x-bex.builder buildpack) changes the build strategy, but
// neither half alone does: the runtime probe still reads a Dockerfile build
// with the live builder, the builder probe still reads one with the live
// runtime, and x-bex itself applies nothing. The plan named an update with
// no changed fields beside it; it names the strategy's fields.
func TestBlueprintServicePlanNamesABuildpackSwitch(t *testing.T) {
	const deployed = `services:
  - name: api
    type: web
    runtime: docker
    repo: https://github.com/bex-co/api
    branch: main
`
	const planned = `services:
  - name: api
    type: web
    runtime: docker
    repo: https://github.com/bex-co/api
    branch: main
    x-bex:
      builder: buildpack
`
	svc, ctx := newRefsPlanService(t, deployed)
	api := planAction(t, planActionsForTest(ctx, t, svc, planned), "api")
	if api.Operation != BlueprintPlanUpdate || !slices.Equal(fieldPaths(api.ChangedFields), []string{"builder", "runtime"}) {
		t.Fatalf("api plan = %+v, want an update of builder and runtime", api)
	}
}
