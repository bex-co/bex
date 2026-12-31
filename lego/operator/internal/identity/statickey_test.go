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
	"strings"
	"testing"
	"unicode/utf8"
)

// The store names a key that is UTF-8, holds no line feed and fits in its
// 1,024 bytes; a key failing several rules reports the first.
func TestStaticKeyFault(t *testing.T) {
	prefix := "tea-x/web/rev-3/"
	for key, want := range map[string]string{
		prefix + "index.html":    "",
		prefix + "café.txt":      "",
		prefix + "a\rb\tc d.txt": "",
		prefix + strings.Repeat("a", MaxStaticKeyBytes-len(prefix)):   "",
		prefix + "caf\xe9-l1.txt":                                     StaticKeyNotUTF8,
		prefix + "docs/\xff/x.html":                                   StaticKeyNotUTF8,
		prefix + "a\nb.txt":                                           StaticKeyLineFeed,
		prefix + strings.Repeat("a", MaxStaticKeyBytes-len(prefix)+1): StaticKeyTooLong,
		prefix + "\xe9\n" + strings.Repeat("a", MaxStaticKeyBytes):    StaticKeyNotUTF8,
		prefix + "\n" + strings.Repeat("a", MaxStaticKeyBytes):        StaticKeyLineFeed,
	} {
		if got := StaticKeyFault(key); got != want {
			t.Errorf("StaticKeyFault(%.40q…, %d bytes) = %q, want %q", key, len(key), got, want)
		}
	}
}

// A directory's fault is that of the shortest key under it, its own with the
// slash and one byte more: a directory a one-byte file under which fits is
// kept, and one a byte longer has no file the store can name.
func TestStaticPathFault(t *testing.T) {
	prefix := "tea-x/web/rev-3/"
	fits := strings.Repeat("d", MaxStaticKeyBytes-len(prefix)-2) // a one-byte file under it fits
	for _, tc := range []struct {
		rel  string
		dir  bool
		want string
	}{
		{fits, true, ""},
		{fits + "d", true, StaticKeyTooLong},
		{fits + "d", false, ""},
		{"docs/\xff", true, StaticKeyNotUTF8},
		{"a\nb", true, StaticKeyLineFeed},
	} {
		if got := StaticPathFault(prefix, tc.rel, tc.dir); got != tc.want {
			t.Errorf("StaticPathFault(%d bytes, dir=%t) = %q, want %q", len(tc.rel), tc.dir, got, tc.want)
		}
	}
}

// A shown path is valid UTF-8 on one line: each byte that is not UTF-8 and
// each byte of a control character is written \xNN, everything else as it is.
func TestShownStaticPath(t *testing.T) {
	for p, want := range map[string]string{
		"caf\xe9-l1.txt":    `caf\xe9-l1.txt`,
		"docs/\xff/x.html":  `docs/\xff/x.html`,
		"a\nb.txt":          `a\x0ab.txt`,
		"café.txt":          "café.txt",
		"日本/索引.html":        "日本/索引.html",
		"tab\there\r.txt":   `tab\x09here\x0d.txt`,
		"esc\x1b[31m.txt":   `esc\x1b[31m.txt`,
		"nel\u0085.txt":     `nel\xc2\x85.txt`,
		"back\\slash.txt":   `back\slash.txt`,
		"\xe9\xe9\xe9":      `\xe9\xe9\xe9`,
		"truncated\xe6\x97": `truncated\xe6\x97`,
	} {
		if got := ShownStaticPath(p); got != want {
			t.Errorf("ShownStaticPath(%q) = %q, want %q", p, got, want)
		}
	}
}

// A path too long to show whole keeps its start and its end, never part of
// an escape or of a character.
func TestShownStaticPathCutsALongPathInItsMiddle(t *testing.T) {
	dir := strings.Repeat("d", 200)
	long := strings.Join([]string{dir, dir, dir, dir, dir, "f.txt"}, "/")
	got := ShownStaticPath(long)
	if len(got) > maxShownPathBytes || !strings.HasPrefix(got, strings.Repeat("d", 100)) || !strings.HasSuffix(got, "d/f.txt") ||
		strings.Count(got, shownElision) != 1 {
		t.Fatalf("ShownStaticPath(1,005 bytes) = %q (%d bytes), want its start and its end around one ellipsis", got, len(got))
	}
	for p, tokens := range map[string][]string{
		strings.Repeat("\xe9", 300):     {`\xe9`},
		strings.Repeat("日", 300):        {"日"},
		strings.Repeat("a\n", 300):      {`\x0a`, "a"},
		strings.Repeat("\xe6\x97", 300): {`\xe6`, `\x97`},
	} {
		got := ShownStaticPath(p)
		head, tail, cut := strings.Cut(got, shownElision)
		rest := head + tail
		for _, token := range tokens {
			rest = strings.ReplaceAll(rest, token, "")
		}
		if !cut || rest != "" || !utf8.ValidString(got) || len(got) > maxShownPathBytes {
			t.Errorf("ShownStaticPath(%.12q…) = %.60q…, want whole escapes and characters around one ellipsis", p, got)
		}
	}
	if exact := strings.Repeat("a", maxShownPathBytes); ShownStaticPath(exact) != exact {
		t.Error("a path of exactly the bound is cut")
	}
}

