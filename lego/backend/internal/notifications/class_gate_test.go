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
	"bytes"
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/core/coretest"
)

// Registering a device or browser for push takes the mint class (ADR012 §7):
// a person's session and the bex mobile app register one, a connected app does
// not, though it may still list and unregister. An API key registers none, and
// reads the mint gate's refusal of every key.
func TestPushRegistrationTakesTheMintClass(t *testing.T) {
	ua, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	browser := RegisterWebPushInput{
		BrowserID: "browser-1", Endpoint: "https://push.example.com/send/1",
		P256dh: base64.RawURLEncoding.EncodeToString(ua.PublicKey().Bytes()),
		Auth:   base64.RawURLEncoding.EncodeToString(bytes.Repeat([]byte{7}, 16)),
	}
	device := RegisterDeviceInput{DeviceID: "device-1", SessionID: "session-1", Provider: "expo", Platform: "ios", Token: testPushToken}

	st := newFakeStore()
	svc := subscriptionService(st, fakeWorkspace{"alice": "tea-a", "key-alice": "tea-a"}, nil)
	svc.KeyCreators = coretest.KeyCreators{"key-alice": "alice"}
	app := core.WithIdentity(context.Background(), core.Identity{
		Subject: "alice", Method: core.MethodOAuth2, Human: true, ClientID: "claude", CanonicalScopes: core.ScopeRead + " " + core.ScopeWrite,
	})

	if _, err := svc.RegisterDeviceSubscription(app, device); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a connected app's device = %v, want ErrForbidden", err)
	}
	if _, err := svc.RegisterWebPushSubscription(app, browser); !errors.Is(err, core.ErrForbidden) {
		t.Errorf("a connected app's browser = %v, want ErrForbidden", err)
	}
	devices, err := svc.ListDeviceSubscriptions(app)
	if err != nil || len(devices) != 0 {
		t.Fatalf("devices after the refusals = %+v, %v, want none", devices, err)
	}
	browsers, err := svc.ListWebPushSubscriptions(app)
	if err != nil || len(browsers) != 0 {
		t.Fatalf("browsers after the refusals = %+v, %v, want none", browsers, err)
	}

	_, err = svc.RegisterDeviceSubscription(apiKeyCtx("key-alice"), device)
	if !errors.Is(err, core.ErrAPIKeyRefused) {
		t.Errorf("an API key's device = %v, want %q", err, core.ErrAPIKeyRefused)
	}
	_, err = svc.RegisterWebPushSubscription(apiKeyCtx("key-alice"), browser)
	if !errors.Is(err, core.ErrAPIKeyRefused) {
		t.Errorf("an API key's browser = %v, want %q", err, core.ErrAPIKeyRefused)
	}

	for who, ctx := range map[string]context.Context{"session": humanSessionCtx("alice"), "mobile app": identity("alice")} {
		if _, err := svc.RegisterDeviceSubscription(ctx, device); err != nil {
			t.Errorf("%s registering a device = %v", who, err)
		}
		if _, err := svc.RegisterWebPushSubscription(ctx, browser); err != nil {
			t.Errorf("%s registering a browser = %v", who, err)
		}
	}
	if ok, err := svc.UnregisterDeviceSubscription(app, device.DeviceID); err != nil || !ok {
		t.Errorf("a connected app unregistering = %v, %v", ok, err)
	}
}
