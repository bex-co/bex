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

package registry

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const builderPassword = "builder-password"

// newSnapshotPushFixture is an install whose snapshot push Secret holds
// bex-builder's credential as `kubectl apply` wrote it, and whose Zot serves
// what the test projects. probes counts the requests Zot answers.
func newSnapshotPushFixture(t *testing.T, objs ...client.Object) (c *Creds, zot *projectedZot, probes *atomic.Int32) {
	t.Helper()
	c, _ = newVerifyFixture(t, &fakeZot{}, 0)
	zot, probes = &projectedZot{}, &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		probes.Add(1)
		zot.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	c.Registry = strings.TrimPrefix(srv.URL, "http://")
	c.SandboxMeterUsers = true
	for _, obj := range objs {
		if err := c.Client.Create(context.Background(), obj); err != nil {
			t.Fatal(err)
		}
	}
	return c, zot, probes
}

func snapshotJobNamespace() *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: SnapshotJobNamespace}}
}

// builderPushSecret is the Secret as an install before the committer has it.
func builderPushSecret(c *Creds) *corev1.Secret {
	data := map[string][]byte{corev1.DockerConfigJsonKey: c.dockerConfig(zotBuilderUser, builderPassword)}
	applied, _ := json.Marshal(map[string]any{"data": data})
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Namespace: SnapshotJobNamespace, Name: SnapshotPushSecretName,
			Annotations: map[string]string{corev1.LastAppliedConfigAnnotation: string(applied), "example.com/kept": "yes"}},
		Type: corev1.SecretTypeDockerConfigJson,
		Data: data,
	}
}

// The commit Jobs' push Secret moves to the committer only once the running Zot
// accepts it both on snapshots/** and under a workspace's own pattern, and
// nothing of the credential it replaces stays in the object.
func TestSnapshotPushSecretMovesToTheCommitterOnceZotAcceptsIt(t *testing.T) {
	ctx := context.Background()
	c, zot, probes := newSnapshotPushFixture(t, snapshotJobNamespace())
	if err := c.Client.Create(ctx, builderPushSecret(c)); err != nil {
		t.Fatal(err)
	}
	const ns = "tea-a-sandbox"
	if err := c.EnsureSnapshotCreds(ctx, ns); err != nil {
		t.Fatal(err)
	}
	before := readSecret(t, c, SnapshotJobNamespace, SnapshotPushSecretName)
	refused := func(state, pattern string) {
		t.Helper()
		err := c.EnsureSandboxMeterCreds(ctx)
		if err == nil || !strings.Contains(err.Error(), "does not accept "+SandboxCommitterUser+" on "+pattern) {
			t.Errorf("%s: err = %v, want Zot's refusal on %s", state, err, pattern)
		}
		if after := readSecret(t, c, SnapshotJobNamespace, SnapshotPushSecretName); after.ResourceVersion != before.ResourceVersion {
			t.Fatalf("%s: the push Secret was written", state)
		}
	}

	refused("Zot has reloaded nothing", snapshotsRepoGlob)

	if err := zot.project(ctx, c.Client); err != nil {
		t.Fatal(err)
	}
	granted := readSecret(t, c, c.ZotNamespace, c.ConfigName).Data[zotConfigKey]
	partial := mustDecode(t, granted)
	removeZotRepoUser(partial, SnapshotRepoGlob(ns), SandboxCommitterUser)
	document, _ := json.Marshal(partial)
	zot.serve(document)
	refused("Zot has the committer on snapshots/** alone", SnapshotRepoGlob(ns))

	zot.serve(granted)
	if err := c.EnsureSandboxMeterCreds(ctx); err != nil {
		t.Fatal(err)
	}
	after := readSecret(t, c, SnapshotJobNamespace, SnapshotPushSecretName)
	password, err := c.passwordFrom(after.Data[corev1.DockerConfigJsonKey], SandboxCommitterUser)
	if err != nil {
		t.Fatal(err)
	}
	if minted := readSecret(t, c, c.ZotNamespace, SandboxMeterSecretName).Data[SandboxCommitterPasswordKey]; password != string(minted) {
		t.Error("the push Secret's password is not the one Zot verifies")
	}
	whole, _ := json.Marshal(after)
	for _, trace := range []string{zotBuilderUser, builderPassword, base64.StdEncoding.EncodeToString(builderPushSecret(c).Data[corev1.DockerConfigJsonKey])} {
		if strings.Contains(string(whole), trace) {
			t.Errorf("the push Secret still carries the replaced credential: %s", whole)
		}
	}
	if after.Type != corev1.SecretTypeDockerConfigJson || after.Annotations["example.com/kept"] != "yes" {
		t.Errorf("type %q, annotations %v: only the credential may change", after.Type, after.Annotations)
	}

	probed := probes.Load()
	if err := c.EnsureSandboxMeterCreds(ctx); err != nil {
		t.Fatal(err)
	}
	if again := readSecret(t, c, SnapshotJobNamespace, SnapshotPushSecretName); again.ResourceVersion != after.ResourceVersion || probes.Load() != probed {
		t.Error("a second run rewrote the push Secret or probed Zot again")
	}
}

// A new install has the Jobs' namespace and no push Secret in it.
func TestSnapshotPushSecretIsCreatedWhenMissing(t *testing.T) {
	ctx := context.Background()
	c, zot, _ := newSnapshotPushFixture(t, snapshotJobNamespace())
	if err := c.EnsureSandboxMeterCreds(ctx); err == nil {
		t.Fatal("Zot has not reloaded the committer yet: want an error to retry on")
	}
	if err := zot.project(ctx, c.Client); err != nil {
		t.Fatal(err)
	}
	if err := c.EnsureSandboxMeterCreds(ctx); err != nil {
		t.Fatal(err)
	}
	sec := readSecret(t, c, SnapshotJobNamespace, SnapshotPushSecretName)
	if _, err := c.passwordFrom(sec.Data[corev1.DockerConfigJsonKey], SandboxCommitterUser); err != nil || sec.Type != corev1.SecretTypeDockerConfigJson {
		t.Errorf("push Secret: type %q, %v", sec.Type, err)
	}
}

// Without sandbox snapshots there is no namespace to write to: the users are
// provisioned all the same, and nothing asks Zot.
func TestNoSnapshotPushSecretWithoutTheJobsNamespace(t *testing.T) {
	ctx := context.Background()
	c, _, probes := newSnapshotPushFixture(t)
	if err := c.EnsureSandboxMeterCreds(ctx); err != nil {
		t.Fatalf("an install without %s: %v", SnapshotJobNamespace, err)
	}
	var secrets corev1.SecretList
	if err := c.Client.List(ctx, &secrets, client.InNamespace(SnapshotJobNamespace)); err != nil || len(secrets.Items) != 0 || probes.Load() != 0 {
		t.Errorf("%d Secrets, %d probes, %v: want none", len(secrets.Items), probes.Load(), err)
	}
}
