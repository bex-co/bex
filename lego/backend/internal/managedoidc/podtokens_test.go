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

package managedoidc

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	authenticationv1 "k8s.io/api/authentication/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// reviewer stands in for the API server's TokenReview: each token it knows
// reviews as the pod-bound ServiceAccount token it was issued as.
type reviewer map[string]authenticationv1.TokenReviewStatus

// podBound is the review of a token the kubelet requested for pod, for the
// driver's audience.
func podBound(pod *corev1.Pod) authenticationv1.TokenReviewStatus {
	return authenticationv1.TokenReviewStatus{
		Authenticated: true,
		Audiences:     []string{appv1alpha1.ManagedOIDCCSIDriver},
		User: authenticationv1.UserInfo{
			Username: "system:serviceaccount:" + pod.Namespace + ":default",
			Extra: map[string]authenticationv1.ExtraValue{
				extraPodName: {pod.Name},
				extraPodUID:  {string(pod.UID)},
			},
		},
	}
}

// csiPod is a pod of app that reads the files attrs name from the driver's
// volume, as the operator writes it.
func csiPod(name, app string, attrs map[string]string) *corev1.Pod {
	return &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: wsA, UID: types.UID("uid-pod-" + name),
			Labels: map[string]string{appv1alpha1.LabelApp: app, appv1alpha1.LabelAppUID: "uid-" + app}},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: "app", Image: "example"}},
			Volumes: []corev1.Volume{{Name: "bex-oidc", VolumeSource: corev1.VolumeSource{CSI: &corev1.CSIVolumeSource{
				Driver: appv1alpha1.ManagedOIDCCSIDriver, ReadOnly: new(true), VolumeAttributes: attrs,
			}}}},
		},
	}
}

type podTokensFixture struct {
	*fixture
	cl      client.Client
	review  reviewer
	handler *PodTokens
	reg     *prometheus.Registry
}

func newPodTokensFixture(t *testing.T, objects ...client.Object) *podTokensFixture {
	t.Helper()
	f := &podTokensFixture{fixture: newFixture(t), review: reviewer{}, reg: prometheus.NewRegistry()}
	f.cl = fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(objects...).
		WithInterceptorFuncs(interceptor.Funcs{Create: func(ctx context.Context, cl client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			tr, ok := obj.(*authenticationv1.TokenReview)
			if !ok {
				return cl.Create(ctx, obj, opts...)
			}
			if tr.Spec.Token == "unreachable" {
				return errors.New("the API server is unreachable")
			}
			st := f.review[tr.Spec.Token]
			// The API server answers only the audiences the token and the
			// request share.
			st.Audiences = slices.DeleteFunc(slices.Clone(st.Audiences), func(a string) bool { return !slices.Contains(tr.Spec.Audiences, a) })
			if len(st.Audiences) == 0 {
				st = authenticationv1.TokenReviewStatus{Error: "token audiences are invalid"}
			}
			tr.Status = st
			return nil
		}}).Build()
	f.handler = &PodTokens{Client: f.cl, Issuer: f.issuer, Metrics: NewMetrics(f.reg)}
	return f
}

// ask is the driver's request with token as its bearer.
func (f *podTokensFixture) ask(t *testing.T, method, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, appv1alpha1.ManagedOIDCPodTokensPath, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, req)
	return w
}

func (f *podTokensFixture) files(t *testing.T, token string) map[string][]byte {
	t.Helper()
	w := f.ask(t, http.MethodPost, token)
	if w.Code != http.StatusOK {
		t.Fatalf("answer %d %q, want 200", w.Code, w.Body.String())
	}
	var body appv1alpha1.ManagedOIDCPodTokens
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	return body.Files
}

