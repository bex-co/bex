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

// Package cachesave is a build's cache-save phase for the S3 build cache
// (BEX_BUILD_CACHE=s3, docs/ADR060 D3): it stores the layer cache BuildKit
// exported to its layout directory and, on a native build, the
// $XDG_CACHE_HOME archive, under keys of this App lifetime's own.
//
// The phase holds the store's credential and runs beside BuildKit's container
// (w22/m1174), and everything it stores was written by that container, which
// runs tenant code. So it reads tenant files only as regular files inside the
// two trees it was given, through an os.Root over each: no path it opens
// leaves its tree, and a file is read only when it is still the regular file
// that was listed (os.SameFile), opened without blocking, so a symlink, FIFO
// or device swapped in at any moment is refused rather than read. It reads
// each file through the descriptor it opened, and only the size it listed.
// Every object key is this package's own: the operator-set prefix and a fixed
// name (index.json, oci-layout, the archive's), or a blob's sha256 name. A
// name from the tree outside that layout is never stored.
//
// The phase never fails the build: whatever happens it records an outcome
// line in its termination log, and it exits 0.
package cachesave

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/aws-sdk-go-v2/service/s3/types"
	"golang.org/x/sync/errgroup"
)

// The phase's environment, set by the operator (internal/build). Paths are
// passed rather than assumed, so the operator's mount layout stays its own.
const (
	EnvLayerURI    = "BEX_CACHE_URI"            // s3://<bucket>/<root>layer-cache/
	EnvLayerDir    = "BEX_CACHE_OUT"            // the layout BuildKit exported
	EnvLayerMax    = "BEX_CACHE_MAX_BYTES"      // the largest layout stored
	EnvXDGURI      = "BEX_XDG_URI"              // s3://<bucket>/<root>xdg-cache.tar.gz; unset without an archive
	EnvXDGDir      = "BEX_XDG_OUT"              // the directory BuildKit left the archive in
	EnvXDGMax      = "BEX_XDG_MAX_BYTES"        // the largest archive stored
	EnvEndpoint    = "BEX_CACHE_ENDPOINT"       // the store's endpoint URL
	EnvBudget      = "BEX_CACHE_BUDGET_SECONDS" // the phase's deadline, from the end of its wait
	EnvReadyFile   = "BEX_CACHE_READY"          // BuildKit's "the cache is exported"
	EnvAliveFIFO   = "BEX_BUILDKIT_ALIVE"       // the FIFO BuildKit holds while it runs
	EnvOutcomeFile = "BEX_CACHE_OUTCOME"        // the termination log
)

// The termination log's words this phase writes. The operator reads them
// back (internal/build cachePhaseSignals, waitedSeconds).
const (
	Saved      = "saved"   // the layout or archive was stored
	Skipped    = "skipped" // there was nothing to store, or it was over its bound
	Failed     = "error"   // the store could not be reached or refused a request
	XDGKind    = "xdg"     // heads the archive's line
	WaitedLine = "waited"  // heads the seconds the phase waited for BuildKit
)

// The layout's fixed names, which are its object keys under the prefix.
const (
	indexName     = "index.json"
	ociLayoutName = "oci-layout"
	blobsDir      = "blobs/sha256"
	// XDGObject is the archive's name in its directory and the last part of
	// its key.
	XDGObject = "xdg-cache.tar.gz"
	// xdgSkippedName is BuildKit's marker for a build that left
	// $XDG_CACHE_HOME empty or over its bound, holding the bytes it had.
	xdgSkippedName = "skipped"
)

// The messages the build log shows, the same ones aws-cli's script printed.
const (
	noCacheMessage  = "bex: the build exported no cache; nothing saved"
	tooLargeMessage = "bex: the build cache is larger than its limit; not saved"
	failedMessage   = "bex: build cache step failed; continuing (the cache affects speed, never results)"
)

