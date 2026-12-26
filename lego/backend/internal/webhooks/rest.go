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

package webhooks

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rest.go is the REST fragment. It serves Render's public route family
// (POST/GET /v1/webhooks, GET/PATCH/DELETE /v1/webhooks/{id},
// GET /v1/webhooks/{id}/events — per the live spec re-fetched w3/m27).
// /v1/webhooks/git (the inbound push
// webhook) is a sibling route registered by the webhooks-git package and is
// unaffected by any pattern below.

// endpointWire is the wire shape every surface renders. Secret is the signing
// secret for a caller who may manage webhooks, on create, list, get and patch
// as on Render (w3/m282). Anyone else reads "": Render's schema requires the
// string, and Render's Python SDK cannot read a webhook without it (w22/094).
type endpointWire struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	URL         string   `json:"url"`
	EventFilter []string `json:"eventFilter"`
	Enabled     bool     `json:"enabled"`
	Secret      string   `json:"secret"`
}

func toWire(v EndpointView) endpointWire {
	eventFilter := v.EventTypes
	if eventFilter == nil {
		eventFilter = []string{}
	}
	return endpointWire{
		ID: v.ID, Name: v.Name, URL: v.URL,
		EventFilter: eventFilter,
		Enabled:     v.Enabled, Secret: v.Secret,
	}
}

type endpointWithCursor struct {
	Webhook endpointWire `json:"webhook"`
	Cursor  string       `json:"cursor"`
}

func toWirePage(views []EndpointView) []endpointWithCursor {
	out := make([]endpointWithCursor, 0, len(views))
	for _, v := range views {
		out = append(out, endpointWithCursor{Webhook: toWire(v), Cursor: v.Cursor})
	}
	return out
}

func toWireList(views []EndpointView) []endpointWire {
	out := make([]endpointWire, 0, len(views))
	for _, v := range views {
		out = append(out, toWire(v))
	}
	return out
}

// webhookEventWire is Render's public delivery-history item. Rich bex retry
// state remains on GraphQL/MCP; REST uses Render's exact supported fields,
// plus serviceName — the one labeled bex extension here, added so a REST
// consumer reads the same recorded subject name GraphQL reports (w2/m96/t004)
// without re-parsing the delivered payload itself. Always present, "" when the
// stored payload recorded no name.
type webhookEventWire struct {
	ID           string `json:"id"`
	EventID      string `json:"eventId"`
	EventType    string `json:"eventType"`
	ServiceName  string `json:"serviceName"`
	SentAt       string `json:"sentAt"`
	StatusCode   int    `json:"statusCode,omitempty"`
	ResponseBody string `json:"responseBody,omitempty"`
	Error        string `json:"error,omitempty"`
}

type webhookEventWithCursor struct {
	WebhookEvent webhookEventWire `json:"webhookEvent"`
	Cursor       string           `json:"cursor"`
}

func toWebhookEventWire(v DeliveryView) webhookEventWire {
	w := webhookEventWire{
		ID: v.ID, EventID: v.EventID, EventType: v.EventType,
		ServiceName: v.ServiceName, SentAt: v.SentAt,
		StatusCode: v.StatusCode, ResponseBody: v.ResponseBody,
	}
	// Render's `error` is for failures without an HTTP response. A non-2xx
	// response is represented by statusCode + responseBody alone.
	if v.StatusCode == 0 {
		w.Error = v.TransportError
	}
	return w
}

func toWebhookEventList(views []DeliveryView) []webhookEventWithCursor {
	out := make([]webhookEventWithCursor, 0, len(views))
	for _, v := range views {
		out = append(out, webhookEventWithCursor{WebhookEvent: toWebhookEventWire(v), Cursor: v.Cursor})
	}
	return out
}

// createEndpointRequest is POST /v1/webhooks' canonical Render body.
// EventFilter stays raw: see decodeEventFilter. An omitted filter is refused,
// as Render's schema requires the key.
type createEndpointRequest struct {
	OwnerID     *string         `json:"ownerId"`
	Name        string          `json:"name"`
	URL         string          `json:"url"`
	EventFilter json.RawMessage `json:"eventFilter"`
	Enabled     *bool           `json:"enabled"`
}

