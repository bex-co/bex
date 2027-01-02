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

// Package staticpublish is the static-site publish Job's object-store step
// (w37/m1138, docs/ADR029-static-sites.md), and two of the image pass's that
// may follow it: cmd/static-publish in the bex image.
// It replaces `aws s3 sync`, which stored a site ten files at a time behind
// a Python start-up, and the rollback's download and re-upload of every byte.
//
//	static-publish upload -endpoint E -bucket B -prefix P -site DIR [-staged FIFO] [-variants DIR [-variants-running F]] [-termination-log F]
//	static-publish copy   -endpoint E -bucket B -prefix P -source S [-termination-log F]
//	static-publish fetch-left -endpoint E -bucket B -prefix P -site DIR
//	static-publish store-late -endpoint E -bucket B -prefix P -variants DIR [-termination-log F]
//
// upload stores the staged site under the revision prefix P as the sync did:
// every regular file, symlinks skipped, and every other key under P removed.
// Unlike the sync it stores no Content-Type (put). A file whose key the store
// cannot name (identity.StaticKeyFault: not UTF-8, holding a line feed, past
// 1,024 bytes) is left out, which no visitor could reach anyway, and so is a
// FIFO, socket or device and a file or directory it cannot read, which the
// sync skipped with exit status 2 (w8-routine/489). A successful upload lists
// each on -termination-log (identity.UnpublishedReport), for the deploy's log
// to name (w8-routine/m988). With -variants it first
// removes the revision's manifest (identity.StaticManifestKey), so one an
// earlier attempt stored never describes other files, and after the site it
// stores the variants step's output under P's variant prefix, the manifest
// last; a failure there leaves the site published, served identity.
// With -variants-running the variants step runs beside the upload (w37/045):
// the upload stores the site meanwhile, and the variants once no process
// holds F locked (awaitStep). With -staged the staging step runs beside it
// too (w37/m1147): the upload makes the FIFO and waits on it before any
// store request (stagesignal.Await), and when the site was not staged it
// stores and removes nothing and exits stagesignal.NotStagedExit.
//
// copy restores the retained publication S as the revision P, in the store:
// each object is copied server-side, and its variants and manifest after it,
// best effort. An empty or unreadable S fails in a fixed sentence on
// -termination-log, as the fetch it replaces did. A copy that leaves images
// without their forms says how many there (identity.ImagesLeftReport).
//
// fetch-left and store-late are the first and the last step of a pass over
// the images a publish left (late.go, w8-routine/m1003). A store-late that leaves
// some to another pass says how many on -termination-log, as the copy does.
//
// With -new-key-wait a run that starts with a key the store does not know yet
// asks again for that long: a workspace's own key may have been made seconds
// before its first publish (docs/ADR029-static-sites.md § Workspace publishing
// keys).
//
// Credentials come from AWS_ACCESS_KEY_ID, AWS_SECRET_ACCESS_KEY and
// AWS_SESSION_TOKEN, and the region from AWS_DEFAULT_REGION, all from the
// publish Secret. A file of partSize or more goes in parts of partSize, the sync's
// own sizes, so a file's store ETag (which the static server derives a large
// file's validator from) is the one the sync gave it, and a copy keeps it.
package staticpublish

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"maps"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aws/aws-sdk-go-v2/aws"
	awshttp "github.com/aws/aws-sdk-go-v2/aws/transport/http"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
	"github.com/aws/smithy-go"
)

const (
	// workers is how many store requests a run keeps in flight. The sync's
	// default was 10, with a Python process's overhead on each.
	workers = 32
	// partSize is the sync's multipart threshold and part size (8 MiB).
	partSize = 8 << 20
)

// Main runs the step on the process's arguments and environment and returns
// its exit status.
func Main() int {
	return run(context.Background(), os.Args[1:], os.Getenv, os.Stderr)
}

// config is one run's arguments.
type config struct {
	endpoint, bucket, prefix string
	site, variants           string // upload, fetch-left and store-late
	staged, variantsRunning  string // upload
	source                   string // copy
	terminationLog           string
	newKeyWait               time.Duration
}

// run carries out one mode and returns the process's exit status: 0, 1 for a
// store or site failure, 3 for an empty retained publication, and
// stagesignal.NotStagedExit (4) for a site the staging step did not stage.
func run(ctx context.Context, args []string, getenv func(string) string, stderr io.Writer) int {
	modes := map[string]struct {
		do func(context.Context, *store, config, io.Writer) int
		// complete reports whether c holds what the mode needs beside the store
		// and the prefix.
		complete func(c config) bool
	}{
		"upload":     {upload, func(c config) bool { return c.site != "" }},
		"copy":       {restore, func(c config) bool { return strings.HasSuffix(c.source, "/") }},
		"fetch-left": {fetchLeft, func(c config) bool { return c.site != "" }},
		"store-late": {storeLate, func(c config) bool { return c.variants != "" }},
	}
	name := ""
	if len(args) > 0 {
		name = args[0]
	}
	mode, known := modes[name]
	if !known {
		_, _ = fmt.Fprintln(stderr, "usage: static-publish upload|copy|fetch-left|store-late -endpoint E -bucket B -prefix P ...")
		return 1
	}
	flags := flag.NewFlagSet("static-publish "+name, flag.ContinueOnError)
	flags.SetOutput(stderr)
	var c config
	flags.StringVar(&c.endpoint, "endpoint", "", "the store's endpoint URL")
	flags.StringVar(&c.bucket, "bucket", "", "the static-site bucket")
	flags.StringVar(&c.prefix, "prefix", "", "the revision's key prefix, ending in /")
	flags.StringVar(&c.site, "site", "", "upload: the staged site; fetch-left: where the images are written")
	flags.StringVar(&c.staged, "staged", "", "upload: the FIFO to make and wait on for the staging step beside the upload")
	flags.StringVar(&c.variants, "variants", "", "upload: the variants step's output; store-late: the forms")
	flags.StringVar(&c.variantsRunning, "variants-running", "", "upload: the file the variants step holds locked while it runs")
	flags.StringVar(&c.source, "source", "", "copy: the retained publication's prefix, ending in /")
	flags.StringVar(&c.terminationLog, "termination-log", "", "copy: where a failure's sentence, or the number of images left, is written; store-late: where that number is; upload: where the files left out are listed")
	flags.DurationVar(&c.newKeyWait, "new-key-wait", 0, "how long after its start the run asks again when the store refuses its key")
	if err := flags.Parse(args[1:]); err != nil {
		return 1
	}
	if c.endpoint == "" || c.bucket == "" || !strings.HasSuffix(c.prefix, "/") || !mode.complete(c) {
		_, _ = fmt.Fprintf(stderr, "static-publish %s: missing or malformed arguments\n", name)
		return 1
	}
	s := newStore(c.endpoint, c.bucket, getenv)
	s.newKeyUntil = time.Now().Add(c.newKeyWait)
	return mode.do(ctx, s, c, stderr)
}

