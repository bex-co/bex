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
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func TestKeyValueConnectionSecretDataRegionalExternalURI(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name     string
		region   string
		username string
		public   bool
		wantExt  string
	}{
		{
			name:     "default oregon regional externalUri",
			username: "red-a",
			public:   true,
			wantExt:  "rediss://red-a:secret@oregon-keyvalue.kv.bex.co:6379",
		},
		{
			name:     "stamped frankfurt regional externalUri",
			region:   "frankfurt",
			username: "red-a",
			public:   true,
			wantExt:  "rediss://red-a:secret@frankfurt-keyvalue.kv.bex.co:6379",
		},
		{
			name:     "legacy default-user keeps per-store externalUri",
			region:   "frankfurt",
			username: "",
			public:   true,
			wantExt:  "rediss://default:secret@red-a.kv.bex.co:6379",
		},
		{
			name:     "private store omits externalUri",
			region:   "oregon",
			username: "red-a",
			public:   false,
			wantExt:  "",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kv := &appv1alpha1.KeyValue{
				ObjectMeta: metav1.ObjectMeta{Name: "red-a", Namespace: "tea-a"},
				Status:     appv1alpha1.KeyValueStatus{Username: tc.username},
			}
			if tc.region != "" {
				kv.Annotations = map[string]string{appv1alpha1.AnnotationRegion: tc.region}
			}
			data := keyValueConnectionSecretData(kv, "secret", "red-a.tea-a.svc", tc.public, "kv.bex.co")
			got := string(data["externalUri"])
			if got != tc.wantExt {
				t.Fatalf("externalUri = %q, want %q", got, tc.wantExt)
			}
		})
	}
}
