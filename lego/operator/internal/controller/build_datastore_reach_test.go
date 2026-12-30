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

package controller

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"
	"testing"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w8/m129: Render's free-plan recipe runs `manage.py migrate` in the build
// against the fromDatabase DATABASE_URL. These tests pin the two halves bex
// needs and the boundary the user decision kept: the value reaches the build
// only through the mounted env Secret, and the build reaches its own
// workspace's datastores and nothing in another workspace.

const (
	reachBuildNs = "bex-build"
	wsA          = "tea-aaaaaaaaaaaaaaaaaaaa"
	wsB          = "tea-bbbbbbbbbbbbbbbbbbbb"
	dbURI        = "postgresql://app:s3cr3t-pw@dpg-one-rw.tea-aaaaaaaaaaaaaaaaaaaa.svc:5432/app"
)

func reachScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	return scheme
}

// reachApp is a source-built service in ws's own namespace whose DATABASE_URL
// comes from a fromDatabase reference, as a Blueprint writes it.
func reachApp(name, ws string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: ws, UID: types.UID("uid-" + name + "-" + ws),
			Labels: map[string]string{labelWorkspace: ws},
		},
		Spec: appv1alpha1.AppSpec{
			Repo: "https://github.com/render-examples/django", Runtime: "python",
			BuildCommand: "./build.sh", StartCommand: "gunicorn mysite.wsgi",
			Env: []appv1alpha1.EnvVar{
				{Name: "DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "dpg-one-app", Key: "uri"}}},
				{Name: "PYTHON_VERSION", Value: "3.12.11"},
			},
		},
	}
}

func reachReconciler(t *testing.T, objs ...client.Object) (*AppReconciler, client.Client) {
	t.Helper()
	cl := fake.NewClientBuilder().WithScheme(reachScheme(t)).WithObjects(objs...).Build()
	return &AppReconciler{Client: cl, BuildClient: cl, Scheme: cl.Scheme(), BuildNamespace: reachBuildNs}, cl
}

// DATABASE_URL arrives through the merged env Secret the build mounts; neither
// the native nor the Dockerfile build Job carries the value anywhere in its
// spec (env, args, scripts, generated Dockerfile).
func TestBuildEnvCarriesFromDatabaseThroughTheMountOnly(t *testing.T) {
	app := reachApp("mysite", wsA)
	r, cl := reachReconciler(t, envSecret(wsA, "dpg-one-app", map[string]string{"uri": dbURI, "password": "s3cr3t-pw"}))
	ctx := context.Background()

	for _, builder := range []string{build.BuilderNative, build.BuilderDockerfile} {
		t.Run(builder, func(t *testing.T) {
			literals := buildEnv(builder, app.Spec.Env)
			for _, e := range literals {
				if e.Name == "DATABASE_URL" {
					t.Fatalf("DATABASE_URL must not be a build literal: %+v", e)
				}
			}
			projectLiterals := literals
			if builder != build.BuilderNative {
				projectLiterals = nil
			}
			inputs, err := r.projectBuildInputs(ctx, app, reachBuildNs, projectLiterals)
			if err != nil {
				t.Fatal(err)
			}
			merged := readSecret(t, cl, reachBuildNs, inputs.envSecret)
			if got := string(merged.Data["DATABASE_URL"]); got != dbURI {
				t.Fatalf("merged build env DATABASE_URL = %q, want the connection Secret's uri", got)
			}
			if _, leaked := merged.Data["password"]; leaked {
				t.Fatal("only the referenced key may enter the build env, not the whole connection Secret")
			}

			job := build.BuildJob(build.Options{
				Repo: app.Spec.Repo, Ref: "main", Name: app.Name, AppUID: string(app.UID),
				Registry: "zot:5000", Revision: "gen-1", Namespace: reachBuildNs, AppNamespace: app.Namespace,
				Workspace: wsA, Builder: builder, Runtime: app.Spec.Runtime,
				BuildCommand: app.Spec.BuildCommand, StartCommand: app.Spec.StartCommand,
				BuildEnv: literals, RuntimeEnvSecret: inputs.envSecret, NativeEnvRevision: inputs.revision,
			}, "zot:5000/mysite:gen-1")
			raw, err := json.Marshal(job)
			if err != nil {
				t.Fatal(err)
			}
			for _, secret := range []string{dbURI, "s3cr3t-pw"} {
				if strings.Contains(string(raw), secret) {
					t.Fatalf("the build Job spec carries a connection-string literal (%q)", secret)
				}
			}
			mounted := false
			for _, v := range job.Spec.Template.Spec.Volumes {
				if v.Secret != nil && v.Secret.SecretName == inputs.envSecret {
					mounted = true
				}
			}
			if !mounted {
				t.Fatalf("the build Job does not mount the merged env Secret %s", inputs.envSecret)
			}
		})
	}
}

// A Blueprint creates the database and the service together: until CNPG has
// written the connection Secret, the build waits rather than running a migrate
// with no DATABASE_URL. A protected Secret or a missing key fails the build.
func TestReadBuildEnvRefsContract(t *testing.T) {
	ctx := context.Background()
	app := reachApp("mysite", wsA)

	r, _ := reachReconciler(t)
	if _, err := r.readBuildEnvRefs(ctx, app, buildEnvRefs(app)); !errors.Is(err, errBuildEnvRefPending) {
		t.Fatalf("missing connection Secret: err = %v, want errBuildEnvRefPending", err)
	}

	protected := envSecret(wsA, "dpg-one-app", map[string]string{"uri": dbURI})
	protected.Labels = map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount}
	r, _ = reachReconciler(t, protected)
	if _, err := r.readBuildEnvRefs(ctx, app, buildEnvRefs(app)); err == nil || errors.Is(err, errBuildEnvRefPending) {
		t.Fatalf("protected Secret: err = %v, want a hard refusal", err)
	}

	r, _ = reachReconciler(t, envSecret(wsA, "dpg-one-app", map[string]string{"host": "x"}))
	_, err := r.readBuildEnvRefs(ctx, app, buildEnvRefs(app))
	if err == nil || errors.Is(err, errBuildEnvRefPending) {
		t.Fatalf("missing key: err = %v, want a hard failure", err)
	}

	// A later duplicate wins, like a container's env list; PORT stays the
	// operator's.
	app.Spec.Env = append(app.Spec.Env,
		appv1alpha1.EnvVar{Name: "DATABASE_URL", ValueFrom: &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "dpg-one-app", Key: "host"}}},
		appv1alpha1.EnvVar{Name: "PORT", ValueFrom: &appv1alpha1.EnvVarSource{SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "dpg-one-app", Key: "host"}}},
	)
	r, _ = reachReconciler(t, envSecret(wsA, "dpg-one-app", map[string]string{"uri": dbURI, "host": "dpg-one-rw"}))
	got, err := r.readBuildEnvRefs(ctx, app, buildEnvRefs(app))
	if err != nil {
		t.Fatal(err)
	}
	if string(got["DATABASE_URL"]) != "dpg-one-rw" || got["PORT"] != nil {
		t.Fatalf("refs = %q", got)
	}
}