// TestAPodReadsItsOwnTokensEachWithAJTI is the definition of done's token per
// instance: two pods of one service, each proving itself with its own
// ServiceAccount token, get the files their volume lists, each token signed
// for its own audience with the App's subject and a jti no other signing
// carries; a second answer for the same pod carries new ones.
func TestAPodReadsItsOwnTokensEachWithAJTI(t *testing.T) {
	ctx := context.Background()
	attrs := map[string]string{appv1alpha1.ManagedOIDCCSIProviders: "aws,anthropic,openai"}
	one, two := csiPod("web-1", "web", attrs), csiPod("web-2", "web", attrs)
	f := newPodTokensFixture(t, optedIn("web", srvA), one, two)
	f.review["token-1"], f.review["token-2"] = podBound(one), podBound(two)

	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for _, token := range []string{"token-1", "token-2", "token-1"} {
		files := f.files(t, token)
		if got, want := slices.Sorted(maps.Keys(files)), []string{"anthropic.jwt", "aws.jwt", "openai.jwt"}; !slices.Equal(got, want) {
			t.Fatalf("%s: files %v, want %v", token, got, want)
		}
		for file, audience := range map[string]string{"aws.jwt": "sts.amazonaws.com", "anthropic.jwt": "api.anthropic.com", "openai.jwt": "api.openai.com"} {
			idt, err := p.Verifier(&oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).Verify(ctx, string(files[file]))
			if err != nil || idt.Subject != "workspace:"+wsA+":environment:"+evmA+":service:"+srvA {
				t.Fatalf("%s's %s: %v (%v); want it verified for %s with the service's sub", token, file, err, idt, audience)
			}
			jti := wantRendersClaims(t, token+"'s "+file, idt, evmA, srvA, true)
			if earlier, ok := seen[jti]; ok {
				t.Fatalf("%s's %s carries the jti %s of %s", token, file, jti, earlier)
			}
			seen[jti] = token + " " + file
		}
	}
	if got := testutil.ToFloat64(f.handler.Metrics.podAnswers.WithLabelValues(podTokensIssued)); got != 3 {
		t.Fatalf("issued answers = %v, want 3", got)
	}
}

// TestAPodsGCPAndAtlasFilesComeFromItsOwnVolume: the GCP configuration names
// the .jwt the pod reads, and both audiences are the ones the pod's own
// volume records, never another release's.
func TestAPodsGCPAndAtlasFilesComeFromItsOwnVolume(t *testing.T) {
	ctx := context.Background()
	gcp := appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: gcpProvider, ServiceAccountEmail: "ci@p.iam.gserviceaccount.com"}
	pod := csiPod("web-1", "web", map[string]string{
		appv1alpha1.ManagedOIDCCSIProviders:                   "gcp,mongodb-atlas",
		appv1alpha1.ManagedOIDCCSIGCPWorkloadIdentityProvider: gcp.WorkloadIdentityProvider,
		appv1alpha1.ManagedOIDCCSIGCPServiceAccountEmail:      gcp.ServiceAccountEmail,
		appv1alpha1.ManagedOIDCCSIMongoDBAtlasAudience:        "Atlas-Prod",
	})
	app := optedIn("web", srvA)
	// The App's own status names another release's inputs: the pod signs from
	// its own volume.
	app.Status.ManagedOIDC.MongoDBAtlas = &appv1alpha1.ManagedOIDCAtlas{Audience: "newer"}
	f := newPodTokensFixture(t, app, pod)
	f.review["t"] = podBound(pod)
	files := f.files(t, "t")
	if got, want := slices.Sorted(maps.Keys(files)), []string{"gcp-credentials.json", "gcp.jwt", "mongodb-atlas.jwt"}; !slices.Equal(got, want) {
		t.Fatalf("files %v, want %v", got, want)
	}
	if string(files["gcp-credentials.json"]) != string(gcpCredentialConfiguration(gcp, "/var/lib/render/oidc/gcp.jwt")) {
		t.Fatalf("credential configuration %s, want gcloud's naming gcp.jwt", files["gcp-credentials.json"])
	}
	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	for file, audience := range map[string]string{"gcp.jwt": gcp.Audience(), "mongodb-atlas.jwt": "Atlas-Prod"} {
		if _, err := p.Verifier(&oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).Verify(ctx, string(files[file])); err != nil {
			t.Fatalf("%s does not verify for %s: %v", file, audience, err)
		}
	}
}