// digestName is a blob's name: its sha256, which BuildKit names it by.
var digestName = regexp.MustCompile(`^[0-9a-f]{64}$`)

const (
	// partSize is a multipart upload's part, and the largest file stored in
	// one request. An 8 GB layout's largest file fits in 10,000 of them.
	partSize = 16 << 20
	// maxRequests bounds the uploads in flight across the whole phase. aws-cli
	// ran ten in each of its two processes.
	maxRequests = 16
)

// Config is one run of the phase. FromEnv reads it.
type Config struct {
	Endpoint, Region     string
	AccessKey, SecretKey string
	SessionToken         string
	Bucket               string
	LayerPrefix          string // the layout's key prefix, ending in "/"
	LayerDir             string
	LayerMax             int64
	XDGKey               string // "" when the build keeps no archive
	XDGDir               string
	XDGMax               int64
	Budget               time.Duration
	ReadyFile, AliveFIFO string
	OutcomeFile          string
}

// FromEnv reads the phase's Config from getenv.
func FromEnv(getenv func(string) string) (Config, error) {
	cfg := Config{
		Endpoint:     getenv(EnvEndpoint),
		Region:       getenv("AWS_DEFAULT_REGION"),
		AccessKey:    getenv("AWS_ACCESS_KEY_ID"),
		SecretKey:    getenv("AWS_SECRET_ACCESS_KEY"),
		SessionToken: getenv("AWS_SESSION_TOKEN"),
		LayerDir:     getenv(EnvLayerDir),
		XDGDir:       getenv(EnvXDGDir),
		ReadyFile:    getenv(EnvReadyFile),
		AliveFIFO:    getenv(EnvAliveFIFO),
		OutcomeFile:  getenv(EnvOutcomeFile),
	}
	var err error
	if cfg.Bucket, cfg.LayerPrefix, err = splitURI(getenv(EnvLayerURI)); err != nil {
		return cfg, err
	}
	if !strings.HasSuffix(cfg.LayerPrefix, "/") {
		return cfg, fmt.Errorf("%s %q is not a prefix", EnvLayerURI, getenv(EnvLayerURI))
	}
	if cfg.LayerMax, err = strconv.ParseInt(getenv(EnvLayerMax), 10, 64); err != nil {
		return cfg, fmt.Errorf("%s: %w", EnvLayerMax, err)
	}
	seconds, err := strconv.Atoi(getenv(EnvBudget))
	if err != nil || seconds <= 0 {
		return cfg, fmt.Errorf("%s %q is not a number of seconds", EnvBudget, getenv(EnvBudget))
	}
	cfg.Budget = time.Duration(seconds) * time.Second
	if uri := getenv(EnvXDGURI); uri != "" {
		bucket, key, err := splitURI(uri)
		if err != nil {
			return cfg, err
		}
		if bucket != cfg.Bucket {
			return cfg, fmt.Errorf("%s and %s name different buckets", EnvXDGURI, EnvLayerURI)
		}
		cfg.XDGKey = key
		if cfg.XDGMax, err = strconv.ParseInt(getenv(EnvXDGMax), 10, 64); err != nil {
			return cfg, fmt.Errorf("%s: %w", EnvXDGMax, err)
		}
	}
	for name, value := range map[string]string{EnvLayerDir: cfg.LayerDir, EnvReadyFile: cfg.ReadyFile, EnvAliveFIFO: cfg.AliveFIFO, EnvOutcomeFile: cfg.OutcomeFile} {
		if value == "" {
			return cfg, fmt.Errorf("%s is unset", name)
		}
	}
	if cfg.XDGKey != "" && cfg.XDGDir == "" {
		return cfg, fmt.Errorf("%s is unset", EnvXDGDir)
	}
	return cfg, nil
}

// splitURI splits s3://<bucket>/<key> into its bucket and key.
func splitURI(uri string) (bucket, key string, err error) {
	rest, ok := strings.CutPrefix(uri, "s3://")
	if bucket, key, _ = strings.Cut(rest, "/"); !ok || bucket == "" || key == "" {
		return "", "", fmt.Errorf("%q is not an s3://<bucket>/<key> URI", uri)
	}
	return bucket, key, nil
}

