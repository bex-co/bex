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

package s3gw

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/objectstorage"
)

// revocableRelations is the rig's OpenFGA seen from a replica that still
// caches positives: CheckFresh asks the source of truth (the embedded
// relations, whose held set a test revokes), Check answers from cached, and
// down makes the source of truth unreachable while the cache still answers.
// It records which path each decision took.
type revocableRelations struct {
	*relations
	cached map[string]bool
	down   bool

	mu          sync.Mutex
	cachedAsked []string
	freshAsked  []string
}

func newRevocable(truth *relations) *revocableRelations {
	return &revocableRelations{relations: truth, cached: map[string]bool{
		core.RelCanView: true, core.RelCanViewSensitive: true, core.RelCanCreate: true,
	}}
}

func (c *revocableRelations) Check(_ context.Context, subject, relation, object string) (bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cachedAsked = append(c.cachedAsked, relation)
	return subject == "user:"+c.subject && object == core.WorkspaceObject(c.workspace) && c.cached[relation], nil
}

func (c *revocableRelations) CheckFresh(ctx context.Context, subject, relation, object string) (bool, error) {
	c.mu.Lock()
	c.freshAsked = append(c.freshAsked, relation)
	down := c.down
	c.mu.Unlock()
	if down {
		return false, errors.New("openfga: connection refused")
	}
	return c.relations.Check(ctx, subject, relation, object)
}

// asked returns and forgets the decisions made so far.
func (c *revocableRelations) asked() (cached, fresh []string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	cached, fresh = c.cachedAsked, c.freshAsked
	c.cachedAsked, c.freshAsked = nil, nil
	return cached, fresh
}

// An object GET hands out customer bytes, so it is decided by exactly one
// uncached OpenFGA check (w22/m1213, ADR112 D6): a creator demoted a moment
// ago is refused on the next GET whatever another replica cached, and the
// handler never runs. A HEAD, which sends no bytes, stays one cached check.
func TestAnObjectGetMakesOneUncachedCheck(t *testing.T) {
	g := newRig(t)
	k := g.newKey(objectstorage.KeyPermissionRead, 0)
	chk := newRevocable(g.authz)
	g.gw.cfg.Base.Authz = chk
	reached := 0
	spyOn(t, "GetObject", func(*request) *Error { reached++; return nil })

	if rec, doc := g.do(g.signed(k, "GET", "/b/k", nil)); rec.Code != http.StatusOK || reached != 1 {
		t.Fatalf("GET = %d %q (handler ran %d times), want 200", rec.Code, doc.Code, reached)
	}
	if cached, fresh := chk.asked(); len(cached) != 0 || len(fresh) != 1 || fresh[0] != core.RelCanViewSensitive {
		t.Fatalf("a GET asked cached %v and fresh %v, want one fresh can_view_sensitive", cached, fresh)
	}

	g.authz.held = map[string]bool{core.RelCanView: true} // demoted: the cache still holds can_view_sensitive
	rec, doc := g.do(g.signed(k, "GET", "/b/k", nil))
	if rec.Code != http.StatusForbidden || doc.Code != "AccessDenied" || reached != 1 {
		t.Errorf("GET after the demotion = %d %q (handler ran %d times), want 403 AccessDenied and no second run", rec.Code, doc.Code, reached)
	}
	if cached, fresh := chk.asked(); len(cached) != 0 || len(fresh) != 1 {
		t.Errorf("a refused GET asked cached %v and fresh %v, want one fresh check", cached, fresh)
	}

	spyOn(t, "HeadObject", func(*request) *Error { return nil })
	if rec, _ := g.do(g.signed(k, "HEAD", "/b/k", nil)); rec.Code != http.StatusOK {
		t.Errorf("HEAD = %d, want 200", rec.Code)
	}
	if cached, fresh := chk.asked(); len(cached) != 1 || len(fresh) != 0 {
		t.Errorf("a HEAD asked cached %v and fresh %v, want one cached can_view", cached, fresh)
	}
}

// With OpenFGA unreachable a GET is a 503 an SDK retries, never a 403 and
// never served from a positive the cache still holds: the GET gives up the
// cache's grace, a HEAD keeps it.
func TestAnObjectGetIsA503WhenOpenFGAIsDown(t *testing.T) {
	g := newRig(t)
	k := g.newKey(objectstorage.KeyPermissionRead, 0)
	chk := newRevocable(g.authz)
	chk.down = true
	g.gw.cfg.Base.Authz = chk
	reached := false
	spyOn(t, "GetObject", func(*request) *Error { reached = true; return nil })
	spyOn(t, "HeadObject", func(*request) *Error { return nil })

	rec, doc := g.do(g.signed(k, "GET", "/b/k", nil))
	if rec.Code != http.StatusServiceUnavailable || doc.Code != "ServiceUnavailable" || reached {
		t.Errorf("GET with OpenFGA down = %d %q (handler ran: %v), want 503 ServiceUnavailable", rec.Code, doc.Code, reached)
	}
	if rec, _ := g.do(g.signed(k, "HEAD", "/b/k", nil)); rec.Code != http.StatusOK {
		t.Errorf("HEAD with OpenFGA down and a cached positive = %d, want 200", rec.Code)
	}
}

// w34-routine/214's S3 half: a GET, and the source read of a CopyObject and
// of an UploadPartCopy, refuse a creator whose can_view_sensitive is gone even
// while a replica's cache still allows it, before any Wasabi request.
func TestAStaleAllowReadsAndCopiesNoObject(t *testing.T) {
	p := newPGRig(t)
	k := p.newKey(objectstorage.KeyPermissionReadWrite, 0)
	p.bucket("src", objectstorage.Oregon)
	dst := p.bucket("dst", objectstorage.Oregon)
	if rec, doc := p.put(k, "/src/o.bin", 1000); rec.Code != http.StatusOK {
		t.Fatalf("put = %d %q", rec.Code, doc.Code)
	}
	upload := p.createUpload(k, "dst", "parts.bin")
	chk := newRevocable(p.authz)
	p.gw.cfg.Base.Authz = chk
	// The source of truth now grants the destination's write and no read of
	// the source; the cache still holds all three.
	p.authz.held = map[string]bool{core.RelCanView: true, core.RelCanCreate: true}
	before := len(p.Fakes[objectstorage.Oregon].Requests())

	copyFrom := func(target string) *http.Request {
		return p.signed(k, "PUT", target, nil, func(r *http.Request) {
			r.ContentLength = 0
			r.Header.Set("x-amz-copy-source", "/src/o.bin")
		})
	}
	for name, r := range map[string]*http.Request{
		"GetObject":      p.signed(k, "GET", "/src/o.bin", nil),
		"CopyObject":     copyFrom("/dst/copy.bin"),
		"UploadPartCopy": copyFrom("/dst/parts.bin?partNumber=1&uploadId=" + upload),
	} {
		if rec, doc := p.do(r); rec.Code != http.StatusForbidden || doc.Code != "AccessDenied" {
			t.Errorf("%s on a stale allow = %d %q, want 403 AccessDenied", name, rec.Code, doc.Code)
		}
	}
	if got := p.Fakes[objectstorage.Oregon].Requests()[before:]; len(got) != 0 {
		t.Errorf("refused reads sent %d requests to Wasabi: %+v", len(got), got)
	}
	if _, ok := p.stored(objectstorage.Oregon, dst, "copy.bin"); ok {
		t.Error("a refused copy stored an object")
	}
}