// TestEveryPodKindOfTheCurrentAppGetsItsTokens: a pod names its App by the
// labels the operator gives its kind (appPodLabels, reconcileCronJob,
// appJobPodLabels and predeploy.Job in lego/operator), and each kind is
// answered. A refused first answer keeps the pod from starting.
func TestEveryPodKindOfTheCurrentAppGetsItsTokens(t *testing.T) {
	const uid, crn = "uid-web", "crn-d0ibji4funbc73fd4h30"
	web, cron := optedIn("web", srvA), optedIn("nightly", crn)
	// A rename changes the public name alone.
	renamed := optedIn("renamed", srvA)
	renamed.Labels[core.LabelServiceName] = "another-name"
	// The projector re-creates a lost App from its row under the same id.
	recreated := optedIn("recreated", srvA)
	recreated.UID = "uid-a-later-one"
	objects := []client.Object{web, cron, renamed, recreated}

	pods := map[string]*corev1.Pod{}
	for name, tc := range map[string]struct {
		app    string
		labels map[string]string
	}{
		"strict-instance":    {"web", map[string]string{core.LabelAppID: srvA}},
		"render-v1-instance": {"web", map[string]string{core.LabelAppID: srvA, appv1alpha1.LabelAppUID: uid}},
		"strict-cron-run":    {"nightly", map[string]string{core.LabelAppID: crn}},
		"render-v1-cron-run": {"nightly", map[string]string{core.LabelAppID: crn, appv1alpha1.LabelAppUID: "uid-nightly"}},
		"job": {"web", map[string]string{appv1alpha1.LabelAppUID: uid,
			appv1alpha1.LabelComponent: appv1alpha1.ComponentJob, appv1alpha1.LabelJob: "job-1", appv1alpha1.LabelEgressAppID: srvA}},
		"shell": {"web", map[string]string{appv1alpha1.LabelAppUID: uid,
			appv1alpha1.LabelComponent: appv1alpha1.ComponentJob, appv1alpha1.LabelJob: "shell-1", appv1alpha1.LabelEgressAppID: srvA}},
		"pre-deploy": {"web", map[string]string{appv1alpha1.LabelAppUID: uid,
			appv1alpha1.LabelPreDeploy: "web", appv1alpha1.LabelEgressAppID: srvA}},
		"initial-deploy-hook": {"web", map[string]string{appv1alpha1.LabelAppUID: uid,
			appv1alpha1.LabelPreDeploy: "web", appv1alpha1.LabelPreDeployStep: appv1alpha1.PreDeployStepInitialDeployHook}},
		"instance-of-a-renamed-service":    {"renamed", map[string]string{core.LabelAppID: srvA, appv1alpha1.LabelAppUID: "uid-renamed"}},
		"strict-instance-of-a-renamed-one": {"renamed", map[string]string{core.LabelAppID: srvA}},
		"strict-instance-of-a-recreated":   {"recreated", map[string]string{core.LabelAppID: srvA}},
	} {
		pod := csiPod(name, tc.app, map[string]string{appv1alpha1.ManagedOIDCCSIProviders: "aws"})
		pod.Labels = tc.labels
		pod.Labels[appv1alpha1.LabelApp] = tc.app
		pods[name], objects = pod, append(objects, pod)
	}
	f := newPodTokensFixture(t, objects...)
	for name, pod := range pods {
		f.review[name] = podBound(pod)
		if w := f.ask(t, http.MethodPost, name); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "aws.jwt") {
			t.Errorf("%s: answer %d %q, want 200 and its token", name, w.Code, w.Body.String())
		}
	}
}