func TestBuildDatabasePendingHoldsOnlyWhileProvisioning(t *testing.T) {
	ctx := context.Background()
	app := reachApp("mysite", wsA)
	app.Spec.Env = append(app.Spec.Env, appv1alpha1.EnvVar{Name: "REDIS_URL", ValueFrom: &appv1alpha1.EnvVarSource{
		SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "red-one", Key: "uri"}}})
	for phase, wantHold := range map[appv1alpha1.DatabasePhase]bool{
		"": true, appv1alpha1.DBPhasePending: true, appv1alpha1.DBPhaseProvisioning: true,
		appv1alpha1.DBPhaseReady: false, appv1alpha1.DBPhaseUpgrading: false, appv1alpha1.DBPhaseFailed: false,
	} {
		db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-one", Namespace: wsA}}
		db.Status.Phase = phase
		r, _ := reachReconciler(t, db)
		pending, err := r.datastorePending(ctx, app.Namespace, buildEnvRefs(app))
		got := pending.name
		if err != nil {
			t.Fatal(err)
		}
		if (got == "dpg-one") != wantHold {
			t.Errorf("phase %q: pending = %q, want hold=%v", phase, got, wantHold)
		}
	}
	// The pooled Secret names the same Database; no Database at all never holds.
	app.Spec.Env[0].ValueFrom.SecretKeyRef.Name = "dpg-one-pooler-app"
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-one", Namespace: wsA}}
	r, _ := reachReconciler(t, db)
	if pending, _ := r.datastorePending(ctx, app.Namespace, buildEnvRefs(app)); pending.name != "dpg-one" {
		t.Errorf("pooler Secret: pending = %q, want dpg-one", pending.name)
	}
	r, _ = reachReconciler(t)
	if pending, _ := r.datastorePending(ctx, app.Namespace, buildEnvRefs(app)); pending.name != "" {
		t.Errorf("no Database: pending = %q, want none", pending.name)
	}
}

// policyAllows evaluates Kubernetes NetworkPolicy semantics over policies for
// one TCP connection, with every namespace default-deny (bex-build and every
// tenant namespace are): it is allowed only if an egress policy selecting the
// source admits the destination AND an ingress policy selecting the
// destination admits the source.
type endpoint struct {
	ns     string
	labels map[string]string
}

func peerMatches(t *testing.T, peer networkingv1.NetworkPolicyPeer, policyNs string, other endpoint) bool {
	t.Helper()
	if peer.IPBlock != nil {
		t.Fatalf("build reach must never use ipBlock peers: %+v", peer)
	}
	if peer.NamespaceSelector == nil {
		if other.ns != policyNs {
			return false
		}
	} else if !selectorMatches(t, *peer.NamespaceSelector, map[string]string{corev1.LabelMetadataName: other.ns}) {
		return false
	}
	return peer.PodSelector == nil || selectorMatches(t, *peer.PodSelector, other.labels)
}

func selectorMatches(t *testing.T, sel metav1.LabelSelector, set map[string]string) bool {
	t.Helper()
	s, err := metav1.LabelSelectorAsSelector(&sel)
	if err != nil {
		t.Fatal(err)
	}
	return s.Matches(labels.Set(set))
}

func portMatches(ports []networkingv1.NetworkPolicyPort, port int) bool {
	if len(ports) == 0 {
		return true
	}
	for _, p := range ports {
		if p.Port == nil || p.Port.IntValue() == port {
			return true
		}
	}
	return false
}

func policyAllows(t *testing.T, policies []networkingv1.NetworkPolicy, src, dst endpoint, port int) bool {
	t.Helper()
	egress, ingress := false, false
	for _, np := range policies {
		for _, pt := range np.Spec.PolicyTypes {
			switch {
			case pt == networkingv1.PolicyTypeEgress && np.Namespace == src.ns && selectorMatches(t, np.Spec.PodSelector, src.labels):
				for _, rule := range np.Spec.Egress {
					for _, peer := range rule.To {
						if peerMatches(t, peer, np.Namespace, dst) && portMatches(rule.Ports, port) {
							egress = true
						}
					}
				}
			case pt == networkingv1.PolicyTypeIngress && np.Namespace == dst.ns && selectorMatches(t, np.Spec.PodSelector, dst.labels):
				for _, rule := range np.Spec.Ingress {
					for _, peer := range rule.From {
						if peerMatches(t, peer, np.Namespace, src) && portMatches(rule.Ports, port) {
							ingress = true
						}
					}
				}
			}
		}
	}
	return egress && ingress
}

func listPolicies(t *testing.T, cl client.Client) []networkingv1.NetworkPolicy {
	t.Helper()
	var list networkingv1.NetworkPolicyList
	if err := cl.List(context.Background(), &list); err != nil {
		t.Fatal(err)
	}
	return list.Items
}

// buildPod is the labelled pod a BuildKit Job creates for app — taken from the
// real Job template, so the policy and the pod cannot drift apart.
func buildPod(app *appv1alpha1.App) endpoint {
	job := build.BuildJob(build.Options{
		Repo: app.Spec.Repo, Ref: "main", Name: app.Name, AppUID: string(app.UID), Registry: "zot:5000",
		Revision: "gen-1", Namespace: reachBuildNs, AppNamespace: app.Namespace, Workspace: app.Labels[labelWorkspace],
		Builder: build.BuilderDockerfile,
	}, "zot:5000/x:gen-1")
	return endpoint{ns: reachBuildNs, labels: job.Spec.Template.Labels}
}

