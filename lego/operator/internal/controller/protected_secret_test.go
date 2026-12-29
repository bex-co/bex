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
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	"github.com/bex-co/bex/lego/operator/internal/build"
	"github.com/bex-co/bex/lego/operator/internal/execution"
	"github.com/bex-co/bex/lego/operator/internal/publish"
	"github.com/bex-co/bex/lego/operator/internal/registry"
	"github.com/bex-co/bex/lego/types/tiers"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func protectedSecretScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	_ = clientgoscheme.AddToScheme(scheme)
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("add app scheme: %v", err)
	}
	return scheme
}

// secretMountFields are the ways an App names a Secret its own pods read.
var secretMountFields = map[string]func(*appv1alpha1.App, string){
	"envFromSecret":    func(a *appv1alpha1.App, n string) { a.Spec.EnvFromSecret = n },
	"envFromSecrets":   func(a *appv1alpha1.App, n string) { a.Spec.EnvFromSecrets = []string{n} },
	"filesFromSecrets": func(a *appv1alpha1.App, n string) { a.Spec.FilesFromSecrets = []string{n} },
	"env secretKeyRef": func(a *appv1alpha1.App, n string) {
		a.Spec.Env = []appv1alpha1.EnvVar{secretKeyRef("X", n)}
	},
	// The pending-projection annotations are runtime Secret
	// references exactly like the spec fields (runtimeEnvSecret projects
	// pending-env-secret into envFrom; secretFileMounts projects
	// pending-files-secret into the /etc/secrets volume) — the validator
	// must refuse them too.
	"pending-env annotation": func(a *appv1alpha1.App, n string) {
		a.Annotations = map[string]string{appv1alpha1.PendingEnvSecretAnnotation: n}
	},
	"pending-files annotation": func(a *appv1alpha1.App, n string) {
		a.Annotations = map[string]string{appv1alpha1.PendingFilesSecretAnnotation: n}
	},
}

func secretKeyRef(variable, secret string) appv1alpha1.EnvVar {
	return appv1alpha1.EnvVar{Name: variable, ValueFrom: &appv1alpha1.EnvVarSource{
		SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: secret, Key: "value"}}}
}

// TestRejectProtectedSecretRefs is the codex F1 guard: a tenant App may not wire
// an operator-managed protected Secret (the shared S3 backup credential) into any
// kubelet-projected reference. A reference to an ordinary Secret still passes.
func TestRejectProtectedSecretRefs(t *testing.T) {
	scheme := protectedSecretScheme(t)
	protected := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: "bex-tenant-postgres", Namespace: "tea-a",
			Labels: map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount},
		},
		Data: map[string][]byte{"AWS_SECRET_ACCESS_KEY": []byte("shared")},
	}
	ordinary := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: "web-env", Namespace: "tea-a"},
		Data:       map[string][]byte{"FOO": []byte("bar")},
	}
	buildClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(protected, ordinary).Build()
	r := &AppReconciler{Client: buildClient, BuildClient: buildClient}
	base := func() *appv1alpha1.App {
		return &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
	}

	// Every projection field that names the protected Secret must be refused.
	fields := maps.Clone(secretMountFields)
	// The two remaining tenant-settable
	// Secret-name fields. copyCloneSecret resolves spec.cloneSecret by name
	// and relocates the Secret into the shared build namespace (stripping its
	// labels on the old code); the kubelet resolves
	// spec.externalRegistryPullSecret by name. Both belong in the same
	// denylist as the mount fields.
	fields["cloneSecret"] = func(a *appv1alpha1.App, n string) { a.Spec.CloneSecret = n }
	fields["externalRegistryPullSecret"] = func(a *appv1alpha1.App, n string) { a.Spec.ExternalRegistryPullSecret = n }
	for name, mutate := range fields {
		t.Run("rejects "+name, func(t *testing.T) {
			app := base()
			mutate(app, "bex-tenant-postgres")
			if err := r.rejectProtectedSecretRefs(context.Background(), app); !errors.Is(err, errProtectedSecretRef) {
				t.Fatalf("%s referencing a protected Secret = %v, want a refusal", name, err)
			}
		})
	}

	// An ordinary Secret reference, and no references at all, both pass.
	okApp := base()
	okApp.Spec.EnvFromSecret = "web-env"
	if err := r.rejectProtectedSecretRefs(context.Background(), okApp); err != nil {
		t.Fatalf("ordinary secret reference was refused: %v", err)
	}
	if err := r.rejectProtectedSecretRefs(context.Background(), base()); err != nil {
		t.Fatalf("App with no secret references was refused: %v", err)
	}
}

