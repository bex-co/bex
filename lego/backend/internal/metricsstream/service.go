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

// Package metricsstream is Render's metrics stream (/metrics-stream/{ownerId},
// w6/m1003, docs/ADR129-telemetry-streams.md): a Pro or higher workspace's
// Admin names a provider, an OpenTelemetry URL and a token, and the exporter
// (exporter.go, run by cmd/log-forwarder) pushes the workspace's services'
// metrics there under Render's names. Settings live in the control-plane
// database; the token lives in OpenBao and is never read back.
package metricsstream

import (
	"context"
	"fmt"
	"strings"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/logstreams"
	"github.com/bex-co/bex/lego/backend/internal/store"
)

// Audit verbs, one per operation. Put's allowed row is the stream's create or
// update (core.AuditVerbCreateMetricsStream, AuditVerbUpdateMetricsStream),
// written once the setting lands; metricsstream.Put names only its denial.
const (
	AuditVerbGet    = "metricsstream.Get"
	AuditVerbPut    = "metricsstream.Put"
	AuditVerbDelete = "metricsstream.Delete"
)

// Providers are the pinned OpenAPI's `provider` enum.
const (
	ProviderBetterStack = "BETTER_STACK"
	ProviderGrafana     = "GRAFANA"
	ProviderDatadog     = "DATADOG"
	ProviderNewRelic    = "NEW_RELIC"
	ProviderHoneycomb   = "HONEYCOMB"
	ProviderSigNoz      = "SIGNOZ"
	ProviderGroundcover = "GROUNDCOVER"
	ProviderLogfire     = "LOGFIRE"
	ProviderCustom      = "CUSTOM"
)

var providers = []string{ProviderBetterStack, ProviderGrafana, ProviderDatadog, ProviderNewRelic,
	ProviderHoneycomb, ProviderSigNoz, ProviderGroundcover, ProviderLogfire, ProviderCustom}

// ValidProvider reports whether p is one of Render's nine.
func ValidProvider(p string) bool {
	for _, v := range providers {
		if v == p {
			return true
		}
	}
	return false
}

// SecretPath is where a workspace's metrics stream token is kept in OpenBao.
func SecretPath(workspaceID string) string { return "metrics-streams/" + workspaceID }

// SecretKey is the key of the token inside that entry; secretProviderKey and
// secretURLKey are those of the destination it was saved for.
const (
	SecretKey         = "token"
	secretProviderKey = "provider"
	secretURLKey      = "url"
)

// tokenFor reads the token out of the OpenBao entry of a stream that sends to
// provider at url, as logstreams.TokenFor does for a log stream's endpoint.
func tokenFor(entry map[string]string, provider, url string) (token string, ok bool) {
	if savedURL, named := entry[secretURLKey]; named && (savedURL != url || entry[secretProviderKey] != provider) {
		return "", false
	}
	return entry[SecretKey], true
}

// Store is the Service's seam to the control-plane store; nil means off (503).
type Store interface {
	PutMetricsStreamSetting(ctx context.Context, in store.MetricsStreamSetting) (store.MetricsStreamSetting, error)
	GetMetricsStreamSetting(ctx context.Context, workspaceID string) (store.MetricsStreamSetting, bool, error)
	DeleteMetricsStreamSetting(ctx context.Context, workspaceID string) (bool, error)
}

// Service manages a workspace's metrics stream: one implementation behind
// REST and GraphQL.
type Service struct {
	*core.Base
	Store  Store
	Secret core.SecretKV
	// Resolve answers a URL host's addresses; nil uses the system resolver.
	Resolve logstreams.Resolver
}

// View is Render's metrics stream answer. The token is never part of it.
type View struct {
	OwnerID  string
	Provider string
	URL      string
	// HasToken says a token is stored, for GraphQL only: the dashboard's edit
	// dialog reads it, and Render's REST schema has no such field.
	HasToken bool
}

// Input is PUT /metrics-stream/{ownerId}'s body. A nil field is absent.
type Input struct {
	Provider *string
	URL      *string
	Token    *string
}

func (s *Service) configured() bool { return s.Store != nil && s.Secret != nil }

func unavailable() error {
	return core.Unavailable("metrics streams are not configured on this platform")
}

func errDatadogNeedsToken() error {
	return fmt.Errorf("%w: token (a Datadog organization API key) is required for DATADOG", core.ErrBadRequest)
}