// The user-approved boundary (m129 unblock record): a build reaches only its
// own workspace's datastores. Two workspaces each run a build with the grant in
// place; every cross-workspace pairing must be denied by construction.
func TestBuildDatastoreReachIsOwnWorkspaceOnly(t *testing.T) {
	ctx := context.Background()
	// Service ids are globally unique, so two workspaces' Apps never share a
	// name in the build namespace (a collision fails closed — see
	// TestBuildDatastoreReachRevocationAndEligibility).
	appA, appB := reachApp("srv-a", wsA), reachApp("srv-b", wsB)
	isolated := reachApp("guarded", wsA)
	isolated.Labels[labelNetworkIsolation] = "evm-prod"
	r, cl := reachReconciler(t, appA, appB, isolated)
	for _, app := range []*appv1alpha1.App{appA, appB, isolated} {
		if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
			t.Fatal(err)
		}
	}
	policies := listPolicies(t, cl)

	pgA := endpoint{ns: wsA, labels: map[string]string{"app.bex.co/component": "database", labelWorkspace: wsA, "cnpg.io/cluster": "dpg-one"}}
	poolerA := endpoint{ns: wsA, labels: map[string]string{"cnpg.io/poolerName": "dpg-one-pooler"}}
	kvA := endpoint{ns: wsA, labels: map[string]string{labelKeyValueInternalProxy: "red-one", labelWorkspace: wsA}}
	pgB := endpoint{ns: wsB, labels: map[string]string{"app.bex.co/component": "database", labelWorkspace: wsB}}
	prodPgA := endpoint{ns: wsA, labels: map[string]string{"app.bex.co/component": "database", labelWorkspace: wsA, labelEnvironment: "evm-prod", labelNetworkIsolation: "evm-prod"}}
	// An HA Postgres's primary and standby, as CNPG labels them (w6/287).
	withRole := func(pg endpoint, role string) endpoint {
		set := maps.Clone(pg.labels)
		set[cnpgInstanceRoleLabel] = role
		return endpoint{ns: pg.ns, labels: set}
	}
	haPrimaryA, standbyA := withRole(pgA, "primary"), withRole(pgA, cnpgReplicaRole)
	prodStandbyA := withRole(prodPgA, cnpgReplicaRole)
	platform := endpoint{ns: "bex-system", labels: map[string]string{"control-plane": "controller-manager"}}
	strangerBuild := endpoint{ns: reachBuildNs, labels: map[string]string{
		appv1alpha1.LabelBuild: "mysite", execution.LabelAppUID: "uid-forged", execution.LabelComponent: "build", labelWorkspace: wsA}}
	publish := endpoint{ns: reachBuildNs, labels: map[string]string{
		labelApp: appA.Name, execution.LabelAppUID: string(appA.UID), execution.LabelComponent: "publish", labelWorkspace: wsA}}

	for _, tc := range []struct {
		name      string
		src, dst  endpoint
		port      int
		wantAllow bool
	}{
		{"A build → A Postgres", buildPod(appA), pgA, pgPort, true},
		{"A build → A PgBouncer", buildPod(appA), poolerA, pgPort, true},
		{"A build → A Key Value", buildPod(appA), kvA, kvPort, true},
		{"A build → A Key Value TLS", buildPod(appA), kvA, kvTLSPort, true},
		{"B build → B Postgres", buildPod(appB), pgB, pgPort, true},
		{"A build → B Postgres (cross-workspace)", buildPod(appA), pgB, pgPort, false},
		{"B build → A Postgres (cross-workspace)", buildPod(appB), pgA, pgPort, false},
		{"A build → A Postgres on a non-datastore port", buildPod(appA), pgA, 8000, false},
		{"A build → A HA Postgres's primary", buildPod(appA), haPrimaryA, pgPort, true},
		{"A build → A HA Postgres's standby", buildPod(appA), standbyA, pgPort, false},
		{"isolated build → its environment's HA standby", buildPod(isolated), prodStandbyA, pgPort, false},
		{"A build → A isolated environment's Postgres", buildPod(appA), prodPgA, pgPort, false},
		{"isolated build → its environment's Postgres", buildPod(isolated), prodPgA, pgPort, true},
		{"isolated build → the workspace's ordinary Postgres", buildPod(isolated), pgA, pgPort, false},
		{"A build → platform namespace", buildPod(appA), platform, pgPort, false},
		{"a build pod with another App lifetime's UID → A Postgres", strangerBuild, pgA, pgPort, false},
		{"A's publish pod → A Postgres", publish, pgA, pgPort, false},
	} {
		if got := policyAllows(t, policies, tc.src, tc.dst, tc.port); got != tc.wantAllow {
			t.Errorf("%s: allowed=%v, want %v", tc.name, got, tc.wantAllow)
		}
	}

	// Structural pins: the egress peer names exactly one namespace — the App's
	// own — by the API-server-owned metadata.name label, and nothing lands in
	// the other workspace's namespace on A's behalf.
	for _, np := range policies {
		if np.Namespace == reachBuildNs {
			for _, rule := range np.Spec.Egress {
				for _, peer := range rule.To {
					ns := peer.NamespaceSelector.MatchLabels[corev1.LabelMetadataName]
					if len(peer.NamespaceSelector.MatchLabels) != 1 || len(peer.NamespaceSelector.MatchExpressions) != 0 || ns != np.Labels[execution.LabelAppNamespace] {
						t.Errorf("%s: egress peer %+v must name exactly the App's own namespace", np.Name, peer.NamespaceSelector)
					}
				}
			}
			continue
		}
		if np.Labels[labelWorkspace] != np.Namespace {
			t.Errorf("%s/%s: an ingress grant must live in its own App's workspace namespace (labels %v)", np.Namespace, np.Name, np.Labels)
		}
	}
}

// reachService is a sibling of type typ and tier in ws's namespace, the way a
// Blueprint's fromService host/hostport target exists beside the building App.
func reachService(name, ws, typ, tier string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: ws, UID: types.UID("uid-" + name + "-" + ws),
			Labels: map[string]string{labelWorkspace: ws, labelAppID: "id-" + name},
		},
		Spec: appv1alpha1.AppSpec{Image: "ghcr.io/acme/" + name, Type: typ, Tier: tier},
	}
}

// newbornPod is a runtime pod of app as its template creates it — taken from the
// real template labels, so the policy and the pod cannot drift apart. It never
// carries the isolation label, which reaches it in place afterwards.
func newbornPod(app *appv1alpha1.App) endpoint {
	return endpoint{ns: app.Namespace, labels: appPodLabels(app, false)}
}

// servingPod is newbornPod once relabelAppPods has reached it.
func servingPod(app *appv1alpha1.App) endpoint {
	return endpoint{ns: app.Namespace, labels: withInPlaceLabels(newbornPod(app).labels, inPlaceLabelsOf(app))}
}

// isolatedIn puts obj in env, isolated as bex-api stamps it.
func isolatedIn[T client.Object](obj T, env string) T {
	set := inEnvironment(obj, env).GetLabels()
	set[labelNetworkIsolation] = env
	obj.SetLabels(set)
	return obj
}

// inEnvironment puts obj in env without isolation.
func inEnvironment[T client.Object](obj T, env string) T {
	set := maps.Clone(obj.GetLabels())
	if set == nil {
		set = map[string]string{}
	}
	set[labelEnvironment] = env
	obj.SetLabels(set)
	return obj
}

