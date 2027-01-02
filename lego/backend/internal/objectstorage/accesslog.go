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

package objectstorage

import (
	"context"
	"crypto/subtle"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	v4 "github.com/aws/aws-sdk-go-v2/aws/signer/v4"
	"github.com/aws/smithy-go/encoding/httpbinding"

	"github.com/bex-co/bex/lego/backend/internal/store"
)

// accessLogTime is how an access log writes a request's time.
const accessLogTime = "02/Jan/2006:15:04:05 -0700"

// signedURLClockSkew is how far the log's clock may be from the one that signed
// a URL before the request falls outside the URL's life.
const signedURLClockSkew = 5 * time.Minute

// objectRead is the operation of a request that reads an object.
const objectRead = "REST.GET.OBJECT"

// maxSignedPath is longer than the path of any URL bex signs: a key of
// MaxKeyBytes under its prefix, each byte escaped to three.
const maxSignedPath = 4 << 10

// accessRecord is what one line of an access log says that a download is
// counted by.
type accessRecord struct {
	requestID, operation string
	at                   time.Time
	// target is the request's path and query as the client sent them. On a line
	// with more than one reading it is the leftmost one's.
	target string
	// oneStart and oneEnd say that the line has one place where the request can
	// start, and one where it can end. Without the second, status, sent and size
	// may be a client's words, and are not read.
	oneStart, oneEnd bool

	// status is 0 when not said. sent is the bytes of the answer; size the
	// object's, -1 when not said.
	status, sent, size int64
	// firstSent is the bytes of the first answer after target, on a whole line
	// with more than one place where the request can end; 0 when that gives none.
	// It may be a client's words, so it is for an estimate and never for a bill.
	firstSent int64
}

// sentObject reports whether the answer can have been an object: bytes were sent,
// and not with the status of another answer.
func (r accessRecord) sentObject() bool {
	return r.sent > 0 && (r.status == 0 || r.status == http.StatusOK || r.status == http.StatusPartialContent)
}

// estimate is about how many bytes the line says were sent. It is not a count to
// bill from.
func (r accessRecord) estimate() int64 {
	return min(max(r.sent, r.firstSent), MaxObjectBytesPresigned)
}

// A request starts at a quote and a method, and ends at a quote and the status of
// its answer. Any field can be a dash, which stands for no value, so a dash is a
// status when an error and two counts follow it: one also follows the user agent.
// Either place can also stand in what a client chose.
var (
	requestStart = regexp.MustCompile(`"[A-Z]+ `)
	requestEnd   = regexp.MustCompile(`" (?:[0-9]{3}|- [^ "]+ (?:[0-9]+|-) (?:[0-9]+|-)) `)
)

// parseAccessRecord reads one line in the S3 server access log format, which is
// Wasabi's:
//
//	owner bucket [time] ip requester request-id operation key "request" status error sent size total turnaround "referrer" "user-agent" version …
//
// The key, the request, the referrer and the user agent are a client's words, and
// the format does not say that a quote or a space in them is escaped. So the line
// is read from the left, and every place where the request can start or end is
// counted: with one of each, the fields read around it are the server's, if the
// operation is one that has a request. cut says that the line's end is missing,
// which can hide another.
func parseAccessRecord(line string, cut bool) (accessRecord, bool) {
	start := requestStart.FindStringIndex(line)
	if start == nil {
		return accessRecord{}, false
	}
	// The time is two fields: "[06/Feb/2026:00:00:38" and "+0000]". What is read
	// of the head stands before the key.
	head := strings.Fields(line[:start[0]])
	if len(head) < 8 {
		return accessRecord{}, false
	}
	at, err := time.Parse("["+accessLogTime+"]", head[2]+" "+head[3])
	if err != nil {
		return accessRecord{}, false
	}
	request, tail := line[start[1]:], ""
	if end := requestEnd.FindStringIndex(request); end != nil {
		request, tail = request[:end[0]], request[end[0]+1:]
	} else if !cut {
		return accessRecord{}, false
	}
	rec := accessRecord{
		requestID: head[6], operation: head[7], at: at, target: request,
		oneStart: !requestStart.MatchString(request),
		oneEnd:   !cut && len(requestEnd.FindAllStringIndex(line, 2)) == 1,
	}
	// The protocol is the last field: a target may hold a space.
	if i := strings.LastIndexByte(request, ' '); i >= 0 && strings.HasPrefix(request[i+1:], "HTTP/") {
		rec.target = request[:i]
	}
	answer := strings.Fields(tail)
	if !rec.oneEnd {
		if !cut && len(answer) > 2 {
			if sent, ok := logCount(answer[2], 0); ok {
				rec.firstSent = sent
			}
		}
		return rec, true
	}
	if len(answer) < 4 {
		return accessRecord{}, false
	}
	var statusOK, sentOK, sizeOK bool
	rec.status, statusOK = logCount(answer[0], 0)
	rec.sent, sentOK = logCount(answer[2], 0)
	rec.size, sizeOK = logCount(answer[3], -1)
	return rec, statusOK && sentOK && sizeOK
}