// controllerSecrets are the Secrets a workspace namespace holds beside a
// service, with the type and owner their writers give them. None is labelled.
// keys hold a private key: cert-manager and CloudNativePG write them.
// connections hold what a service connects to its datastores with.
func controllerSecrets(namespace string) (keys, connections []*corev1.Secret) {
	secret := func(name string, secretType corev1.SecretType, apiVersion, ownerKind string) *corev1.Secret {
		out := envSecret(namespace, name, map[string]string{"value": name})
		out.Type = secretType
		if ownerKind != "" {
			out.OwnerReferences = []metav1.OwnerReference{{APIVersion: apiVersion, Kind: ownerKind, Name: "owner", UID: "uid-owner", Controller: new(true)}}
		}
		return out
	}
	const cnpg, bex = "postgresql.cnpg.io/v1", "app.bex.co/v1alpha1"
	db := &appv1alpha1.Database{ObjectMeta: metav1.ObjectMeta{Name: "dpg-1"}}
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-1"}}
	longHost := strings.Repeat(strings.Repeat("a", 60)+".", 4) + "example.com"
	keys = []*corev1.Secret{
		secret(databasePublicTLSName(db), corev1.SecretTypeTLS, "", ""),
		secret(keyValueTLSName(kv), corev1.SecretTypeTLS, "", ""),
		secret(appv1alpha1.TLSSecretName("web", true, "web.example.com"), corev1.SecretTypeTLS, "", ""),
		secret(appv1alpha1.TLSSecretName("web", false, "www.example.com"), corev1.SecretTypeTLS, "", ""),
		secret(appv1alpha1.TLSSecretName("web", false, longHost), corev1.SecretTypeTLS, "", ""),
		secret("web-tls-x7k2p", corev1.SecretTypeOpaque, "cert-manager.io/v1", "Certificate"),
		secret("dpg-1-ca", corev1.SecretTypeOpaque, cnpg, "Cluster"),
		secret("dpg-1-server", corev1.SecretTypeTLS, cnpg, "Cluster"),
		secret("dpg-1-replication", corev1.SecretTypeTLS, cnpg, "Cluster"),
		secret("dpg-1-pooler", corev1.SecretTypeTLS, cnpg, "Cluster"),
	}
	credential := appv1alpha1.CredentialConnectionSecretName("dpg-1", "dpg-1-user-2")
	connections = []*corev1.Secret{
		secret(appv1alpha1.ApplicationSecretName("dpg-1"), corev1.SecretTypeBasicAuth, bex, "Database"),
		// CloudNativePG wrote it for a database created before the operator did.
		secret(appv1alpha1.ApplicationSecretName("dpg-0"), corev1.SecretTypeBasicAuth, cnpg, "Cluster"),
		secret(appv1alpha1.PoolerSecretName("dpg-1"), corev1.SecretTypeOpaque, bex, "Database"),
		secret(credential, corev1.SecretTypeOpaque, bex, "Database"),
		secret(appv1alpha1.PoolerConnectionSecretName("dpg-1", credential), corev1.SecretTypeOpaque, bex, "Database"),
		secret(appv1alpha1.DefaultConnectionSecretName("dpg-1"), corev1.SecretTypeOpaque, bex, "Database"),
		secret(kv.Name, corev1.SecretTypeOpaque, bex, "KeyValue"),
	}
	return keys, connections
}

