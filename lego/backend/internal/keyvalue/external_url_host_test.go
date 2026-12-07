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

package keyvalue

import (
	"context"
	"net/http"
	"testing"

	"github.com/graphql-go/graphql"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// w1/m699: the Environment editor matches a pasted External URL on the host
// the store's own read names, so a member who may read the store but not its
// credentials (a Contributor) gets the External URL's host, public or
// private, and internalAuth, with no secret view. REST keeps Render's shape.
func TestKeyValueReadCarriesTheExternalURLHostWithoutASecretView(t *testing.T) {
	kv, auth := flippedKeyValue(nil)
	svc, cl := newService(kv, auth)
	svc.Base.Authz = contributorChecker{}
	ctx := core.WithIdentity(context.Background(), core.Identity{Subject: "contributor", Method: "session"})
	schema, err := kvGQLSchema(svc)
	if err != nil {
		t.Fatal(err)
	}
	read := func(stage string) map[string]any {
		t.Helper()
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
			RequestString: `{ keyValue(id:"red-flip") { externalUrlHost externalHost internalAuth internalAuthOptional } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: %v", stage, res.Errors)
		}
		return res.Data.(map[string]any)["keyValue"].(map[string]any)
	}

	if got := read("public"); got["externalUrlHost"] != "oregon-keyvalue.kv.bex.co" || got["internalAuth"] != false || got["internalAuthOptional"] != true {
		t.Errorf("public store = %v, want externalUrlHost oregon-keyvalue.kv.bex.co, internalAuth false, internalAuthOptional true", got)
	}
	res := graphql.Do(graphql.Params{Schema: schema, Context: ctx,
		RequestString: `{ keyValueConnectionInfo(id:"red-flip") { externalConnectionString } }`})
	if len(res.Errors) == 0 {
		t.Fatalf("connection info for a Contributor = %v, want refused", res.Data)
	}

	// Private, with internal auth on: the External URL keeps its host, while
	// the routed host is withdrawn.
	var live appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(kv), &live); err != nil {
		t.Fatal(err)
	}
	live.Spec.Public, live.Spec.InternalAuth = false, true
	if err := cl.Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}
	if got := read("private"); got["externalUrlHost"] != "oregon-keyvalue.kv.bex.co" || got["externalHost"] != "" || got["internalAuth"] != true {
		t.Errorf("private store = %v, want externalUrlHost oregon-keyvalue.kv.bex.co, no externalHost, internalAuth true", got)
	}

	// A store whose Service never cut over to the proxy (w8/204) reads
	// internalAuthOptional false with internalAuth off: its served internal
	// URL still carries the password, so the editor's Use Internal URL must
	// keep the pasted credentials there too.
	old, oldAuth := flippedKeyValue(func(kv *appv1alpha1.KeyValue) {
		kv.ObjectMeta.Name = "red-old"
		kv.Spec.Public = false
		kv.Status.InternalAuthOptional = false
		kv.Status.SecretName = "red-old"
		kv.Status.CredentialSecretName = "red-old-auth"
	})
	oldAuth.ObjectMeta.Name = "red-old-auth"
	oldSvc, _ := newService(old, oldAuth)
	oldSvc.Base.Authz = contributorChecker{}
	oldSchema, err := kvGQLSchema(oldSvc)
	if err != nil {
		t.Fatal(err)
	}
	res = graphql.Do(graphql.Params{Schema: oldSchema, Context: ctx,
		RequestString: `{ keyValue(id:"red-old") { internalAuth internalAuthOptional } }`})
	if len(res.Errors) > 0 {
		t.Fatalf("pre-cutover read: %v", res.Errors)
	}
	if got := res.Data.(map[string]any)["keyValue"].(map[string]any); got["internalAuth"] != false || got["internalAuthOptional"] != false {
		t.Errorf("pre-cutover store = %v, want internalAuth false and internalAuthOptional false", got)
	}

	rec := serveREST(svc, http.MethodGet, "/v1/key-value/red-flip", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/key-value/red-flip => %d %s", rec.Code, rec.Body.String())
	}
	if body := decodeMap(t, rec.Body.Bytes()); body["externalUrlHost"] != nil || body["ExternalURLHost"] != nil {
		t.Errorf("REST key value carries the External URL host: %v", body)
	}
	if body := decodeMap(t, rec.Body.Bytes()); body["internalAuthOptional"] != nil || body["InternalAuthOptional"] != nil {
		t.Errorf("REST key value carries the proxy-cutover bit: %v", body)
	}
}
