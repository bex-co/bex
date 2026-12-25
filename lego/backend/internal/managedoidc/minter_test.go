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
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coreos/go-oidc/v3/oidc"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
	"github.com/bex-co/bex/lego/backend/internal/store"
	"github.com/bex-co/bex/lego/backend/internal/testenv"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

const (
	wsA  = "tea-d4ahtvtpdjhs73eclslg"
	evmA = "evm-d4ahtvtpdjhs73eclsm0"
	srvA = "srv-d4ahtvtpdjhs73eclsmg"
	srvB = "srv-d4ahtvtpdjhs73eclsn0"
	bdsA = "bds-d4ahtvtpdjhs73eclsn0"
)

// keys is an in-memory key store: the issuer's key set, without a database.
type keys struct {
	mu   sync.Mutex
	now  func() time.Time
	rows []store.OIDCSigningKey
}

func (k *keys) OIDCSigningKeys(context.Context) ([]store.OIDCSigningKey, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	return append([]store.OIDCSigningKey(nil), k.rows...), nil
}

func (k *keys) BootstrapOIDCSigningKey(_ context.Context, kid string, der []byte) (bool, error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.rows) > 0 {
		return false, nil
	}
	k.rows = append(k.rows, store.OIDCSigningKey{KID: kid, PrivateKey: der, CreatedAt: k.now(), ActivatesAt: k.now()})
	return true, nil
}

func (k *keys) DeleteOIDCSigningKeys(context.Context, []string) error { return nil }

// clock is the test's time, shared by the issuer and the minter.
type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) Now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

// fixture is an issuer served on a real listener, so a token the minter
// writes verifies with go-oidc through discovery alone, as AWS STS does.
type fixture struct {
	clock  *clock
	keys   *oidcissuer.KeySet
	issuer *oidcissuer.Issuer
	base   string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{clock: &clock{t: time.Now().Truncate(time.Second)}}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { f.issuer.ServeHTTP(w, r) }))
	t.Cleanup(srv.Close)
	f.base = srv.URL
	f.keys = &oidcissuer.KeySet{Store: &keys{now: f.clock.Now}, Now: f.clock.Now}
	issuer, err := oidcissuer.New(srv.URL, f.keys)
	if err != nil {
		t.Fatal(err)
	}
	f.issuer = issuer
	if err := f.keys.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
	return f
}

// reload is the issuer's minute reload, so the set never reads as stale
// while the test's clock jumps ahead.
func (f *fixture) reload(t *testing.T) {
	t.Helper()
	if err := f.keys.Load(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func scheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	s := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	if err := appv1alpha1.AddToScheme(s); err != nil {
		t.Fatal(err)
	}
	return s
}

// optedIn is a Pro service whose running release mounts the AWS token.
func optedIn(name, service string) *appv1alpha1.App {
	return &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: wsA, UID: types.UID("uid-" + name),
			Labels: map[string]string{
				appv1alpha1.LabelManagedOIDC: appv1alpha1.ManagedOIDCEnabled,
				core.LabelTenant:             wsA,
				core.LabelEnvironment:        evmA,
				core.LabelAppID:              service,
			},
		},
		Status: appv1alpha1.AppStatus{ManagedOIDC: &appv1alpha1.ManagedOIDCStatus{Generation: 3, Providers: []string{"aws"}, PlanAllowed: true}},
	}
}

func tokenSecret(t *testing.T, cl client.Client, app string) (*corev1.Secret, bool) {
	t.Helper()
	var s corev1.Secret
	err := cl.Get(context.Background(), client.ObjectKey{Namespace: wsA, Name: appv1alpha1.ManagedOIDCSecretName(app)}, &s)
	if apierrors.IsNotFound(err) {
		return nil, false
	}
	if err != nil {
		t.Fatal(err)
	}
	return &s, true
}

func issued(t *testing.T, s *corev1.Secret) int64 {
	t.Helper()
	n, err := strconv.ParseInt(s.Annotations[annotationIssuedAt], 10, 64)
	if err != nil {
		t.Fatalf("issued-at annotation %q: %v", s.Annotations[annotationIssuedAt], err)
	}
	return n
}

// wantRendersClaims checks a verified token's standard-service claims
// (ADR116 D3, w41/m7): the groups of its workspace, environment and service
// in Render's order, the three ids, is_preview the boolean false, and no
// preview claim. jti is whether it must carry a UUID v4 jti (one reader:
// a build's or a pod's token, w41/m9) or must carry none (the shared Secret).
// It returns the jti.
func wantRendersClaims(t *testing.T, what string, idt *oidc.IDToken, env, service string, jti bool) string {
	t.Helper()
	var claims map[string]any
	if err := idt.Claims(&claims); err != nil {
		t.Fatal(err)
	}
	groups := []any{"workspace:" + wsA, "workspace:" + wsA + ":environment:" + env, "workspace:" + wsA + ":service:" + service}
	if !reflect.DeepEqual(claims["groups"], groups) || claims["workspace_id"] != wsA || claims["environment_id"] != env ||
		claims["service_id"] != service || claims["is_preview"] != false {
		t.Errorf("%s: claims %v; want Render's standard-service claims for %s in %s", what, claims, service, env)
	}
	if _, has := claims["parent_service_id"]; has {
		t.Errorf("%s carries parent_service_id", what)
	}
	id, _ := claims["jti"].(string)
	if parsed, err := uuid.Parse(id); jti && (err != nil || parsed.Version() != 4 || parsed.String() != id) {
		t.Errorf("%s: jti %v, want a UUID v4 string", what, claims["jti"])
	}
	if _, present := claims["jti"]; !jti && present {
		t.Errorf("%s carries jti %v, but every instance reads it", what, claims["jti"])
	}
	return id
}