// A build's grant holds its isolation boundary over the pods as they start,
// before any label reaches them in place, and keeps the build's own
// environment reachable throughout.
func TestBuildReachHoldsIsolationFromAPodsStart(t *testing.T) {
	ctx := context.Background()
	const prod, staging, open = "evm-prod", "evm-staging", "evm-open"
	keyValue := func(name string) *appv1alpha1.KeyValue {
		return &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: wsA, Labels: map[string]string{labelWorkspace: wsA}}}
	}
	database := func(name string) *appv1alpha1.Database {
		return &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: wsA, Labels: map[string]string{labelWorkspace: wsA}}}
	}
	service := func(name string) *appv1alpha1.App {
		return reachService(name, wsA, appv1alpha1.TypePrivateService, "starter")
	}
	// A pod restarted from a template holding env ("" for none).
	restarted := func(key, name, env string) endpoint {
		set := map[string]string{key: name, labelWorkspace: wsA}
		if env != "" {
			set[labelEnvironment] = env
		}
		return endpoint{ns: wsA, labels: set}
	}

	ordinary := reachApp("ordinary", wsA)
	openApp := inEnvironment(reachApp("open-app", wsA), open)
	prodApp := isolatedIn(reachApp("prod-app", wsA), prod)
	// Its environment's isolation has reached its siblings and not it yet.
	lateApp := inEnvironment(reachApp("late-app", wsA), prod)

	plainSvc, openSvc := service("plain-svc"), inEnvironment(service("open-svc"), open)
	prodSvc, stagingSvc := isolatedIn(service("prod-svc"), prod), isolatedIn(service("staging-svc"), staging)
	prodDB := isolatedIn(database("dpg-prod"), prod)
	prodDB.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "reports"}}
	r, cl := reachReconciler(t, ordinary, openApp, prodApp, lateApp, plainSvc, openSvc, prodSvc, stagingSvc,
		database("dpg-plain"), prodDB,
		keyValue("red-plain"), inEnvironment(keyValue("red-open"), open),
		isolatedIn(keyValue("red-prod"), prod), isolatedIn(keyValue("red-staging"), staging))
	for _, app := range []*appv1alpha1.App{ordinary, openApp, prodApp, lateApp} {
		if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
			t.Fatal(err)
		}
	}
	policies := listPolicies(t, cl)

	// A service that moved into an isolated environment keeps the template it
	// had, so its new pods name no environment until they are relabelled.
	moved := newbornPod(prodSvc)
	delete(moved.labels, labelEnvironment)

	for _, tc := range []struct {
		name      string
		app       *appv1alpha1.App
		dst       endpoint
		port      int
		wantAllow bool
	}{
		{"ordinary build → isolated service's new pod", ordinary, newbornPod(prodSvc), 8080, false},
		{"ordinary build → isolated service's new pod on a datastore port", ordinary, newbornPod(prodSvc), pgPort, false},
		{"ordinary build → moved service's new pod", ordinary, moved, 8080, false},
		{"ordinary build → moved service's new pod on a datastore port", ordinary, moved, pgPort, false},
		{"ordinary build → isolated Key Value's restarted pod", ordinary, restarted(labelKeyValue, "red-prod", prod), kvPort, false},
		{"ordinary build → moved Key Value's restarted pod", ordinary, restarted(labelKeyValue, "red-prod", ""), kvPort, false},
		{"ordinary build → moved Key Value's restarted proxy", ordinary, restarted(labelKeyValueInternalProxy, "red-prod", ""), kvPort, false},
		{"ordinary build → isolated Postgres's PgBouncer", ordinary, restarted(cnpgPoolerNameLabel, poolerName("dpg-prod"), ""), pgPort, false},
		{"ordinary build → isolated read replica's PgBouncer", ordinary,
			restarted(cnpgPoolerNameLabel, appv1alpha1.ReadReplicaPoolerName("dpg-prod", "reports"), ""), pgPort, false},
		{"open environment's build → isolated service's new pod", openApp, newbornPod(prodSvc), 8080, false},
		{"isolated build → another isolated environment's new pod", prodApp, newbornPod(stagingSvc), 8080, false},
		{"isolated build → Key Value moved to another isolated environment", prodApp, restarted(labelKeyValue, "red-staging", prod), kvPort, false},

		{"ordinary build → ordinary service", ordinary, newbornPod(plainSvc), 8080, true},
		{"ordinary build → open environment's service", ordinary, newbornPod(openSvc), 8080, true},
		{"ordinary build → ordinary Key Value", ordinary, restarted(labelKeyValue, "red-plain", ""), kvPort, true},
		{"ordinary build → ordinary Postgres's PgBouncer", ordinary, restarted(cnpgPoolerNameLabel, poolerName("dpg-plain"), ""), pgPort, true},
		{"open environment's build → its Key Value", openApp, restarted(labelKeyValue, "red-open", open), kvPort, true},
		{"open environment's build → its service", openApp, newbornPod(openSvc), 8080, true},
		{"isolated build → its service's new pod", prodApp, newbornPod(prodSvc), 8080, true},
		{"isolated build → its Key Value's restarted pod", prodApp, restarted(labelKeyValue, "red-prod", prod), kvPort, true},
		{"mid-toggle build → its environment's service", lateApp, newbornPod(prodSvc), 8080, true},
		{"mid-toggle build → its environment's Key Value", lateApp, restarted(labelKeyValue, "red-prod", prod), kvPort, true},
	} {
		if got := policyAllows(t, policies, buildPod(tc.app), tc.dst, tc.port); got != tc.wantAllow {
			t.Errorf("%s: allowed=%v, want %v", tc.name, got, tc.wantAllow)
		}
	}
}

