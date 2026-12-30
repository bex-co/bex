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
	"crypto/x509"
	"encoding/pem"
	"time"
)

// CertificateIssued reports whether tlsCrt, the tls.crt of a host's TLS
// Secret, holds a certificate visitors accept at now: one is there, and the
// first, which the edge presents, has not expired. cert-manager leaves the old
// certificate in the Secret while a renewal keeps failing, so its presence
// alone says nothing past its end date. Bytes that do not parse count as
// issued: only an end date that was read can be past.
//
// bex-api reports certificateStatus and stamps a retry with this predicate,
// and the operator acts on the stamp with it, so both read a Secret the same.
func CertificateIssued(tlsCrt []byte, now time.Time) bool {
	rest := tlsCrt
	for {
		var block *pem.Block
		block, rest = pem.Decode(rest)
		if block == nil {
			return len(tlsCrt) > 0
		}
		if block.Type != "CERTIFICATE" {
			continue
		}
		cert, err := x509.ParseCertificate(block.Bytes)
		return err != nil || !now.After(cert.NotAfter)
	}
}
