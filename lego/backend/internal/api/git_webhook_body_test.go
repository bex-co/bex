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

package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// gitPush is a signed push of after to acme/app's main, padded to size bytes.
func gitPush(t *testing.T, after string, size int) []byte {
	t.Helper()
	base, err := json.Marshal(map[string]any{
		"ref": "refs/heads/main", "after": after,
		"repository":  map[string]string{"clone_url": "https://github.com/acme/app.git"},
		"head_commit": map[string]string{"id": after, "message": "merge the long-lived branch"},
	})
	if err != nil {
		t.Fatal(err)
	}
	pad := size - len(base) - len(`"pad":"",`)
	return append([]byte(`{"pad":"`+strings.Repeat("x", pad)+`",`), base[1:]...)
}

func signedGitWebhook(body []byte) *http.Request {
	r := httptest.NewRequest(http.MethodPost, "/v1/webhooks/git", bytes.NewReader(body))
	r.Header.Set("X-Hub-Signature-256", signGitWebhook("manual-key", body))
	r.Header.Set("X-GitHub-Event", "push")
	return r
}

// w2/m1207: through the route's own limiter and cap, a push of every size
// GitHub sends deploys once (the handler cut bodies at 1 MiB and the route at
// 2 MiB before), one past 25 MiB is 413 rather than a false 401, and the
// Stripe webhook keeps the 2 MiB cap.
func TestGitWebhookTakesEveryPayloadGitHubSends(t *testing.T) {
	app := sampleApp("web")
	app.Spec.Image = ""
	app.Spec.Repo, app.Spec.Branch, app.Spec.AutoDeploy = "https://github.com/acme/app", "main", true
	cl := fakeClient(app)
	srv := NewServer(&core.Base{Client: cl, Namespace: "default"}, Deps{})
	srv.HydraAdminURL = fakeHydraURL(t)
	srv.WebhookSecret = "manual-key"
	srv.WebhookRateLimiter = NewRateLimiter(600, 10)
	srv.MaxBodyBytes = 2 << 20 // BEX_MAX_BODY_BYTES's default
	srv.StripeWebhook = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	h, err := srv.Handler()
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}

	for i, size := range []int{1<<20 + 1, 2<<20 + 1, 25_000_000} {
		after := strings.Repeat(string(rune('a'+i)), 40)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, signedGitWebhook(gitPush(t, after, size)))
		var got struct {
			Redeployed []string `json:"redeployed"`
		}
		if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || len(got.Redeployed) != 1 {
			t.Fatalf("signed push of %d bytes => %d %s, want 200 redeploying web once", size, w.Code, w.Body)
		}
		var a appv1alpha1.App
		if err := cl.Get(context.Background(), client.ObjectKey{Namespace: "default", Name: "web"}, &a); err != nil || a.Spec.BuildCommit != after {
			t.Fatalf("push of %d bytes deployed %q (%v), want %s", size, a.Spec.BuildCommit, err, after)
		}
	}

	w := httptest.NewRecorder()
	h.ServeHTTP(w, signedGitWebhook(gitPush(t, strings.Repeat("f", 40), apps.MaxWebhookBody+1)))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("signed push of 25 MiB + 1 => %d %s, want 413", w.Code, w.Body)
	}

	w = httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/v1/webhooks/stripe", bytes.NewReader(make([]byte, 2<<20+1))))
	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("Stripe webhook of 2 MiB + 1 => %d, want 413", w.Code)
	}
}