// An environment is isolated when bex-api keeps a boundary around it, whether or
// not its resources say so themselves.
func TestBuildReachFollowsTheEnvironmentsBoundary(t *testing.T) {
	ctx := context.Background()
	const prod, open = "evm-prod", "evm-open"
	meta := func(name string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, Namespace: wsA, Labels: map[string]string{labelWorkspace: wsA}}
	}
	boundary := &networkingv1.NetworkPolicy{
		ObjectMeta: metav1.ObjectMeta{Name: "isolate-" + prod, Namespace: wsA, Labels: map[string]string{appv1alpha1.LabelIsolatedEnvironment: prod}},
		Spec:       networkingv1.NetworkPolicySpec{PodSelector: metav1.LabelSelector{MatchLabels: map[string]string{labelEnvironment: prod}}},
	}
	// Another workspace's boundary says nothing about this one.
	foreign := boundary.DeepCopy()
	foreign.Name, foreign.Namespace, foreign.Labels[appv1alpha1.LabelIsolatedEnvironment] = "isolate-"+open, wsB, open

	ordinary, openApp := reachApp("ordinary", wsA), inEnvironment(reachApp("open-app", wsA), open)
	prodApp := isolatedIn(reachApp("prod-app", wsA), prod)
	// lateApp is isolated by its environment's boundary alone, as yet.
	lateApp := inEnvironment(reachApp("late-app", wsA), prod)
	prodSvc := inEnvironment(reachService("prod-svc", wsA, appv1alpha1.TypePrivateService, "starter"), prod)
	plainSvc := reachService("plain-svc", wsA, appv1alpha1.TypePrivateService, "starter")
	// prodApp stays out of the listing: its label would name the environment.
	r, cl := reachReconciler(t, boundary, foreign, ordinary, openApp, lateApp, prodSvc, plainSvc,
		inEnvironment(&appv1alpha1.KeyValue{ObjectMeta: meta("red-prod")}, prod),
		inEnvironment(&appv1alpha1.KeyValue{ObjectMeta: meta("red-open")}, open),
		inEnvironment(&appv1alpha1.Database{ObjectMeta: meta("dpg-prod")}, prod),
		inEnvironment(&appv1alpha1.Database{ObjectMeta: meta("dpg-open")}, open))
	for _, app := range []*appv1alpha1.App{ordinary, openApp, prodApp, lateApp} {
		if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
			t.Fatal(err)
		}
	}
	policies := listPolicies(t, cl)
	pod := func(key, name, env string) endpoint {
		return endpoint{ns: wsA, labels: map[string]string{key: name, labelWorkspace: wsA, labelEnvironment: env}}
	}
	plain := func(key, name string) endpoint {
		return endpoint{ns: wsA, labels: map[string]string{key: name, labelWorkspace: wsA}}
	}
	pooler := func(db string) endpoint { return plain(cnpgPoolerNameLabel, poolerName(db)) }
	// labelled is a pod of prod the isolation label has reached.
	labelled := func(p endpoint) endpoint {
		return endpoint{ns: p.ns, labels: withInPlaceLabels(p.labels, map[string]string{labelEnvironment: prod, labelNetworkIsolation: prod})}
	}
	for _, tc := range []struct {
		name      string
		app       *appv1alpha1.App
		dst       endpoint
		port      int
		wantAllow bool
	}{
		{"ordinary build → isolated Key Value", ordinary, pod(labelKeyValue, "red-prod", prod), kvPort, false},
		{"ordinary build → isolated Key Value's proxy", ordinary, pod(labelKeyValueInternalProxy, "red-prod", prod), kvPort, false},
		{"ordinary build → isolated Postgres", ordinary, pod(cnpgClusterLabel, "dpg-prod", prod), pgPort, false},
		{"ordinary build → isolated Postgres's PgBouncer", ordinary, pooler("dpg-prod"), pgPort, false},
		{"ordinary build → isolated service", ordinary, newbornPod(prodSvc), 8080, false},
		{"open environment's build → isolated Postgres", openApp, pod(cnpgClusterLabel, "dpg-prod", prod), pgPort, false},

		{"open environment's build → its Postgres", openApp, pod(cnpgClusterLabel, "dpg-open", open), pgPort, true},
		{"open environment's build → its Postgres's PgBouncer", openApp, pooler("dpg-open"), pgPort, true},
		{"open environment's build → its Key Value", openApp, pod(labelKeyValue, "red-open", open), kvPort, true},
		{"isolated build → its Key Value", prodApp, pod(labelKeyValue, "red-prod", prod), kvPort, true},
		{"isolated build → its Postgres", prodApp, pod(cnpgClusterLabel, "dpg-prod", prod), pgPort, true},
		{"isolated build → its service", prodApp, newbornPod(prodSvc), 8080, true},

		{"unlabelled isolated build → ordinary Key Value", lateApp, plain(labelKeyValue, "red-plain"), kvPort, false},
		{"unlabelled isolated build → ordinary Postgres", lateApp, plain(cnpgClusterLabel, "dpg-plain"), pgPort, false},
		{"unlabelled isolated build → ordinary service", lateApp, servingPod(plainSvc), 8080, false},
		{"unlabelled isolated build → open environment's Postgres", lateApp, pod(cnpgClusterLabel, "dpg-open", open), pgPort, false},
		{"unlabelled isolated build → its unlabelled Key Value", lateApp, pod(labelKeyValue, "red-prod", prod), kvPort, true},
		{"unlabelled isolated build → its Key Value", lateApp, labelled(pod(labelKeyValue, "red-prod", prod)), kvPort, true},
		{"unlabelled isolated build → its Postgres", lateApp, labelled(pod(cnpgClusterLabel, "dpg-prod", prod)), pgPort, true},
		{"unlabelled isolated build → its service", lateApp, labelled(newbornPod(prodSvc)), 8080, true},
	} {
		if got := policyAllows(t, policies, buildPod(tc.app), tc.dst, tc.port); got != tc.wantAllow {
			t.Errorf("%s: allowed=%v, want %v", tc.name, got, tc.wantAllow)
		}
	}
}

// kpack builds get no build reach: neither half of a grant selects a pod that
// carries kpack's build label, and both select the App's own build.
func TestBuildReachSelectsNoKpackBuildPod(t *testing.T) {
	ctx := context.Background()
	app := reachApp("web", wsA)
	svc := reachService("api", wsA, appv1alpha1.TypePrivateService, "starter")
	r, cl := reachReconciler(t, app, svc)
	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
		t.Fatal(err)
	}
	policies := listPolicies(t, cl)
	ours := buildPod(app)
	kpacks := endpoint{ns: ours.ns, labels: maps.Clone(ours.labels)}
	kpacks.labels["kpack.io/build"] = "web-build-1"

	postgres := endpoint{ns: wsA, labels: map[string]string{cnpgClusterLabel: "dpg-one", labelWorkspace: wsA}}
	for _, tc := range []struct {
		name string
		dst  endpoint
		port int
	}{
		{"Postgres", postgres, pgPort},
		{"private service", servingPod(svc), 8080},
	} {
		if !policyAllows(t, policies, ours, tc.dst, tc.port) {
			t.Errorf("the App's build must reach its workspace's %s", tc.name)
		}
		if policyAllows(t, policies, kpacks, tc.dst, tc.port) {
			t.Errorf("a kpack build pod must not reach the workspace's %s", tc.name)
		}
	}

	// Each half holds on its own.
	selects := func(np networkingv1.NetworkPolicy, src endpoint) bool {
		if np.Namespace == reachBuildNs {
			return selectorMatches(t, np.Spec.PodSelector, src.labels)
		}
		return peerMatches(t, np.Spec.Ingress[0].From[0], np.Namespace, src)
	}
	if len(policies) != 3 {
		t.Fatalf("got %d policies, want the egress half and two ingress halves", len(policies))
	}
	for _, np := range policies {
		if !selects(np, ours) {
			t.Errorf("%s/%s does not select the App's build", np.Namespace, np.Name)
		}
		if selects(np, kpacks) {
			t.Errorf("%s/%s selects a kpack build pod", np.Namespace, np.Name)
		}
	}
}

// NotIn with no values is invalid, so a workspace with nothing isolated gets no
// such clause, and an environment isolated through any one kind of resource is
// excluded.
func TestBuildReachExclusionsFollowTheWorkspace(t *testing.T) {
	ctx := context.Background()
	meta := func() metav1.ObjectMeta { return metav1.ObjectMeta{Name: "one", Namespace: wsA} }
	for name, sibling := range map[string]client.Object{
		"none":     nil,
		"app":      &appv1alpha1.App{ObjectMeta: meta()},
		"database": &appv1alpha1.Database{ObjectMeta: meta()},
		"keyvalue": &appv1alpha1.KeyValue{ObjectMeta: meta()},
	} {
		t.Run(name, func(t *testing.T) {
			app := reachApp("mysite", wsA)
			r, cl := reachReconciler(t, app)
			if sibling != nil {
				if err := cl.Create(ctx, isolatedIn(sibling, "evm-prod")); err != nil {
					t.Fatal(err)
				}
			}
			if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
				t.Fatal(err)
			}
			for _, np := range listPolicies(t, cl) {
				selectors := []metav1.LabelSelector{np.Spec.PodSelector}
				for _, rule := range np.Spec.Egress {
					selectors = append(selectors, *rule.To[0].PodSelector)
				}
				for _, sel := range selectors {
					if _, err := metav1.LabelSelectorAsSelector(&sel); err != nil {
						t.Errorf("%s: %v", np.Name, err)
					}
				}
			}
			stranger := endpoint{ns: wsA, labels: map[string]string{labelEnvironment: "evm-prod"}}
			if got, want := policyAllows(t, listPolicies(t, cl), buildPod(app), stranger, pgPort), sibling == nil; got != want {
				t.Errorf("reach to the environment's pods = %v, want %v", got, want)
			}
		})
	}
}