// logCount reads a count, or none for the dash that stands for no value.
func logCount(field string, none int64) (int64, bool) {
	if field == "-" {
		return none, true
	}
	n, err := strconv.ParseInt(field, 10, 64)
	return n, err == nil && n >= 0
}

// downloadSigner recognizes the GET URLs one credential signed for one bucket.
type downloadSigner struct {
	creds        aws.Credentials
	region       string
	endpoint     *url.URL
	bucketPrefix string // "/<bucket>/"
	// objectStart is requestStart with a path in the bucket, its first group,
	// however the client escaped it.
	objectStart *regexp.Regexp
}

func newDownloadSigner(cfg Config) (*downloadSigner, error) {
	endpoint, err := url.Parse(cfg.Endpoint)
	if err != nil {
		return nil, err
	}
	s := &downloadSigner{
		creds:  aws.Credentials{AccessKeyID: cfg.AccessKey, SecretAccessKey: cfg.SecretKey},
		region: cfg.Region, endpoint: endpoint, bucketPrefix: "/" + cfg.Bucket + "/",
	}
	start := requestStart.String() + `((?:https?://[^/ "]*)?`
	for _, c := range []byte(s.bucketPrefix) {
		start += fmt.Sprintf(`(?:%s|%%(?i:%02x))`, regexp.QuoteMeta(string(c)), c)
	}
	s.objectStart, err = regexp.Compile(start + ")")
	return s, err
}

// The query parameters SigV4 adds when it signs, so signing again adds them.
var signatureParams = []string{"X-Amz-Algorithm", "X-Amz-Credential", "X-Amz-Date", "X-Amz-SignedHeaders", "X-Amz-Signature"}

// names reports whether a request's query claims to be signed by this
// credential, which anyone can write.
func (s *downloadSigner) names(query url.Values) bool {
	return strings.HasPrefix(query.Get("X-Amz-Credential"), s.creds.AccessKeyID+"/")
}

// signed returns the workspace whose object a GET URL downloads, if this
// credential signed the URL and it was valid at at. It signs the URL again and
// compares, so one that someone made up is nobody's. whole says that the query is
// the one that was signed and holds nothing else. Without it a line bills nobody:
// a signature does not cover what stands in its own parameters.
func (s *downloadSigner) signed(ctx context.Context, path string, query url.Values, at time.Time) (workspaceID string, whole bool) {
	u, err := url.ParseRequestURI(path)
	if err != nil {
		return "", false
	}
	key, ok := strings.CutPrefix(u.Path, s.bucketPrefix)
	if !ok {
		return "", false
	}
	workspaceID, _, _, ok = ParseObjectKey(key)
	if !ok {
		return "", false
	}
	signedAt, err := time.Parse("20060102T150405Z", query.Get("X-Amz-Date"))
	if err != nil {
		return "", false
	}
	seconds, err := strconv.Atoi(query.Get("X-Amz-Expires"))
	if err != nil {
		return "", false
	}
	if at.Before(signedAt.Add(-signedURLClockSkew)) || at.After(signedAt.Add(time.Duration(seconds)*time.Second+signedURLClockSkew)) {
		return "", false
	}
	unsigned := maps.Clone(query)
	for _, name := range signatureParams {
		unsigned.Del(name)
	}
	// The path is escaped again as S3 escapes it: a client may send the same path
	// escaped another way, which signs the same.
	target := *s.endpoint
	target.Path, target.RawPath, target.RawQuery = u.Path, httpbinding.EscapePath(u.Path, false), unsigned.Encode()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		return "", false
	}
	// S3 signs the escaped path, not one escaped a second time.
	again, _, err := v4.NewSigner().PresignHTTP(ctx, s.creds, req, "UNSIGNED-PAYLOAD", "s3", s.region, signedAt,
		func(o *v4.SignerOptions) { o.DisableURIPathEscaping = true })
	if err != nil {
		return "", false
	}
	resigned, err := url.Parse(again)
	if err != nil {
		return "", false
	}
	want := resigned.Query()
	if subtle.ConstantTimeCompare([]byte(want.Get("X-Amz-Signature")), []byte(query.Get("X-Amz-Signature"))) != 1 {
		return "", false
	}
	return workspaceID, maps.EqualFunc(want, query, slices.Equal[[]string])
}

