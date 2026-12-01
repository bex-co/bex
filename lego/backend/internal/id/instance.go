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

package id

import (
	"maps"
	"slices"
	"strings"
)

// Instance identity (w5/m87, w4/m736): one public id for live listing,
// metrics, logs, and SSH. Prometheus and Loki retain only Kubernetes pod (or
// PVC ordinal) names, so the id is derived from the name alone: the resource
// id, a hyphen, then the first InstanceSlugLen characters of a 20-character
// base32-hex hash of the name, as Render's instance ids end in a 5-character
// slug (render.com/docs/ssh § Connecting to a specific instance). Every form
// bex has issued keeps resolving to the same pod: the 20-character hash
// (w5/m87 to w4/m736), any prefix of it from InstanceSlugLen characters on
// (w4/m733's slug, and the ids ServiceInstanceIDs lengthens), the pre-m87
// Pod-UID hash, and a raw pod name bookmarked in a log filter. New outputs
// never emit the raw name or the legacy forms.

// InstanceSlugLen is the length of a public instance id's suffix, as Render's
// instance slug is 5 characters. Only an id that would collide with another
// pod's in the same answer is longer (ServiceInstanceIDs).
const InstanceSlugLen = 5

// instanceHash is the 20-character base32-hex hash of podName that every
// issued name-derived form is a prefix of.
func instanceHash(podName string) string { return deriveComponent(podName) }

// ServiceInstanceID is the public instance id of one pod/ordinal of resourceID
// (a service, Postgres, or Key Value public id) when it stands alone:
// "<resourceID>-<5 characters>". A surface that answers several pods at once
// names them with ServiceInstanceIDs, so two pods whose 5 characters collide
// stay apart.
func ServiceInstanceID(resourceID, podName string) string {
	return resourceID + "-" + instanceHash(podName)[:InstanceSlugLen]
}

// ServiceInstanceIDs names each pod of one answer (a listing, a metrics read,
// a log page): the shortest prefix of its 20-character hash, InstanceSlugLen
// characters or more, that no other pod of the set shares. A pod alone in its
// set, or whose 5 characters no sibling shares, gets ServiceInstanceID. The
// result depends only on the set, so the same pods always get the same ids.
// Duplicate and empty names are ignored.
func ServiceInstanceIDs(resourceID string, podNames []string) map[string]string {
	hashOf := make(map[string]string, len(podNames))
	for _, name := range podNames {
		if _, seen := hashOf[name]; !seen && name != "" {
			hashOf[name] = instanceHash(name)
		}
	}
	// In sorted order a hash shares its longest prefix with a neighbor.
	hashes := slices.Compact(slices.Sorted(maps.Values(hashOf)))
	out := make(map[string]string, len(hashOf))
	for name, h := range hashOf {
		i, _ := slices.BinarySearch(hashes, h)
		n := InstanceSlugLen
		if i > 0 {
			n = max(n, commonPrefixLen(h, hashes[i-1])+1)
		}
		if i+1 < len(hashes) {
			n = max(n, commonPrefixLen(h, hashes[i+1])+1)
		}
		out[name] = resourceID + "-" + h[:n] // neighbors differ, so n ≤ 20
	}
	return out
}

func commonPrefixLen(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// LegacyNameInstanceID is the 20-character id w5/m87 to w4/m736 issued for
// podName. Emit paths must not use it; resolve paths accept it (through
// MatchServiceInstance) for ids already copied, bookmarked, or stored.
func LegacyNameInstanceID(resourceID, podName string) string {
	return DeriveServiceInstance(resourceID, podName)
}

// LegacyServiceInstanceID is the pre-m87 live id derived from Pod UID. Emit
// paths must not use it; resolve paths may accept it for already-issued SSH
// selectors and similar bookmarks.
func LegacyServiceInstanceID(resourceID, podUID string) string {
	return DeriveServiceInstance(resourceID, podUID)
}

// InstanceCandidate is one authorized pod (or ordinal) that may satisfy an
// instance selector. Name is required; UID is optional and enables legacy
// live-id matching when present.
type InstanceCandidate struct {
	Name string
	UID  string
}

// MatchServiceInstance reports whether candidate may name this pod:
// "<resourceID>-<p>" where p is InstanceSlugLen to 20 characters that begin
// the pod's name hash (the id, a lengthened id, Render's slug, or the
// 20-character legacy id), the legacy UID-derived id, or the raw pod name
// (bookmarked log filters). Empty candidate never matches. A short form can
// name several pods, so callers that need uniqueness use
// ResolveInstanceSelector over a bounded candidate set, and a foreign or
// ambiguous selector is never remapped onto a different pod.
func MatchServiceInstance(candidate, resourceID, podName, podUID string) bool {
	if candidate == "" || podName == "" {
		return false
	}
	if candidate == podName {
		return true
	}
	if podUID != "" && candidate == LegacyServiceInstanceID(resourceID, podUID) {
		return true
	}
	prefix, ok := strings.CutPrefix(candidate, resourceID+"-")
	return ok && len(prefix) >= InstanceSlugLen && strings.HasPrefix(instanceHash(podName), prefix)
}

// ResolveInstanceSelector maps one instance selector (any form
// MatchServiceInstance takes) onto a unique pod name from the authorized
// candidate set.
// ok is false when no candidate matches or more than one does — callers must
// not broaden the query.
func ResolveInstanceSelector(selector, resourceID string, candidates []InstanceCandidate) (podName string, ok bool) {
	if selector == "" {
		return "", false
	}
	var match string
	for _, c := range candidates {
		if c.Name == "" {
			continue
		}
		if !MatchServiceInstance(selector, resourceID, c.Name, c.UID) {
			continue
		}
		if match != "" && match != c.Name {
			return "", false
		}
		match = c.Name
	}
	if match == "" {
		return "", false
	}
	return match, true
}

// ResolveInstanceSelectors translates a filter's public/legacy selectors into
// the internal pod names Loki and the live tail match on. Unresolved or
// ambiguous selectors are dropped (they match nothing) rather than widening
// the query; an all-unresolved input yields a nil slice so the caller can
// fail closed.
func ResolveInstanceSelectors(selectors []string, resourceID string, candidates []InstanceCandidate) []string {
	if len(selectors) == 0 {
		return nil
	}
	out := make([]string, 0, len(selectors))
	seen := make(map[string]struct{}, len(selectors))
	for _, sel := range selectors {
		name, ok := ResolveInstanceSelector(sel, resourceID, candidates)
		if !ok {
			continue
		}
		if _, dup := seen[name]; dup {
			continue
		}
		seen[name] = struct{}{}
		out = append(out, name)
	}
	return out
}
