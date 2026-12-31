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

package identity

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// MaxStaticKeyBytes is the static-site store's cap on an object key's length:
// S3's 1,024 bytes, the revision prefix counted (w6/047).
const MaxStaticKeyBytes = 1024

// Why the static-site store cannot name a key (StaticKeyFault). Each is also
// the reason an App's status.unpublishedFiles records for a file the publish
// left out, the same words as appv1alpha1.UnpublishedNotUTF8 and its
// siblings: they are restated here because static-publish, which writes them,
// links no Kubernetes type (TestCRDHoldsEveryUnpublishedReport pins them).
const (
	// StaticKeyNotUTF8: an S3 key is UTF-8, so no store holds the name.
	StaticKeyNotUTF8 = "notUTF8"
	// StaticKeyLineFeed: the store refuses a key holding a line feed as it
	// does an over-long one, and no request the static server answers names
	// one (w8-routine/483).
	StaticKeyLineFeed = "lineFeed"
	// StaticKeyTooLong: the key passes MaxStaticKeyBytes.
	StaticKeyTooLong = "tooLong"
)

// Why the upload leaves out an entry whatever its name (w8-routine/489): it
// holds no bytes the upload could store. Each is also a reason
// status.unpublishedFiles records, appv1alpha1.UnpublishedNotRegular and
// UnpublishedUnreadable.
const (
	// StaticEntryNotRegular: a FIFO, socket or device, which `aws s3 sync`
	// skipped too.
	StaticEntryNotRegular = "notRegular"
	// StaticEntryUnreadable: a file or directory the upload cannot read.
	StaticEntryUnreadable = "unreadable"
)

// UnpublishedReasons is every reason an UnpublishedReport gives: each fault
// StaticKeyFault reports, then each entry reason.
var UnpublishedReasons = [...]string{StaticKeyNotUTF8, StaticKeyLineFeed, StaticKeyTooLong, StaticEntryNotRegular, StaticEntryUnreadable}

// StaticKeyFault is why the static-site store cannot name key, or "" when it
// can. It is the one rule for the publish's upload and variants steps, which
// leave out a file whose key has a fault, and for the static server, which
// never looks such a key up (w8-routine/m988). A key with several faults
// reports the first of not UTF-8, a line feed and too long.
func StaticKeyFault(key string) string {
	switch {
	case !utf8.ValidString(key):
		return StaticKeyNotUTF8
	case strings.IndexByte(key, '\n') >= 0:
		return StaticKeyLineFeed
	case len(key) > MaxStaticKeyBytes:
		return StaticKeyTooLong
	}
	return ""
}

// StaticPathFault is StaticKeyFault for the site path rel stored under
// prefix: a file's key, or for a directory the shortest key under it, its own
// with the slash and one byte more, which every key under it extends. A
// directory with a fault has no file the store can name, and is left out
// whole.
func StaticPathFault(prefix, rel string, dir bool) string {
	if dir {
		return StaticKeyFault(prefix + rel + "/_")
	}
	return StaticKeyFault(prefix + rel)
}

// Bounds on a path as ShownStaticPath gives it: one longer than
// maxShownPathBytes keeps its first and last shownPathEndBytes or so around
// an ellipsis, so a report names many files and a long path still reads by
// its top directory and its file. Two ends shorter than the bound keep both
// cuts inside the path.
const (
	maxShownPathBytes = 256
	shownPathEndBytes = 120
	shownElision      = "…"
)

// ShownStaticPath is the site path p as a deploy log names it: valid UTF-8 on
// one line, with each byte that is not UTF-8 and each byte of a control
// character (a line feed among them) written as \xNN, so "caf\xe9-l1.txt"
// reads `caf\xe9-l1.txt`. A path past maxShownPathBytes once written is cut
// in its middle.
func ShownStaticPath(p string) string {
	var tokens []string
	size := 0
	for i := 0; i < len(p); {
		r, n := utf8.DecodeRuneInString(p[i:])
		if (r == utf8.RuneError && n == 1) || unicode.IsControl(r) {
			for _, b := range []byte(p[i : i+n]) {
				tokens = append(tokens, fmt.Sprintf(`\x%02x`, b))
				size += 4
			}
		} else {
			tokens = append(tokens, p[i:i+n])
			size += n
		}
		i += n
	}
	if size <= maxShownPathBytes {
		return strings.Join(tokens, "")
	}
	head, tail := 0, len(tokens)
	for kept := 0; kept+len(tokens[head]) <= shownPathEndBytes; head++ {
		kept += len(tokens[head])
	}
	for kept := 0; kept+len(tokens[tail-1]) <= shownPathEndBytes; tail-- {
		kept += len(tokens[tail-1])
	}
	return strings.Join(tokens[:head], "") + shownElision + strings.Join(tokens[tail:], "")
}

