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
	"strings"
	"testing"

	"github.com/graphql-go/graphql"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// flippedKeyValue is a private store just made public: the update wrote
// spec.public (generation 2), and the operator's last pass, which saw the
// private store, recorded its reserved host but no routed one.
func flippedKeyValue(mutate func(*appv1alpha1.KeyValue)) (*appv1alpha1.KeyValue, *corev1.Secret) {
	kv := &appv1alpha1.KeyValue{
		ObjectMeta: metav1.ObjectMeta{Name: "red-flip", Namespace: "default", Generation: 2},
		Spec:       appv1alpha1.KeyValueSpec{Name: "flip", Plan: "free", Public: true},
		Status: appv1alpha1.KeyValueStatus{
			ObservedGeneration: 1, Phase: appv1alpha1.KVPhaseReady,
			Host: "red-flip.default.svc", Port: 6379,
			SecretName: "red-flip", CredentialSecretName: "red-flip-auth",
			InternalAuthOptional: true, Username: "red-flip",
			ReservedExternalHost: "red-flip.kv.bex.co",
			Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: "Ready", ObservedGeneration: 1,
			}},
		},
	}
	if mutate != nil {
		mutate(kv)
	}
	auth := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "red-flip-auth", Namespace: "default"},
		Data: map[string][]byte{"username": []byte("default"), "password": []byte("flip-password")}}
	return kv, auth
}

// w32/126: turning external access on writes spec.public at once, and the
// operator copies the reserved host into status.externalHost on its next pass.
// Render answers connection info for every store at any time, so a read in
// between answers the external strings over the reserved host, the host that
// pass records, with externalCertificate pending, on REST (both dialects),
// GraphQL and the store's own read. It answered 503 "configure BEX_KV_DOMAIN".
func TestConnectionInfoServesTheReservedHostUntilTheOperatorRecordsIt(t *testing.T) {
	kv, auth := flippedKeyValue(nil)
	svc, cl := newService(kv, auth)
	const external = "rediss://red-flip:flip-password@oregon-keyvalue.kv.bex.co:6379"
	const cli = " REDISCLI_AUTH=flip-password valkey-cli --user red-flip -h oregon-keyvalue.kv.bex.co -p 6379 --tls"

	read := func(stage string) KeyValueConnectionInfo {
		t.Helper()
		for path, cliField := range map[string]string{
			"/v1/key-value/red-flip/connection-info": "cliCommand",
			"/v1/redis/red-flip/connection-info":     "redisCLICommand",
		} {
			rec := serveREST(svc, http.MethodGet, path, "")
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: GET %s => %d %s, want 200", stage, path, rec.Code, rec.Body.String())
			}
			body := decodeMap(t, rec.Body.Bytes())
			if body["externalConnectionString"] != external || body[cliField] != cli {
				t.Errorf("%s: GET %s external = %q, %s = %q; want %q, %q", stage, path,
					body["externalConnectionString"], cliField, body[cliField], external, cli)
			}
		}
		rec := serveREST(svc, http.MethodGet, "/v1/key-value/red-flip", "")
		if body := decodeMap(t, rec.Body.Bytes()); body["externalHost"] != "oregon-keyvalue.kv.bex.co" ||
			body["externalCertificate"] != core.ExternalCertificatePending {
			t.Errorf("%s: GET /v1/key-value/red-flip externalHost = %v, externalCertificate = %v; want oregon-keyvalue.kv.bex.co, pending",
				stage, body["externalHost"], body["externalCertificate"])
		}
		schema, err := kvGQLSchema(svc)
		if err != nil {
			t.Fatalf("schema: %v", err)
		}
		res := graphql.Do(graphql.Params{Schema: schema, Context: ctxAs("user-a"),
			RequestString: `{ keyValueConnectionInfo(id: "red-flip") { externalConnectionString externalCertificate } }`})
		if len(res.Errors) > 0 {
			t.Fatalf("%s: GraphQL errors: %v", stage, res.Errors)
		}
		gql, _ := res.Data.(map[string]any)["keyValueConnectionInfo"].(map[string]any)
		if gql["externalConnectionString"] != external || gql["externalCertificate"] != core.ExternalCertificatePending {
			t.Errorf("%s: GraphQL = %v, want %q and pending", stage, gql, external)
		}
		info, err := svc.KeyValueConnectionInfo(context.Background(), "red-flip")
		if err != nil {
			t.Fatalf("%s: connection info: %v", stage, err)
		}
		return info
	}

	before := read("before the operator's pass")
	if before.ExternalCertificate != core.ExternalCertificatePending {
		t.Errorf("before the operator's pass: externalCertificate = %q, want pending", before.ExternalCertificate)
	}

	// The operator's pass records the routed host: the answer stays the same.
	var live appv1alpha1.KeyValue
	if err := cl.Get(context.Background(), client.ObjectKeyFromObject(kv), &live); err != nil {
		t.Fatal(err)
	}
	live.Status.ExternalHost, live.Status.ObservedGeneration = live.Status.ReservedExternalHost, 2
	if err := cl.Update(context.Background(), &live); err != nil {
		t.Fatal(err)
	}
	if after := read("after the operator's pass"); after != before {
		t.Errorf("connection info changed across the operator's pass:\n before %+v\n after  %+v", before, after)
	}
}