// TestServicesReadConnectionSecretsNotPrivateKeys pins which of the Secrets
// beside it a service gets, at each place the operator resolves a name an App
// gives: the check of its fields, both reads of a build, the copy into the
// build namespace, and both copies a release makes of its configuration.
func TestServicesReadConnectionSecretsNotPrivateKeys(t *testing.T) {
	const namespace = "tea-a"
	ctx := t.Context()
	keys, connections := controllerSecrets(namespace)
	scheme := protectedSecretScheme(t)
	builder := fake.NewClientBuilder().WithScheme(scheme)
	for _, secret := range slices.Concat(keys, connections) {
		builder = builder.WithObjects(secret)
	}
	cl := builder.Build()
	r := &AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme}
	service := func() *appv1alpha1.App {
		return &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: namespace, UID: "uid-web"}}
	}
	buildReads := map[string]func(name string) error{
		"build environment": func(name string) error {
			_, err := r.readBuildSecretSources(ctx, service(), "env", []buildSecretSource{{name: name}})
			return err
		},
		"build variable": func(name string) error {
			_, err := r.readBuildEnvRefs(ctx, service(), envRefs([]appv1alpha1.EnvVar{secretKeyRef("X", name)}))
			return err
		},
	}
	releaseCopies := map[string]func(secret *corev1.Secret) error{
		"release snapshot": func(secret *corev1.Secret) error {
			return r.copyConfigSecret(ctx, service(), secret.Name, 2)
		},
		"selected release snapshot": func(secret *corev1.Secret) error {
			return r.createReleaseSnapshot(ctx, service(), secret.Name, 3, secret)
		},
	}

	for _, secret := range keys {
		t.Run("keeps "+secret.Name, func(t *testing.T) {
			fields := maps.Clone(secretMountFields)
			fields["cloneSecret"] = func(a *appv1alpha1.App, n string) { a.Spec.CloneSecret = n }
			fields["externalRegistryPullSecret"] = func(a *appv1alpha1.App, n string) { a.Spec.ExternalRegistryPullSecret = n }
			for field, set := range fields {
				app := service()
				set(app, secret.Name)
				if err := r.rejectProtectedSecretRefs(ctx, app); !errors.Is(err, errProtectedSecretRef) {
					t.Errorf("a service naming it through %s = %v, want a refusal", field, err)
				}
			}
			for read, from := range buildReads {
				if err := from(secret.Name); err == nil {
					t.Errorf("the %s read it", read)
				}
			}
			if err := r.copyCloneSecret(ctx, service(), namespace, "bex-build", secret.Name); err == nil {
				t.Error("it was copied into the build namespace")
			}
			for copied, from := range releaseCopies {
				if err := from(secret); !errors.Is(err, errProtectedSecretRef) {
					t.Errorf("the %s = %v, want a refusal", copied, err)
				}
			}
		})
	}
	for _, secret := range connections {
		t.Run("gives "+secret.Name, func(t *testing.T) {
			for field, set := range secretMountFields {
				app := service()
				set(app, secret.Name)
				if err := r.rejectProtectedSecretRefs(ctx, app); err != nil {
					t.Errorf("a service naming it through %s was refused: %v", field, err)
				}
			}
			for read, from := range buildReads {
				if err := from(secret.Name); err != nil {
					t.Errorf("the %s was refused it: %v", read, err)
				}
			}
			for copied, from := range releaseCopies {
				if err := from(secret); err != nil {
					t.Errorf("the %s was refused it: %v", copied, err)
				}
			}
		})
	}
}

// TestRejectConfiguredOperationalSecretNames is the round-11 #1 guard for the
// out-of-band operational Secrets: the shared registry pull/push credentials,
// build-namespace pull credential, tenant signing key, static-site publish
// credential, and disk-snapshot and datastore backup credentials are created by
// scripts, so a copy may lack the protected label. The operator knows their
// configured names and refuses them by name — no Secret lookup needed, so the
// denial holds even before the Secret exists, and a release copies none.
func TestRejectConfiguredOperationalSecretNames(t *testing.T) {
	scheme := protectedSecretScheme(t)
	buildClient := fake.NewClientBuilder().WithScheme(scheme).Build()
	r := &AppReconciler{
		Client:              buildClient,
		BuildClient:         buildClient,
		Scheme:              scheme,
		RegistryPullSecret:  "zot-shared-pull",
		RegistryPushSecret:  "bex-registry-push",
		TenantSignKeySecret: "bex-tenant-sign",
		StaticStore:         publish.Store{Secret: "bex-static-publish-s3"},
		BuildCacheStore:     build.CacheStore{Secret: "bex-build-cache-s3"},
		DiskSnapshots:       DiskSnapshotStore{S3Secret: "bex-disk-snapshot", AgeSecret: "bex-disk-snapshot-age"},
		PerAppRegistry:      &registry.Creds{HTPasswdName: "zot-htpasswd", ConfigName: "zot-config"},

		DatastoreBackupSecrets: []string{"bex-db-backup-s3", "bex-kv-backup-s3"},
	}
	app := func(field func(*appv1alpha1.App)) *appv1alpha1.App {
		a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: "tea-a", UID: "uid-web"}}
		field(a)
		return a
	}
	for name, mutate := range map[string]func(*appv1alpha1.App){
		"shared pull secret": func(a *appv1alpha1.App) { a.Spec.EnvFromSecret = "zot-shared-pull" },
		"push secret":        func(a *appv1alpha1.App) { a.Spec.EnvFromSecrets = []string{"bex-registry-push"} },
		"tenant signing key": func(a *appv1alpha1.App) {
			a.Spec.FilesFromSecrets = []string{"bex-tenant-sign"}
		},
		// Round-18: in a co-located install (BEX_BUILD_NAMESPACE unset) the
		// static publisher credential sits in the App's own namespace, so a
		// tenant App could mount it for bucket-wide read/write/delete across
		// every tenant's static content.
		"static publish credential": func(a *appv1alpha1.App) {
			a.Spec.Env = []appv1alpha1.EnvVar{{Name: "AWS_SECRET_ACCESS_KEY", ValueFrom: &appv1alpha1.EnvVarSource{
				SecretKeyRef: &appv1alpha1.SecretKeySelector{Name: "bex-static-publish-s3", Key: "AWS_SECRET_ACCESS_KEY"}}}}
		},
	} {
		t.Run("rejects "+name, func(t *testing.T) {
			if err := r.rejectProtectedSecretRefs(context.Background(), app(mutate)); err == nil {
				t.Fatalf("%s reference was ACCEPTED — operational credential exfil", name)
			}
		})
	}

	// Each script-made credential must be refused through EVERY
	// projection field the validator covers, not just one.
	for _, secret := range []string{
		"bex-static-publish-s3", "bex-build-cache-s3", "bex-disk-snapshot", "bex-disk-snapshot-age",
		"bex-db-backup-s3", "bex-kv-backup-s3", "zot-htpasswd", "zot-config",
	} {
		for field, mutate := range secretMountFields {
			t.Run("rejects "+secret+" via "+field, func(t *testing.T) {
				a := app(func(a *appv1alpha1.App) { mutate(a, secret) })
				if err := r.rejectProtectedSecretRefs(context.Background(), a); !errors.Is(err, errProtectedSecretRef) {
					t.Fatalf("%s via %s = %v, want a refusal", secret, field, err)
				}
			})
		}
		// Nor does a release copy one, unlabelled and present or not there yet.
		t.Run("copies no "+secret, func(t *testing.T) {
			ctx := t.Context()
			unlabelled := envSecret("tea-a", secret, map[string]string{"value": secret})
			if err := r.copyConfigSecret(ctx, app(func(*appv1alpha1.App) {}), secret, 2); !errors.Is(err, errProtectedSecretRef) {
				t.Errorf("a release snapshot of %s = %v, want a refusal", secret, err)
			}
			if err := r.createReleaseSnapshot(ctx, app(func(*appv1alpha1.App) {}), secret, 2, unlabelled); !errors.Is(err, errProtectedSecretRef) {
				t.Errorf("a selected release snapshot of %s = %v, want a refusal", secret, err)
			}
		})
	}
}

