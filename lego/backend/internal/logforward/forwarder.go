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

package logforward

import (
	"context"
	"hash/maphash"
	"log"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Settings reads every workspace's log stream settings.
type Settings interface {
	ListAllLogStreamSettings(ctx context.Context) ([]store.LogStreamSetting, error)
}

// Tokens reads a stream's token from OpenBao (logstreams.SecretPath).
type Tokens interface {
	Get(ctx context.Context, path string) (map[string]string, error)
}

// Config tunes the forwarder.
type Config struct {
	// Interval is how often each streaming workspace's Loki is read.
	Interval time.Duration
	// SyncEvery is how often settings, tokens and resources are re-read
	// (ADR129 D6).
	SyncEvery time.Duration
	// Lags are how far behind the present each read of the same lines stays,
	// shortest first. A line reaches Loki some time after it was written: about
	// a second as a rule, 10 s for the end of a 6,000-line burst on production
	// (w6/m1002), longer while a node's log shipper restarts. A later read
	// sends what an earlier one came too soon for, and no line twice
	// (ADR129 D5a).
	Lags []time.Duration
	// PageLimit and MaxPages bound one read: PageLimit lines a request, at
	// most MaxPages requests a read each tick. The rest waits for the next tick.
	PageLimit, MaxPages int
	Sender              Options
}

func (c Config) withDefaults() Config {
	if c.Interval <= 0 {
		c.Interval = 5 * time.Second
	}
	if c.SyncEvery <= 0 {
		c.SyncEvery = 30 * time.Second
	}
	if len(c.Lags) == 0 {
		c.Lags = []time.Duration{2 * time.Second, 15 * time.Second, 2 * time.Minute}
	}
	if c.PageLimit <= 0 {
		c.PageLimit = 5000
	}
	if c.MaxPages <= 0 {
		c.MaxPages = 20
	}
	return c
}

// Forwarder sends each streaming workspace's lines to its destinations.
type Forwarder struct {
	Settings  Settings
	Tokens    Tokens
	Resources Lister
	// Deploys names the deploy and build a Datadog line's instance runs; nil
	// leaves those tags out.
	Deploys Deploys
	Source  Source
	Dial    Dialer
	// HTTP posts to Datadog and Loggly intakes; nil is NewHTTPClient.
	HTTP    *http.Client
	Metrics *Metrics
	Config  Config
	// Now is the clock; nil is time.Now.
	Now func() time.Time

	deploys deployCache

	mu      sync.RWMutex
	plan    map[string]*workspacePlan
	dir     Directory
	senders map[string]*Sender
	pollers map[string]context.CancelFunc
	tokens  map[string]lastToken // by SecretPath, kept through an OpenBao outage
	wg      sync.WaitGroup
	once    sync.Once
}

// workspacePlan is one workspace's routing: its default destination, if any,
// and each overriding resource's.
type workspacePlan struct {
	def       *Spec
	overrides map[string]override
}

type override struct {
	drop bool
	spec Spec
}

// lastToken is the last token read for a stream, and the endpoint of the row
// it was read for: it goes to no other.
type lastToken struct{ endpoint, token string }

func (f *Forwarder) now() time.Time {
	if f.Now != nil {
		return f.Now()
	}
	return time.Now()
}

// defaults fills the zero values of Config, once, before any reader runs.
func (f *Forwarder) defaults() {
	f.once.Do(func() {
		f.Config = f.Config.withDefaults()
		f.Config.Sender.HTTP = f.HTTP
	})
}

// Run syncs and polls until ctx ends.
func (f *Forwarder) Run(ctx context.Context) {
	f.defaults()
	f.Sync(ctx)
	t := time.NewTicker(f.Config.SyncEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			f.Stop()
			return
		case <-t.C:
			f.Sync(ctx)
		}
	}
}

// Stop ends the pollers and closes the senders.
func (f *Forwarder) Stop() {
	f.mu.Lock()
	for _, cancel := range f.pollers {
		cancel()
	}
	f.pollers = nil
	senders := f.senders
	f.senders = nil
	f.mu.Unlock()
	f.wg.Wait()
	for _, s := range senders {
		s.Close()
	}
}