// TestPodTokensRefusesWhatItCannotTieToAPod: each refusal has a status the
// driver can tell apart, and none signs anything.
func TestPodTokensRefusesWhatItCannotTieToAPod(t *testing.T) {
	attrs := map[string]string{appv1alpha1.ManagedOIDCCSIProviders: "aws"}
	pod := csiPod("web-1", "web", attrs)
	gone := csiPod("web-gone", "web", attrs)
	moved := csiPod("web-moved", "web", attrs)
	plain := csiPod("web-plain", "web", attrs)
	plain.Spec.Volumes = nil
	orphan := csiPod("orphan", "", attrs)
	delete(orphan.Labels, appv1alpha1.LabelApp)
	stranger := csiPod("stranger", "missing", attrs)
	earlier := csiPod("earlier", "web", attrs)
	earlier.Labels[appv1alpha1.LabelAppUID] = "uid-an-earlier-web"
	earlierStrict := csiPod("earlier-strict", "web", attrs)
	earlierStrict.Labels = map[string]string{appv1alpha1.LabelApp: "web", core.LabelAppID: "srv-c185th5c2rvvnhbfiltg"}
	// One label that is right does not make up for one that is not.
	halfUID, halfID := csiPod("half-uid", "web", attrs), csiPod("half-id", "web", attrs)
	halfUID.Labels[core.LabelAppID] = "srv-c185th5c2rvvnhbfiltg"
	halfID.Labels[core.LabelAppID], halfID.Labels[appv1alpha1.LabelAppUID] = srvA, "uid-an-earlier-web"
	nameOnly := csiPod("name-only", "web", attrs)
	delete(nameOnly.Labels, appv1alpha1.LabelAppUID)
	other := csiPod("other-sa", "web", attrs)
	other.Spec.ServiceAccountName = "builder"
	twice := csiPod("twice", "web", attrs)
	twice.Spec.Volumes = append(twice.Spec.Volumes, twice.Spec.Volumes[0])
	unknown := csiPod("unknown", "web", map[string]string{appv1alpha1.ManagedOIDCCSIProviders: "aws,azure"})
	f := newPodTokensFixture(t, optedIn("web", srvA), pod, moved, plain, orphan, stranger, earlier, earlierStrict, halfUID, halfID, nameOnly, other, twice, unknown)

	f.review["ok"] = podBound(pod)
	f.review["gone"] = podBound(gone)
	movedReview := podBound(moved)
	movedReview.User.Extra[extraPodUID] = authenticationv1.ExtraValue{"uid-of-a-pod-that-left"}
	f.review["moved"] = movedReview
	for name, p := range map[string]*corev1.Pod{"plain": plain, "orphan": orphan, "stranger": stranger, "earlier": earlier, "earlier-strict": earlierStrict,
		"half-uid": halfUID, "half-id": halfID, "name-only": nameOnly, "other-sa": other, "twice": twice, "unknown": unknown} {
		f.review[name] = podBound(p)
	}
	elsewhere := podBound(pod)
	elsewhere.Audiences = []string{"https://kubernetes.default.svc"}
	f.review["another-audience"] = elsewhere
	user := podBound(pod)
	user.User.Username = "alice"
	f.review["not-a-service-account"] = user
	unbound := podBound(pod)
	unbound.User.Extra = nil
	f.review["unbound"] = unbound

	for token, want := range map[string]int{
		"":                      http.StatusUnauthorized, // no bearer
		"forged":                http.StatusUnauthorized, // reviews as nobody
		"another-audience":      http.StatusUnauthorized,
		"not-a-service-account": http.StatusUnauthorized,
		"unbound":               http.StatusUnauthorized, // a ServiceAccount token bound to no pod
		"unreachable":           http.StatusServiceUnavailable,
		"gone":                  http.StatusNotFound,
		"moved":                 http.StatusNotFound, // the name now belongs to another pod
		"plain":                 http.StatusForbidden,
		"twice":                 http.StatusForbidden,
		"unknown":               http.StatusForbidden,
		"orphan":                http.StatusForbidden,
		"stranger":              http.StatusForbidden,
		"earlier":               http.StatusForbidden,
		"earlier-strict":        http.StatusForbidden,
		"half-uid":              http.StatusForbidden,
		"half-id":               http.StatusForbidden,
		"name-only":             http.StatusForbidden, // no label ties it to one App of the name
		"other-sa":              http.StatusForbidden,
	} {
		if w := f.ask(t, http.MethodPost, token); w.Code != want || strings.Contains(w.Body.String(), "eyJ") {
			t.Errorf("token %q: answer %d %q, want %d and no token", token, w.Code, w.Body.String(), want)
		}
	}
	if got := testutil.ToFloat64(f.handler.Metrics.podAnswers.WithLabelValues(podTokensIssued)); got != 0 {
		t.Errorf("issued answers = %v, want none", got)
	}
	if got := testutil.ToFloat64(f.handler.Metrics.podAnswers.WithLabelValues(podTokensRefused)); got != 18 {
		t.Errorf("refused answers = %v, want 18", got)
	}
	if f.ask(t, http.MethodPost, "ok").Code != http.StatusOK {
		t.Error("the qualifying pod was refused")
	}
}