// TestAPassWritesTheTokenAWSAcceptsAndReplacesItBeforeThirtyMinutes is the
// definition of done's token: in the App's Secret, under the file name the
// pods read, a bex-signed token that verifies through the workspace's
// discovery with aud sts.amazonaws.com, Render's sub and a 60-minute life;
// replaced at 20 minutes, never later than 30.
func TestAPassWritesTheTokenAWSAcceptsAndReplacesItBeforeThirtyMinutes(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(optedIn("web", srvA)).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	s, ok := tokenSecret(t, cl, "web")
	if !ok {
		t.Fatal("no token Secret after the first pass")
	}
	if len(s.Data) != 2 || len(s.Data["aws-token"]) == 0 || string(s.Data["aws-token"]) != string(s.Data["aws.jwt"]) {
		t.Fatalf("Secret keys = %v, want the same token under aws-token and aws.jwt", slices.Sorted(maps.Keys(s.Data)))
	}
	if s.Labels[appv1alpha1.LabelProtectedFromTenantMount] != appv1alpha1.ProtectedFromTenantMount {
		t.Error("the token Secret is not protected from another service's mount")
	}
	if len(s.OwnerReferences) != 1 || s.OwnerReferences[0].UID != "uid-web" || s.OwnerReferences[0].Controller != nil {
		t.Errorf("owner references = %+v, want the App as a non-controller owner, so deleting the service deletes its tokens", s.OwnerReferences)
	}

	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: "sts.amazonaws.com", SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).
		Verify(ctx, string(s.Data["aws-token"]))
	if err != nil {
		t.Fatalf("the written token does not verify through its workspace's discovery: %v", err)
	}
	wantSub := "workspace:" + wsA + ":environment:" + evmA + ":service:" + srvA
	if idt.Subject != wantSub || idt.Expiry.Sub(idt.IssuedAt) != time.Hour {
		t.Fatalf("token sub %q, lifetime %v; want %q, 1h", idt.Subject, idt.Expiry.Sub(idt.IssuedAt), wantSub)
	}
	wantRendersClaims(t, "the runtime token", idt, evmA, srvA, false)
	first := issued(t, s)

	// A pass before RefreshAfter writes nothing; the one at RefreshAfter
	// replaces the token, well before 30 minutes.
	f.clock.advance(RefreshAfter - time.Second)
	f.reload(t)
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	if s, _ := tokenSecret(t, cl, "web"); issued(t, s) != first {
		t.Fatal("a token younger than RefreshAfter was replaced")
	}
	f.clock.advance(time.Second)
	f.reload(t)
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	s, _ = tokenSecret(t, cl, "web")
	if got := issued(t, s); got-first != int64(RefreshAfter/time.Second) || RefreshAfter >= 30*time.Minute {
		t.Fatalf("refreshed at +%ds; want +%ds, under 30 minutes", got-first, int64(RefreshAfter/time.Second))
	}
}

// TestAServiceWithSeveralProvidersGetsOneTokenPerAudience (w2/m478, ADR116
// D10): a release that mounts AWS and then also Anthropic and OpenAI gets a
// token per provider, each verifying for its own audience only, all for the
// same workspace issuer and subject; a provider added at a deploy is minted
// at once whatever the age of the others, and one dropped at a deploy loses
// only its own file.
func TestAServiceWithSeveralProvidersGetsOneTokenPerAudience(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).WithStatusSubresource(app).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	gcpInputs := appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: gcpProvider}
	atlasInputs := appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-prod"}
	audienceOf := func(p appv1alpha1.ManagedOIDCProvider) string {
		switch p.Name {
		case appv1alpha1.ManagedOIDCGCPName:
			return gcpInputs.Audience()
		case appv1alpha1.ManagedOIDCMongoDBAtlasName:
			return atlasInputs.Audience
		}
		return p.Audience
	}
	setProviders := func(names ...string) {
		t.Helper()
		var cur appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		cur.Status.ManagedOIDC.Providers = names
		cur.Status.ManagedOIDC.GCP = &gcpInputs
		cur.Status.ManagedOIDC.MongoDBAtlas = &atlasInputs
		cur.Status.ManagedOIDC.Generation++
		if err := cl.Status().Update(ctx, &cur); err != nil {
			t.Fatal(err)
		}
	}
	pass := func() *corev1.Secret {
		t.Helper()
		if err := m.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		s, ok := tokenSecret(t, cl, "web")
		if !ok {
			t.Fatal("no token Secret")
		}
		return s
	}
	keysOf := func(s *corev1.Secret) []string { return slices.Sorted(maps.Keys(s.Data)) }

	pass()
	f.clock.advance(RefreshAfter / 2)
	f.reload(t)
	setProviders("aws", "gcp", "anthropic", "openai", "mongodb-atlas")
	s := pass()
	if got, want := keysOf(s), []string{"anthropic-token", "anthropic.jwt", "aws-token", "aws.jwt", "gcp-credentials-jwt.json", "gcp-credentials.json", "gcp-token", "gcp.jwt", "mongodb-atlas-token", "mongodb-atlas.jwt", "openai-token", "openai.jwt"}; !slices.Equal(got, want) {
		t.Fatalf("a provider added at a deploy: Secret keys = %v, want %v at once", got, want)
	}

	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	verify := func(raw []byte, audience string) (*oidc.IDToken, error) {
		return p.Verifier(&oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).Verify(ctx, string(raw))
	}
	wantSub := "workspace:" + wsA + ":environment:" + evmA + ":service:" + srvA
	for _, own := range appv1alpha1.ManagedOIDCProviders {
		tok := s.Data[own.File]
		idt, err := verify(tok, audienceOf(own))
		if err != nil {
			t.Fatalf("the %s token does not verify for %s: %v", own.Name, audienceOf(own), err)
		}
		if idt.Subject != wantSub || idt.Issuer != f.base+"/"+wsA {
			t.Errorf("the %s token: iss %q sub %q, want the workspace's issuer and %q", own.Name, idt.Issuer, idt.Subject, wantSub)
		}
		wantRendersClaims(t, "the "+own.Name+" token", idt, evmA, srvA, false)
		for _, other := range appv1alpha1.ManagedOIDCProviders {
			if other.Name == own.Name {
				continue
			}
			if _, err := verify(tok, audienceOf(other)); err == nil {
				t.Errorf("the %s token verifies where %s's audience %s is expected", own.Name, other.Name, audienceOf(other))
			}
		}
	}

	setProviders("aws", "openai")
	s = pass()
	if got, want := keysOf(s), []string{"aws-token", "aws.jwt", "openai-token", "openai.jwt"}; !slices.Equal(got, want) {
		t.Fatalf("a provider dropped at a deploy: Secret keys = %v, want %v", got, want)
	}
	for _, name := range []string{"aws", "openai"} {
		own, _ := appv1alpha1.ManagedOIDCProviderNamed(name)
		if _, err := verify(s.Data[own.File], own.Audience); err != nil {
			t.Errorf("the %s token left after dropping Anthropic does not verify: %v", name, err)
		}
	}
}

