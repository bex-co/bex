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

package logstreams

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestResourceLogStreamsAnswerAZeroLimitWithEveryRow: Render's list answers
// an explicit zero limit with every row, as its other lists with more than a
// page do (read live 2026-12-24, w6/m1164), so 25 overrides read 25 under a
// zero where an absent limit reads the first 20.
func TestResourceLogStreamsAnswerAZeroLimitWithEveryRow(t *testing.T) {
	svc, _, _ := newTest("scale")
	ctx := as("admin")
	const overrides = 25
	for i := range overrides {
		id, name := fmt.Sprintf("srv-%020d", i), fmt.Sprintf("web-%02d", i)
		app := &appv1alpha1.App{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: testWS,
			Labels: map[string]string{core.LabelTenant: testWS, core.LabelAppID: id, core.LabelServiceName: name}}}
		if err := svc.Client.Create(context.Background(), app); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.PutResource(ctx, id, ResourceInput{Setting: SettingDrop}); err != nil {
			t.Fatalf("PUT drop for %s: %v", id, err)
		}
	}
	for _, tc := range []struct {
		query string
		want  int
	}{{"", core.DefaultPageLimit}, {"?limit=0", overrides}, {"?limit=-0", overrides}, {"?limit=1", 1}} {
		w := restDo(svc, ctx, http.MethodGet, "/v1/logs/streams/resource"+tc.query, "")
		var rows []map[string]any
		if err := json.Unmarshal(w.Body.Bytes(), &rows); w.Code != http.StatusOK || err != nil || len(rows) != tc.want {
			t.Errorf("GET /v1/logs/streams/resource%s = %d, %d rows (%v), want 200 and %d", tc.query, w.Code, len(rows), err, tc.want)
		}
	}
}