// Main runs the phase from the process environment and returns its exit
// status, which is always 0: the cache affects speed, never results.
func Main() int {
	cfg, err := FromEnv(os.Getenv)
	if err != nil {
		// The operator set every value; a phase it set wrong stores nothing.
		fmt.Fprintln(os.Stderr, failedMessage)
		return 0
	}
	Run(context.Background(), cfg, os.Stderr)
	return 0
}

// Run waits until BuildKit has exported the caches, then stores them, each
// under the phase's one deadline, and records what came of each. It stores
// nothing and records nothing when BuildKit ended without exporting them.
func Run(ctx context.Context, cfg Config, stderr io.Writer) {
	waited, ready := awaitExport(cfg.ReadyFile, cfg.AliveFIFO)
	if !ready {
		return
	}
	out := outcomes{path: cfg.OutcomeFile}
	out.add(fmt.Sprintf("%s %d", WaitedLine, int64(waited/time.Second)))
	ctx, cancel := context.WithTimeout(ctx, cfg.Budget)
	defer cancel()
	s := newStore(cfg)
	var wg sync.WaitGroup
	if cfg.XDGKey != "" {
		wg.Go(func() { out.add(saveXDG(ctx, s, cfg)) })
	}
	out.add(saveLayer(ctx, s, cfg, stderr))
	wg.Wait()
}

// outcomes appends the phase's lines to its termination log, one writer at a
// time. A log it cannot write costs the operator's metrics, never the build.
type outcomes struct {
	mu   sync.Mutex
	path string
}

func (o *outcomes) add(line string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	f, err := os.OpenFile(o.path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		return
	}
	_, _ = fmt.Fprintln(f, line)
	_ = f.Close()
}

// pollInterval is how often the phase looks for BuildKit's files.
const pollInterval = 200 * time.Millisecond

// awaitExport waits for readyFile, BuildKit's word that the solves after the
// image are done, and reports how long it waited and whether the file came.
// It stops waiting once BuildKit has ended (exportEnded), looking for the
// file once more, since BuildKit writes it before it ends.
//
// Both files sit in a volume BuildKit's container writes, so a tenant that
// escaped into it can forge either. That costs at most its own cache: a forged
// word only makes the phase store, sooner, files of the tenant's own.
func awaitExport(readyFile, aliveFIFO string) (time.Duration, bool) {
	start := time.Now()
	for {
		if exists(readyFile) {
			return time.Since(start), true
		}
		if exportEnded(aliveFIFO) {
			return time.Since(start), exists(readyFile)
		}
		time.Sleep(pollInterval)
	}
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// exportEnded reports whether the phase holding the FIFO at path has ended:
// the FIFO is there and nothing holds it open. BuildKit holds it open to read
// and write for as long as it runs, however it ends (internal/build
// holdFIFO), so a read that would block says it runs and end-of-file says it
// has ended. The FIFO is opened without blocking and without following a
// link, so nothing put in its place can hold the phase.
func exportEnded(path string) bool {
	if info, err := os.Lstat(path); err != nil || info.Mode()&fs.ModeNamedPipe == 0 {
		return false
	}
	fd, err := syscall.Open(path, syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0)
	if err != nil {
		return false
	}
	defer func() { _ = syscall.Close(fd) }()
	var b [1]byte
	n, err := syscall.Read(fd, b[:])
	return n == 0 && err == nil
}

// layout is the layer cache BuildKit exported, as listed before anything is
// stored: the files the save may store and their sizes, with the directories
// they are opened from held open.
type layout struct {
	root, blobs *os.Root // blobs is nil without a blobs/sha256 directory
	index       fs.FileInfo
	ociLayout   fs.FileInfo // nil without one
	blob        map[string]fs.FileInfo
	bytes       int64 // the bytes the save stores, its bound's measure
}

// errNoLayout is a directory that holds no layout this phase stores.
var errNoLayout = errors.New("no OCI layout")

// listLayout lists the layout in dir: index.json, oci-layout when present,
// and every blob named by its digest in blobs/sha256, each a regular file as
// it was listed. Anything else in the tree, BuildKit's ingest directory
// included, is never stored. A link where index.json, blobs or blobs/sha256
// should be is no layout.
func listLayout(dir string) (*layout, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, errNoLayout
	}
	l := &layout{root: root, blob: map[string]fs.FileInfo{}}
	if l.index, err = root.Lstat(indexName); err != nil || !l.index.Mode().IsRegular() {
		l.close()
		return nil, errNoLayout
	}
	l.bytes = l.index.Size()
	if info, err := root.Lstat(ociLayoutName); err == nil && info.Mode().IsRegular() {
		l.ociLayout = info
		l.bytes += info.Size()
	}
	for _, d := range []string{"blobs", blobsDir} {
		info, err := root.Lstat(d)
		if errors.Is(err, fs.ErrNotExist) {
			return l, nil
		}
		if err != nil || !info.IsDir() {
			l.close()
			return nil, errNoLayout
		}
	}
	if l.blobs, err = root.OpenRoot(blobsDir); err != nil {
		l.close()
		return nil, errNoLayout
	}
	names, err := readDirNames(l.blobs)
	if err != nil {
		l.close()
		return nil, errNoLayout
	}
	for _, name := range names {
		if !digestName.MatchString(name) {
			continue
		}
		if info, err := l.blobs.Lstat(name); err == nil && info.Mode().IsRegular() {
			l.blob[name] = info
			l.bytes += info.Size()
		}
	}
	return l, nil
}

