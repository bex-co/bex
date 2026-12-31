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

// Package k8sname derives Kubernetes object names that stay within the
// 63-character DNS-1123 label limit. A leaf utility shared by both sides of the
// App CR boundary; it carries no bex domain types.
package k8sname

import (
	"crypto/sha256"
	"fmt"
	"strings"
)

// MaxLabel is Kubernetes' DNS-1123 label limit.
const MaxLabel = 63

// MaxCronJob is the API server's CronJob name limit: 11 characters short of a
// label so the Jobs it spawns (name + "-" + a minutes timestamp) still fit.
const MaxCronJob = 52

// Stable preserves a readable prefix while binding every truncated name to the
// complete identity tuple, so names that differ only past the cut cannot
// collide. Truncation must never discard the revision or purpose that
// distinguishes two resources: a plain slice makes every revision of a
// long-named object resolve to ONE name, which silently turns "reuse the
// existing object for this revision" into "serve the wrong revision".
func Stable(raw string, parts ...string) string {
	return stable(MaxLabel, raw, parts...)
}

func stable(limit int, raw string, parts ...string) string {
	const hashLength = 12
	raw = strings.ToLower(raw)
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	suffix := fmt.Sprintf("%x", sum[:hashLength/2])
	maxBase := limit - 1 - len(suffix)
	if len(raw) > maxBase {
		raw = raw[:maxBase]
	}
	raw = strings.TrimRight(raw, "-.")
	return raw + "-" + suffix
}

// Fit returns raw unchanged when it fits a DNS-1123 label, and its Stable
// truncation otherwise.
func Fit(raw string) string {
	return fit(MaxLabel, raw)
}

// Prefixed returns "<prefix><raw>" when it fits a DNS-1123 label, and a
// digest-truncated spelling otherwise. The digest binds the truncation to the
// raw name alone, so every prefixed child-object family of one App keeps the
// same cut point and long names cannot collide onto one object.
func Prefixed(prefix, raw string) string {
	if len(prefix)+len(raw) <= MaxLabel {
		return prefix + raw
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))[:8]
	keep := max(MaxLabel-len(prefix)-len(sum)-1, 0)
	base := strings.TrimRight(raw[:keep], "-.")
	if base == "" {
		return prefix + sum
	}
	return prefix + base + "-" + sum
}

// FitCronJob is Fit bounded by MaxCronJob. Names that already fit keep their
// identity, so existing CronJobs are never renamed.
func FitCronJob(raw string) string {
	return fit(MaxCronJob, raw)
}

func fit(limit int, raw string) string {
	raw = strings.ToLower(raw)
	if len(raw) <= limit {
		return raw
	}
	return stable(limit, raw, raw)
}
