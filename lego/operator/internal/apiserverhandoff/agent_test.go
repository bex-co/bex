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

package apiserverhandoff

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

const manifestBody = "apiVersion: v1\nkind: Pod\nmetadata:\n  name: kube-apiserver\n"

// TestAgentStopsTheAPIServerOnlyWhenAsked: the manifest moves aside, to a name
// the kubelet ignores, only on a cordoned node drain-guard asked about, once.
func TestAgentStopsTheAPIServerOnlyWhenAsked(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name        string
		annotations map[string]string
		cordoned    bool
		wantMoved   bool
	}{
		{"asked on a cordoned node", map[string]string{StopAnnotation: "2026-12-11T08:59:00Z"}, true, true},
		{"not asked", nil, true, false},
		{"asked on a node still schedulable", map[string]string{StopAnnotation: "2026-12-11T08:59:00Z"}, false, false},
		{"an empty request", map[string]string{StopAnnotation: ""}, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, Manifest), []byte(manifestBody), 0o600); err != nil {
				t.Fatal(err)
			}
			node := &corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "cp-1", Annotations: tc.annotations}, Spec: corev1.NodeSpec{Unschedulable: tc.cordoned}}
			a := &Agent{Nodes: fake.NewClientBuilder().WithScheme(scheme).WithObjects(node).Build(), NodeName: "cp-1", ManifestDir: dir}

			moved, err := a.Check(context.Background())
			if err != nil || moved != tc.wantMoved {
				t.Fatalf("Check = (%v, %v), want (%v, nil)", moved, err, tc.wantMoved)
			}
			_, liveErr := os.Stat(filepath.Join(dir, Manifest))
			stopped, stoppedErr := os.ReadFile(filepath.Join(dir, StoppedManifest))
			if tc.wantMoved {
				if !os.IsNotExist(liveErr) || stoppedErr != nil || string(stopped) != manifestBody {
					t.Fatalf("after a stop: live manifest err=%v, stopped manifest %q err=%v; want only the stopped one, intact", liveErr, stopped, stoppedErr)
				}
				// Asked again (every few seconds until the node goes): nothing left to move.
				if again, err := a.Check(context.Background()); again || err != nil {
					t.Fatalf("second Check = (%v, %v), want (false, nil)", again, err)
				}
				return
			}
			if liveErr != nil || !os.IsNotExist(stoppedErr) {
				t.Fatalf("without a stop: live manifest err=%v, stopped manifest err=%v; want the live one untouched", liveErr, stoppedErr)
			}
		})
	}

	t.Run("a node that cannot be read", func(t *testing.T) {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, Manifest), []byte(manifestBody), 0o600); err != nil {
			t.Fatal(err)
		}
		a := &Agent{Nodes: fake.NewClientBuilder().WithScheme(scheme).Build(), NodeName: "cp-1", ManifestDir: dir}
		if moved, err := a.Check(context.Background()); moved || err == nil {
			t.Fatalf("Check = (%v, %v), want an error and nothing moved", moved, err)
		}
		if _, err := os.Stat(filepath.Join(dir, Manifest)); err != nil {
			t.Fatalf("live manifest: %v, want it untouched", err)
		}
	})
}
