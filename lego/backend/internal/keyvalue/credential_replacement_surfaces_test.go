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
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestConnectionInfoAgreesAcrossSurfacesThroughAPasswordReplacement pins
// w22/m1113 t005. The operator's one password replacement (w22/m1092) writes
// the new password to a successor authority `<id>-auth-<10 hex>`, records it
// in status.credentialSecretName, and moves status.credentialRevision once the
// pods serve it; the old `<id>-auth` goes last. REST under both of Render's
// bases and GraphQL's keyValueConnectionInfo (the dashboard's Info →
// Connections query) read that through one verb, so in every state they
// answer alike: the old strings while the pods serve the old password, a
// conflict that carries no password while they move, and then the new strings,
// never the old password again.
func TestConnectionInfoAgreesAcrossSurfacesThroughAPasswordReplacement(t *testing.T) {
	const name = "red-replacement000000000"
	oldPassword := "0ld-base64url-password-with-dash" // the shape w22/m1092 replaces
	newPassword := "N3wPasswordOfLettersAndDigits032" // credpw's shape
	if len(oldPassword) != 32 || len(newPassword) != 32 {
		t.Fatalf("fixture passwords must be 32 characters")
	}
	successor := name + "-auth-" + strings.TrimPrefix(appv1alpha1.KeyValueCredentialRevision([]byte(oldPassword)), "sha256:")[:10]
	authority := func(secretName, password string) *corev1.Secret {
		return &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: secretName, Namespace: "default",
				Labels: map[string]string{"app.bex.co/keyvalue-authority": name}},
			Immutable: new(true),
			Data:      map[string][]byte{"username": []byte("default"), "password": []byte(password)},
		}
	}
	// A private store cut over to the auth proxy, as every store the
	// replacement qualifies is: its internal URL is credential-free, and its
	// external URL and CLI command carry the password.
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default"},
		Spec:       appv1alpha1.KeyValueSpec{Name: "replacement-kv", Plan: "starter"},
		Status: appv1alpha1.KeyValueStatus{
			Phase: appv1alpha1.KVPhaseReady, Host: name + ".default.svc", Port: 6379,
			SecretName: name, CredentialSecretName: name + "-auth",
			CredentialRevision:   appv1alpha1.KeyValueCredentialRevision([]byte(oldPassword)),
			InternalAuthOptional: true, Username: name,
			ReservedExternalHost: name + ".kv.bex.co", TLSListener: true,
		},
	}
	svc, cl := newService(kv, authority(name+"-auth", oldPassword))
	schema, err := kvGQLSchema(svc)
	if err != nil {
		t.Fatalf("schema: %v", err)
	}
	ctx := context.Background()

	type answer struct {
		ok                          bool
		internal, external, cliText string
		raw                         string
	}
	rest := func(path, cliKey string) answer {
		rec := serveREST(svc, http.MethodGet, path, "")
		if rec.Code != http.StatusOK {
			if rec.Code != http.StatusConflict {
				t.Fatalf("GET %s => %d, want 200 or 409: %s", path, rec.Code, rec.Body.String())
			}
			return answer{raw: rec.Body.String()}
		}
		body := decodeMap(t, rec.Body.Bytes())
		internal, _ := body["internalConnectionString"].(string)
		external, _ := body["externalConnectionString"].(string)
		cliText, _ := body[cliKey].(string)
		return answer{ok: true, internal: internal, external: external, cliText: cliText, raw: rec.Body.String()}
	}
	// The dashboard's KeyValueConnectionInfo document
	// (dashboard/src/features/keyvalue/api/keyvalue.graphql).
	gql := func() answer {
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"), RequestString: fmt.Sprintf(
			`{ keyValueConnectionInfo(id: %q) { internalConnectionString externalConnectionString cliCommand externalCertificate externalCertificateReason } }`, name)})
		raw, _ := json.Marshal(res)
		if len(res.Errors) > 0 {
			return answer{raw: string(raw)}
		}
		info, _ := res.Data.(map[string]any)["keyValueConnectionInfo"].(map[string]any)
		internal, _ := info["internalConnectionString"].(string)
		external, _ := info["externalConnectionString"].(string)
		cliText, _ := info["cliCommand"].(string)
		return answer{ok: true, internal: internal, external: external, cliText: cliText, raw: string(raw)}
	}
	surfaces := func() map[string]answer {
		return map[string]answer{
			"REST /v1/key-value": rest("/v1/key-value/"+name+"/connection-info", "cliCommand"),
			"REST /v1/redis":     rest("/v1/redis/"+name+"/connection-info", "redisCLICommand"),
			"GraphQL":            gql(),
		}
	}
	// expect checks that every surface answers alike: served with want's
	// strings and never with not's password, or (want == "") refused with
	// neither password.
	expect := func(state, want, not string) {
		t.Helper()
		got := surfaces()
		var first *answer
		for surface, a := range got {
			if strings.Contains(a.raw, not) {
				t.Errorf("%s: %s carries the password it must not serve", state, surface)
			}
			switch {
			case want == "" && a.ok:
				t.Errorf("%s: %s served connection info; want a conflict", state, surface)
			case want != "" && !a.ok:
				t.Errorf("%s: %s refused: %s", state, surface, a.raw)
			case want != "" && !(strings.Contains(a.external, want) && strings.Contains(a.cliText, want)):
				t.Errorf("%s: %s does not serve the expected password", state, surface)
			}
			if first == nil {
				first = &a
				continue
			}
			if a.ok != first.ok || a.internal != first.internal || a.external != first.external || a.cliText != first.cliText {
				t.Errorf("%s: surfaces disagree (%s)", state, surface)
			}
		}
	}
	setStatus := func(mutate func(*appv1alpha1.KeyValue)) {
		t.Helper()
		cur := getKeyValueCR(t, cl, name)
		mutate(cur)
		if err := cl.Update(ctx, cur); err != nil {
			t.Fatal(err)
		}
	}

	expect("before", oldPassword, newPassword)

	// The pass that writes the successor and the pod templates naming it,
	// before its status write: the pods still serve the old password.
	if err := cl.Create(ctx, authority(successor, newPassword)); err != nil {
		t.Fatal(err)
	}
	expect("successor written", oldPassword, newPassword)

	// The status names the successor while the pods still record the old
	// revision: no surface serves either password.
	setStatus(func(kv *appv1alpha1.KeyValue) { kv.Status.CredentialSecretName = successor })
	expect("rolling", "", oldPassword)
	expect("rolling", "", newPassword)

	// The pods serve the new password.
	setStatus(func(kv *appv1alpha1.KeyValue) {
		kv.Status.CredentialRevision = appv1alpha1.KeyValueCredentialRevision([]byte(newPassword))
	})
	expect("served", newPassword, oldPassword)

	// The old authority is retired once nothing names it.
	if err := cl.Delete(ctx, authority(name+"-auth", oldPassword)); err != nil {
		t.Fatal(err)
	}
	expect("retired", newPassword, oldPassword)
}