// store is the static-site bucket, with a bound on the requests in flight.
type store struct {
	client *s3.Client
	bucket string
	slots  chan struct{}
	// newKeyUntil is until when a request is made again after the store refused
	// its key (-new-key-wait). Zero is never.
	newKeyUntil time.Time
}

func newStore(endpoint, bucket string, getenv func(string) string) *store {
	region := getenv("AWS_DEFAULT_REGION")
	if region == "" {
		// Signing needs a region even where the store ignores it.
		region = "us-east-1"
	}
	client := s3.NewFromConfig(aws.Config{
		Region: region,
		Credentials: aws.NewCredentialsCache(credentials.NewStaticCredentialsProvider(
			getenv("AWS_ACCESS_KEY_ID"), getenv("AWS_SECRET_ACCESS_KEY"), getenv("AWS_SESSION_TOKEN"))),
		HTTPClient: awshttp.NewBuildableClient().WithTransportOptions(func(t *http.Transport) {
			t.MaxIdleConnsPerHost = workers
		}),
		// A checksum only where S3 requires one, as bex's other writers to
		// S3-compatible stores send: not every such store takes the trailing
		// checksum the SDK would add, and the transfer is TLS.
		RequestChecksumCalculation: aws.RequestChecksumCalculationWhenRequired,
		ResponseChecksumValidation: aws.ResponseChecksumValidationWhenRequired,
	}, func(o *s3.Options) {
		o.BaseEndpoint = aws.String(endpoint)
		// The bucket is a path segment, as for every S3-compatible store bex
		// targets.
		o.UsePathStyle = true
	})
	return &store{client: client, bucket: bucket, slots: make(chan struct{}, workers)}
}

// newKeyRetry is the pause before a request whose key was refused is made again
// (store.newKeyUntil).
var newKeyRetry = 2 * time.Second

// request runs one store request in one of the run's slots. do may run more
// than once (store.newKeyUntil).
func (s *store) request(ctx context.Context, do func() error) error {
	select {
	case s.slots <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	defer func() { <-s.slots }()
	for {
		err := do()
		if !keyRefused(err) || !time.Now().Before(s.newKeyUntil) {
			return err
		}
		select {
		case <-time.After(newKeyRetry):
		case <-ctx.Done():
			return err
		}
	}
}

// keyRefused reports an answer a store gives a key it does not know yet, or
// whose policy it does not.
func keyRefused(err error) bool {
	refusal, ok := errors.AsType[smithy.APIError](err)
	return ok && (refusal.ErrorCode() == "InvalidAccessKeyId" || refusal.ErrorCode() == "AccessDenied")
}

// list returns the size of every object under prefix, by key.
func (s *store) list(ctx context.Context, prefix string) (map[string]int64, error) {
	objects := map[string]int64{}
	err := s.eachPage(ctx, prefix, func(page map[string]int64) error {
		maps.Copy(objects, page)
		return nil
	})
	if err != nil {
		return nil, err
	}
	return objects, nil
}

// eachPage calls do with each page of the objects under prefix, their sizes by
// key.
func (s *store) eachPage(ctx context.Context, prefix string, do func(page map[string]int64) error) error {
	pages := s3.NewListObjectsV2Paginator(s.client, &s3.ListObjectsV2Input{Bucket: aws.String(s.bucket), Prefix: aws.String(prefix)})
	for pages.HasMorePages() {
		var page *s3.ListObjectsV2Output
		err := s.request(ctx, func() (err error) {
			page, err = pages.NextPage(ctx)
			return err
		})
		if err != nil {
			return err
		}
		objects := make(map[string]int64, len(page.Contents))
		for _, o := range page.Contents {
			objects[aws.ToString(o.Key)] = aws.ToInt64(o.Size)
		}
		if err := do(objects); err != nil {
			return err
		}
	}
	return nil
}

// remove deletes key; a key the store does not hold deletes cleanly.
func (s *store) remove(ctx context.Context, key string) error {
	return s.request(ctx, func() error {
		_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
		return err
	})
}

// prune deletes every key of stored that keep does not hold.
func (s *store) prune(ctx context.Context, stored map[string]int64, keep map[string]bool) error {
	var errs []error
	for key := range stored {
		if !keep[key] {
			errs = append(errs, s.remove(ctx, key))
		}
	}
	return errors.Join(errs...)
}
