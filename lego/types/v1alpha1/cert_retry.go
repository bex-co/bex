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
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// AnnotationCertRetryRequests records manual per-host TLS certificate retry
// timestamps (JSON object mapping canonical hostname -> RFC3339 UTC timestamp)
// stamped by bex-api's VerifyDomain when a DNS-verified custom domain has no
// issued certificate, or only an expired one (CertificateIssued, w22/m832). The
// operator honors any entry whose timestamp is strictly newer than the host's
// stuck Certificate's creationTimestamp, deleting it once so cert-manager
// immediately re-issues instead of waiting out its 1h-32h failure backoff.
const AnnotationCertRetryRequests = "app.bex.co/cert-retry-requests"

// CertRetryCooldown bounds how often a host's manual TLS retry timestamp may
// advance, protecting ACME rate limits against rapid repeated Verify clicks.
const CertRetryCooldown = 60 * time.Second

func normalizeCertRetryHost(host string) string {
	return strings.ToLower(strings.TrimSuffix(strings.TrimSpace(host), "."))
}

// CertRetryRequestsOf decodes a's AnnotationCertRetryRequests into a map of
// canonical hostname -> UTC timestamp. Missing, empty, or malformed values
// yield nil so reconciliation never stalls on a bad annotation.
func CertRetryRequestsOf(a *App) map[string]time.Time {
	if a == nil || len(a.Annotations) == 0 {
		return nil
	}
	raw := strings.TrimSpace(a.Annotations[AnnotationCertRetryRequests])
	if raw == "" {
		return nil
	}
	var encoded map[string]string
	if err := json.Unmarshal([]byte(raw), &encoded); err != nil {
		return nil
	}
	out := make(map[string]time.Time, len(encoded))
	for host, ts := range encoded {
		key := normalizeCertRetryHost(host)
		if key == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			continue
		}
		out[key] = parsed.UTC()
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// CertRetryForHosts returns the newest manual retry timestamp in retries
// matching any host in hosts, or the zero time when none matches.
func CertRetryForHosts(retries map[string]time.Time, hosts []string) time.Time {
	var latest time.Time
	for _, host := range hosts {
		if ts, ok := retries[normalizeCertRetryHost(host)]; ok && ts.After(latest) {
			latest = ts
		}
	}
	return latest
}

// StampCertRetryRequest records a manual TLS retry timestamp for host on a
// when host is outside CertRetryCooldown of its previous timestamp. Entries
// for hosts absent from activeHosts (other than host itself) are pruned so the
// annotation stays bounded to the App's active domains. Returns true when a's
// annotation was updated, or false (without mutating a) when still in cooldown
// or host is empty.
func StampCertRetryRequest(a *App, host string, now time.Time, activeHosts []string) (bool, error) {
	key := normalizeCertRetryHost(host)
	if a == nil || key == "" {
		return false, nil
	}
	stamp := now.UTC().Truncate(time.Second)
	existing := CertRetryRequestsOf(a)
	if prev, ok := existing[key]; ok && stamp.Sub(prev) < CertRetryCooldown {
		return false, nil
	}

	active := make(map[string]bool, len(activeHosts)+1)
	for _, h := range activeHosts {
		if norm := normalizeCertRetryHost(h); norm != "" {
			active[norm] = true
		}
	}
	active[key] = true

	encoded := make(map[string]string, len(existing)+1)
	for h, ts := range existing {
		if active[h] {
			encoded[h] = ts.UTC().Truncate(time.Second).Format(time.RFC3339)
		}
	}
	encoded[key] = stamp.Format(time.RFC3339)

	raw, err := json.Marshal(encoded)
	if err != nil {
		return false, fmt.Errorf("annotation %s: %w", AnnotationCertRetryRequests, err)
	}
	if a.Annotations == nil {
		a.Annotations = map[string]string{}
	}
	a.Annotations[AnnotationCertRetryRequests] = string(raw)
	return true, nil
}