// TestAGCPReleaseGetsItsCredentialConfigurationBesideItsToken (w2/m479,
// ADR116 D11): a release that mounts GCP gets its token for the provider's
// default audience and, beside it, gcloud's credential configuration naming
// that token file. A deploy that changes the provider or the service account
// rewrites the configuration and re-mints the token for the new audience at
// once; a release recorded without inputs gets nothing minted for an empty
// audience, and the pass says so.
func TestAGCPReleaseGetsItsCredentialConfigurationBesideItsToken(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	app.Status.ManagedOIDC.Providers = []string{"gcp"}
	app.Status.ManagedOIDC.GCP = &appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: gcpProvider}
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).WithStatusSubresource(app).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	expect := func(gcp appv1alpha1.ManagedOIDCGCP, golden string) {
		t.Helper()
		if err := m.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		s, ok := tokenSecret(t, cl, "web")
		if !ok {
			t.Fatal("no token Secret")
		}
		if got := slices.Sorted(maps.Keys(s.Data)); !slices.Equal(got, []string{"gcp-credentials-jwt.json", "gcp-credentials.json", "gcp-token", "gcp.jwt"}) {
			t.Fatalf("Secret keys = %v, want the token and its credential configuration", got)
		}
		if string(s.Data["gcp-credentials-jwt.json"]) != string(gcpCredentialConfiguration(gcp, "/var/lib/render/oidc/gcp.jwt")) {
			t.Fatal("the new GCP credential configuration must name gcp.jwt")
		}
		if string(s.Data["gcp-token"]) != string(s.Data["gcp.jwt"]) {
			t.Fatal("the old and new GCP credential configurations must see the same token")
		}
		if golden != "" {
			want, err := os.ReadFile("testdata/" + golden)
			if err != nil {
				t.Fatal(err)
			}
			if string(s.Data["gcp-credentials.json"]) != string(want) {
				t.Fatalf("credential configuration:\n%s\nwant gcloud's %s:\n%s", s.Data["gcp-credentials.json"], golden, want)
			}
		}
		if _, err := p.Verifier(&oidc.Config{ClientID: gcp.Audience(), SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).
			Verify(ctx, string(s.Data["gcp-token"])); err != nil {
			t.Fatalf("the GCP token does not verify for %s: %v", gcp.Audience(), err)
		}
	}
	redeploy := func(gcp *appv1alpha1.ManagedOIDCGCP) {
		t.Helper()
		var cur appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		cur.Status.ManagedOIDC.Generation++
		cur.Status.ManagedOIDC.GCP = gcp
		if err := cl.Status().Update(ctx, &cur); err != nil {
			t.Fatal(err)
		}
	}

	expect(appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: gcpProvider}, "gcloud-direct.json")
	impersonate := appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: gcpProvider, ServiceAccountEmail: gcpAccount}
	redeploy(&impersonate)
	expect(impersonate, "gcloud-impersonate.json")
	moved := appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: strings.Replace(gcpProvider, "bex-provider", "other-provider", 1)}
	redeploy(&moved)
	expect(moved, "")

	redeploy(nil)
	before, _ := tokenSecret(t, cl, "web")
	if err := m.Pass(ctx); err == nil {
		t.Fatal("a release that mounts GCP with no recorded inputs passed without an error")
	}
	if after, _ := tokenSecret(t, cl, "web"); string(after.Data["gcp-token"]) != string(before.Data["gcp-token"]) {
		t.Fatal("a release without GCP inputs changed the token the service reads")
	}
}