// w9/m495: fromService host/hostport work in the build as at runtime. A build
// reaches its own workspace's paid web and private services on any TCP port,
// within its isolation scope, and nothing a Render build could not: not
// another workspace, not another isolated environment, not a worker, cron job
// or free web service (they receive no private traffic), not a Job pod, not
// the platform. A static site's build gets none (not on the private network).
func TestBuildServiceReachIsOwnWorkspaceAndScopeOnly(t *testing.T) {
	ctx := context.Background()
	appA, appB := reachApp("srv-a", wsA), reachApp("srv-b", wsB)
	isolated := reachApp("guarded", wsA)
	isolated.Labels[labelNetworkIsolation] = "evm-prod"
	isolated.Labels[labelEnvironment] = "evm-prod"
	site := reachApp("site-a", wsA)
	site.Spec.Type = appv1alpha1.TypeStaticSite

	cms := reachService("cms-a", wsA, appv1alpha1.TypePrivateService, "starter")
	web := reachService("web-a", wsA, appv1alpha1.TypeWebService, "standard")
	defaultTyped := reachService("legacy-a", wsA, "", "starter")
	freeWeb := reachService("free-a", wsA, appv1alpha1.TypeWebService, "free")
	worker := reachService("worker-a", wsA, appv1alpha1.TypeBackgroundWorker, "starter")
	cron := reachService("cron-a", wsA, appv1alpha1.TypeCronJob, "starter")
	prodAPI := reachService("api-prod", wsA, appv1alpha1.TypePrivateService, "starter")
	prodAPI.Labels[labelEnvironment] = "evm-prod"
	prodAPI.Labels[labelNetworkIsolation] = "evm-prod"
	cmsB := reachService("cms-b", wsB, appv1alpha1.TypePrivateService, "starter")

	r, cl := reachReconciler(t, appA, appB, isolated, site, cms, web, defaultTyped, freeWeb, worker, cron, prodAPI, cmsB)
	for _, app := range []*appv1alpha1.App{appA, appB, isolated, site} {
		if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
			t.Fatal(err)
		}
	}
	policies := listPolicies(t, cl)

	predeploy := endpoint{ns: wsA, labels: map[string]string{labelApp: cms.Name, labelWorkspace: wsA, execution.LabelComponent: "predeploy"}}
	kvProxy := endpoint{ns: wsA, labels: map[string]string{labelKeyValueInternalProxy: "red-one", labelWorkspace: wsA}}
	pgA := endpoint{ns: wsA, labels: map[string]string{"app.bex.co/component": "database", labelWorkspace: wsA}}
	platform := endpoint{ns: "bex-system", labels: map[string]string{"control-plane": "controller-manager", labelApp: cms.Name, labelAppID: "id-cms-a"}}
	strangerBuild := endpoint{ns: reachBuildNs, labels: map[string]string{
		appv1alpha1.LabelBuild: appA.Name, execution.LabelAppUID: "uid-forged", execution.LabelComponent: "build", labelWorkspace: wsA}}
	publish := endpoint{ns: reachBuildNs, labels: map[string]string{
		labelApp: appA.Name, execution.LabelAppUID: string(appA.UID), execution.LabelComponent: "publish", labelWorkspace: wsA}}

	for _, tc := range []struct {
		name      string
		src, dst  endpoint
		port      int
		wantAllow bool
	}{
		{"A build → A private service on PORT's default", buildPod(appA), servingPod(cms), appv1alpha1.DefaultPort, true},
		{"A build → A private service on a custom port", buildPod(appA), servingPod(cms), 3000, true},
		{"A build → A private service on an image-declared port", buildPod(appA), servingPod(cms), 8080, true},
		{"A build → A paid web service", buildPod(appA), servingPod(web), appv1alpha1.DefaultPort, true},
		{"A build → A service of the empty (web) type", buildPod(appA), servingPod(defaultTyped), 3000, true},
		{"A build → A free web service (receives no private traffic)", buildPod(appA), servingPod(freeWeb), appv1alpha1.DefaultPort, false},
		{"A build → A background worker", buildPod(appA), servingPod(worker), appv1alpha1.DefaultPort, false},
		{"A build → A cron job's run pod", buildPod(appA), servingPod(cron), appv1alpha1.DefaultPort, false},
		{"A build → A private service's pre-deploy pod", buildPod(appA), predeploy, appv1alpha1.DefaultPort, false},
		{"A build → A Key Value proxy off its datastore ports", buildPod(appA), kvProxy, appv1alpha1.DefaultPort, false},
		{"A build → A Postgres off its datastore ports", buildPod(appA), pgA, appv1alpha1.DefaultPort, false},
		{"A build → B private service (cross-workspace)", buildPod(appA), servingPod(cmsB), appv1alpha1.DefaultPort, false},
		{"B build → A private service (cross-workspace)", buildPod(appB), servingPod(cms), appv1alpha1.DefaultPort, false},
		{"B build → B private service", buildPod(appB), servingPod(cmsB), appv1alpha1.DefaultPort, true},
		{"A build → A isolated environment's service", buildPod(appA), servingPod(prodAPI), appv1alpha1.DefaultPort, false},
		{"isolated build → its environment's service", buildPod(isolated), servingPod(prodAPI), appv1alpha1.DefaultPort, true},
		{"isolated build → the workspace's ordinary service", buildPod(isolated), servingPod(cms), appv1alpha1.DefaultPort, false},
		{"static site build → A private service", buildPod(site), servingPod(cms), appv1alpha1.DefaultPort, false},
		{"static site build → A Postgres (datastore reach unchanged)", buildPod(site), pgA, pgPort, true},
		{"A build → a platform pod carrying a service's labels", buildPod(appA), platform, 8090, false},
		{"a build pod with another App lifetime's UID → A private service", strangerBuild, servingPod(cms), appv1alpha1.DefaultPort, false},
		{"A's publish pod → A private service", publish, servingPod(cms), appv1alpha1.DefaultPort, false},
	} {
		if got := policyAllows(t, policies, tc.src, tc.dst, tc.port); got != tc.wantAllow {
			t.Errorf("%s: allowed=%v, want %v", tc.name, got, tc.wantAllow)
		}
	}

	// Structural pins: TCP only, and every workspace-side half lives in its
	// own App's workspace namespace.
	for _, np := range policies {
		var ports []networkingv1.NetworkPolicyPort
		for _, rule := range np.Spec.Egress {
			ports = append(ports, rule.Ports...)
		}
		for _, rule := range np.Spec.Ingress {
			ports = append(ports, rule.Ports...)
		}
		for _, p := range ports {
			if p.Protocol == nil || *p.Protocol != corev1.ProtocolTCP {
				t.Errorf("%s/%s: build reach must be TCP only, got %+v", np.Namespace, np.Name, p)
			}
		}
		if np.Namespace != reachBuildNs && np.Labels[labelWorkspace] != np.Namespace {
			t.Errorf("%s/%s: an ingress grant must live in its own App's workspace namespace", np.Namespace, np.Name)
		}
	}
	// The static site got its datastore half only.
	if err := cl.Get(ctx, client.ObjectKey{Namespace: wsA, Name: buildServiceIngressPolicyName(site.Name)}, &networkingv1.NetworkPolicy{}); !apierrors.IsNotFound(err) {
		t.Errorf("a static site's build got a service grant: err = %v", err)
	}
}

