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

// Package ecr knows AWS ECR's private registry hosts and the one name they
// log in with. bex-api writes that name into a service's pull Secret and
// checks an image with it, and both bex-api and the operator read ECR's 400 as
// a refused login, which it is on no other registry. Neither module may import
// the other, so the rule lives in the module both import.
package ecr

import (
	"regexp"
	"strings"
)

// LoginName is the username every ECR login takes; the token says which
// account it is for. ECR answers any other name 401 without reading the token
// (docs.aws.amazon.com/AmazonECR/latest/userguide/registry_auth.html).
const LoginName = "AWS"

// hostPattern is a whole ECR private registry host: an account's in one
// region, FIPS or not, on the IPv4 names and the dual-stack ones, in the
// commercial, China and European Sovereign Cloud partitions. It stays
// anchored: customers control other names under amazonaws.com and on.aws (a
// load balancer's, a function URL's), and none may receive an ECR token. The
// dashboard keeps a copy (ECR_HOST,
// dashboard/src/features/registry-credentials/lib/registries.ts).
var hostPattern = regexp.MustCompile(`^[0-9]{12}\.(dkr\.ecr(-fips)?\.[a-z0-9-]+\.amazonaws\.(com|com\.cn|eu)|dkr-ecr(-fips)?\.[a-z0-9-]+\.on\.(aws|amazonwebservices\.(com\.cn|eu)))$`)

// IsHost reports whether host is an ECR private registry.
func IsHost(host string) bool { return hostPattern.MatchString(strings.ToLower(host)) }