// TestMintedOperationalSecretsAreProtected: the Secrets the operator mints for
// an encrypted volume and for a database's monitoring carry the label from
// their creation. One from before that gains it on the next pass, with
// everything else as it was, and a settled one is not written again.
func TestMintedOperationalSecretsAreProtected(t *testing.T) {
	const namespace = "tea-a"
	ctx := context.Background()
	scheme := protectedSecretScheme(t)
	disk := diskApp("srv-disk", &appv1alpha1.DiskSpec{Name: "data", MountPath: "/var/data", SizeGB: 1})
	disk.Namespace, disk.UID = namespace, "uid-disk"
	claim := cnpgClaim("dpg-a", "1", testLUKSClass)
	claim.Namespace = namespace
	kv := &appv1alpha1.KeyValue{ObjectMeta: metav1.ObjectMeta{Name: "red-a", Namespace: namespace, UID: "uid-kv"}}
	starter, _ := tiers.Valkey.ByID("starter")
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-a", Namespace: namespace, UID: "uid-db"},
		Spec:       appv1alpha1.DatabaseSpec{Datadog: &appv1alpha1.DatabaseDatadog{Site: "US1", APIKeySecretName: "dpg-a-datadog-0011223344556677"}},
	}

	for name, tc := range map[string]struct {
		secret string
		mint   func(client.Client) error
	}{
		"service disk passphrase": {diskLUKSSecretName(disk.Name), func(cl client.Client) error {
			return (&AppReconciler{Client: cl, BuildClient: cl, Scheme: scheme}).ensureDiskPassphrase(ctx, disk)
		}},
		"Postgres volume passphrase": {volumeLUKSSecretName(claim.Name), func(cl client.Client) error {
			return reconcileVolumeKey(t, &DatastoreVolumeKeyReconciler{Client: cl, StorageClass: testLUKSClass}, claim)
		}},
		"Key Value volume passphrase": {volumeLUKSSecretName(keyValuePVCName(kv.Name)), func(cl client.Client) error {
			sts := &appsv1.StatefulSet{ObjectMeta: metav1.ObjectMeta{Name: kv.Name, Namespace: namespace}}
			return (&KeyValueReconciler{Client: cl, Scheme: scheme}).ensureKeyValueVolumeKey(ctx, kv, sts, starter)
		}},
		"Datadog agent": {appv1alpha1.DatadogAgentSecretName(db.Name), func(cl client.Client) error {
			return (&DatabaseReconciler{Client: cl, Scheme: scheme}).reconcileDatadogAgentSecret(ctx, db, nil)
		}},
	} {
		t.Run(name, func(t *testing.T) {
			cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(claim.DeepCopy()).Build()
			r := &AppReconciler{Client: cl, BuildClient: cl}
			pass := func() *corev1.Secret {
				t.Helper()
				if err := tc.mint(cl); err != nil {
					t.Fatal(err)
				}
				secret := &corev1.Secret{}
				if err := cl.Get(ctx, client.ObjectKey{Namespace: namespace, Name: tc.secret}, secret); err != nil {
					t.Fatal(err)
				}
				for field, mutate := range secretMountFields {
					app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: "web", Namespace: namespace, UID: "uid-web"}}
					mutate(app, tc.secret)
					if err := r.rejectProtectedSecretRefs(ctx, app); !errors.Is(err, errProtectedSecretRef) {
						t.Fatalf("a service naming it through %s = %v, want a refusal", field, err)
					}
				}
				return secret
			}

			minted := pass()
			unlabelled := minted.DeepCopy()
			delete(unlabelled.Labels, execution.LabelProtectedFromTenantMount)
			if err := cl.Update(ctx, unlabelled); err != nil {
				t.Fatal(err)
			}
			labelled := pass()
			settled := pass()
			if settled.ResourceVersion != labelled.ResourceVersion {
				t.Fatal("a pass over a labelled Secret wrote it again")
			}
			labelled.ResourceVersion = minted.ResourceVersion
			if !equality.Semantic.DeepEqual(labelled, minted) {
				t.Fatal("adding the label changed something else in the Secret")
			}
		})
	}

	// The service whose disk it is names no passphrase Secret: it stays accepted.
	if err := (&AppReconciler{}).rejectProtectedSecretRefs(ctx, disk); err != nil {
		t.Fatalf("a service with an encrypted disk was refused: %v", err)
	}
}