// UnpublishedFile is a file, or a directory with everything in it, that a
// static publish leaves out: its path under the site as ShownStaticPath gives
// it, a directory's ending in "/", and one of UnpublishedReasons, the
// StaticKeyFault of its key or why it holds nothing to store, the fields of
// appv1alpha1.UnpublishedFile.
type UnpublishedFile struct {
	Path, Reason string
}

// Bounds on UnpublishedReport: the upload writes it as its termination
// message, which holds 4,096 bytes, and the files it names go into the App's
// status.unpublishedFiles, whose list holds 64.
const (
	MaxUnpublishedReportBytes = 4096
	MaxUnpublishedFiles       = 64
)

// unpublishedMore opens the report's last line when it counts files it has
// no room to name.
const unpublishedMore = "more"

// UnpublishedReport is how the upload tells the operator what it left out
// (w8-routine/m988): one line "<reason> <path>" per file, in order, as many as
// fit in MaxUnpublishedReportBytes up to MaxUnpublishedFiles, then
// "more <N>" counting the rest. "" for none.
func UnpublishedReport(files []UnpublishedFile) string {
	var b strings.Builder
	moreLine := len(unpublishedMore+" ") + len(strconv.Itoa(len(files))) + 1
	for i, f := range files {
		line := f.Reason + " " + f.Path + "\n"
		need := len(line)
		if i < len(files)-1 {
			need += moreLine // room to count the files after it
		}
		if i == MaxUnpublishedFiles || need > MaxUnpublishedReportBytes-b.Len() {
			b.WriteString(unpublishedMore + " " + strconv.Itoa(len(files)-i) + "\n")
			break
		}
		b.WriteString(line)
	}
	return b.String()
}

// ParseUnpublishedReport reads UnpublishedReport's text back: the files it
// names, at most MaxUnpublishedFiles, and how many more it counts. A line it
// cannot read is left out: a reason it does not know, or a path no
// ShownStaticPath gives (too long, not UTF-8, holding a control character).
func ParseUnpublishedReport(report string) (files []UnpublishedFile, more int) {
	for line := range strings.SplitSeq(report, "\n") {
		head, rest, _ := strings.Cut(line, " ")
		if head == unpublishedMore {
			if n, err := strconv.Atoi(rest); err == nil && n > 0 {
				more += n
			}
			continue
		}
		if !slices.Contains(UnpublishedReasons[:], head) || rest == "" || len(rest) > maxShownPathBytes+1 ||
			!utf8.ValidString(rest) || strings.ContainsFunc(rest, unicode.IsControl) {
			continue
		}
		if len(files) == MaxUnpublishedFiles {
			more++
			continue
		}
		files = append(files, UnpublishedFile{Path: rest, Reason: head})
	}
	return files, more
}

// imagesLeft opens ImagesLeftReport's one line.
const imagesLeft = "imagesLeft "

// ImagesLeftReport is how the step of a static publish that knows it tells
// the operator that the revision's manifest lists n images the publish did not
// get to, whose forms are still to be made (w8-routine/m1003).
func ImagesLeftReport(n int) string { return imagesLeft + strconv.Itoa(n) + "\n" }

// ParseImagesLeftReport reads ImagesLeftReport's text back, 0 for any other.
func ParseImagesLeftReport(report string) int {
	digits, ok := strings.CutPrefix(strings.TrimSuffix(report, "\n"), imagesLeft)
	if n, err := strconv.Atoi(digits); ok && err == nil && n > 0 {
		return n
	}
	return 0
}