// Sync re-reads the settings, tokens and resources, and starts, keeps or stops
// each workspace's reader and each destination's sender to match. A source
// that fails keeps what the forwarder last knew of it.
func (f *Forwarder) Sync(ctx context.Context) {
	f.defaults()
	rows, err := f.Settings.ListAllLogStreamSettings(ctx)
	if err != nil {
		f.Metrics.sourceError("settings")
		log.Printf("log-forwarder: read settings: %v", err)
		return
	}
	dir, err := f.Resources.Resources(ctx)
	if err != nil {
		f.Metrics.sourceError("resources")
		log.Printf("log-forwarder: list resources: %v", err)
		f.mu.RLock()
		dir = f.dir
		f.mu.RUnlock()
	}
	plan := map[string]*workspacePlan{}
	wanted := map[string]Spec{}
	live := map[string]lastToken{}
	for _, r := range rows {
		spec, held := Spec{Workspace: r.WorkspaceID, Endpoint: r.Endpoint}, false
		if r.HasToken {
			spec.Token, held = f.token(ctx, r, live)
		}
		p := plan[r.WorkspaceID]
		if p == nil {
			p = &workspacePlan{overrides: map[string]override{}}
			plan[r.WorkspaceID] = p
		}
		switch {
		case r.ResourceID == logstreams.OwnerResource:
			if Deliverable(r.Endpoint) && !held {
				p.def = &spec
				wanted[spec.key()] = spec
			}
		case r.Setting == logstreams.SettingDrop || held:
			// A held override stays in the plan: without one its lines would
			// follow the default.
			p.overrides[r.ResourceID] = override{drop: true}
		case Deliverable(r.Endpoint):
			p.overrides[r.ResourceID] = override{spec: spec}
			wanted[spec.key()] = spec
		}
	}

	f.mu.Lock()
	if f.senders == nil {
		f.senders = map[string]*Sender{}
		f.pollers = map[string]context.CancelFunc{}
	}
	f.tokens = live
	var stale []*Sender
	for key, spec := range wanted {
		if f.senders[key] == nil {
			f.senders[key] = NewSender(spec, f.Dial, f.Config.Sender, f.Metrics)
		}
	}
	for key, s := range f.senders {
		if _, ok := wanted[key]; !ok {
			stale = append(stale, s)
			delete(f.senders, key)
		}
	}
	f.plan, f.dir = plan, dir
	for ws, p := range plan {
		if _, running := f.pollers[ws]; !running && p.streams() {
			pctx, cancel := context.WithCancel(ctx)
			f.pollers[ws] = cancel
			f.wg.Add(1)
			go f.poll(pctx, ws)
		}
	}
	for ws, cancel := range f.pollers {
		if p := plan[ws]; p == nil || !p.streams() {
			cancel()
			delete(f.pollers, ws)
		}
	}
	f.mu.Unlock()
	for _, s := range stale {
		s.Close()
	}
}

func (p *workspacePlan) streams() bool {
	if p.def != nil {
		return true
	}
	for _, o := range p.overrides {
		if !o.drop {
			return true
		}
	}
	return false
}

// token reads a stream's token. While OpenBao fails, or holds a token saved
// for another endpoint, that is the last one read for this row's endpoint;
// with none, held says to send the stream nothing until its own can be read.
// A forwarder that has read no token since it started, because OpenBao is
// down, sends the lines without one.
func (f *Forwarder) token(ctx context.Context, r store.LogStreamSetting, live map[string]lastToken) (token string, held bool) {
	path := logstreams.SecretPath(r.WorkspaceID, r.ResourceID)
	entry, err := f.Tokens.Get(ctx, path)
	if err == nil {
		if token, ok := logstreams.TokenFor(entry, r.Endpoint); ok {
			live[path] = lastToken{r.Endpoint, token}
			return token, false
		}
	}
	f.Metrics.sourceError("tokens")
	f.mu.RLock()
	last, read := f.tokens[path]
	f.mu.RUnlock()
	if err != nil && !read {
		return "", false
	}
	// Kept when held too, so the stream stays held if OpenBao fails next.
	live[path] = last
	if last.endpoint != r.Endpoint {
		log.Printf("log-forwarder: %s: no token for the stream's endpoint, sending it nothing", path)
		return "", true
	}
	return last.token, false
}

// reader is how far one workspace's lines have been read: a cursor for each of
// Config.Lags, and the lines already settled since the last of them.
type reader struct {
	cursors []time.Time
	settled map[entryKey]struct{}
}

// readFrom is a reader that has read nothing from start on.
func (f *Forwarder) readFrom(start time.Time) *reader {
	return &reader{cursors: slices.Repeat([]time.Time{start}, len(f.Config.Lags)), settled: map[entryKey]struct{}{}}
}

// entryKey tells one line from another as Loki does, which keeps a line once
// for each time and stream.
type entryKey struct {
	at  int64
	sum uint64
}

var entrySeed = maphash.MakeSeed()

func (e Entry) key() entryKey {
	return entryKey{at: e.Time.UnixNano(), sum: maphash.Comparable(entrySeed, [3]string{e.Labels["pod"], e.Labels["container"], e.Line})}
}

