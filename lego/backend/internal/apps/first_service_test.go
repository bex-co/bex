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
package apps

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// The workspace's first service is recorded by the create that lands, of any
// type, and by nothing else (w1/m686): not a preview, a refusal, a create the
// cluster rejected, or a build source, which is not a service.
func TestFirstServiceIsRecordedByACreateThatLands(t *testing.T) {
	newRecorder := func(s *Service) *[]string {
		recorded := &[]string{}
		s.MarkFirstServiceCreated = func(_ context.Context, workspaceID string) error {
			*recorded = append(*recorded, workspaceID)
			return nil
		}
		return recorded
	}
	ctx := ctxAs("dana")
	for _, req := range []CreateRequest{
		{Name: "web", Image: "nginx"},
		{Name: "site", Type: "static_site", Repo: "https://github.com/acme/site", PublishPath: "public"},
		{Name: "api", Type: "private_service", Plan: "starter", Image: "nginx"},
		{Name: "queue", Type: "background_worker", Plan: "starter", Image: "nginx"},
		{Name: "nightly", Type: "cron_job", Plan: "starter", Schedule: "0 0 * * *", Image: "nginx"},
	} {
		req.OwnerID = "tea-2"
		t.Run(req.Name, func(t *testing.T) {
			s := danaService()
			recorded := newRecorder(s)
			preview := req
			preview.DryRun = true
			if _, err := s.Create(ctx, preview); err != nil {
				t.Fatal(err)
			}
			invalid := req
			invalid.Plan = "no-such-plan"
			if _, err := s.Create(ctx, invalid); err == nil {
				t.Fatal("a create on a plan that does not exist succeeded")
			}
			cluster := s.Client
			s.Client = createErrorClient{Client: cluster, err: errors.New("CR rejected")}
			if _, err := s.Create(ctx, req); err == nil {
				t.Fatal("a create the cluster rejected succeeded")
			}
			if len(*recorded) != 0 {
				t.Fatalf("recorded %v before any create landed", *recorded)
			}
			s.Client = cluster
			if _, err := s.Create(ctx, req); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(*recorded, []string{"tea-2"}) {
				t.Fatalf("recorded %v, want tea-2 once", *recorded)
			}
		})
	}

	t.Run("a build source", func(t *testing.T) {
		s, _, ctx := newBuildSourceService(t)
		recorded := newRecorder(s)
		if _, err := s.CreateBuildSource(ctx, monorepoSource); err != nil {
			t.Fatal(err)
		}
		if len(*recorded) != 0 {
			t.Fatalf("a build source recorded %v", *recorded)
		}
	})
}