// TestAMongoDBAtlasReleaseGetsATokenForItsOwnAudience (w41/m6, ADR116 D13):
// the token at mongodb-atlas.jwt is for the audience the release recorded
// from MONGODB_ATLAS_OIDC_AUDIENCE, with D3's other claims. A redeploy with
// another audience is minted on the next pass, not when the token ages out;
// a release whose audience was refused mints nothing, and one recorded
// without an audience keeps the old token and fails the pass instead of
// minting for nobody.
func TestAMongoDBAtlasReleaseGetsATokenForItsOwnAudience(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	app.Status.ManagedOIDC.Providers = []string{"mongodb-atlas"}
	app.Status.ManagedOIDC.RenderFileNames = true
	app.Status.ManagedOIDC.MongoDBAtlas = &appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-prod"}
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).WithStatusSubresource(app).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	verify := func(raw []byte, audience string) (*oidc.IDToken, error) {
		return p.Verifier(&oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).Verify(ctx, string(raw))
	}
	pass := func() *corev1.Secret {
		t.Helper()
		f.reload(t)
		if err := m.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		s, ok := tokenSecret(t, cl, "web")
		if !ok {
			t.Fatal("no token Secret")
		}
		return s
	}
	redeploy := func(atlas *appv1alpha1.ManagedOIDCAtlas, providers ...string) {
		t.Helper()
		var cur appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		cur.Status.ManagedOIDC.Generation++
		cur.Status.ManagedOIDC.Providers = providers
		cur.Status.ManagedOIDC.MongoDBAtlas = atlas
		if err := cl.Status().Update(ctx, &cur); err != nil {
			t.Fatal(err)
		}
	}

	s := pass()
	if got := slices.Sorted(maps.Keys(s.Data)); !slices.Equal(got, []string{"mongodb-atlas-token", "mongodb-atlas.jwt"}) {
		t.Fatalf("Secret keys = %v, want the token under mongodb-atlas.jwt and its legacy key", got)
	}
	if string(s.Data["mongodb-atlas-token"]) != string(s.Data["mongodb-atlas.jwt"]) {
		t.Fatal("the legacy key must hold the same token")
	}
	idt, err := verify(s.Data["mongodb-atlas.jwt"], "mongodb-atlas-prod")
	if err != nil {
		t.Fatalf("the Atlas token does not verify for its audience: %v", err)
	}
	wantSub := "workspace:" + wsA + ":environment:" + evmA + ":service:" + srvA
	if idt.Issuer != f.base+"/"+wsA || idt.Subject != wantSub || !slices.Equal(idt.Audience, []string{"mongodb-atlas-prod"}) || idt.Expiry.Sub(idt.IssuedAt) != time.Hour {
		t.Fatalf("token iss %q sub %q aud %v life %v; want the workspace's issuer, %q, [mongodb-atlas-prod], 1h",
			idt.Issuer, idt.Subject, idt.Audience, idt.Expiry.Sub(idt.IssuedAt), wantSub)
	}
	for _, other := range []string{"sts.amazonaws.com", "api.openai.com", "mongodb-atlas-staging"} {
		if _, err := verify(s.Data["mongodb-atlas.jwt"], other); err == nil {
			t.Errorf("the Atlas token verifies for %s", other)
		}
	}
	first := issued(t, s)

	// A redeploy with another audience, a minute later: minted at once.
	f.clock.advance(time.Minute)
	redeploy(&appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-staging"}, "mongodb-atlas")
	s = pass()
	if issued(t, s) == first {
		t.Fatal("a new audience kept the old token until it aged out")
	}
	if _, err := verify(s.Data["mongodb-atlas.jwt"], "mongodb-atlas-staging"); err != nil {
		t.Fatalf("the re-minted token does not verify for the new audience: %v", err)
	}
	if string(s.Data["mongodb-atlas-token"]) != string(s.Data["mongodb-atlas.jwt"]) {
		t.Fatal("the legacy key kept the old audience's token")
	}
	second := issued(t, s)

	// The same audience at the next deploy keeps the token while it is fresh.
	f.clock.advance(time.Minute)
	redeploy(&appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-staging"}, "mongodb-atlas")
	if s = pass(); issued(t, s) != second {
		t.Fatal("an unchanged audience was re-minted before RefreshAfter")
	}

	// Recorded without an audience: the pass fails and the file stays.
	redeploy(nil, "mongodb-atlas")
	f.reload(t)
	if err := m.Pass(ctx); err == nil {
		t.Fatal("a release that mounts MongoDB Atlas with no recorded audience passed without an error")
	}
	if after, _ := tokenSecret(t, cl, "web"); string(after.Data["mongodb-atlas.jwt"]) != string(s.Data["mongodb-atlas.jwt"]) {
		t.Fatal("a release without an audience changed the token the service reads")
	}
}

// A build's MongoDB Atlas token is for the audience its own decision
// recorded, which may differ from the running release's: the build's
// Secret and the release's each carry their own (D12, D13).
func TestABuildsMongoDBAtlasTokenIsForTheBuildsAudience(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 3, Providers: []string{"mongodb-atlas"}, PlanAllowed: true, RenderFileNames: true,
		MongoDBAtlas: &appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-prod"}}
	app.Status.BuildManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 4, Providers: []string{"mongodb-atlas"}, PlanAllowed: true, RenderFileNames: true,
		MongoDBAtlas: &appv1alpha1.ManagedOIDCAtlas{Audience: "mongodb-atlas-next"}}
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	var build corev1.Secret
	if err := cl.Get(ctx, client.ObjectKey{Namespace: wsA, Name: appv1alpha1.ManagedOIDCBuildSecretName("web")}, &build); err != nil {
		t.Fatal(err)
	}
	if got := slices.Sorted(maps.Keys(build.Data)); !slices.Equal(got, []string{"mongodb-atlas.jwt"}) {
		t.Fatalf("build Secret keys = %v, want mongodb-atlas.jwt alone", got)
	}
	runtime, _ := tokenSecret(t, cl, "web")
	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		token    []byte
		audience string
	}{
		"build":   {build.Data["mongodb-atlas.jwt"], "mongodb-atlas-next"},
		"runtime": {runtime.Data["mongodb-atlas.jwt"], "mongodb-atlas-prod"},
	} {
		if _, err := p.Verifier(&oidc.Config{ClientID: tc.audience, SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).Verify(ctx, string(tc.token)); err != nil {
			t.Errorf("the %s token does not verify for %s: %v", name, tc.audience, err)
		}
	}
}

// A release whose MONGODB_ATLAS_OIDC_AUDIENCE was refused records why and
// leaves mongodb-atlas out of its providers: nothing is minted for it.
func TestARefusedMongoDBAtlasAudienceMintsNothing(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	app.Status.ManagedOIDC.Providers = nil
	app.Status.ManagedOIDC.MongoDBAtlas = &appv1alpha1.ManagedOIDCAtlas{Refused: "MONGODB_ATLAS_OIDC_AUDIENCE is empty, so no MongoDB Atlas identity token is mounted"}
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := tokenSecret(t, cl, "web"); ok {
		t.Fatal("a refused audience got a token Secret")
	}
}

// TestAPassStopsForADowngradeOrADroppedTrigger: a service that left Pro, or
// whose running release no longer sets AWS_ROLE_ARN or never mounted the
// token, gets no new token; the one it has expires on its own.
func TestAPassStopsForADowngradeOrADroppedTrigger(t *testing.T) {
	ctx := context.Background()
	for name, change := range map[string]func(*appv1alpha1.App){
		"a downgraded workspace": func(a *appv1alpha1.App) { delete(a.Labels, appv1alpha1.LabelManagedOIDC) },
		"a dropped trigger":      func(a *appv1alpha1.App) { a.Status.ManagedOIDC.Providers = nil },
		"no trigger at all":      func(a *appv1alpha1.App) { a.Status.ManagedOIDC = nil },
		"a release the plan refused": func(a *appv1alpha1.App) {
			a.Status.ManagedOIDC.PlanAllowed = false
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)
			app := optedIn("web", srvA)
			cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).WithStatusSubresource(app).Build()
			m := NewMinter(cl, f.issuer)
			m.Now = f.clock.Now
			if err := m.Pass(ctx); err != nil {
				t.Fatal(err)
			}
			before, _ := tokenSecret(t, cl, "web")

			var cur appv1alpha1.App
			if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
				t.Fatal(err)
			}
			// The labels and the status are written apart, as bex-api and the
			// operator write them; each write returns the stored object.
			change(&cur)
			if err := cl.Update(ctx, &cur); err != nil {
				t.Fatal(err)
			}
			change(&cur)
			if err := cl.Status().Update(ctx, &cur); err != nil {
				t.Fatal(err)
			}
			f.clock.advance(RefreshAfter + time.Minute)
			f.reload(t)
			if err := m.Pass(ctx); err != nil {
				t.Fatal(err)
			}
			after, _ := tokenSecret(t, cl, "web")
			if issued(t, after) != issued(t, before) {
				t.Fatalf("%s still gets new tokens", name)
			}
		})
	}
}