// CheckURL validates a stream URL: https only, with a public host (the
// exporter's dialer checks again at every dial).
func CheckURL(ctx context.Context, raw string, resolve logstreams.Resolver) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(raw), "https://") {
		return "", fmt.Errorf("%w: url must be an https:// URL", core.ErrBadRequest)
	}
	return logstreams.CheckEndpoint(ctx, raw, resolve)
}

// CheckURLForm is CheckURL's pure half: the https scheme and the endpoint
// syntax, deciding nothing about the host. Put judges it before the plan
// gate, so a malformed URL answers its 400 on any plan; resolution and the
// public-host refusal stay behind the gate in CheckURL, as logstreams
// keeps its endpoint check's lookup half there.
func CheckURLForm(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(raw), "https://") {
		return "", fmt.Errorf("%w: url must be an https:// URL", core.ErrBadRequest)
	}
	form, _, err := logstreams.CheckEndpointForm(raw)
	return form, err
}

// authorizePutCreate is createOtelIntegration's head for the adapter's
// surface-required provider: it authorizes before the adapter judges it, so
// an unauthorized caller reads the authz refusal, never a 400 naming which
// field was wrong — the authorize-before-validate contract REST's PUT
// already keeps (Put authorizes before validating). The deferred audit keeps
// an allowed head silent (Put records the one create or update row once the
// setting lands) while a denial is written at once under the verb Put's
// denial carries, so every path audits as Put does. The checks run in Put's
// own order.
func (s *Service) authorizePutCreate(ctx context.Context, ownerID string) (context.Context, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return ctx, err
	}
	ctx = core.WithWorkspace(ctx, ownerID)
	if _, err := s.AuthorizeWorkspaceAs(core.WithDeferredAllowedWriteAudit(ctx), AuditVerbPut, core.RelCanManage, ownerID); err != nil {
		return ctx, err
	}
	return ctx, nil
}

// Get returns the workspace's stream, or not found when none is set.
func (s *Service) Get(ctx context.Context, ownerID string) (View, error) {
	ws, err := s.AuthorizeWorkspaceAs(ctx, AuditVerbGet, core.RelCanView, ownerID)
	if err != nil {
		return View{}, err
	}
	if s.Store == nil {
		return View{}, unavailable()
	}
	row, ok, err := s.Store.GetMetricsStreamSetting(ctx, ws)
	if err != nil {
		return View{}, err
	}
	if !ok {
		return View{}, core.NotFound("metrics stream")
	}
	return View{OwnerID: ws, Provider: row.Provider, URL: row.URL, HasToken: row.HasToken}, nil
}

