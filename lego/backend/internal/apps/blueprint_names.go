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
	"crypto/sha256"
	"fmt"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// blueprintResourceSlug is the resource name a create's or a Blueprint's
// `name` maps onto. Render refuses an empty name alone, while a bex resource
// name is ADR020's slug (lowercase letters, digits and hyphens, at most 30
// characters). A name that already is one is kept unchanged; any other is
// lowercased, every other character becomes a hyphen, none at either end, and
// a name still too long keeps its start plus a short hash of the whole, so the
// mapping is stable across syncs and distinct long names stay distinct
// (w5/m150). A name with nothing in a–z or 0–9, one of spaces included, takes
// anonymousSlug.
func blueprintResourceSlug(name string) string {
	if slugKeepsName(name) {
		return name
	}
	slug := foldedSlug(name)
	if slug == "" {
		return anonymousSlug(name)
	}
	return capResourceSlug(name, slug)
}

// anonymousSlug is the slug of a name that leaves none: ten characters that
// read as random, as Render gives a service named with one space (read live
// 2026-12-28, w6/465). They come from the name's hash, so a Blueprint finds
// its service again and two such names stay distinct; the first is a letter,
// which a Kubernetes Service name must start with.
func anonymousSlug(name string) string {
	const letters, alphabet = "abcdefghijklmnopqrstuvwxyz", "abcdefghijklmnopqrstuvwxyz0123456789"
	sum := sha256.Sum256([]byte(name))
	slug := []byte{letters[int(sum[0])%len(letters)]}
	for _, b := range sum[1:10] {
		slug = append(slug, alphabet[int(b)%len(alphabet)])
	}
	return string(slug)
}

// slugKeepsName reports whether a service name is kept unchanged as its
// resource name: a valid resource name with no run of hyphens. The resource
// name is the platform hostname's label, and a label with a hyphen run never
// routed in production (w8/230); such a name is slugified like any other
// free-form name, and the name as typed stays the label.
func slugKeepsName(name string) bool {
	return appv1alpha1.ValidResourceName(name) && !strings.Contains(name, "--")
}

// legacyBlueprintResourceSlugs are the names earlier mappings gave name: the
// one before w4/385, which dropped accented letters and gave every name with
// no a–z or 0–9 the one name "resource", and the one before w6/465, which gave
// such a name "resource-<hash>". A service created under either keeps its
// name; a Blueprint still finds it (legacyServiceNames).
func legacyBlueprintResourceSlugs(name string) []string {
	if appv1alpha1.ValidResourceName(name) {
		return []string{name}
	}
	if slug := asciiSlug(strings.ToLower(name)); slug != "" {
		return []string{capResourceSlug(name, slug)}
	}
	slugs := []string{"resource"}
	if foldedSlug(name) == "" {
		slugs = append(slugs, "resource-"+slugHash(name))
	}
	return slugs
}

// foldedSlug is name's slug with accents folded onto their base letters
// (NFKD, combining marks dropped), so "Ünï" reads "uni" rather than "n".
func foldedSlug(name string) string {
	var folded strings.Builder
	for _, r := range norm.NFKD.String(strings.ToLower(name)) {
		if !unicode.IsMark(r) {
			folded.WriteRune(r)
		}
	}
	return asciiSlug(folded.String())
}

// asciiSlug keeps a–z and 0–9 and hyphenates every other run.
func asciiSlug(lower string) string {
	var b strings.Builder
	dash := false
	for _, r := range lower {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// slugHash tells apart two names whose slugs are cut to one.
func slugHash(name string) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(name)))[:6]
}

// capResourceSlug is slug, or, past the resource-name cap, its start plus
// name's hash.
func capResourceSlug(name, slug string) string {
	if len(slug) <= appv1alpha1.MaxResourceNameLength {
		return slug
	}
	hash := slugHash(name)
	return strings.TrimRight(slug[:appv1alpha1.MaxResourceNameLength-len(hash)-1], "-") + "-" + hash
}

// serviceNameLabel is the label a new service keeps, name as typed, when name
// is not itself its resource name, "" when it is. Only an empty name is refused
// (core.CheckTypedName).
func serviceNameLabel(name string) (string, error) {
	if err := core.CheckTypedName("name", name); err != nil {
		return "", err
	}
	if name == blueprintResourceSlug(name) {
		return "", nil
	}
	return name, nil
}

// nameServiceRef points a reference to a service at the resource name of the
// service it names, so fromService resolves. A Postgres or Key Value keeps its
// free-form name (w5/m153), so references to one stay as written.
func (n blueprintServiceNames) nameServiceRef(e *bexEnvVar) {
	if e.FromService != nil && !isKeyValueType(e.FromService.Type) {
		e.FromService.Name = n.target(e.FromService.Name)
	}
}