// TestAServiceThatMovesGetsATokenForItsNewSubjectAtOnce: the sub claim names
// the environment, so a token for the old one is replaced on the next pass
// whatever its age.
func TestAServiceThatMovesGetsATokenForItsNewSubjectAtOnce(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	var cur appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
		t.Fatal(err)
	}
	delete(cur.Labels, core.LabelEnvironment)
	if err := cl.Update(ctx, &cur); err != nil {
		t.Fatal(err)
	}
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	s, _ := tokenSecret(t, cl, "web")
	if want := "workspace:" + wsA + ":environment:default:service:" + srvA; s.Annotations[annotationSubject] != want {
		t.Fatalf("subject after the move = %q, want %q", s.Annotations[annotationSubject], want)
	}
}

// TestAFailedMintKeepsTheOldTokenAndCountsTheFailure: an issuer that cannot
// sign (its key set went unread for an hour) leaves the Secret as it was and
// raises the failure counter, which is what pages.
func TestAFailedMintKeepsTheOldTokenAndCountsTheFailure(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(optedIn("web", srvA)).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	m.Metrics = NewMetrics(prometheus.NewRegistry())
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	before, _ := tokenSecret(t, cl, "web")
	f.clock.advance(oidcissuer.MaxStaleness + time.Minute) // no reload: the signer refuses
	if err := m.Pass(ctx); err == nil {
		t.Fatal("a pass whose mint failed reported no error")
	}
	after, _ := tokenSecret(t, cl, "web")
	if issued(t, after) != issued(t, before) || string(after.Data["aws-token"]) != string(before.Data["aws-token"]) {
		t.Fatal("a failed refresh changed the token the service reads")
	}
	if got := testutil.ToFloat64(m.Metrics.failures); got != 1 {
		t.Fatalf("refresh failures = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.Metrics.oldest); got < (oidcissuer.MaxStaleness + time.Minute).Seconds() {
		t.Fatalf("oldest token age = %vs, want the stale token's age", got)
	}
}

// TestTwoReplicasNeverBothWrite runs two minters as two bex-api replicas do:
// separate database pools, one advisory lock. While one replica's pass is
// writing, the other's pass runs and writes nothing, so a token is never
// minted twice or overwritten by a slower replica's older one.
func TestTwoReplicasNeverBothWrite(t *testing.T) {
	uri := os.Getenv("BEX_TEST_DB_URI")
	if uri == "" {
		testenv.Skip(t, "BEX_TEST_DB_URI not set")
	}
	ctx := context.Background()
	replica := func() *store.PGStore {
		pool, err := pgxpool.New(ctx, uri)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(pool.Close)
		return store.NewPGStore(pool)
	}
	f := newFixture(t)
	base := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(optedIn("web", srvA), optedIn("api", srvB)).Build()

	var writes atomic.Int32
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	writer := func(block bool) client.Client {
		return interceptor.NewClient(base.(client.WithWatch), interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				writes.Add(1)
				if block {
					once.Do(func() { close(entered) })
					<-release
				}
				return c.Create(ctx, obj, opts...)
			},
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				writes.Add(1)
				return c.Update(ctx, obj, opts...)
			},
		})
	}
	a := NewMinter(writer(true), f.issuer)
	a.Exclusive, a.Now = replica().RunExclusive, f.clock.Now
	b := NewMinter(writer(false), f.issuer)
	b.Exclusive, b.Now = replica().RunExclusive, f.clock.Now

	done := make(chan error, 1)
	go func() { done <- a.Pass(ctx) }()
	<-entered
	bErr := b.Pass(ctx)
	during := writes.Load()
	// Release A before judging, so a failure ends the test instead of leaving
	// A's pass (and its pooled connection) blocked.
	close(release)
	if bErr != nil {
		t.Fatalf("the second replica's pass: %v", bErr)
	}
	if during != 1 {
		t.Fatalf("writes while replica A holds the pass = %d, want 1 (replica B must write nothing)", during)
	}
	if err := <-done; err != nil {
		t.Fatalf("replica A's pass: %v", err)
	}
	if got := writes.Load(); got != 2 {
		t.Fatalf("writes after replica A's pass = %d, want 2 (one token Secret per service)", got)
	}
	// With A done, B takes the next pass, and finds both tokens fresh.
	if err := b.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	if got := writes.Load(); got != 2 {
		t.Fatalf("writes after replica B's pass over fresh tokens = %d, want 2", got)
	}
}