// TestAPodBelowProGetsNoNewTokens: a workspace below Pro, or a service being
// deleted, gets 204 rather than an error, so the driver keeps what it holds
// and a new pod starts with an empty directory instead of waiting.
func TestAPodBelowProGetsNoNewTokens(t *testing.T) {
	pod := csiPod("web-1", "web", map[string]string{appv1alpha1.ManagedOIDCCSIProviders: "aws"})
	hobby := optedIn("web", srvA)
	delete(hobby.Labels, appv1alpha1.LabelManagedOIDC)
	f := newPodTokensFixture(t, hobby, pod)
	f.review["t"] = podBound(pod)
	if w := f.ask(t, http.MethodPost, "t"); w.Code != http.StatusNoContent || w.Body.Len() != 0 {
		t.Fatalf("below Pro: %d %q, want 204 and nothing", w.Code, w.Body.String())
	}

	deleting := optedIn("web", srvA)
	deleting.Finalizers = []string{"app.bex.co/finalizer"}
	f = newPodTokensFixture(t, deleting, pod)
	f.review["t"] = podBound(pod)
	if err := f.cl.Delete(context.Background(), deleting); err != nil {
		t.Fatal(err)
	}
	if w := f.ask(t, http.MethodPost, "t"); w.Code != http.StatusNoContent {
		t.Fatalf("a service being deleted: %d %q, want 204", w.Code, w.Body.String())
	}
	if got := testutil.ToFloat64(f.handler.Metrics.podAnswers.WithLabelValues(podTokensWithheld)); got != 1 {
		t.Fatalf("withheld answers = %v, want 1", got)
	}
}

// TestPodTokensWaitsForAnIssuerThatCannotSign: a key set this replica has not
// loaded, or not reloaded for an hour, is a 503 the driver retries.
func TestPodTokensWaitsForAnIssuerThatCannotSign(t *testing.T) {
	pod := csiPod("web-1", "web", map[string]string{appv1alpha1.ManagedOIDCCSIProviders: "aws"})
	f := newPodTokensFixture(t, optedIn("web", srvA), pod)
	f.review["t"] = podBound(pod)
	f.clock.advance(oidcissuer.MaxStaleness + time.Minute)
	if w := f.ask(t, http.MethodPost, "t"); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("a stale key set: %d %q, want 503", w.Code, w.Body.String())
	}
	if got := testutil.ToFloat64(f.handler.Metrics.podAnswers.WithLabelValues(podTokensFailed)); got != 1 {
		t.Fatalf("failed answers = %v, want 1", got)
	}
}
