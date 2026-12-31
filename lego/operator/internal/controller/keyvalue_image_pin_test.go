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
	"maps"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// keyvalue_image_pin_test.go guards the CLASS, not a sample of it (w1/m73).
//
// The digest-pinning inventory was re-reported by seven consecutive security
// rounds partly because each pass pinned the images it happened to touch and
// asserted those. A test that names the images it knows about cannot fail when
// somebody adds an eighth — so this one derives the expectation from the CRD
// instead: every Valkey major a tenant is PERMITTED to ask for must have a
// pinned digest recorded for it.

// permittedVersionsRE reads the kubebuilder enum marker off KeyValueSpec.Version
// — the same line the generated CRD schema is built from, so the test cannot
// drift from what the API actually accepts.
var permittedVersionsRE = regexp.MustCompile(`\+kubebuilder:validation:Enum=([^\n]+)`)

func permittedValkeyVersions(t *testing.T) []string {
	t.Helper()
	src, err := os.ReadFile("../../../types/v1alpha1/keyvalue_types.go")
	if err != nil {
		t.Fatalf("read keyvalue_types.go: %v", err)
	}
	// The Version field's marker is the one immediately preceding `Version string`.
	idx := strings.Index(string(src), "Version string `json:\"version,omitempty\"`")
	if idx < 0 {
		t.Fatal("KeyValueSpec.Version not found — did the field move?")
	}
	m := permittedVersionsRE.FindAllStringSubmatch(string(src)[:idx], -1)
	if len(m) == 0 {
		t.Fatal("no kubebuilder enum marker found before KeyValueSpec.Version")
	}
	var out []string
	for raw := range strings.SplitSeq(m[len(m)-1][1], ";") {
		if v := strings.Trim(strings.TrimSpace(raw), `"`); v != "" {
			out = append(out, v)
		}
	}
	return out
}

func TestValkeyImagesArePinnedForEveryPermittedVersion(t *testing.T) {
	versions := permittedValkeyVersions(t)
	if len(versions) == 0 {
		t.Fatal("parsed an empty permitted-version set — the guard would be vacuous")
	}
	t.Logf("permitted spec.version values: %v", versions)

	for _, v := range versions {
		image, ok := kvVersionImages[v]
		if !ok {
			t.Errorf("spec.version=%q is permitted by the CRD enum but kvVersionImages has no entry — a tenant asking for it would run an unpinned tag.\n"+
				"Resolve the digest (docker buildx imagetools inspect valkey/valkey:%s-alpine --format '{{.Manifest.Digest}}') and add it.", v, v)
			continue
		}
		if !strings.Contains(image, "@sha256:") {
			t.Errorf("kvVersionImages[%q] = %q is not digest-pinned", v, image)
		}
		// And the resolver must actually return it.
		if got := valkeyImage(v); got != image {
			t.Errorf("valkeyImage(%q) = %q, want %q", v, got, image)
		}
	}
}

// TestValkeyImageNeverComposesAMutableTag: the resolver has no path that
// concatenates a version into a tag. An unrecognized version — which the CRD
// enum should make unreachable — falls back to the pinned default rather than
// to whatever `valkey:<version>-alpine` resolves to today.
func TestValkeyImageNeverComposesAMutableTag(t *testing.T) {
	for _, v := range []string{"", "8", "7", "9", "unknown", "latest", "8-alpine"} {
		got := valkeyImage(v)
		if !strings.Contains(got, "@sha256:") {
			t.Errorf("valkeyImage(%q) = %q — not digest-pinned", v, got)
		}
	}
	if got := valkeyImage("9"); got != kvDefaultImage {
		t.Errorf("valkeyImage(unrecognized) = %q, want the pinned default", got)
	}
}