// updateEndpointRequest is PATCH /v1/webhooks/{id}'s body — Render's full-body
// PATCH: any combination of name/url/enabled/eventFilter may be supplied;
// omitted fields keep their current values. EventFilter stays raw: see
// decodeEventFilter.
type updateEndpointRequest struct {
	Name        *string         `json:"name"`
	URL         *string         `json:"url"`
	Enabled     *bool           `json:"enabled"`
	EventFilter json.RawMessage `json:"eventFilter"`
}

// decodeEventFilter reads a raw eventFilter: nil when the key was omitted, so
// a caller can tell omission from an explicit null. Render's Terraform provider
// sends null for a render_webhook with no event_filter (or an empty one), on
// create, which Render answers 201 with an all-events webhook (w9/m472 t002),
// and on every update. null decodes to the nil list, which Create and Update
// store as the all-events subscription [] gives: on update that is the
// provider's own meaning, since it stores the response as its state and only
// every event lets dropping event_filter converge on a clean plan (w9/103).
func decodeEventFilter(raw json.RawMessage) (*[]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var eventTypes []string
	if err := json.Unmarshal(raw, &eventTypes); err != nil {
		return nil, fmt.Errorf("%w: eventFilter: must be a list of event types", core.ErrBadRequest)
	}
	return &eventTypes, nil
}

