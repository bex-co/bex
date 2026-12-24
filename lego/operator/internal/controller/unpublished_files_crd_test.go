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
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	apiextensionsv1 "k8s.io/apiextensions-apiserver/pkg/apis/apiextensions/v1"
	"sigs.k8s.io/yaml"

	"github.com/bex-co/bex/lego/operator/internal/identity"
)

// w8-routine/m988: the App CRD's status.unpublishedFiles holds every report
// the upload can write: its MaxUnpublishedFiles files, the longest path
// ShownStaticPath gives with a directory's slash, and every reason
// (w8-routine/489 added a FIFO's and an unreadable entry's). A record
// the schema refused would fail the status write that makes the site live.
func TestCRDHoldsEveryUnpublishedReport(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "config", "crd", "bases", "app.bex.co_apps.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	var crd apiextensionsv1.CustomResourceDefinition
	if err := yaml.Unmarshal(raw, &crd); err != nil {
		t.Fatal(err)
	}
	longest := 0 // bytes, which a path's characters never pass
	for n := range 2 * identity.MaxStaticKeyBytes {
		longest = max(longest, len(identity.ShownStaticPath(strings.Repeat("d", n))+"/"))
	}
	for _, v := range crd.Spec.Versions {
		files := v.Schema.OpenAPIV3Schema.Properties["status"].Properties["unpublishedFiles"].Properties["files"]
		if files.MaxItems == nil || *files.MaxItems < identity.MaxUnpublishedFiles {
			t.Errorf("%s: status.unpublishedFiles.files holds %v items, want at least %d", v.Name, files.MaxItems, identity.MaxUnpublishedFiles)
		}
		item := files.Items.Schema.Properties
		if path := item["path"]; path.MaxLength == nil || int(*path.MaxLength) < longest {
			t.Errorf("%s: a path holds %v characters, want at least %d", v.Name, path.MaxLength, longest)
		}
		var reasons []string
		for _, e := range item["reason"].Enum {
			var s string
			if err := json.Unmarshal(e.Raw, &s); err != nil {
				t.Fatal(err)
			}
			reasons = append(reasons, s)
		}
		for _, reason := range identity.UnpublishedReasons {
			if !slices.Contains(reasons, reason) {
				t.Errorf("%s: the reason enum %q lacks %q; regenerate with `make manifests`", v.Name, reasons, reason)
			}
		}
	}
}