// poll reads one workspace's lines from the present on, until cancelled. A
// forwarder that starts or a workspace that begins streaming resumes from now:
// lines written before are not replayed (ADR129 D5).
func (f *Forwarder) poll(ctx context.Context, ws string) {
	defer f.wg.Done()
	r := f.readFrom(f.now())
	t := time.NewTicker(f.Config.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			f.tick(ctx, ws, r)
		}
	}
}

// tick moves each of r's reads up to its lag behind the present.
func (f *Forwarder) tick(ctx context.Context, ws string, r *reader) {
	now := f.now()
	for i, lag := range f.Config.Lags {
		if !f.read(ctx, ws, r, i, now.Add(-lag)) {
			return
		}
	}
	// No read goes back past the furthest behind.
	oldest := slices.MinFunc(r.cursors, time.Time.Compare).UnixNano()
	maps.DeleteFunc(r.settled, func(k entryKey, _ struct{}) bool { return k.at < oldest })
}

// read routes the lines r's i-th read finds before end that no read has settled
// yet, and moves its cursor past them. A line of a resource the directory does
// not know is left for the next read, by when a new service is listed. It
// reports whether Loki answered.
func (f *Forwarder) read(ctx context.Context, ws string, r *reader, i int, end time.Time) bool {
	last := i == len(r.cursors)-1
	for range f.Config.MaxPages {
		if !end.After(r.cursors[i]) {
			return true
		}
		entries, err := f.Source.Query(ctx, ws, r.cursors[i], end, f.Config.PageLimit)
		if err != nil {
			if ctx.Err() == nil {
				f.Metrics.sourceError("loki")
				log.Printf("log-forwarder: read loki for %s: %v", ws, err)
			}
			return false
		}
		for _, e := range entries {
			k := e.key()
			if _, done := r.settled[k]; done {
				continue
			}
			if f.route(ws, e) {
				r.settled[k] = struct{}{}
			} else if last {
				f.Metrics.unroutedLine()
			}
		}
		if len(entries) < f.Config.PageLimit {
			r.cursors[i] = end
			return true
		}
		r.cursors[i] = entries[len(entries)-1].Time.Add(time.Nanosecond)
	}
	return true
}

// route sends one line to its destination, or nowhere: a resource the
// directory does not know has no setting to apply, a dropped resource sends
// nothing, and a workspace with no default sends only what an override sends.
// A read replica with no override of its own follows its Postgres's. It
// reports whether the directory knew the resource.
func (f *Forwarder) route(ws string, e Entry) bool {
	f.mu.RLock()
	p, dir := f.plan[ws], f.dir
	if p == nil {
		f.mu.RUnlock()
		return true
	}
	res, ok := dir.resource(ws, e.Labels)
	if !ok {
		f.mu.RUnlock()
		return false
	}
	spec := p.def
	o, has := p.overrides[res.ID]
	if !has && res.Parent != "" {
		o, has = p.overrides[res.Parent]
	}
	if has {
		if o.drop {
			f.mu.RUnlock()
			return true
		}
		spec = &o.spec
	}
	if spec == nil {
		f.mu.RUnlock()
		return true
	}
	sender := f.senders[spec.key()]
	f.mu.RUnlock()
	if sender == nil {
		return true
	}
	line := Line{
		Time: e.Time, Level: e.Labels["level"], Slug: res.Slug, Type: res.Type,
		Instance: instanceOf(e.Labels["pod"]), ResourceID: res.ID, Message: e.Line,
	}
	if providerOf(spec.Endpoint) == datadog {
		refs := f.deploys.refs(f.Deploys, f.now(), res, e.Labels["revision"])
		line.Deploy, line.Build = refs.Deploy, refs.Build
	}
	sender.Enqueue(Encode(*spec, line))
	return true
}

// instanceOf is a pod's instance: its name after the last dash, or "0".
func instanceOf(pod string) string {
	if i := strings.LastIndexByte(pod, '-'); i >= 0 && i+1 < len(pod) {
		return pod[i+1:]
	}
	if pod != "" {
		return pod
	}
	return "0"
}

// Health reports the number of destinations, how many of them failed their
// last dial or write, and the age of the oldest line waiting for any of them.
func (f *Forwarder) Health() (destinations, failing int, oldest time.Duration) {
	f.mu.RLock()
	defer f.mu.RUnlock()
	for _, s := range f.senders {
		if age := s.OldestAge(); age > oldest {
			oldest = age
		}
		if s.Failing() {
			failing++
		}
	}
	return len(f.senders), failing, oldest
}