// readDirNames lists the names in root's own directory.
func readDirNames(root *os.Root) ([]string, error) {
	f, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return f.Readdirnames(-1)
}

func (l *layout) close() {
	if l.blobs != nil {
		_ = l.blobs.Close()
	}
	_ = l.root.Close()
}

// saveLayer stores the layer cache and returns its outcome line: "saved
// <bytes>", "skipped" without a layout, "skipped <bytes>" over the bound, or
// "error".
//
// Blobs go first, and only those the store lacks at their size: each is named
// for its digest, so a name already stored at its size is that content, and an
// unchanged dependency layer is never uploaded again. The index follows, so a
// reader never sees an index ahead of its blobs, and blobs no index names any
// more are pruned last, when a failure costs only dead weight.
func saveLayer(ctx context.Context, s *store, cfg Config, stderr io.Writer) string {
	l, err := listLayout(cfg.LayerDir)
	if err != nil {
		_, _ = fmt.Fprintln(stderr, noCacheMessage)
		return Skipped
	}
	defer l.close()
	if l.bytes > cfg.LayerMax {
		_, _ = fmt.Fprintln(stderr, tooLargeMessage)
		return fmt.Sprintf("%s %d", Skipped, l.bytes)
	}
	if err := storeLayout(ctx, s, cfg.LayerPrefix, l); err != nil {
		_, _ = fmt.Fprintln(stderr, failedMessage)
		return Failed
	}
	return fmt.Sprintf("%s %d", Saved, l.bytes)
}

