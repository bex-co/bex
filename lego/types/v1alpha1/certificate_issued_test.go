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

package v1alpha1

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"slices"
	"testing"
	"time"
)

func TestCertificateIssued(t *testing.T) {
	end := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	certificate := func(notAfter time.Time) []byte {
		public, key, err := ed25519.GenerateKey(rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		template := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: end.AddDate(0, 0, -90), NotAfter: notAfter}
		der, err := x509.CreateCertificate(rand.Reader, template, template, public, key)
		if err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	leaf, longLived, expired := certificate(end), certificate(end.AddDate(5, 0, 0)), certificate(end.AddDate(0, 0, -1))
	broken := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: []byte("not DER")})
	other := pem.EncodeToMemory(&pem.Block{Type: "EC PARAMETERS", Bytes: []byte("P-256")})

	for name, tc := range map[string]struct {
		tlsCrt []byte
		now    time.Time
		want   bool
	}{
		"no certificate yet":                   {nil, end, false},
		"at its end date":                      {leaf, end, true},
		"past its end date":                    {leaf, end.Add(time.Second), false},
		"the first decides, past its end":      {slices.Concat(leaf, longLived), end.Add(time.Second), false},
		"the first decides, an expired issuer": {slices.Concat(leaf, expired), end, true},
		"a block before the certificate":       {slices.Concat(other, leaf), end.Add(time.Second), false},
		"not PEM":                              {[]byte("certificate"), end, true},
		"PEM that is not a certificate":        {broken, end, true},
	} {
		t.Run(name, func(t *testing.T) {
			if got := CertificateIssued(tc.tlsCrt, tc.now); got != tc.want {
				t.Fatalf("CertificateIssued = %v, want %v", got, tc.want)
			}
		})
	}
}