// TestANativeBuildGetsItsOwnTokensWhileItBuilds (w2/m480, ADR116 D12): a
// native build's decision is minted into <app>-oidc-build, stamped with the
// build's release generation, beside and apart from the running release's
// <app>-oidc; a newer build is minted afresh whatever the age of the last
// one's tokens, the tokens are refreshed while the App builds, and once it
// stops building (the build ended, or was canceled and left its decision)
// they are no longer minted.
func TestAServiceBuildGetsItsOwnTokensWhileItBuilds(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	app.Status.Phase = appv1alpha1.PhaseBuilding
	gcpInputs := appv1alpha1.ManagedOIDCGCP{WorkloadIdentityProvider: gcpProvider}
	app.Status.BuildManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 4, Providers: []string{"aws", "gcp"}, PlanAllowed: true, GCP: &gcpInputs}
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).WithStatusSubresource(app).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	buildSecret := func() (*corev1.Secret, bool) {
		t.Helper()
		var s corev1.Secret
		err := cl.Get(ctx, client.ObjectKey{Namespace: wsA, Name: appv1alpha1.ManagedOIDCBuildSecretName("web")}, &s)
		if apierrors.IsNotFound(err) {
			return nil, false
		}
		if err != nil {
			t.Fatal(err)
		}
		return &s, true
	}
	pass := func() {
		t.Helper()
		f.reload(t)
		if err := m.Pass(ctx); err != nil {
			t.Fatal(err)
		}
	}
	setStatus := func(mutate func(*appv1alpha1.AppStatus)) {
		t.Helper()
		var cur appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		mutate(&cur.Status)
		if err := cl.Status().Update(ctx, &cur); err != nil {
			t.Fatal(err)
		}
	}

	pass()
	s, ok := buildSecret()
	if !ok {
		t.Fatal("no build token Secret while the App builds")
	}
	if got, want := slices.Sorted(maps.Keys(s.Data)), []string{"aws-token", "gcp-credentials.json", "gcp-token"}; !slices.Equal(got, want) {
		t.Fatalf("build Secret keys = %v, want %v", got, want)
	}
	if s.Annotations[appv1alpha1.AnnotationManagedOIDCGeneration] != "4" {
		t.Fatalf("build Secret generation = %q, want the build's release 4", s.Annotations[appv1alpha1.AnnotationManagedOIDCGeneration])
	}
	if s.Labels[appv1alpha1.LabelProtectedFromTenantMount] != appv1alpha1.ProtectedFromTenantMount || len(s.OwnerReferences) != 1 || s.OwnerReferences[0].UID != "uid-web" {
		t.Fatalf("build Secret labels %v owners %+v: want protected and owned by the App", s.Labels, s.OwnerReferences)
	}
	runtime, ok := tokenSecret(t, cl, "web")
	if !ok || len(runtime.Data) != 2 || len(runtime.Data["aws-token"]) == 0 {
		t.Fatal("the running release's Secret must retain its own AWS credentials")
	}
	if _, has := runtime.Annotations[appv1alpha1.AnnotationManagedOIDCGeneration]; has {
		t.Fatal("the running release's Secret carries a build generation")
	}
	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	// One build reads them, so each carries a jti of its own (w41/m9).
	jtis := map[string]bool{}
	for file, audience := range map[string]string{"aws-token": "sts.amazonaws.com", "gcp-token": gcpInputs.Audience()} {
		idt, err := p.Verifier(&oidc.Config{ClientID: audience, SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).Verify(ctx, string(s.Data[file]))
		if err != nil || idt.Subject != "workspace:"+wsA+":environment:"+evmA+":service:"+srvA {
			t.Fatalf("the build's %s: %v (sub %v); want it verified for %s with the service's sub", file, err, idt, audience)
		}
		jtis[wantRendersClaims(t, "the build's "+file, idt, evmA, srvA, true)] = true
	}
	if len(jtis) != 2 {
		t.Fatalf("the build's two tokens carry jtis %v, want one each", jtis)
	}
	if string(s.Data["gcp-credentials.json"]) != string(gcpCredentialConfiguration(gcpInputs, "/var/lib/render/oidc/gcp-token")) {
		t.Fatalf("the build's credential configuration = %s", s.Data["gcp-credentials.json"])
	}
	first := issued(t, s)

	// A newer build takes nothing of the last one's tokens, however young.
	f.clock.advance(time.Minute)
	setStatus(func(st *appv1alpha1.AppStatus) {
		st.BuildManagedOIDC.Generation = 5
		st.BuildManagedOIDC.RenderFileNames = true
	})
	pass()
	if s, _ = buildSecret(); s.Annotations[appv1alpha1.AnnotationManagedOIDCGeneration] != "5" || issued(t, s) == first {
		t.Fatalf("a newer build reused the last build's tokens: generation %q issued %d", s.Annotations[appv1alpha1.AnnotationManagedOIDCGeneration], issued(t, s))
	}
	if got, want := slices.Sorted(maps.Keys(s.Data)), []string{"aws.jwt", "gcp-credentials.json", "gcp.jwt"}; !slices.Equal(got, want) {
		t.Fatalf("new build Secret keys = %v, want %v", got, want)
	}
	if string(s.Data["gcp-credentials.json"]) != string(gcpCredentialConfiguration(gcpInputs, "/var/lib/render/oidc/gcp.jwt")) {
		t.Fatal("the build's new GCP credential configuration must name gcp.jwt")
	}
	second := issued(t, s)

	// Refreshed while the build waits or runs.
	f.clock.advance(RefreshAfter)
	pass()
	if s, _ = buildSecret(); issued(t, s) == second {
		t.Fatal("a building App's build tokens were not refreshed at RefreshAfter")
	}
	third := issued(t, s)

	// The App no longer builds: the decision it left is minted no more.
	setStatus(func(st *appv1alpha1.AppStatus) { st.Phase = appv1alpha1.PhaseRunning })
	f.clock.advance(RefreshAfter)
	pass()
	if s, _ = buildSecret(); issued(t, s) != third {
		t.Fatal("a decision left once the App stopped building was refreshed")
	}

	// A build without a trigger needs no tokens.
	other := optedIn("dock", srvB)
	other.Status.ManagedOIDC = nil
	other.Status.Phase = appv1alpha1.PhaseBuilding
	other.Status.BuildManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 2, PlanAllowed: true}
	if err := cl.Create(ctx, other); err != nil {
		t.Fatal(err)
	}
	hobby := optedIn("hobby", srvB)
	hobby.Status.ManagedOIDC = nil
	hobby.Status.Phase = appv1alpha1.PhaseBuilding
	hobby.Status.BuildManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 2, Providers: []string{"aws"}}
	if err := cl.Create(ctx, hobby); err != nil {
		t.Fatal(err)
	}
	// A Build Source carrier has a bds- id (not a service id); even if
	// labeled with a build decision, Pass skips it without failing or minting.
	carrier := optedIn("carrier", bdsA)
	carrier.Spec.Type = appv1alpha1.TypeBuildSource
	carrier.Status.ManagedOIDC = nil
	carrier.Status.Phase = appv1alpha1.PhaseBuilding
	carrier.Status.BuildManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 2, Providers: []string{"aws"}, PlanAllowed: true}
	if err := cl.Create(ctx, carrier); err != nil {
		t.Fatal(err)
	}
	pass()
	for _, name := range []string{"dock", "hobby", "carrier"} {
		var s corev1.Secret
		for _, secret := range []string{appv1alpha1.ManagedOIDCBuildSecretName(name), appv1alpha1.ManagedOIDCSecretName(name)} {
			if err := cl.Get(ctx, client.ObjectKey{Namespace: wsA, Name: secret}, &s); !apierrors.IsNotFound(err) {
				t.Fatalf("%s: %s exists (%v); want no token for a build that mounts none", name, secret, err)
			}
		}
	}
}