func storeLayout(ctx context.Context, s *store, prefix string, l *layout) error {
	blobPrefix := prefix + blobsDir + "/"
	stored, err := s.list(ctx, blobPrefix)
	if err != nil {
		return err
	}
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxRequests)
	for _, name := range slices.Sorted(maps.Keys(l.blob)) {
		listed := l.blob[name]
		if size, ok := stored[blobPrefix+name]; ok && size == listed.Size() {
			continue
		}
		g.Go(func() error { return s.upload(gctx, l.blobs, name, listed, blobPrefix+name) })
	}
	if err := g.Wait(); err != nil {
		return err
	}
	if l.ociLayout != nil {
		if err := s.upload(ctx, l.root, ociLayoutName, l.ociLayout, prefix+ociLayoutName); err != nil {
			return err
		}
	}
	if err := s.upload(ctx, l.root, indexName, l.index, prefix+indexName); err != nil {
		return err
	}
	var prune errgroup.Group
	prune.SetLimit(maxRequests)
	for key := range stored {
		if _, kept := l.blob[strings.TrimPrefix(key, blobPrefix)]; !kept {
			prune.Go(func() error { return s.remove(ctx, key) })
		}
	}
	_ = prune.Wait()
	return nil
}

// saveXDG stores a native build's archive and returns its outcome line, "xdg
// <outcome> <bytes> <seconds>". A "skipped" marker means the build left
// $XDG_CACHE_HOME empty or over its bound, so the stored archive is removed
// and the next build starts without one, as on Render. Neither file means the
// export did not run to the end, and the stored archive stays.
func saveXDG(ctx context.Context, s *store, cfg Config) string {
	start := time.Now()
	outcome, bytes := xdgOutcome(ctx, s, cfg)
	return fmt.Sprintf("%s %s %d %d", XDGKind, outcome, bytes, int64(time.Since(start)/time.Second))
}

func xdgOutcome(ctx context.Context, s *store, cfg Config) (string, int64) {
	root, err := os.OpenRoot(cfg.XDGDir)
	if err != nil {
		return Skipped, 0
	}
	defer func() { _ = root.Close() }()
	if listed, err := root.Lstat(XDGObject); err == nil && listed.Mode().IsRegular() {
		if listed.Size() > cfg.XDGMax {
			_ = s.remove(ctx, cfg.XDGKey)
			return Skipped, listed.Size()
		}
		if err := s.upload(ctx, root, XDGObject, listed, cfg.XDGKey); err != nil {
			return Failed, 0
		}
		return Saved, listed.Size()
	}
	listed, err := root.Lstat(xdgSkippedName)
	if err != nil || !listed.Mode().IsRegular() {
		return Skipped, 0
	}
	bytes := markerBytes(root, listed)
	if err := s.remove(ctx, cfg.XDGKey); err != nil {
		return Failed, 0
	}
	return Skipped, bytes
}

// markerBytes is the byte count the skipped marker holds, 0 when it holds
// none: the digits of its first 20 bytes.
func markerBytes(root *os.Root, listed fs.FileInfo) int64 {
	f, err := openListed(root, xdgSkippedName, listed)
	if err != nil {
		return 0
	}
	defer func() { _ = f.Close() }()
	head := make([]byte, 20)
	n, _ := io.ReadFull(f, head)
	digits := strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, string(head[:n]))
	bytes, err := strconv.ParseInt(digits, 10, 64)
	if err != nil {
		return 0
	}
	return bytes
}

// errNotListed is a file that is no longer the regular file listed.
var errNotListed = errors.New("not the regular file listed")

// openListed opens name in dir as the regular file listed, or not at all. The
// open neither blocks nor leaves dir, and what it opened must be the very
// file listed, so a link, FIFO or other file swapped in after the listing is
// refused rather than read.
func openListed(dir *os.Root, name string, listed fs.FileInfo) (*os.File, error) {
	f, err := dir.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, err
	}
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() || !os.SameFile(info, listed) {
		_ = f.Close()
		return nil, errNotListed
	}
	return f, nil
}

// store is the S3 bucket the caches go to, with the phase's request bound.
type store struct {
	client *s3.Client
	bucket string
	slots  chan struct{}
}