// anySigned looks at every place in a line where a download's request can start.
// It returns the workspace of a URL this credential signed that stands at one, and
// whether a URL at one names the credential.
func (s *downloadSigner) anySigned(ctx context.Context, line string, at time.Time) (workspaceID string, named bool) {
	// Of what a client chose, only the key stands before the request, and it has
	// room for fewer such places than this. The bound keeps a long line cheap.
	left := MaxKeyBytes/len(s.bucketPrefix) + 1
	for left > 0 {
		before, after, ok := strings.Cut(line, "?")
		if !ok {
			break
		}
		// A path can be logged with a space in it. The query of a URL bex signs has
		// none, and ends at the first space, or at the quote when no protocol is
		// logged.
		rawQuery, rest, _ := strings.Cut(after, " ")
		line = rest
		query, _ := url.ParseQuery(strings.TrimSuffix(rawQuery, `"`))
		if !s.names(query) {
			continue
		}
		before = before[max(0, len(before)-maxSignedPath):]
		for _, start := range s.objectStart.FindAllStringSubmatchIndex(before, left) {
			left--
			named = true
			if workspaceID, _ = s.signed(ctx, before[start[2]:], query, at); workspaceID != "" {
				return workspaceID, true
			}
		}
	}
	return "", named
}

// What a line of an access log came to, the result label of the records counter.
const (
	recordDownload   = "download"   // a presigned download, counted
	recordOther      = "other"      // any other request: a write, a listing, bex's own reads
	recordMalformed  = "malformed"  // not a line of the format, which a client can cause
	recordUnverified = "unverified" // a presigned download that does not hold: its URL, its size or its line
)

var recordResults = []string{recordDownload, recordOther, recordMalformed, recordUnverified}

// download reads one line: the presigned download it records, or what else it
// is. An unverified record is not billed, and carries the workspace of the URL
// when this credential signed it. What the line says it sent is returned beside
// it, as the estimate of an unverified record: nothing bills from that. cut says
// that the line's end is missing.
//
// Only a URL MintGet signed is a download here. The gateways' own reads of the
// same bucket are in the same log, and what they send is counted where they send
// it: bex-s3 signs in headers, and objectgw with another credential.
func (s *downloadSigner) download(ctx context.Context, line string, cut bool) (d store.ObjectStorageDownload, result string, estimate int64) {
	rec, ok := parseAccessRecord(line, cut)
	switch {
	case !ok:
		return d, recordMalformed, 0
	case rec.oneEnd && !rec.sentObject():
		// A presigned PUT names the credential too, and is answered with nothing.
		return d, recordOther, 0
	case !rec.oneStart, !rec.oneEnd:
		workspaceID, named := s.anySigned(ctx, line, rec.at)
		// Without one end nothing says that the request was answered, and anyone can
		// send one that names the credential.
		if workspaceID == "" && !(named && rec.oneEnd) {
			return d, recordOther, 0
		}
		return store.ObjectStorageDownload{WorkspaceID: workspaceID}, recordUnverified, rec.estimate()
	}
	path, rawQuery, _ := strings.Cut(rec.target, "?")
	query, err := url.ParseQuery(rawQuery)
	if !s.names(query) {
		return d, recordOther, 0
	}
	// The query is read on its own, so a path that does not parse still says whose
	// signature the request claims.
	workspaceID, whole := s.signed(ctx, path, query, rec.at)
	if !whole || err != nil || rec.operation != objectRead || rec.status == 0 ||
		rec.sent > MaxObjectBytesPresigned || rec.size >= 0 && rec.sent > rec.size {
		return store.ObjectStorageDownload{WorkspaceID: workspaceID}, recordUnverified, rec.estimate()
	}
	return store.ObjectStorageDownload{WorkspaceID: workspaceID, RequestID: rec.requestID, At: rec.at, Bytes: rec.sent}, recordDownload, 0
}