// TestABuildAttemptAfterASpentOneGetsTokensOfItsOwn (w41/021, ADR116 D12):
// once the operator records that an attempt read the build's tokens and
// failed, the next pass signs new ones, stamped with that count, whose jti no
// earlier attempt read. A build that never retries is signed once per
// RefreshAfter, as before, and a newer build's tokens carry no stamp.
func TestABuildAttemptAfterASpentOneGetsTokensOfItsOwn(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	app.Status.ManagedOIDC = nil
	app.Status.Phase = appv1alpha1.PhaseBuilding
	app.Status.BuildManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 4, Providers: []string{"aws"}, PlanAllowed: true, RenderFileNames: true}
	buildKey := client.ObjectKey{Namespace: wsA, Name: appv1alpha1.ManagedOIDCBuildSecretName("web")}
	var writes atomic.Int32
	count := func(obj client.Object) {
		if client.ObjectKeyFromObject(obj) == buildKey {
			writes.Add(1)
		}
	}
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).WithStatusSubresource(app).
		WithInterceptorFuncs(interceptor.Funcs{
			Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
				count(obj)
				return c.Create(ctx, obj, opts...)
			},
			Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
				count(obj)
				return c.Update(ctx, obj, opts...)
			},
		}).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	pass := func() {
		t.Helper()
		f.reload(t)
		if err := m.Pass(ctx); err != nil {
			t.Fatal(err)
		}
	}
	// held is the build Secret's spent stamp and its token's jti.
	held := func() (stamp, jti string) {
		t.Helper()
		var s corev1.Secret
		if err := cl.Get(ctx, buildKey, &s); err != nil {
			t.Fatal(err)
		}
		var claims jwt.RegisteredClaims
		if _, _, err := jwt.NewParser().ParseUnverified(string(s.Data["aws.jwt"]), &claims); err != nil || claims.ID == "" {
			t.Fatalf("the build's token: %v, jti %q", err, claims.ID)
		}
		stamp, has := s.Annotations[appv1alpha1.AnnotationManagedOIDCSpentAttempts]
		if has && stamp == "" {
			t.Fatal("an empty spent stamp: want none or a count")
		}
		return stamp, claims.ID
	}
	setStatus := func(mutate func(*appv1alpha1.ManagedOIDCStatus)) {
		t.Helper()
		var cur appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		mutate(cur.Status.BuildManagedOIDC)
		if err := cl.Status().Update(ctx, &cur); err != nil {
			t.Fatal(err)
		}
	}

	pass()
	stamp, first := held()
	if stamp != "" || writes.Load() != 1 {
		t.Fatalf("first attempt's tokens: stamp %q after %d writes, want none after 1", stamp, writes.Load())
	}
	// No attempt spent them: the passes before RefreshAfter sign nothing.
	for range 5 {
		f.clock.advance(time.Minute)
		pass()
	}
	if _, jti := held(); jti != first || writes.Load() != 1 {
		t.Fatalf("a build that never retries was signed again: jti %q (was %q), %d writes", jti, first, writes.Load())
	}

	// The first attempt read them and failed.
	setStatus(func(st *appv1alpha1.ManagedOIDCStatus) { st.SpentAttempts = 1 })
	pass()
	stamp, second := held()
	if stamp != "1" || second == first || writes.Load() != 2 {
		t.Fatalf("after a spent attempt: stamp %q jti %q (first %q), %d writes; want stamp 1, a new jti, 2 writes", stamp, second, first, writes.Load())
	}
	f.clock.advance(time.Minute)
	pass()
	if _, jti := held(); jti != second || writes.Load() != 2 {
		t.Fatalf("the retry's tokens were signed again before RefreshAfter: jti %q, %d writes", jti, writes.Load())
	}
	// Their refresh keeps the stamp.
	f.clock.advance(RefreshAfter)
	pass()
	if stamp, jti := held(); stamp != "1" || jti == second {
		t.Fatalf("the retry's refresh: stamp %q jti %q; want stamp 1 and a new jti", stamp, jti)
	}

	// A newer build starts unspent: its tokens carry no stamp.
	setStatus(func(st *appv1alpha1.ManagedOIDCStatus) { st.Generation, st.SpentAttempts = 5, 0 })
	pass()
	if stamp, _ := held(); stamp != "" {
		t.Fatalf("a newer build's tokens carry spent stamp %q, want none", stamp)
	}
}

// TestACronJobsTokenNamesItsCrnID: a cron job's App carries its crn- id, so
// the token its runs read names it in sub, service_id and the service group,
// with default for a cron job in no environment.
func TestACronJobsTokenNamesItsCrnID(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	const crnA = "crn-d0ibji4funbc73fd4h30"
	app := optedIn("nightly", crnA)
	delete(app.Labels, core.LabelEnvironment)
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	if err := m.Pass(ctx); err != nil {
		t.Fatal(err)
	}
	s, ok := tokenSecret(t, cl, "nightly")
	if !ok {
		t.Fatal("no token Secret for the cron job")
	}
	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: "sts.amazonaws.com", SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).Verify(ctx, string(s.Data["aws-token"]))
	if err != nil {
		t.Fatal(err)
	}
	if want := "workspace:" + wsA + ":environment:default:service:" + crnA; idt.Subject != want {
		t.Fatalf("sub = %q, want %q", idt.Subject, want)
	}
	wantRendersClaims(t, "the cron job's token", idt, "default", crnA, false)
}

