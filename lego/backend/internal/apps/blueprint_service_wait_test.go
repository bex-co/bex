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
	"strings"
	"testing"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w6/189: a Blueprint sync that creates two services where one references the
// other through fromService (host, hostport, port, or envVarKey — literal,
// generated, or platform) stamps AnnotationWaitForServices on the consumer's
// very first write with the target's App CR name so the operator holds the
// consumer's first release until the target is live.
func TestBlueprintFromServiceStampsWaitForServices(t *testing.T) {
	cases := []struct {
		name   string
		envVar string
	}{
		{"host", `fromService: {name: backend, type: pserv, property: host}`},
		{"hostport", `fromService: {name: backend, type: pserv, property: hostport}`},
		{"port", `fromService: {name: backend, type: pserv, property: port}`},
		{"literal envVarKey", `fromService: {name: backend, type: pserv, envVarKey: SHARED_KEY}`},
		{"generated envVarKey", `fromService: {name: backend, type: pserv, envVarKey: GEN_SECRET}`},
		{"platform envVarKey", `fromService: {name: backend, type: pserv, envVarKey: RENDER_SERVICE_NAME}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			manifest := `
services:
  - name: consumer
    type: worker
    runtime: image
    image: {url: "consumer:1"}
    envVars:
      - key: DEP
        ` + tc.envVar + `
  - name: backend
    type: pserv
    runtime: image
    image: {url: "backend:1"}
    envVars:
      - {key: PORT, value: "9000"}
      - {key: SHARED_KEY, value: "abc"}
      - {key: GEN_SECRET, generateValue: true}
`
			rec := &recordingStore{}
			copyLog := &copyLog{}
			svc, _ := connectionService(t)
			svc.Store = rec
			svc.EnvSeeder = loggingSeeder{copyLog}
			svc.EnvCopier = loggingCopier{log: copyLog}
			if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: manifest}); err != nil {
				t.Fatalf("DeployStack: %v", err)
			}
			if len(rec.appCreates) != 2 || len(rec.deployCalls) != 0 {
				t.Fatalf("creates = %d, redeploys = %+v; want 2 creates and no redeploy", len(rec.appCreates), rec.deployCalls)
			}
			backend := getTenantApp(t, svc.Client, connOwner, "backend")
			consumer := getTenantApp(t, svc.Client, connOwner, "consumer")
			if got := backend.Annotations[appv1alpha1.AnnotationWaitForServices]; got != "" {
				t.Errorf("backend wait-for-services = %q, want empty", got)
			}
			if got := consumer.Annotations[appv1alpha1.AnnotationWaitForServices]; got != backend.Name {
				t.Errorf("consumer wait-for-services = %q, want %q", got, backend.Name)
			}
		})
	}
}

// w6/189: mutually referencing services (a <-> b) must not wait on each other
// (which would deadlock their first deploy), while both still wait on any
// acyclic downstream dependency (c) they reference.
func TestBlueprintServiceWaitExcludesCyclesKeepsAcyclicDeps(t *testing.T) {
	const manifest = `
services:
  - name: a
    type: web
    runtime: image
    image: {url: "a:1"}
    envVars:
      - {key: B_HOST, fromService: {name: b, type: web, property: host}}
      - {key: C_HOST, fromService: {name: c, type: pserv, property: host}}
  - name: b
    type: web
    runtime: image
    image: {url: "b:1"}
    envVars:
      - {key: A_HOST, fromService: {name: a, type: web, property: host}}
      - {key: C_HOST, fromService: {name: c, type: pserv, property: host}}
  - name: c
    type: pserv
    runtime: image
    image: {url: "c:1"}
`
	rec := &recordingStore{}
	svc, _ := connectionService(t)
	svc.Store = rec
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: manifest}); err != nil {
		t.Fatalf("DeployStack: %v", err)
	}
	a := getTenantApp(t, svc.Client, connOwner, "a")
	b := getTenantApp(t, svc.Client, connOwner, "b")
	c := getTenantApp(t, svc.Client, connOwner, "c")

	if got := a.Annotations[appv1alpha1.AnnotationWaitForServices]; got != c.Name {
		t.Errorf("a wait-for-services = %q, want %q only (not b)", got, c.Name)
	}
	if got := b.Annotations[appv1alpha1.AnnotationWaitForServices]; got != c.Name {
		t.Errorf("b wait-for-services = %q, want %q only (not a)", got, c.Name)
	}
	if got := c.Annotations[appv1alpha1.AnnotationWaitForServices]; got != "" {
		t.Errorf("c wait-for-services = %q, want empty", got)
	}
}

// w6/189: a multi-service chain (modeled on Render's temporal Blueprint)
// creates dependencies before consumers and stamps each consumer's direct
// same-sync dependencies, while a repeat unchanged sync remains a no-op and
// adding a new dependency stamps only the new target.
func TestBlueprintServiceWaitChainAndResyncBehavior(t *testing.T) {
	const initial = `
services:
  - name: worker
    type: pserv
    runtime: image
    image: {url: "worker:1"}
    envVars:
      - {key: DEPENDS_ON_HISTORY, fromService: {name: history, type: pserv, property: host}}
      - {key: FRONTEND_HOST, fromService: {name: frontend, type: pserv, property: host}}
  - name: history
    type: pserv
    runtime: image
    image: {url: "history:1"}
    envVars:
      - {key: FRONTEND_HOST, fromService: {name: frontend, type: pserv, property: host}}
  - name: frontend
    type: pserv
    runtime: image
    image: {url: "frontend:1"}
`
	rec := &recordingStore{}
	svc, _ := connectionService(t)
	svc.Store = rec
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: initial}); err != nil {
		t.Fatalf("initial DeployStack: %v", err)
	}
	frontend := getTenantApp(t, svc.Client, connOwner, "frontend")
	history := getTenantApp(t, svc.Client, connOwner, "history")
	worker := getTenantApp(t, svc.Client, connOwner, "worker")

	if got := frontend.Annotations[appv1alpha1.AnnotationWaitForServices]; got != "" {
		t.Errorf("frontend wait-for-services = %q, want empty", got)
	}
	if got := history.Annotations[appv1alpha1.AnnotationWaitForServices]; got != frontend.Name {
		t.Errorf("history wait-for-services = %q, want %q", got, frontend.Name)
	}
	wantWorker := strings.Join([]string{history.Name, frontend.Name}, ",")
	if got := worker.Annotations[appv1alpha1.AnnotationWaitForServices]; got != wantWorker {
		t.Errorf("worker wait-for-services = %q, want %q", got, wantWorker)
	}

	// Unchanged re-sync must open zero redeploys.
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: initial}); err != nil {
		t.Fatalf("unchanged re-sync: %v", err)
	}
	if len(rec.deployCalls) != 0 {
		t.Fatalf("unchanged re-sync opened redeploys: %+v", rec.deployCalls)
	}

	// Re-sync adding a brand-new dependency referenced by frontend stamps it on frontend.
	const added = initial + `
  - name: es
    type: pserv
    runtime: image
    image: {url: "es:1"}
`
	withES := strings.Replace(added,
		"  - name: frontend\n    type: pserv\n    runtime: image\n    image: {url: \"frontend:1\"}",
		"  - name: frontend\n    type: pserv\n    runtime: image\n    image: {url: \"frontend:1\"}\n    envVars:\n      - {key: ES_HOST, fromService: {name: es, type: pserv, property: host}}",
		1)
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: withES}); err != nil {
		t.Fatalf("re-sync adding es: %v", err)
	}
	es := getTenantApp(t, svc.Client, connOwner, "es")
	frontend = getTenantApp(t, svc.Client, connOwner, "frontend")
	if got := frontend.Annotations[appv1alpha1.AnnotationWaitForServices]; got != es.Name {
		t.Errorf("updated frontend wait-for-services = %q, want %q", got, es.Name)
	}
}

func consumerManifest(refs, extra string) string {
	return `
services:
  - name: consumer
    type: worker
    runtime: image
    image: {url: "consumer:1"}
    envVars:
` + refs + `  - name: backend
    type: pserv
    runtime: image
    image: {url: "backend:1"}
` + extra
}

const consumerCacheService = `  - name: cache
    type: pserv
    runtime: image
    image: {url: "cache:1"}
`

// w6/189 follow-up: the wait-for annotation tracks the CURRENT manifest on
// every spec-changing sync. Adding a second dependency keeps the still-creating
// first one (overwrite-with-new-only would drop it and let the consumer
// deploy early), and replacing a reference with a literal drops it (write-only
// would leave a stale entry that stalls the consumer on an unreferenced
// service).
func TestBlueprintServiceWaitTracksCurrentManifest(t *testing.T) {
	backendRef := "      - {key: BACKEND_HOST, fromService: {name: backend, type: pserv, property: host}}\n"
	cacheRef := "      - {key: CACHE_HOST, fromService: {name: cache, type: pserv, property: host}}\n"
	svc, _ := connectionService(t)
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: consumerManifest(backendRef, "")}); err != nil {
		t.Fatalf("initial DeployStack: %v", err)
	}
	backend := getTenantApp(t, svc.Client, connOwner, "backend")
	consumer := getTenantApp(t, svc.Client, connOwner, "consumer")
	if got := consumer.Annotations[appv1alpha1.AnnotationWaitForServices]; got != backend.Name {
		t.Fatalf("after first sync wait-for-services = %q, want %q", got, backend.Name)
	}

	// A second sync that adds a brand-new cache service and a dependency on it
	// keeps the still-creating backend entry.
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: consumerManifest(backendRef+cacheRef, consumerCacheService)}); err != nil {
		t.Fatalf("re-sync adding cache: %v", err)
	}
	cache := getTenantApp(t, svc.Client, connOwner, "cache")
	wantBoth := strings.Join([]string{backend.Name, cache.Name}, ",")
	consumer = getTenantApp(t, svc.Client, connOwner, "consumer")
	if got := consumer.Annotations[appv1alpha1.AnnotationWaitForServices]; got != wantBoth {
		t.Fatalf("after adding cache wait-for-services = %q, want %q", got, wantBoth)
	}

	// An unchanged re-sync preserves the in-flight wait.
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: consumerManifest(backendRef+cacheRef, consumerCacheService)}); err != nil {
		t.Fatalf("unchanged re-sync: %v", err)
	}
	consumer = getTenantApp(t, svc.Client, connOwner, "consumer")
	if got := consumer.Annotations[appv1alpha1.AnnotationWaitForServices]; got != wantBoth {
		t.Fatalf("after unchanged re-sync wait-for-services = %q, want %q", got, wantBoth)
	}

	// Replacing the backend reference with a literal drops it, keeping only
	// cache. (An explicit envVars block only upserts, so dropping the key
	// would leave the spec — and the wait — untouched.)
	backendLiteral := "      - {key: BACKEND_HOST, value: \"http://localhost:9000\"}\n"
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: consumerManifest(backendLiteral+cacheRef, consumerCacheService)}); err != nil {
		t.Fatalf("re-sync replacing backend ref with literal: %v", err)
	}
	consumer = getTenantApp(t, svc.Client, connOwner, "consumer")
	if got := consumer.Annotations[appv1alpha1.AnnotationWaitForServices]; got != cache.Name {
		t.Fatalf("after replacing backend ref wait-for-services = %q, want %q", got, cache.Name)
	}

	// Replacing the last reference with a literal clears the annotation
	// entirely.
	cacheLiteral := "      - {key: CACHE_HOST, value: \"http://localhost:9001\"}\n"
	if _, err := svc.DeployStack(ownershipCtx(), DeployRequest{Manifest: consumerManifest(backendLiteral+cacheLiteral, consumerCacheService)}); err != nil {
		t.Fatalf("re-sync replacing last ref with literal: %v", err)
	}
	consumer = getTenantApp(t, svc.Client, connOwner, "consumer")
	if got := consumer.Annotations[appv1alpha1.AnnotationWaitForServices]; got != "" {
		t.Fatalf("after removing last ref wait-for-services = %q, want empty", got)
	}
}