// TestVolumePassphraseOutlivesARefusedLabel: the label only hardens the mount
// refusal, so a write of it that fails never holds up the volume.
func TestVolumePassphraseOutlivesARefusedLabel(t *testing.T) {
	scheme := protectedSecretScheme(t)
	claim := cnpgClaim("dpg-a", "1", testLUKSClass)
	existing := &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{
			Name: volumeLUKSSecretName(claim.Name), Namespace: claim.Namespace,
			OwnerReferences: []metav1.OwnerReference{claimOwnerReference(claim)},
		},
		Data: map[string][]byte{luksPassphraseKey: []byte("passphrase")},
	}
	refused := false
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(claim, existing).
		WithInterceptorFuncs(interceptor.Funcs{Patch: func(context.Context, client.WithWatch, client.Object, client.Patch, ...client.PatchOption) error {
			refused = true
			return errors.New("refused")
		}}).Build()
	if err := reconcileVolumeKey(t, &DatastoreVolumeKeyReconciler{Client: cl, StorageClass: testLUKSClass}, claim); err != nil || !refused {
		t.Fatalf("reconcile = %v (label write tried: %t), want the volume to go on", err, refused)
	}
}

// TestAllowsOwnBuildPlaneSecretRefs covers the w6/m97 carve-out: bex-api mints
// an App's clone token and external-registry pull credential under names
// derived from that App's own name, stamps the protected label on them so no
// OTHER App can mount them, and writes those names into spec.cloneSecret /
// spec.externalRegistryPullSecret itself — so the guard refusing them failed
// every GitHub-connected deploy on the platform before any build ran. The
// carve-out is exact self-name equality on exactly those two fields; every
// sibling case in this test proves it is no wider than that.
func TestAllowsOwnBuildPlaneSecretRefs(t *testing.T) {
	scheme := protectedSecretScheme(t)
	protectedSecret := func(name string) *corev1.Secret {
		return &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
			Name: name, Namespace: "tea-a",
			Labels: map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount},
		}}
	}
	webClone := appv1alpha1.CloneSecretName("web")                     // "web-clone"
	webPull := appv1alpha1.LegacyExternalRegistryPullSecretName("web") // "web-registry-pull"
	// One per credential since w8/m529: "web-registry-pull-rgc-…".
	webCredentialPull := appv1alpha1.ExternalRegistryPullSecretName("web", "rgc-cv0a1b2c3d4e5f6g7h8i")
	buildClient := fake.NewClientBuilder().WithScheme(scheme).WithObjects(
		protectedSecret(webClone),
		protectedSecret(webPull),
		protectedSecret(webCredentialPull),
		&corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "web-env", Namespace: "tea-a"}},
	).Build()
	r := &AppReconciler{Client: buildClient, BuildClient: buildClient}
	app := func(name string, mutate func(*appv1alpha1.App)) *appv1alpha1.App {
		a := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "tea-a"}}
		mutate(a)
		return a
	}

	for name, mutate := range map[string]func(*appv1alpha1.App){
		"own clone secret": func(a *appv1alpha1.App) { a.Spec.CloneSecret = webClone },
		"own registry-pull secret": func(a *appv1alpha1.App) {
			a.Spec.ExternalRegistryPullSecret = webPull
		},
		"own per-credential registry-pull secret": func(a *appv1alpha1.App) {
			a.Spec.ExternalRegistryPullSecret = webCredentialPull
		},
		// A Restart selects the serving release's binding while the saved
		// spec names another credential's (w8/m529).
		"own per-credential secret a Restart selected": func(a *appv1alpha1.App) {
			a.Spec.ExternalRegistryPullSecret = webPull
			restartSelecting(a, webCredentialPull)
		},
		"both own build-plane secrets": func(a *appv1alpha1.App) {
			a.Spec.CloneSecret = webClone
			a.Spec.ExternalRegistryPullSecret = webPull
		},
		// The two carve-out fields coexisting with a legitimate ordinary
		// reference: the rest of the set is still validated as usual.
		"own secrets alongside an ordinary env secret": func(a *appv1alpha1.App) {
			a.Spec.CloneSecret = webClone
			a.Spec.ExternalRegistryPullSecret = webPull
			a.Spec.EnvFromSecret = "web-env"
		},
	} {
		t.Run("accepts "+name, func(t *testing.T) {
			if err := r.rejectProtectedSecretRefs(context.Background(), app("web", mutate)); err != nil {
				t.Fatalf("App's own build-plane Secret was REFUSED — every connected deploy fails: %v", err)
			}
		})
	}

	// The carve-out is self-name equality, not a "<x>-clone looks fine" suffix
	// rule: these names match the convention exactly, but belong to App "web",
	// and App "other" naming them is still exfiltration.
	for name, mutate := range map[string]func(*appv1alpha1.App){
		"another App's clone secret via cloneSecret": func(a *appv1alpha1.App) {
			a.Spec.CloneSecret = webClone
		},
		"another App's pull secret via externalRegistryPullSecret": func(a *appv1alpha1.App) {
			a.Spec.ExternalRegistryPullSecret = webPull
		},
		"another App's per-credential pull secret via externalRegistryPullSecret": func(a *appv1alpha1.App) {
			a.Spec.ExternalRegistryPullSecret = webCredentialPull
		},
		"another App's per-credential pull secret via a Restart's selection": func(a *appv1alpha1.App) {
			restartSelecting(a, webCredentialPull)
		},
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			if err := r.rejectProtectedSecretRefs(context.Background(), app("other", mutate)); err == nil {
				t.Fatalf("%s was ACCEPTED — clone-token/registry-credential exfil across Apps", name)
			}
		})
	}

	// Each field is exempt only for ITS OWN derived name: naming the clone
	// Secret through externalRegistryPullSecret (or vice versa) is not a
	// self-reference, and must not be laundered into acceptance by the other
	// field legitimately naming the same Secret. Both declaration orders,
	// because exemption is a property of the reference, not of the name.
	for name, mutate := range map[string]func(*appv1alpha1.App){
		"clone secret named through externalRegistryPullSecret": func(a *appv1alpha1.App) {
			a.Spec.ExternalRegistryPullSecret = webClone
		},
		"pull secret named through cloneSecret": func(a *appv1alpha1.App) {
			a.Spec.CloneSecret = webPull
		},
		"clone secret named through a Restart's selection": func(a *appv1alpha1.App) {
			restartSelecting(a, webClone)
		},
		"clone secret named through BOTH fields": func(a *appv1alpha1.App) {
			a.Spec.CloneSecret = webClone
			a.Spec.ExternalRegistryPullSecret = webClone
		},
		"pull secret named through BOTH fields": func(a *appv1alpha1.App) {
			a.Spec.CloneSecret = webPull
			a.Spec.ExternalRegistryPullSecret = webPull
		},
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			if err := r.rejectProtectedSecretRefs(context.Background(), app("web", mutate)); err == nil {
				t.Fatalf("%s was ACCEPTED — the wrong field's self-name is not a self-reference", name)
			}
		})
	}

	// The mount fields keep their full strictness against the App's OWN build
	// -plane Secrets: spec.cloneSecret is read by the operator's copier at
	// build time, but envFrom/files/secretKeyRef/pending would hand the same
	// GitHub installation token and registry password to tenant code at
	// runtime. Every field the validator covers, both self-names.
	for _, self := range []string{webClone, webPull, webCredentialPull} {
		fields := maps.Clone(secretMountFields)
		// The build-plane field AND a mount field naming the same
		// self-secret: the mount reference must still sink it, or the
		// carve-out becomes a laundering channel for the token.
		fields["cloneSecret + envFromSecret"] = func(a *appv1alpha1.App, n string) {
			a.Spec.CloneSecret = n
			a.Spec.EnvFromSecret = n
		}
		fields["externalRegistryPullSecret + filesFromSecrets"] = func(a *appv1alpha1.App, n string) {
			a.Spec.ExternalRegistryPullSecret = n
			a.Spec.FilesFromSecrets = []string{n}
		}
		for field, mutate := range fields {
			t.Run("refuses own "+self+" mounted via "+field, func(t *testing.T) {
				a := app("web", func(a *appv1alpha1.App) { mutate(a, self) })
				if err := r.rejectProtectedSecretRefs(context.Background(), a); err == nil {
					t.Fatalf("App's own %s via %s was ACCEPTED — tenant code would read the credential at runtime", self, field)
				}
			})
		}
	}

	// The out-of-band operational denylist runs over the full reference set,
	// carve-out included: a configured operational Secret that happens to
	// collide with an App's self-name is still refused by name.
	t.Run("refuses a configured operational Secret colliding with the self-name", func(t *testing.T) {
		rc := &AppReconciler{Client: buildClient, BuildClient: buildClient, RegistryPushSecret: webClone}
		a := app("web", func(a *appv1alpha1.App) { a.Spec.CloneSecret = webClone })
		if err := rc.rejectProtectedSecretRefs(context.Background(), a); err == nil {
			t.Fatal("configured operational Secret named via cloneSecret was ACCEPTED")
		}
	})
}