// Only a public store that can have no external host answers 503: one on a
// platform with no Key Value domain (no reserved host), and one the operator
// refuses public access for want of a certificate issuer, which clears the
// host it recorded. The refusal names no operator setting (w32/126), and the
// store's read names no host and no certificate.
func TestConnectionInfoRefusesAPublicStoreWithNoPossibleHost(t *testing.T) {
	for name, mutate := range map[string]func(*appv1alpha1.KeyValue){
		"no Key Value domain": func(kv *appv1alpha1.KeyValue) {
			kv.Status.ReservedExternalHost = ""
		},
		"no certificate issuer": func(kv *appv1alpha1.KeyValue) {
			kv.Status.Phase = appv1alpha1.KVPhaseFailed
			kv.Status.Conditions = []metav1.Condition{{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionFalse,
				Reason: appv1alpha1.ReasonTLSIssuerMissing, ObservedGeneration: 2,
			}}
		},
	} {
		t.Run(name, func(t *testing.T) {
			svc, _ := newService(flippedKeyValue(mutate))
			rec := serveREST(svc, http.MethodGet, "/v1/key-value/red-flip/connection-info", "")
			body := rec.Body.String()
			if rec.Code != http.StatusServiceUnavailable || !strings.Contains(body, "this installation has no external endpoint for Key Value") {
				t.Fatalf("connection info = %d %s, want 503 naming no external endpoint", rec.Code, body)
			}
			if strings.Contains(body, "BEX_") || strings.Contains(body, "flip-password") {
				t.Fatalf("refusal names an operator setting or the password: %s", body)
			}
			view := decodeMap(t, serveREST(svc, http.MethodGet, "/v1/key-value/red-flip", "").Body.Bytes())
			if _, ok := view["externalHost"]; ok {
				t.Errorf("read names externalHost %v for a store with none", view["externalHost"])
			}
			if _, ok := view["externalCertificate"]; ok {
				t.Errorf("read names externalCertificate %v for a store with no host", view["externalCertificate"])
			}
		})
	}
}

// An open TLS listener is proof of trust only while the operator's
// PublicCertificateReady condition does not refuse the certificate: a
// listener left serving an expired certificate while renewal fails reads
// pending or failed, never publiclyTrusted.
func TestExternalCertificateStateExpiredServedCertificate(t *testing.T) {
	condition := func(status metav1.ConditionStatus, reason string) func(*appv1alpha1.KeyValue) {
		return func(kv *appv1alpha1.KeyValue) {
			kv.Status.TLSListener = true
			kv.Status.Conditions = []metav1.Condition{{
				Type: appv1alpha1.ConditionPublicCertificateReady, Status: status, Reason: reason, ObservedGeneration: 2,
			}}
		}
	}
	for _, tc := range []struct {
		name   string
		mutate func(*appv1alpha1.KeyValue)
		want   string
	}{
		{"listening, renewal rate limited", condition(metav1.ConditionFalse, appv1alpha1.ReasonPublicCertificateRateLimited), core.ExternalCertificateFailed},
		{"listening, renewal still issuing", condition(metav1.ConditionFalse, appv1alpha1.ReasonPublicCertificateIssuing), core.ExternalCertificatePending},
		{"listening, issued", condition(metav1.ConditionTrue, appv1alpha1.ReasonPublicCertificateIssued), core.ExternalCertificatePubliclyTrusted},
		{"listening, no condition", func(kv *appv1alpha1.KeyValue) { kv.Status.TLSListener = true }, core.ExternalCertificatePubliclyTrusted},
	} {
		t.Run(tc.name, func(t *testing.T) {
			kv, _ := flippedKeyValue(tc.mutate)
			if state, _ := externalCertificateState(kv); state != tc.want {
				t.Errorf("externalCertificate = %q, want %q", state, tc.want)
			}
		})
	}
}