// TestKeyValueSidecarImageIsPinned covers the other half of the tenant pod: the
// exporter runs beside the datastore and is handed its password, so it is code
// with the same reach as the datastore itself.
func TestKeyValueSidecarImageIsPinned(t *testing.T) {
	if !strings.Contains(kvExporterImage, "@sha256:") {
		t.Errorf("kvExporterImage = %q is not digest-pinned", kvExporterImage)
	}
	if !strings.Contains(kvDefaultImage, "@sha256:") {
		t.Errorf("kvDefaultImage = %q is not digest-pinned", kvDefaultImage)
	}
}

// bexImages is where every image bex runs beside or for a tenant's comes from.
// Docker Hub counts anonymous pulls by address, and every workspace shares the
// platform's.
const bexImages = "ghcr.io/bex-co/"

func wantBexImages(t *testing.T, pod string, spec corev1.PodSpec) {
	t.Helper()
	for _, c := range slices.Concat(spec.InitContainers, spec.Containers) {
		if !strings.HasPrefix(c.Image, bexImages) {
			t.Errorf("%s: container %s starts from %s: name bex's copy (native-image-copies.yml, docs/ADR060 D7)", pod, c.Name, c.Image)
		}
	}
}

// The other half of TestNoBuildPodStartsFromDockerHub (internal/build): a node
// that is added while Docker Hub refuses the platform can still start a Key
// Value and its Jobs, and gets the profile a render-v1 service waits for
// (w8-routine/613).
func TestNoKeyValueOrSeccompPodStartsFromDockerHub(t *testing.T) {
	r := &KeyValueReconciler{Backup: testKeyValueBackupStore, BackupHelperImage: testBackupHelperImage}
	r.Backup.AgePublicKey = "age1sentinel"
	for _, version := range permittedValkeyVersions(t) {
		kv := isolatedKV("")
		kv.Spec = appv1alpha1.KeyValueSpec{Plan: "starter", Version: version}
		plan, _ := resolveKVPlan(kv.Spec)
		sts := &appsv1.StatefulSet{}
		applyKeyValueStatefulSet(sts, kv, keyValueIntentFor(kv, plan, 1, "", false, true))
		if n := len(sts.Spec.Template.Spec.InitContainers); n != 1 {
			t.Errorf("version %s: %d init containers, want the persistence handoff", version, n)
		}
		wantBexImages(t, "Key Value "+version, sts.Spec.Template.Spec)
		wantBexImages(t, "backup "+version, r.keyValueBackupCronJobSpec(kv, plan, "platform").JobTemplate.Spec.Template.Spec)
		wantBexImages(t, "purge", r.keyValueBackupPurgeJob(kv).Spec.Template.Spec)
	}
	wantBexImages(t, "seccomp-profiles", seccompProfilesDaemonSet(t).Spec.Template.Spec)
}

// dockerHubNames are the names a Key Value's pod had for its images before
// w8-routine/613, which every store of that time runs until it next restarts.
var dockerHubNames = map[string]string{
	kvDefaultImage:       "valkey/valkey:8-alpine@sha256:a038175878d66b9d274fbf8be73c0305e93798b83917647f167e18cef3c71eec",
	kvVersionImages["7"]: "valkey/valkey:7-alpine@sha256:211d9cb02395987d3740b11fdbb7be0cb66c5f36a065640ce5753c933700d6cc",
	kvExporterImage:      "oliver006/redis_exporter:alpine@sha256:d4e0a0ad55fa4f968eea4519b518b16dac887debd06c790a6be2f60940538d82",
}

func keyValuePodImages(spec corev1.PodSpec) map[string]string {
	images := map[string]string{}
	for _, c := range slices.Concat(spec.InitContainers, spec.Containers) {
		images[c.Name] = c.Image
	}
	return images
}

// nameImages gives every container of spec the name rename has for its image.
func nameImages(spec *corev1.PodSpec, rename map[string]string) {
	for _, containers := range [][]corev1.Container{spec.InitContainers, spec.Containers} {
		for i := range containers {
			if name, ok := rename[containers[i].Image]; ok {
				containers[i].Image = name
			}
		}
	}
}

