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
	"log"
	"net/http"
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
	// Lag leaves lines Loki has not yet indexed out of a read, so a line is
	// not skipped by a cursor that has already passed it.
	Lag time.Duration
	// PageLimit and MaxPages bound one read: PageLimit lines a request, at
	// most MaxPages requests a tick. The rest waits for the next tick.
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
	if c.Lag <= 0 {
		c.Lag = 2 * time.Second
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
	tokens  map[string]string // last good token by SecretPath, kept through an OpenBao outage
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
	live := map[string]string{}
	for _, r := range rows {
		spec := Spec{Workspace: r.WorkspaceID, Endpoint: r.Endpoint}
		if r.HasToken {
			spec.Token = f.token(ctx, r.WorkspaceID, r.ResourceID, live)
		}
		p := plan[r.WorkspaceID]
		if p == nil {
			p = &workspacePlan{overrides: map[string]override{}}
			plan[r.WorkspaceID] = p
		}
		switch {
		case r.ResourceID == logstreams.OwnerResource:
			if Deliverable(r.Endpoint) {
				p.def = &spec
				wanted[spec.key()] = spec
			}
		case r.Setting == logstreams.SettingDrop:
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

// token reads a stream's token, keeping the last good one when OpenBao fails.
func (f *Forwarder) token(ctx context.Context, ws, resourceID string, live map[string]string) string {
	path := logstreams.SecretPath(ws, resourceID)
	data, err := f.Tokens.Get(ctx, path)
	if err != nil {
		f.Metrics.sourceError("tokens")
		f.mu.RLock()
		prev := f.tokens[path]
		f.mu.RUnlock()
		live[path] = prev
		return prev
	}
	live[path] = data[logstreams.SecretKey]
	return live[path]
}

// poll reads one workspace's lines from the present on, until cancelled. A
// forwarder that starts or a workspace that begins streaming resumes from now:
// lines written before are not replayed (ADR129 D5).
func (f *Forwarder) poll(ctx context.Context, ws string) {
	defer f.wg.Done()
	cursor := f.now()
	t := time.NewTicker(f.Config.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			cursor = f.tick(ctx, ws, cursor)
		}
	}
}

// tick reads [cursor, now - lag) and returns the new cursor.
func (f *Forwarder) tick(ctx context.Context, ws string, cursor time.Time) time.Time {
	end := f.now().Add(-f.Config.Lag)
	for range f.Config.MaxPages {
		if !end.After(cursor) {
			return cursor
		}
		entries, err := f.Source.Query(ctx, ws, cursor, end, f.Config.PageLimit)
		if err != nil {
			if ctx.Err() == nil {
				f.Metrics.sourceError("loki")
				log.Printf("log-forwarder: read loki for %s: %v", ws, err)
			}
			return cursor
		}
		for _, e := range entries {
			f.route(ws, e)
		}
		if len(entries) < f.Config.PageLimit {
			return end
		}
		cursor = entries[len(entries)-1].Time.Add(time.Nanosecond)
	}
	return cursor
}

// route sends one line to its destination, or nowhere: a resource the
// directory does not know has no setting to apply, a dropped resource sends
// nothing, and a workspace with no default sends only what an override sends.
// A read replica with no override of its own follows its Postgres's.
func (f *Forwarder) route(ws string, e Entry) {
	f.mu.RLock()
	p, dir := f.plan[ws], f.dir
	if p == nil {
		f.mu.RUnlock()
		return
	}
	res, ok := dir.resource(ws, e.Labels)
	if !ok {
		f.mu.RUnlock()
		f.Metrics.unroutedLine()
		return
	}
	spec := p.def
	o, has := p.overrides[res.ID]
	if !has && res.Parent != "" {
		o, has = p.overrides[res.Parent]
	}
	if has {
		if o.drop {
			f.mu.RUnlock()
			return
		}
		spec = &o.spec
	}
	if spec == nil {
		f.mu.RUnlock()
		return
	}
	sender := f.senders[spec.key()]
	f.mu.RUnlock()
	if sender == nil {
		return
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