// TestATokenSignedBeforeTheGroupsIsReplacedAtOnce (w41/m7): a Secret written
// before Render's groups and structured claims holds a token with five
// claims. The next pass replaces it whatever its age, so a running release
// gets the claims with no redeploy, and keeps the new one until it ages.
func TestATokenSignedBeforeTheGroupsIsReplacedAtOnce(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(optedIn("web", srvA)).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	pass := func() *corev1.Secret {
		t.Helper()
		f.reload(t)
		if err := m.Pass(ctx); err != nil {
			t.Fatal(err)
		}
		s, ok := tokenSecret(t, cl, "web")
		if !ok {
			t.Fatal("no token Secret")
		}
		return s
	}
	s := pass()
	// The earlier signer's token: the same audience and subject, no groups.
	// freshAt reads it back unverified, so the signing key does not matter.
	now := f.clock.Now()
	old, err := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		"iss": f.base + "/" + wsA, "sub": s.Annotations[annotationSubject], "aud": "sts.amazonaws.com",
		"iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
	}).SignedString([]byte("the earlier signer"))
	if err != nil {
		t.Fatal(err)
	}
	s.Data = map[string][]byte{"aws-token": []byte(old), "aws.jwt": []byte(old)}
	if err := cl.Update(ctx, s); err != nil {
		t.Fatal(err)
	}
	before := issued(t, s)

	f.clock.advance(time.Minute)
	s = pass()
	if issued(t, s) == before || string(s.Data["aws.jwt"]) == old || string(s.Data["aws-token"]) != string(s.Data["aws.jwt"]) {
		t.Fatal("a token without the groups was kept until RefreshAfter")
	}
	p, err := oidc.NewProvider(ctx, f.base+"/"+wsA)
	if err != nil {
		t.Fatal(err)
	}
	idt, err := p.Verifier(&oidc.Config{ClientID: "sts.amazonaws.com", SupportedSigningAlgs: []string{oidc.ES256}, Now: f.clock.Now}).Verify(ctx, string(s.Data["aws.jwt"]))
	if err != nil {
		t.Fatal(err)
	}
	wantRendersClaims(t, "the replacement", idt, evmA, srvA, false)
	replaced := issued(t, s)

	f.clock.advance(time.Minute)
	if s = pass(); issued(t, s) != replaced {
		t.Fatal("a token with the groups was re-minted before RefreshAfter")
	}
}

// TestAnInstanceTokenReleaseRetiresTheSharedSecretOnceItServes (w41/m9,
// ADR116 D9 amendment): a release whose pods read tokens of their own gets
// nothing in <app>-oidc. While it rolls out, the old release's pods keep the
// Secret they read; once it serves, the Secret goes, so a driver-delivered
// release keeps no runtime token in etcd. A Secret another App lifetime owns
// stays, and a rollback to a release that mounts the Secret gets it again.
func TestAnInstanceTokenReleaseRetiresTheSharedSecretOnceItServes(t *testing.T) {
	ctx := context.Background()
	f := newFixture(t)
	app := optedIn("web", srvA)
	app.Status.ActiveRevision = "rev-3"
	// The same name, written for an App lifetime that is gone.
	foreign := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Namespace: wsA, Name: appv1alpha1.ManagedOIDCSecretName("api"),
		Labels:          map[string]string{"app.kubernetes.io/managed-by": managedBy},
		OwnerReferences: []metav1.OwnerReference{{APIVersion: appv1alpha1.SchemeGroupVersion.String(), Kind: "App", Name: "api", UID: "uid-an-earlier-api"}}}}
	api := optedIn("api", srvB)
	api.Status.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 7, Providers: []string{"aws"}, PlanAllowed: true, RenderFileNames: true, InstanceTokens: true}
	api.Status.ActiveRevision = "rev-7"
	cl := fake.NewClientBuilder().WithScheme(scheme(t)).WithObjects(app, api, foreign).WithStatusSubresource(app, api).Build()
	m := NewMinter(cl, f.issuer)
	m.Now = f.clock.Now
	pass := func() {
		t.Helper()
		f.reload(t)
		if err := m.Pass(ctx); err != nil {
			t.Fatal(err)
		}
	}
	setStatus := func(mutate func(*appv1alpha1.AppStatus)) {
		t.Helper()
		var cur appv1alpha1.App
		if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &cur); err != nil {
			t.Fatal(err)
		}
		mutate(&cur.Status)
		if err := cl.Status().Update(ctx, &cur); err != nil {
			t.Fatal(err)
		}
	}

	pass()
	before, ok := tokenSecret(t, cl, "web")
	if !ok {
		t.Fatal("a release decided before the driver got no shared Secret")
	}
	if _, ok := tokenSecret(t, cl, "api"); !ok {
		t.Fatal("another App lifetime's Secret was deleted")
	}

	// Rolling out: the new release reads its own tokens, the old pods still
	// read the Secret. It is neither refreshed for the new decision nor
	// deleted under the old pods.
	setStatus(func(st *appv1alpha1.AppStatus) {
		st.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 4, Providers: []string{"aws"}, PlanAllowed: true, RenderFileNames: true, InstanceTokens: true}
	})
	f.clock.advance(RefreshAfter + time.Minute)
	pass()
	held, ok := tokenSecret(t, cl, "web")
	if !ok || issued(t, held) != issued(t, before) {
		t.Fatalf("while the release rolls out the shared Secret must stay as it was (present %v)", ok)
	}

	// Serving: the Secret goes.
	setStatus(func(st *appv1alpha1.AppStatus) { st.ActiveRevision = "rev-4" })
	pass()
	if _, ok := tokenSecret(t, cl, "web"); ok {
		t.Fatal("the shared Secret outlived the last release that read it")
	}

	// A rollback to a release that mounts the Secret records that decision
	// again; its pods wait for the Secret, which the next pass writes.
	setStatus(func(st *appv1alpha1.AppStatus) {
		st.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 5, Providers: []string{"aws"}, PlanAllowed: true}
		st.ActiveRevision = "rev-4"
	})
	pass()
	if s, ok := tokenSecret(t, cl, "web"); !ok || len(s.Data["aws-token"]) == 0 {
		t.Fatal("a rollback to a Secret-delivered release got no shared Secret")
	}
	// Serving again on the Secret: it stays and is refreshed.
	setStatus(func(st *appv1alpha1.AppStatus) { st.ActiveRevision = "rev-5" })
	pass()
	if _, ok := tokenSecret(t, cl, "web"); !ok {
		t.Fatal("the shared Secret of the release that reads it was deleted")
	}

	// A release that drops every trigger serves: nothing reads the Secret.
	setStatus(func(st *appv1alpha1.AppStatus) {
		st.ManagedOIDC = &appv1alpha1.ManagedOIDCStatus{Generation: 6, PlanAllowed: true, RenderFileNames: true, InstanceTokens: true}
		st.ActiveRevision = "rev-6"
	})
	pass()
	if _, ok := tokenSecret(t, cl, "web"); ok {
		t.Fatal("a serving release without a trigger left the shared Secret behind")
	}
}
