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

import "k8s.io/apimachinery/pkg/util/validation"

// digitHostServicePrefix names the Service behind an in-namespace host that
// starts with a digit, such as the slug of Render's `9router` template
// (w22/068). Render's hostnames follow RFC 1123 and may start with a digit,
// but a Service name is a DNS-1035 label, which must start with a letter. The
// cluster's CoreDNS rewrites `<host>.<namespace>.svc.cluster.local` to this
// prefix and its answers back (deploy/gitops/base/coredns.yaml), so the
// Render-shaped `<slug>:<port>` still resolves (docs/ADR041 D2). Slugs bex
// mints from Blueprint names never hold a double hyphen.
const digitHostServicePrefix = "slug--"

// serviceNameForHost is the name of the Service that answers the in-namespace
// host: the host itself when it is a DNS-1035 label, digitHostServicePrefix
// before it when only its leading digit keeps it from being one, and "" when no
// Service can answer it, so the API server is never sent a name it refuses.
func serviceNameForHost(host string) string {
	if len(validation.IsDNS1035Label(host)) == 0 {
		return host
	}
	if host == "" || host[0] < '0' || host[0] > '9' {
		return ""
	}
	if name := digitHostServicePrefix + host; len(validation.IsDNS1035Label(name)) == 0 {
		return name
	}
	return ""
}