// The service half follows the workspace: it appears only while a service can
// receive the build's traffic, goes when the last one does, and revocation
// removes every half.
func TestBuildServiceReachFollowsTheWorkspacesServices(t *testing.T) {
	ctx := context.Background()
	app := reachApp("mysite", wsA)
	r, cl := reachReconciler(t, app)
	serviceIngress := client.ObjectKey{Namespace: wsA, Name: buildServiceIngressPolicyName(app.Name)}
	egressRules := func() int {
		var np networkingv1.NetworkPolicy
		if err := cl.Get(ctx, client.ObjectKey{Namespace: reachBuildNs, Name: buildEgressPolicyName(app.Name)}, &np); err != nil {
			t.Fatal(err)
		}
		return len(np.Spec.Egress)
	}

	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
		t.Fatal(err)
	}
	if n := egressRules(); n != 1 {
		t.Fatalf("no service to reach: %d egress rules, want the datastore rule alone", n)
	}
	if err := cl.Get(ctx, serviceIngress, &networkingv1.NetworkPolicy{}); !apierrors.IsNotFound(err) {
		t.Fatalf("no service to reach, yet a service ingress exists: err = %v", err)
	}

	cms := reachService("cms", wsA, appv1alpha1.TypePrivateService, "starter")
	if err := cl.Create(ctx, cms); err != nil {
		t.Fatal(err)
	}
	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
		t.Fatal(err)
	}
	if n := egressRules(); n != 2 {
		t.Fatalf("a private service exists: %d egress rules, want datastore + service", n)
	}
	np := &networkingv1.NetworkPolicy{}
	if err := cl.Get(ctx, serviceIngress, np); err != nil {
		t.Fatal(err)
	}
	if ref := metav1.GetControllerOf(np); ref == nil || ref.UID != app.UID {
		t.Fatalf("the service ingress must be owned by the building App: %+v", ref)
	}

	if err := cl.Delete(ctx, cms); err != nil {
		t.Fatal(err)
	}
	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
		t.Fatal(err)
	}
	if n := egressRules(); n != 1 {
		t.Fatalf("the last service went: %d egress rules, want the datastore rule alone", n)
	}
	if err := cl.Get(ctx, serviceIngress, &networkingv1.NetworkPolicy{}); !apierrors.IsNotFound(err) {
		t.Fatalf("the last service went, yet the service ingress stayed: err = %v", err)
	}

	if err := cl.Create(ctx, reachService("cms2", wsA, appv1alpha1.TypePrivateService, "starter")); err != nil {
		t.Fatal(err)
	}
	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
		t.Fatal(err)
	}
	if n := len(listPolicies(t, cl)); n != 3 {
		t.Fatalf("grant created %d policies, want egress + datastore ingress + service ingress", n)
	}
	r.endBuildReach(ctx, app, reachBuildNs, build.PhaseSucceeded)
	if n := len(listPolicies(t, cl)); n != 0 {
		t.Fatalf("the build ended but %d policies remain", n)
	}
}

func TestBuildDatastoreReachRevocationAndEligibility(t *testing.T) {
	ctx := context.Background()
	app := reachApp("mysite", wsA)
	// A same-named App of another lifetime owns a same-named build policy in
	// the shared build namespace: revocation must leave it alone.
	foreign := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{
		Name: buildEgressPolicyName("mysite"), Namespace: reachBuildNs,
		Labels: map[string]string{labelApp: "mysite", execution.LabelAppUID: "uid-other"},
	}}
	r, cl := reachReconciler(t, app, foreign)
	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err == nil {
		t.Fatal("the grant must refuse to take over another App lifetime's policy")
	}
	if err := cl.Delete(ctx, foreign); err != nil {
		t.Fatal(err)
	}
	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
		t.Fatal(err)
	}
	if n := len(listPolicies(t, cl)); n != 2 {
		t.Fatalf("grant created %d policies, want the egress+ingress pair", n)
	}
	ingress := &networkingv1.NetworkPolicy{}
	if err := cl.Get(ctx, client.ObjectKey{Namespace: wsA, Name: buildIngressPolicyName(app.Name)}, ingress); err != nil {
		t.Fatal(err)
	}
	if ref := metav1.GetControllerOf(ingress); ref == nil || ref.UID != app.UID {
		t.Fatalf("the workspace-side policy must be owned by the App so it goes with it: %+v", ref)
	}

	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, false); err != nil {
		t.Fatal(err)
	}
	if n := len(listPolicies(t, cl)); n != 0 {
		t.Fatalf("revoke left %d policies", n)
	}
	// Idempotent once gone.
	if err := r.reconcileBuildReach(ctx, app, reachBuildNs, false); err != nil {
		t.Fatal(err)
	}

	for name, mutate := range map[string]func(*appv1alpha1.App){
		"legacy shared namespace": func(a *appv1alpha1.App) { a.Namespace = "default" },
		"no workspace label":      func(a *appv1alpha1.App) { delete(a.Labels, labelWorkspace) },
	} {
		a := reachApp("mysite", wsA)
		mutate(a)
		r, cl := reachReconciler(t)
		if err := r.reconcileBuildReach(ctx, a, reachBuildNs, true); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if n := len(listPolicies(t, cl)); n != 0 {
			t.Errorf("%s: an ineligible App got %d policies", name, n)
		}
	}
	// Same-namespace builds already have allow-same-namespace: nothing to add.
	r, cl = reachReconciler(t, app)
	if err := r.reconcileBuildReach(ctx, app, wsA, true); err != nil {
		t.Fatal(err)
	}
	if n := len(listPolicies(t, cl)); n != 0 {
		t.Errorf("same-namespace build got %d policies", n)
	}
	var np networkingv1.NetworkPolicy
	if err := cl.Get(ctx, client.ObjectKey{Namespace: reachBuildNs, Name: buildEgressPolicyName(app.Name)}, &np); !apierrors.IsNotFound(err) {
		t.Fatalf("err = %v", err)
	}
}