// The report names the files in order and reads back as it was written.
func TestUnpublishedReportReadsBack(t *testing.T) {
	files := []UnpublishedFile{
		{Path: `caf\xe9-l1.txt`, Reason: StaticKeyNotUTF8},
		{Path: `docs/\xff/`, Reason: StaticKeyNotUTF8},
		{Path: `a\x0ab.txt`, Reason: StaticKeyLineFeed},
		{Path: "dddd…dddd/f.txt", Reason: StaticKeyTooLong},
		{Path: "with space.txt", Reason: StaticKeyTooLong},
		{Path: strings.Repeat("d", maxShownPathBytes) + "/", Reason: StaticKeyTooLong},
		{Path: "pipe", Reason: StaticEntryNotRegular},
		{Path: "shut/", Reason: StaticEntryUnreadable},
	}
	report := UnpublishedReport(files)
	want := "notUTF8 caf\\xe9-l1.txt\nnotUTF8 docs/\\xff/\nlineFeed a\\x0ab.txt\ntooLong dddd…dddd/f.txt\ntooLong with space.txt\n" +
		"tooLong " + strings.Repeat("d", maxShownPathBytes) + "/\nnotRegular pipe\nunreadable shut/\n"
	if report != want {
		t.Fatalf("report = %q, want %q", report, want)
	}
	got, more := ParseUnpublishedReport(report)
	if !slices.Equal(got, files) || more != 0 {
		t.Fatalf("read back %v, %d more; want %v", got, more, files)
	}
	if UnpublishedReport(nil) != "" {
		t.Error("a publish that left nothing out reports something")
	}
}

// A report past the termination message's 4,096 bytes, or past the status's
// 64 files, names the files that fit and counts the rest in its last line.
func TestUnpublishedReportIsBounded(t *testing.T) {
	long := func(n int) []UnpublishedFile {
		files := make([]UnpublishedFile, 0, n)
		for i := range n {
			files = append(files, UnpublishedFile{Path: ShownStaticPath(fmt.Sprintf("%03d-%s\xe9", i, strings.Repeat("x", 300))), Reason: StaticKeyNotUTF8})
		}
		return files
	}
	short := func(n int) []UnpublishedFile {
		files := make([]UnpublishedFile, 0, n)
		for i := range n {
			files = append(files, UnpublishedFile{Path: fmt.Sprintf("%d\\xe9", i), Reason: StaticKeyNotUTF8})
		}
		return files
	}
	for name, files := range map[string][]UnpublishedFile{"by bytes": long(100), "by count": short(200)} {
		t.Run(name, func(t *testing.T) {
			report := UnpublishedReport(files)
			if len(report) > MaxUnpublishedReportBytes {
				t.Fatalf("report is %d bytes, past %d", len(report), MaxUnpublishedReportBytes)
			}
			got, more := ParseUnpublishedReport(report)
			if len(got) == 0 || len(got) > MaxUnpublishedFiles || len(got)+more != len(files) || got[0] != files[0] || got[len(got)-1] != files[len(got)-1] {
				t.Fatalf("read back %d files and %d more of %d", len(got), more, len(files))
			}
		})
	}
	// A list that just fits needs no count.
	exact := short(MaxUnpublishedFiles)
	if got, more := ParseUnpublishedReport(UnpublishedReport(exact)); len(got) != MaxUnpublishedFiles || more != 0 {
		t.Errorf("%d files read back as %d and %d more", MaxUnpublishedFiles, len(got), more)
	}
}

// A message the upload did not write in the report's form names nothing.
func TestParseUnpublishedReportIgnoresWhatItCannotRead(t *testing.T) {
	files, more := ParseUnpublishedReport("static-publish: store the site: AccessDenied\nunknown x.txt\nnotUTF8 \nmore x\nnotUTF8 raw\xe9.txt\nnotUTF8 a\tb\n" +
		"tooLong " + strings.Repeat("a", maxShownPathBytes+2) + "\nnotUTF8 kept\\xe9.txt\nmore 3")
	if len(files) != 1 || files[0] != (UnpublishedFile{Path: `kept\xe9.txt`, Reason: StaticKeyNotUTF8}) || more != 3 {
		t.Fatalf("read %v, %d more; want only the well-formed line and its count", files, more)
	}
}

// The number of images left reads back, and any other text reads as none.
func TestImagesLeftReport(t *testing.T) {
	for _, n := range []int{1, 166, 130000} {
		if got := ParseImagesLeftReport(ImagesLeftReport(n)); got != n {
			t.Errorf("report of %d reads back as %d", n, got)
		}
	}
	for _, text := range []string{"", ImagesLeftReport(0), ImagesLeftReport(-3), "166", "imagesLeft", "imagesLeft x\n", "imagesLeft 1 2\n",
		"imagesLeft 1\nimagesLeft 2\n", "imagesLeft 99999999999999999999\n", UnpublishedReport([]UnpublishedFile{{"a", StaticKeyTooLong}})} {
		if got := ParseImagesLeftReport(text); got != 0 {
			t.Errorf("%q reads as %d images left", text, got)
		}
	}
}