func newStore(cfg Config) *store {
	region := cfg.Region
	if region == "" {
		// Signing needs a region even where the store ignores it.
		region = "us-east-1"
	}
	client := s3.NewFromConfig(aws.Config{
		Region:      region,
		Credentials: aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(cfg.AccessKey, cfg.SecretKey, cfg.SessionToken)),
		HTTPClient: awshttp.NewBuildableClient().WithTransportOptions(func(t *http.Transport) {
			t.MaxIdleConnsPerHost = maxRequests
		}),
		// A checksum only where S3 requires one, as bex's other writers to
		// S3-compatible stores send: not every such store takes the streamed
		// trailing checksum the SDK would add, and the transfer is TLS.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(cfg.Endpoint)
		// The bucket is a path segment, not a hostname label, as for every
		// S3-compatible store bex targets.
		o.UsePathStyle = true
	})
	return &store{client: client, bucket: cfg.Bucket, slots: make(chan struct{}, maxRequests)}
}

// request runs one upload request in one of the phase's slots.
func (s *store) request(ctx context.Context, do func() error) error {
	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-s.slots }()
	return do()
}

// list returns the size of every object under prefix, by key.
func (s *store) list(ctx context.Context, prefix string) (map[string]int64, error) {
	sizes := map[string]int64{}
	pages := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket), Prefix: aws.String(prefix)})
	for pages.HasMorePages() {
		page, err := pages.NextPage(ctx)
		if err != nil {
			return nil, err
		}
		for _, o := range page.Contents {
			sizes[aws.ToString(o.Key)] = aws.ToInt64(o.Size)
		}
	}
	return sizes, nil
}

// remove deletes key; a key the store does not hold deletes cleanly.
func (s *store) remove(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	return err
}

// upload stores name in dir as key: the regular file listed, read through the
// descriptor openListed returned, exactly its listed size. A file that grew
// since is stored as listed; one that shrank fails the request.
func (s *store) upload(ctx context.Context, dir *os.Root, name string, listed fs.FileInfo, key string) error {
	f, err := openListed(dir, name, listed)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	size := listed.Size()
	if size <= partSize {
		return s.request(ctx, func() error {
			_, err := s.client.PutObject(ctx, &s3.PutObjectInput{
				Bucket: aws.String(s.bucket), Key: aws.String(key),
				Body: io.NewSectionReader(f, 0, size), ContentLength: aws.Int64(size),
			})
			return err
		})
	}
	return s.uploadParts(ctx, f, size, key)
}

// uploadParts stores the first size bytes of f as key in parts of partSize,
// several at once, each read from f at its own offset. A failed upload is
// aborted, so it leaves no parts behind.
func (s *store) uploadParts(ctx context.Context, f *os.File, size int64, key string) error {
	created, err := s.client.CreateMultipartUpload(ctx, &s3.CreateMultipartUploadInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	if err != nil {
		return err
	}
	id := created.UploadId
	parts := make([]types.CompletedPart, (size+partSize-1)/partSize)
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxRequests)
	for i := range parts {
		number := aws.Int32(int32(i + 1))
		offset := int64(i) * partSize
		length := min(partSize, size-offset)
		g.Go(func() error {
			return s.request(gctx, func() error {
				out, err := s.client.UploadPart(gctx, &s3.UploadPartInput{
					Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: id, PartNumber: number,
					Body: io.NewSectionReader(f, offset, length), ContentLength: aws.Int64(length),
				})
				if err == nil {
					parts[i] = types.CompletedPart{ETag: out.ETag, PartNumber: number}
				}
				return err
			})
		})
	}
	err = g.Wait()
	if err == nil {
		_, err = s.client.CompleteMultipartUpload(ctx, &s3.CompleteMultipartUploadInput{
			Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: id,
			MultipartUpload: &types.CompletedMultipartUpload{Parts: parts},
		})
	}
	if err != nil {
		// The phase's deadline may be what failed it: the abort gets a moment
		// of its own.
		abort, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		defer cancel()
		_, _ = s.client.AbortMultipartUpload(abort, &s3.AbortMultipartUploadInput{Bucket: aws.String(s.bucket), Key: aws.String(key), UploadId: id})
	}
	return err
}