// w10/m1020: a region partitions nothing — every resource runs in bex's one
// data center — so a build, which runs its migrations on the private network
// against the internal DATABASE_URL, reaches its workspace's pods whatever
// region the App and they name, exactly as the runtime's one
// allow-same-namespace does; environment isolation still holds across
// regions. The table drives the real reconcileBuildReach and evaluates the
// real policies with policyAllows, on the datastore ports and on the service
// ports alike.
func TestBuildReachSpansEveryRegion(t *testing.T) {
	pgPod := func(region, env string) endpoint {
		podLabels := map[string]string{"app.bex.co/component": "database", labelWorkspace: wsA}
		if region != "" {
			podLabels[labelRegion] = region
		}
		if env != "" {
			podLabels[labelEnvironment] = env
			podLabels[labelNetworkIsolation] = env
		}
		return endpoint{ns: wsA, labels: podLabels}
	}
	ctx := context.Background()
	orApp, ffApp, plainApp := reachApp("web-or", wsA), reachApp("web-ff", wsA), reachApp("web-plain", wsA)
	regionAnnotated(orApp, "oregon")
	regionAnnotated(ffApp, "frankfurt")
	isoApp := reachApp("web-iso", wsA)
	regionAnnotated(isoApp, "oregon")
	isoApp.Labels[labelEnvironment] = "evm-prod"
	isoApp.Labels[labelNetworkIsolation] = "evm-prod"
	svcOr, svcFf, svcPlain := reachService("svc-or", wsA, appv1alpha1.TypePrivateService, "starter"),
		reachService("svc-ff", wsA, appv1alpha1.TypePrivateService, "starter"),
		reachService("svc-plain", wsA, appv1alpha1.TypePrivateService, "starter")
	regionAnnotated(svcOr, "oregon")
	regionAnnotated(svcFf, "frankfurt")
	svcIsoFf := reachService("svc-iso-ff", wsA, appv1alpha1.TypePrivateService, "starter")
	regionAnnotated(svcIsoFf, "frankfurt")
	svcIsoFf.Labels[labelEnvironment] = "evm-prod"
	svcIsoFf.Labels[labelNetworkIsolation] = "evm-prod"
	cl := fake.NewClientBuilder().WithScheme(reachScheme(t)).WithObjects(
		orApp, ffApp, plainApp, isoApp, svcOr, svcFf, svcPlain, svcIsoFf).Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: cl.Scheme(),
		BuildNamespace: reachBuildNs}
	for _, app := range []*appv1alpha1.App{orApp, ffApp, plainApp, isoApp} {
		if err := r.reconcileBuildReach(ctx, app, reachBuildNs, true); err != nil {
			t.Fatal(err)
		}
	}
	policies := listPolicies(t, cl)
	pgOregon, pgFrankfurt, pgPlain := pgPod("oregon", ""), pgPod("frankfurt", ""), pgPod("", "")
	pgIsoFrankfurt, pgOtherIsoFrankfurt := pgPod("frankfurt", "evm-prod"), pgPod("frankfurt", "evm-staging")
	orBuild, ffBuild, plainBuild, isoBuild := buildPod(orApp), buildPod(ffApp), buildPod(plainApp), buildPod(isoApp)
	svcOregon, svcFrankfurt, svcPlainPod, svcIsoFrankfurt := servingPod(svcOr), servingPod(svcFf), servingPod(svcPlain), servingPod(svcIsoFf)
	for _, tc := range []struct {
		name      string
		src, dst  endpoint
		port      int
		wantAllow bool
	}{
		// The datastore ports.
		{"oregon build → oregon Postgres", orBuild, pgOregon, pgPort, true},
		{"oregon build → frankfurt Postgres", orBuild, pgFrankfurt, pgPort, true},
		{"oregon build → unstamped Postgres", orBuild, pgPlain, pgPort, true},
		{"frankfurt build → oregon Postgres", ffBuild, pgOregon, pgPort, true},
		{"frankfurt build → unstamped Postgres", ffBuild, pgPlain, pgPort, true},
		{"unstamped build → frankfurt Postgres", plainBuild, pgFrankfurt, pgPort, true},
		// The service ports alike.
		{"oregon build → frankfurt service", orBuild, svcFrankfurt, appv1alpha1.DefaultPort, true},
		{"frankfurt build → oregon service", ffBuild, svcOregon, appv1alpha1.DefaultPort, true},
		{"unstamped build → frankfurt service", plainBuild, svcFrankfurt, appv1alpha1.DefaultPort, true},
		{"frankfurt build → unstamped service", ffBuild, svcPlainPod, appv1alpha1.DefaultPort, true},
		// Environment isolation still holds, across regions too.
		{"isolated oregon build → its environment's frankfurt Postgres", isoBuild, pgIsoFrankfurt, pgPort, true},
		{"isolated oregon build → its environment's frankfurt service", isoBuild, svcIsoFrankfurt, appv1alpha1.DefaultPort, true},
		{"isolated oregon build → the workspace's ordinary oregon Postgres", isoBuild, pgOregon, pgPort, false},
		{"isolated oregon build → the workspace's ordinary frankfurt Postgres", isoBuild, pgFrankfurt, pgPort, false},
		{"isolated oregon build → the workspace's ordinary frankfurt service", isoBuild, svcFrankfurt, appv1alpha1.DefaultPort, false},
		{"isolated oregon build → another isolated environment's frankfurt Postgres", isoBuild, pgOtherIsoFrankfurt, pgPort, false},
		{"oregon build → an isolated environment's frankfurt Postgres", orBuild, pgIsoFrankfurt, pgPort, false},
		{"oregon build → an isolated environment's frankfurt service", orBuild, svcIsoFrankfurt, appv1alpha1.DefaultPort, false},
	} {
		if got := policyAllows(t, policies, tc.src, tc.dst, tc.port); got != tc.wantAllow {
			t.Errorf("%s: allowed=%v, want %v", tc.name, got, tc.wantAllow)
		}
	}
	// No build grant selects a pod by its region: it is metadata only.
	for _, np := range policies {
		selectors := []metav1.LabelSelector{np.Spec.PodSelector}
		for _, rule := range np.Spec.Ingress {
			for _, peer := range rule.From {
				if peer.PodSelector != nil {
					selectors = append(selectors, *peer.PodSelector)
				}
			}
		}
		for _, rule := range np.Spec.Egress {
			for _, peer := range rule.To {
				if peer.PodSelector != nil {
					selectors = append(selectors, *peer.PodSelector)
				}
			}
		}
		for _, sel := range selectors {
			if _, ok := sel.MatchLabels[labelRegion]; ok {
				t.Errorf("%s/%s selects by %s: %+v", np.Namespace, np.Name, labelRegion, sel)
			}
			for _, req := range sel.MatchExpressions {
				if req.Key == labelRegion {
					t.Errorf("%s/%s selects by %s: %+v", np.Namespace, np.Name, labelRegion, sel)
				}
			}
		}
	}
}

// w4/699: the build learns each secret file's size from the bytes it projects,
// so a native build can carry a file over BuildKit's 500 KiB secret limit in
// parts and a Dockerfile build can leave it out of its build secrets.
func TestBuildInputsCarrySecretFileSizes(t *testing.T) {
	app := reachApp("mysite", wsA)
	app.Spec.FilesFromSecrets = []string{"mysite-files"}
	big := strings.Repeat("x", 614400)
	r, _ := reachReconciler(t,
		envSecret(wsA, "dpg-one-app", map[string]string{"uri": dbURI}),
		envSecret(wsA, "mysite-files", map[string]string{"qa-build.txt": big, ".npmrc": "registry=x"}))
	inputs, err := r.projectBuildInputs(context.Background(), app, reachBuildNs, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]int{"qa-build.txt": 614400, ".npmrc": len("registry=x")}
	if !maps.Equal(inputs.fileSizes, want) {
		t.Fatalf("fileSizes = %v, want %v", inputs.fileSizes, want)
	}
}