// TestStandingAppOwnProtectedCloneSurvivesReconcile covers the level-triggered
// half of the w6/m97 regression. The clone Secret remains on a released App
// after its build, so every later unrelated reconcile sees it again. An exact
// self-reference must pass the full reconcile path, not only the guard helper.
func TestStandingAppOwnProtectedCloneSurvivesReconcile(t *testing.T) {
	ctx := context.Background()
	scheme := protectedSecretScheme(t)
	cloneName := appv1alpha1.CloneSecretName("web")
	spec := appv1alpha1.AppSpec{Image: "registry.example/web:v1", CloneSecret: cloneName, Port: 3000}
	identity := desiredAppReleaseIdentity(spec)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "web", Namespace: "default", UID: "uid-web", Generation: 1,
			Finalizers: []string{finalizer},
		},
		Spec: spec,
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseRunning, Image: spec.Image, ArtifactImage: spec.Image,
			ArtifactFingerprint: identity.artifact, ReleaseFingerprint: identity.release,
			ReleaseArtifactFingerprint: identity.artifact, ReleaseGeneration: 1,
			ActiveRevision: "rev-1", ObservedGeneration: 1,
			Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Deployed",
				ObservedGeneration: 1,
			}},
		},
	}
	clone := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: cloneName, Namespace: app.Namespace,
		Labels: map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount},
	}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, clone).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes}

	if _, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: app.Name, Namespace: app.Namespace}}); err != nil {
		t.Fatalf("standing App reconcile rejected its own clone Secret: %v", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status.Phase == appv1alpha1.PhaseFailed {
		t.Fatalf("standing App phase = %q, own clone Secret must not fail a later reconcile", stored.Status.Phase)
	}
	if ready := metaReadyCondition(stored.Status.Conditions); ready != nil && ready.Reason == "ProtectedSecretReference" {
		t.Fatalf("standing App Ready condition = %+v, own clone Secret was rejected", ready)
	}
}

// TestRejectedRedeployPinsReleaseGenerationBeforeFailure covers the remaining
// w6/m97 redeploy bug. A validation failure used to return before release
// classification, leaving status.releaseGeneration on the prior release; the
// deploy projector therefore could not attribute Ready=False to the new row and
// left it queued until timeout.
func TestRejectedRedeployPinsReleaseGenerationBeforeFailure(t *testing.T) {
	ctx := context.Background()
	scheme := protectedSecretScheme(t)
	app := redeployNaming(secretMountFields["envFromSecret"], "platform-secret")
	protected := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{
		Name: "platform-secret", Namespace: app.Namespace,
		Labels: map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount},
	}}
	cl := fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, protected).
		WithStatusSubresource(&appv1alpha1.App{}).Build()
	r := &AppReconciler{Client: cl, Scheme: scheme, Mode: ModeKubernetes}

	_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: types.NamespacedName{Name: app.Name, Namespace: app.Namespace}})
	if err == nil || !strings.Contains(err.Error(), "protected operator Secret") {
		t.Fatalf("reconcile error = %v, want protected-Secret rejection", err)
	}
	var stored appv1alpha1.App
	if err := cl.Get(ctx, client.ObjectKeyFromObject(app), &stored); err != nil {
		t.Fatal(err)
	}
	if stored.Status.ReleaseGeneration != 2 {
		t.Fatalf("releaseGeneration = %d, want rejected deploy generation 2", stored.Status.ReleaseGeneration)
	}
	ready := metaReadyCondition(stored.Status.Conditions)
	if stored.Status.Phase != appv1alpha1.PhaseFailed || ready == nil || ready.Reason != "ProtectedSecretReference" || ready.ObservedGeneration != 2 {
		t.Fatalf("rejected redeploy status = %+v, want Failed/ProtectedSecretReference at generation 2", stored.Status)
	}
}

