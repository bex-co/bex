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

package notifications

import (
	"fmt"
	"net/http"
	"strconv"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// rest.go is the notifications REST fragment. GET/PATCH
// /v1/notification-settings (a bex extension) read/write the CALLER's own preferences — always
// "me", never another member, the same self-service shape GET /v1/usage uses.
//
// They are "me" but not "me, everywhere": preferences live per (tenant,
// subject) and the mail fan-out joins on that pair, so the workspace is part
// of the address. `?ownerId=` names it; omitting it keeps the previous
// behavior, the caller's default workspace (w4/m128).
//
// Render's `/notification-settings/owners/{ownerId}` serves the OWNER-level
// object instead — `{ownerId, slackEnabled, emailEnabled,
// previewNotificationsEnabled, notificationsToSend}`, the workspace-wide
// policy a service on "default" follows (w3/m271), in Render's shape.

// RegisterREST mounts the notification-settings endpoints on the shared mux.
func (s *Service) RegisterREST(mux *http.ServeMux) {
	s.RegisterSlackREST(mux)
	mux.HandleFunc("GET /v1/notification-settings/owners/{ownerId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetOwnerSettings(r.Context(), r.PathValue("ownerId"))
	}))
	mux.HandleFunc("PATCH /v1/notification-settings/owners/{ownerId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[OwnerSettingsInput](r)
		if err != nil {
			return nil, err
		}
		return s.UpdateOwnerSettings(r.Context(), r.PathValue("ownerId"), req)
	}))
	mux.HandleFunc("GET /v1/notifications", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		ctx := core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId"))
		limit, err := inboxLimit(r)
		if err != nil {
			// Authorize before judging the limit (the apikeys allMembers
			// shape, w36/m836): a caller who may not list reads the authz
			// refusal, never the limit's 400. The verb matches
			// ListNotificationInbox so the denial audits as the list
			// itself, not this closure.
			if authErr := s.AuthorizeAs(ctx, "notifications.ListNotificationInbox", core.RelCanView); authErr != nil {
				return nil, authErr
			}
			return nil, err
		}
		return s.ListNotificationInbox(ctx, limit)
	}))
	mux.HandleFunc("POST /v1/notifications/{id}/read", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		read, err := s.MarkPushNotificationRead(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")), r.PathValue("id"))
		return map[string]bool{"read": read}, err
	}))
	mux.HandleFunc("GET /v1/notification-settings", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetSettings(r.Context(), r.URL.Query().Get("ownerId"))
	}))
	mux.HandleFunc("PATCH /v1/notification-settings", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		// A partial update (w4/478): a field the body omits keeps its stored
		// value, and an unknown field is a 400 rather than a silent no-op.
		r = r.WithContext(core.WithStrictJSONDecoding(r.Context()))
		req, err := core.DecodeBody[settingsPatch](r)
		if err != nil {
			return nil, err
		}
		ownerID := r.URL.Query().Get("ownerId")
		return s.patchSettings(r.Context(), ownerID, req.DeployStarted.Ptr(), req.DeploySucceeded.Ptr(), req.DeployFailed.Ptr())
	}))
	mux.HandleFunc("GET /v1/notification-settings/push", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.GetPushSettings(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")))
	}))
	// The urgency each selectable push event is delivered at (w4/m231), the
	// same table GraphQL pushEventUrgencies serves. A bex extension.
	mux.HandleFunc("GET /v1/notification-settings/push/event-urgencies", core.HandleJSON(http.StatusOK, func(*http.Request) (any, error) {
		return pushEventUrgencies, nil
	}))
	mux.HandleFunc("GET /v1/notification-settings/push/availability", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		available, err := s.IsPushAvailable(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")))
		if err != nil {
			return nil, err
		}
		webPush, err := s.IsWebPushAvailable(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")))
		if err != nil {
			return nil, err
		}
		key, err := s.WebPushVAPIDPublicKey(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")))
		if err != nil {
			return nil, err
		}
		out := map[string]any{"available": available, "webPushAvailable": webPush}
		if key != "" {
			out["vapidPublicKey"] = key
		}
		return out, nil
	}))
	mux.HandleFunc("PATCH /v1/notification-settings/push", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[PushSettingsView](r)
		if err != nil {
			return nil, err
		}
		return s.UpdatePushSettings(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")), req)
	}))
	mux.HandleFunc("GET /v1/notification-device-subscriptions", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.ListDeviceSubscriptions(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")))
	}))
	mux.HandleFunc("POST /v1/notification-device-subscriptions", core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[RegisterDeviceInput](r)
		if err != nil {
			return nil, err
		}
		return s.RegisterDeviceSubscription(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")), req)
	}))
	mux.HandleFunc("DELETE /v1/notification-device-subscriptions", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		count, err := s.RevokeDeviceSubscriptions(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")))
		return map[string]int64{"revoked": count}, err
	}))
	mux.HandleFunc("DELETE /v1/notification-device-subscriptions/{deviceId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		changed, err := s.UnregisterDeviceSubscription(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")), r.PathValue("deviceId"))
		return map[string]bool{"revoked": changed}, err
	}))
	mux.HandleFunc("DELETE /v1/notification-device-subscriptions/{deviceId}/sessions/{id}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		count, err := s.RevokeDeviceSession(r.Context(), r.PathValue("deviceId"), r.PathValue("id"))
		return map[string]int64{"revoked": count}, err
	}))
	mux.HandleFunc("GET /v1/notification-webpush-subscriptions", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		return s.ListWebPushSubscriptions(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")))
	}))
	mux.HandleFunc("POST /v1/notification-webpush-subscriptions", core.HandleJSON(http.StatusCreated, func(r *http.Request) (any, error) {
		req, err := core.DecodeBody[RegisterWebPushInput](r)
		if err != nil {
			return nil, err
		}
		return s.RegisterWebPushSubscription(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")), req)
	}))
	mux.HandleFunc("DELETE /v1/notification-webpush-subscriptions/{browserId}", core.HandleJSON(http.StatusOK, func(r *http.Request) (any, error) {
		changed, err := s.UnregisterWebPushSubscription(core.WithWorkspace(r.Context(), r.URL.Query().Get("ownerId")), r.PathValue("browserId"))
		return map[string]bool{"revoked": changed}, err
	}))
}

// inboxLimit reads the optional inbox page size, rejecting anything outside the
// supported range rather than silently clamping.
func inboxLimit(r *http.Request) (int, error) {
	if !r.URL.Query().Has("limit") {
		return defaultNotificationInboxLimit, nil
	}
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit < 1 || limit > maxNotificationInboxLimit {
		return 0, fmt.Errorf("%w: query parameter \"limit\" must be between 1 and %d", core.ErrBadRequest, maxNotificationInboxLimit)
	}
	return limit, nil
}

// settingsPatch is the REST body of PATCH /v1/notification-settings; a nil
// field was not sent and leaves the stored preference alone.
type settingsPatch struct {
	// core.BoolField: an explicit null is refused, as GraphQL and MCP refuse it
	// (w2/124), where *bool read it as an omission.
	DeployStarted   core.BoolField `json:"deployStarted"`
	DeploySucceeded core.BoolField `json:"deploySucceeded"`
	DeployFailed    core.BoolField `json:"deployFailed"`
}
