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
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/validationcorpus"
)

// TestRouteDestinationCorpus pins a static-site redirect's destination, as the
// dashboard's rule row checks it: validateRoutes on a rule whose source is
// /docs/*, which every route writer passes (w33/007).
func TestRouteDestinationCorpus(t *testing.T) {
	t.Parallel()
	validationcorpus.Check(t, "route-destination", func(c validationcorpus.Case) error {
		return validateRoutes([]StaticRouteView{{Type: "redirect", Source: "/docs/*", Destination: c.Text()}})
	})
}

// TestRewriteHostCorpus pins the literal hosts a static-site rewrite may name:
// both ends of every range netutil.UnsafeOriginIP refuses, and the public
// addresses beside them. The dashboard's one copy of that list
// (dashboard/src/common/lib/unsafe-origin-ip.ts) answers the same file.
func TestRewriteHostCorpus(t *testing.T) {
	t.Parallel()
	validationcorpus.Check(t, "rewrite-host", func(c validationcorpus.Case) error {
		return validateRoutes([]StaticRouteView{{Type: "rewrite", Source: "/docs/*", Destination: c.Text()}})
	})
}

// TestCustomDomainCorpus pins a name claimed as a custom domain (see
// core/validation_corpus_test.go): claimableHostname, which every claim passes.
func TestCustomDomainCorpus(t *testing.T) {
	t.Parallel()
	validationcorpus.Check(t, "custom-domain", func(c validationcorpus.Case) error {
		_, err := claimableHostname(c.Text())
		return err
	})
}

// TestHealthCheckPathCorpus pins a web service's Health Check Path, which
// Settings and New Web Service both trim before they send it:
// normalizeHealthCheckPath, which create and update share.
func TestHealthCheckPathCorpus(t *testing.T) {
	t.Parallel()
	validationcorpus.Check(t, "health-check-path", func(c validationcorpus.Case) error {
		_, err := normalizeHealthCheckPath(validationcorpus.FormTrim(c.Text()))
		return err
	})
}