// A new name for the same image restarts no running store, whatever else its
// template still waits to adopt. A store that restarts for a reason of its own,
// a suspended one and a new one start from the new name.
func TestANewImageNameRestartsNoKeyValue(t *testing.T) {
	pending := map[string]func(*appv1alpha1.KeyValue, *appsv1.StatefulSet){
		"nothing":           func(*appv1alpha1.KeyValue, *appsv1.StatefulSet) {},
		"client limit":      func(_ *appv1alpha1.KeyValue, sts *appsv1.StatefulSet) { dropValkeyMaxclients(sts) },
		"priority class":    func(_ *appv1alpha1.KeyValue, sts *appsv1.StatefulSet) { sts.Spec.Template.Spec.PriorityClassName = "" },
		"maxmemory policy":  func(kv *appv1alpha1.KeyValue, _ *appsv1.StatefulSet) { kv.Spec.MaxmemoryPolicy = "volatile-ttl" },
		"environment label": func(kv *appv1alpha1.KeyValue, _ *appsv1.StatefulSet) { kv.Labels[labelEnvironment] = "env-b" },
	}
	all := slices.Collect(maps.Values(pending))
	pending["all of them"] = func(kv *appv1alpha1.KeyValue, sts *appsv1.StatefulSet) {
		for _, change := range all {
			change(kv, sts)
		}
	}
	for _, plan := range []string{"free", "starter"} {
		for _, version := range []string{"", "7", "8"} {
			for waiting, change := range pending {
				name := plan + ", version " + version + ", waiting for " + waiting
				kv := isolatedKV("")
				kv.Spec = appv1alpha1.KeyValueSpec{Plan: plan, Version: version, MaxmemoryPolicy: "allkeys-lru"}
				write := func(sts *appsv1.StatefulSet) *appsv1.StatefulSet {
					tier, storage := resolveKVPlan(kv.Spec)
					intent := keyValueIntentFor(kv, tier, storage, "", false, true)
					intent.skipPersistenceInit = tier.InMemory()
					sts = sts.DeepCopy()
					applyKeyValueStatefulSet(sts, kv, intent)
					return sts
				}
				running := write(&appsv1.StatefulSet{})
				copies := keyValuePodImages(running.Spec.Template.Spec)
				running.CreationTimestamp, running.ResourceVersion = metav1.Now(), "7"
				nameImages(&running.Spec.Template.Spec, dockerHubNames)
				for container, image := range keyValuePodImages(running.Spec.Template.Spec) {
					if strings.HasPrefix(image, bexImages) {
						t.Fatalf("%s: the older store's %s already runs %s", name, container, image)
					}
				}
				change(kv, running)

				if got := write(running); !equality.Semantic.DeepEqual(got.Spec.Template, running.Spec.Template) {
					t.Errorf("%s: the new names restarted the store: %v", name, keyValuePodImages(got.Spec.Template.Spec))
				}

				// Another digest is another image, and one is enough to restart
				// the pod, so every container then starts from its new name.
				patched := running.DeepCopy()
				nameImages(&patched.Spec.Template.Spec, map[string]string{dockerHubNames[kvExporterImage]: "oliver006/redis_exporter:alpine@" + digestOf("b")})
				if got := keyValuePodImages(write(patched).Spec.Template.Spec); !maps.Equal(got, copies) {
					t.Errorf("%s: a store on another exporter build kept %v", name, got)
				}
				kv.Spec.Suspended = true
				if got := keyValuePodImages(write(running).Spec.Template.Spec); !maps.Equal(got, copies) {
					t.Errorf("%s: a suspended store would resume from %v", name, got)
				}
				kv.Spec.Suspended, kv.Spec.Plan = false, "standard"
				if got := keyValuePodImages(write(running).Spec.Template.Spec); got["metrics"] != copies["metrics"] || got[keyValueContainerName] != copies[keyValueContainerName] {
					t.Errorf("%s: a store that restarts for its new plan starts from %v", name, got)
				}
			}
		}
	}
}