// RegisterREST mounts Render's webhook CRUD + delivery-history route family.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	listHandler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		cursor, limit := core.ZeroEveryRow.PageParams(q)
		// The owners it cannot find are 404 `not found: owners <ids>` (read
		// live 2026-12-25, w6/421), before the list authorizes the others.
		pieces := append(core.ListedValues(q, "ownerId"), core.ListedValues(q, "ownerId[]")...)
		if _, _, err := core.FindOwners(r.Context(), core.OwnersNotFound, pieces, s.authorizeListOwner); err != nil {
			core.WriteErr(w, err)
			return
		}
		ownerIDs, err := s.ListOwnerIDs(r.Context(), core.ListValues(pieces))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		views, err := s.ListPage(r.Context(), ownerIDs, cursor, limit)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toWirePage(views))
	}
	createHandler := func(w http.ResponseWriter, r *http.Request) {
		req, err := core.DecodeBody[createEndpointRequest](r)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		// The endpoint authorizes before the required fields are judged,
		// like the deliveries reads: an unauthorized caller reads the authz
		// refusal, never a 400 naming which field was wrong.
		var ownerID string
		if req.OwnerID != nil {
			ownerID = *req.OwnerID
		}
		ctx, err := s.authorizeWebhookCreate(r.Context(), ownerID)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		if req.Enabled == nil {
			core.WriteErr(w, core.NewBadRequestError("WEBHOOK_ENABLED_REQUIRED", "enabled is required", map[string]any{"field": "enabled"}))
			return
		}
		if req.OwnerID == nil || *req.OwnerID == "" {
			core.WriteErr(w, core.NewBadRequestError("WEBHOOK_OWNER_REQUIRED", "ownerId is required", map[string]any{"field": "ownerId"}))
			return
		}
		eventTypes, err := decodeEventFilter(req.EventFilter)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		if eventTypes == nil {
			core.WriteErr(w, core.NewBadRequestError("WEBHOOK_EVENT_FILTER_REQUIRED", "eventFilter is required", map[string]any{"field": "eventFilter"}))
			return
		}
		v, err := s.Create(ctx, CreateRequest{
			OwnerID:    *req.OwnerID,
			Name:       req.Name,
			URL:        req.URL,
			EventTypes: *eventTypes,
			Enabled:    *req.Enabled,
		})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusCreated, toWire(v))
	}
	getHandler := func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Get(r.Context(), r.URL.Query().Get("ownerId"), r.PathValue("id"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toWire(v))
	}
	deleteHandler := func(w http.ResponseWriter, r *http.Request) {
		if err := s.Delete(r.Context(), r.URL.Query().Get("ownerId"), r.PathValue("id")); err != nil {
			core.WriteErr(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}
	deliveriesHandler := func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		// The endpoint scopes (and authorizes) before the window is
		// judged, like the deploy and jobs lists: an unauthorized caller
		// reads the authz refusal, never a 400 naming which argument was
		// wrong. PageParams is lenient, so it stays ahead.
		cursor, limit := core.ZeroFirstThousand.PageParams(q)
		ctx, ep, err := s.scopeDeliveries(r.Context(), "webhooks.ListDeliveriesFiltered", q.Get("ownerId"), r.PathValue("id"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		window, err := deliveryWindow(core.QueryArg(q, "sentBefore"), core.QueryArg(q, "sentAfter"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		views, err := s.listDeliveriesFetched(ctx, ep, DeliveryFilter{
			Cursor: cursor, Limit: limit, SentAfter: window.After, SentBefore: window.Before,
			Status: q.Get("status"),
		})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toWebhookEventList(views))
	}
	resendHandler := func(w http.ResponseWriter, r *http.Request) {
		v, err := s.Resend(r.Context(), r.URL.Query().Get("ownerId"), r.PathValue("id"),
			r.PathValue("attemptId"), r.Header.Get("Idempotency-Key"))
		var coded *core.CodedError
		if errors.As(err, &coded) && coded.Code == WebhookResendIdempotencyKeyInvalidCode {
			err = resendIdempotencyKeyInvalid("Idempotency-Key")
		}
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusAccepted, v)
	}

	// Render's public route family (w3/m27).
	mux.HandleFunc("GET /v1/webhooks", listHandler)
	mux.HandleFunc("POST /v1/webhooks", createHandler)
	mux.HandleFunc("GET /v1/webhooks/{id}", getHandler)
	mux.HandleFunc("PATCH /v1/webhooks/{id}", func(w http.ResponseWriter, r *http.Request) {
		req, err := core.DecodeBody[updateEndpointRequest](r)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		// The endpoint authorizes before the filter shape is judged, like
		// the deliveries reads: an unauthorized caller reads the authz
		// refusal, never the eventFilter's 400.
		ctx, err := s.authorizeWebhookUpdate(r.Context(), r.URL.Query().Get("ownerId"), r.PathValue("id"))
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		eventTypes, err := decodeEventFilter(req.EventFilter)
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		v, err := s.Update(ctx, r.URL.Query().Get("ownerId"), r.PathValue("id"), UpdateRequest{
			Name:       req.Name,
			URL:        req.URL,
			Enabled:    req.Enabled,
			EventTypes: eventTypes,
		})
		if err != nil {
			core.WriteErr(w, err)
			return
		}
		core.WriteJSON(w, http.StatusOK, toWire(v))
	})
	mux.HandleFunc("DELETE /v1/webhooks/{id}", deleteHandler)
	// /events is Render's name for the delivery-history read.
	mux.HandleFunc("GET /v1/webhooks/{id}/events", deliveriesHandler)
	// Render exposes this action only in its dashboard. The authenticated route
	// is a labeled bex extension over the same core attempt semantics.
	mux.HandleFunc("POST /v1/webhooks/{id}/events/{attemptId}/resend", resendHandler)

	// The subscribable vocabulary, served rather than duplicated client-side.
	// The dashboard's own picker reads GraphQL `webhookEventTypes`; this is the
	// REST surface for API clients. It is a bex extension with no Render
	// counterpart, which is why its literal path sits where Render templates
	// `{webhookId}` — see the validator's literal pass-through (w2/m100).
	mux.HandleFunc("GET /v1/webhooks/event-types", func(w http.ResponseWriter, r *http.Request) {
		core.WriteJSON(w, http.StatusOK, EventTypes)
	})
}