// Put creates or updates the workspace's stream. Admin only, Pro and higher
// (checked after authorization and the pure request validation below). An
// omitted url or provider keeps the stored one; an omitted token keeps the
// stored token unless the provider or url changed, which drops it: a token
// meant for one provider is never sent to another. Datadog needs a token.
//
// It takes the export class first (ADR012 §7): a stream outlives the
// caller's own access.
//
// A write that lands records Render's CreateOtelIntegrationEvent when the
// workspace had no stream and UpdateOtelIntegrationEvent when it had one; a
// refused write records only its denial.
func (s *Service) Put(ctx context.Context, ownerID string, in Input) (View, error) {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return View{}, err
	}
	ws, err := s.AuthorizeWorkspaceAs(core.WithDeferredAllowedWriteAudit(ctx), AuditVerbPut, core.RelCanManage, ownerID)
	if err != nil {
		return View{}, err
	}
	if !s.configured() {
		return View{}, unavailable()
	}
	cur, had, err := s.Store.GetMetricsStreamSetting(ctx, ws)
	if err != nil {
		return View{}, err
	}
	provider, rawURL := cur.Provider, cur.URL
	if in.Provider != nil {
		provider = *in.Provider
	}
	if in.URL != nil {
		rawURL = *in.URL
	}
	// Validation first (authorization already ran above): the merged
	// provider, the url's presence and form, and Datadog's token are pure
	// functions of the fetched setting and the input, so they refuse on
	// their own merits before the plan gate a valid write meets below, as
	// logstreams' presence checks do. CheckURL's trimmed form is what the
	// keep comparison judged before, so trimming here keeps it identical.
	// The URL resolution/public-host check stays behind the gate: it is a
	// lookup, as logstreams' endpoint check keeps its lookup half there.
	if !ValidProvider(provider) {
		return View{}, fmt.Errorf("%w: provider must be one of %s", core.ErrBadRequest, strings.Join(providers, ", "))
	}
	if strings.TrimSpace(rawURL) == "" {
		return View{}, fmt.Errorf("%w: url is required", core.ErrBadRequest)
	}
	url := strings.TrimSpace(rawURL)
	keep := had && cur.HasToken && provider == cur.Provider && url == cur.URL
	supplied := in.Token != nil && *in.Token != ""
	if provider == ProviderDatadog && !supplied && !keep {
		return View{}, errDatadogNeedsToken()
	}
	if _, err := CheckURLForm(rawURL); err != nil {
		return View{}, err
	}
	if err := s.RequirePlanFeature(ctx, ws, core.FeatureMetricsStream); err != nil {
		return View{}, err
	}
	url, err = CheckURL(ctx, rawURL, s.Resolve)
	if err != nil {
		return View{}, err
	}
	ctx, cancel := logstreams.SaveContext(ctx)
	defer cancel()
	path := SecretPath(ws)
	keep = keep && !supplied && s.tokenIsFor(ctx, path, provider, url)
	hasToken := supplied || keep
	switch {
	case supplied:
		entry := map[string]string{SecretKey: *in.Token, secretProviderKey: provider, secretURLKey: url}
		if err := s.Secret.Put(ctx, path, entry); err != nil {
			return View{}, fmt.Errorf("store metrics stream token: %w", err)
		}
	case keep:
	case provider == ProviderDatadog:
		return View{}, errDatadogNeedsToken()
	default:
		if err := s.Secret.Delete(ctx, path); err != nil {
			return View{}, fmt.Errorf("remove metrics stream token: %w", err)
		}
	}
	row, err := s.Store.PutMetricsStreamSetting(ctx, store.MetricsStreamSetting{WorkspaceID: ws, Provider: provider, URL: url, HasToken: hasToken})
	if err != nil {
		return View{}, err
	}
	verb := core.AuditVerbCreateMetricsStream
	if had {
		verb = core.AuditVerbUpdateMetricsStream
	}
	s.RecordAllowedWrite(ctx, verb, core.RelCanManage, ws, "", "")
	return View{OwnerID: ws, Provider: row.Provider, URL: row.URL, HasToken: row.HasToken}, nil
}

// tokenIsFor reports whether the token stored at path was saved for provider
// at url. One that cannot be read is taken to be: a save that changes no
// destination does not need OpenBao, and the exporter checks the entry itself.
func (s *Service) tokenIsFor(ctx context.Context, path, provider, url string) bool {
	entry, err := s.Secret.Get(ctx, path)
	if err != nil {
		return true
	}
	token, ok := tokenFor(entry, provider, url)
	return ok && token != ""
}

// Delete removes the workspace's stream and its token, which stops the export.
// Admin only, on the export class, as setting it is. A delete that removed a
// stream records Render's DeleteOtelIntegrationEvent; one that found none
// records nothing.
func (s *Service) Delete(ctx context.Context, ownerID string) error {
	if err := s.AuthorizeExportClass(ctx); err != nil {
		return err
	}
	ws, err := s.AuthorizeWorkspaceAs(core.WithDeferredAllowedWriteAudit(ctx), AuditVerbDelete, core.RelCanManage, ownerID)
	if err != nil {
		return err
	}
	if !s.configured() {
		return unavailable()
	}
	if err := s.Secret.Delete(ctx, SecretPath(ws)); err != nil {
		return fmt.Errorf("remove metrics stream token: %w", err)
	}
	existed, err := s.Store.DeleteMetricsStreamSetting(ctx, ws)
	if err != nil {
		return err
	}
	if !existed {
		return core.NotFound("metrics stream")
	}
	s.RecordAllowedWrite(ctx, AuditVerbDelete, core.RelCanManage, ws, "", "")
	return nil
}

// WorkspacePurger removes a workspace's token from OpenBao before its row is
// deleted; the database cascade removes the setting.
type WorkspacePurger struct{ *Service }

// PurgeWorkspace is idempotent: deleting an absent path succeeds.
func (p *WorkspacePurger) PurgeWorkspace(ctx context.Context, tenantID string) error {
	if p == nil || p.Service == nil || !p.configured() {
		return nil
	}
	if err := p.Secret.Delete(ctx, SecretPath(tenantID)); err != nil {
		return fmt.Errorf("delete metrics stream token: %w", err)
	}
	return nil
}