// redeployNaming is generation 2 of App web, a deploy over a running
// generation 1 whose spec names secret through set.
func redeployNaming(set func(*appv1alpha1.App, string), secret string) *appv1alpha1.App {
	previousSpec := appv1alpha1.AppSpec{Image: "registry.example/web:v1", Port: 3000}
	previous := desiredAppReleaseIdentity(previousSpec)
	app := &appv1alpha1.App{
		ObjectMeta: metav1.ObjectMeta{
			Name: "web", Namespace: "default", UID: "uid-web", Generation: 2,
			Finalizers: []string{finalizer},
		},
		Spec: appv1alpha1.AppSpec{Image: "registry.example/web:v2", Port: 3000},
		Status: appv1alpha1.AppStatus{
			Phase: appv1alpha1.PhaseRunning, Image: previousSpec.Image, ArtifactImage: previousSpec.Image,
			ArtifactFingerprint: previous.artifact, ReleaseFingerprint: previous.release,
			ReleaseArtifactFingerprint: previous.artifact, ReleaseGeneration: 1,
			ActiveRevision: "rev-1", ObservedGeneration: 1,
		},
	}
	set(app, secret)
	metav1.SetMetaDataAnnotation(&app.ObjectMeta, appv1alpha1.AnnotationReleaseGeneration, "2")
	return app
}

// TestRefusedReleaseLeavesNoCopyOfItsSecret: a release refused for a Secret
// an App may not name, by any field, leaves no copy of that Secret's data and
// no record of its spec, so no later release can name a copy, or replay the
// record, in its place.
func TestRefusedReleaseLeavesNoCopyOfItsSecret(t *testing.T) {
	const value = "platform-only-value"
	for source, refuse := range map[string]func(*corev1.Secret, *AppReconciler){
		"platform-secret": func(s *corev1.Secret, _ *AppReconciler) {
			s.Labels = map[string]string{execution.LabelProtectedFromTenantMount: execution.ProtectedFromTenantMount}
		},
		"bex-disk-snapshot-age": func(_ *corev1.Secret, r *AppReconciler) { r.DiskSnapshots.AgeSecret = "bex-disk-snapshot-age" },
		"bex-disk-snapshot":     func(_ *corev1.Secret, r *AppReconciler) { r.DiskSnapshots.S3Secret = "bex-disk-snapshot" },
	} {
		for field, set := range secretMountFields {
			t.Run(source+" via "+field, func(t *testing.T) {
				ctx := t.Context()
				scheme := protectedSecretScheme(t)
				app := redeployNaming(set, source)
				secret := envSecret(app.Namespace, source, map[string]string{"value": value})
				r := &AppReconciler{Scheme: scheme, Mode: ModeKubernetes}
				refuse(secret, r)
				r.Client = fake.NewClientBuilder().WithScheme(scheme).WithObjects(app, secret).
					WithStatusSubresource(&appv1alpha1.App{}).Build()

				_, err := r.Reconcile(ctx, reconcile.Request{NamespacedName: client.ObjectKeyFromObject(app)})
				if !errors.Is(err, errProtectedSecretRef) {
					t.Fatalf("reconcile = %v, want the release refused", err)
				}
				var secrets corev1.SecretList
				if err := r.List(ctx, &secrets, client.InNamespace(app.Namespace)); err != nil {
					t.Fatal(err)
				}
				for _, s := range secrets.Items {
					if s.Name == source {
						continue
					}
					if s.Name == appv1alpha1.ReleaseRecordName(app.Name, 2) {
						t.Errorf("the refused release left its record %s", s.Name)
					}
					for _, v := range s.Data {
						if string(v) == value {
							t.Errorf("the refused release copied %s into %s", source, s.Name)
						}
					}
				}
				copyName := appv1alpha1.AppReleaseSnapshotName(app.Name, source, 2)
				if err := r.Get(ctx, client.ObjectKey{Namespace: app.Namespace, Name: copyName}, &corev1.Secret{}); !apierrors.IsNotFound(err) {
					t.Errorf("a later release naming %s finds it: %v", copyName, err)
				}
			})
		}
	}
}

// restartSelecting makes a the current release of a Restart that selected
// generation 1 with pullSecret as its recorded registry binding.
func restartSelecting(a *appv1alpha1.App, pullSecret string) {
	a.Generation, a.Status.ReleaseGeneration, a.Status.SelectedReleaseGeneration = 2, 2, 2
	a.Spec.ReleaseConfig = &appv1alpha1.ReleaseConfigReference{Generation: 2, SourceGeneration: 1, Image: "nginx@sha256:aa",
		Registry: &appv1alpha1.ReleaseRegistryBinding{PullSecret: pullSecret}}
}
