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

package twofactor

import (
	"context"
	"errors"
	"testing"

	"github.com/bex-co/bex/lego/backend/internal/core"
)

// gate_stream_key_test.go pins what holds a stream an API key opened: the
// key's own rules, whichever ticket or token carries the stream, and that a
// person's stream never needs the key registry.

var streamMethods = []string{
	core.MethodSSH, core.MethodShell, core.MethodAgentAttach,
	core.MethodSandboxExec, core.MethodSandboxConnect, core.MethodSandboxFileConnect,
}

func stream(subject, method string) core.Identity {
	return core.Identity{Subject: subject, Method: method}
}

// Every key gets, through every stream method and every requirement, exactly
// the answer its own request gets.
func TestAStreamAKeyOpenedIsDecidedAsTheKeyIs(t *testing.T) {
	f := newGoogleFixture()
	stamp := func(key, creator string, signIn core.SignIn) {
		f.keys.creators[key], f.keys.signIns[key] = creator, signIn
	}
	stamp("key-unenrolled", "human-unenrolled", core.SignInPassword)
	stamp("key-enrolled", "human-enrolled", core.SignInPassword)
	stamp("key-compliant", "google-enrolled", core.SignInGoogle)
	stamp("key-unstamped", "google-enrolled", core.SignInUnrecorded)
	stamp("key-orphan", "deleted-member", core.SignInGoogle)
	f.keys.keys["key-nocreator"] = true

	ctx := context.Background()
	refused := 0
	for _, ws := range []string{"tea-on", "tea-google", "tea-both", "tea-off"} {
		for _, key := range []string{"key-unenrolled", "key-enrolled", "key-compliant", "key-unstamped", "key-orphan", "key-nocreator"} {
			want := f.gate.Check(ctx, ws, apiKey(key))
			if want != nil {
				refused++
			}
			for _, method := range streamMethods {
				got := f.gate.Check(ctx, ws, stream(key, method))
				if (got == nil) != (want == nil) || (got != nil && got.Error() != want.Error()) {
					t.Errorf("%s by %s in %s = %v, want the key's own answer %v", method, key, ws, got, want)
				}
			}
		}
		for _, method := range streamMethods {
			if err := f.gate.Check(ctx, ws, stream("key-compliant", method)); err != nil {
				t.Errorf("%s by a compliant creator's key in %s = %v, want allowed", method, ws, err)
			}
		}
	}
	if refused == 0 {
		t.Fatal("no key was refused: the comparison proves nothing")
	}
}

// The stream's next check sees its creator stop, and start, complying.
func TestAStreamAKeyOpenedFollowsItsCreator(t *testing.T) {
	f := newFixture()
	f.keys.creators["key"] = "human-enrolled"
	ctx := context.Background()
	id := stream("key", core.MethodShell)
	if err := f.gate.Check(ctx, "tea-on", id); err != nil {
		t.Fatal(err)
	}
	f.enrollment.unenroll("human-enrolled")
	f.clock.advance(TTL + 1)
	requireRefused(t, f.gate.Check(ctx, "tea-on", id), "tea-on")
	f.enrollment.enroll("human-enrolled")
	if err := f.gate.Check(ctx, "tea-on", id); err != nil {
		t.Fatalf("after the creator enrolled again = %v", err)
	}
}

// With the key registry down, a person's stream keeps its answer and never
// asks; a subject that is not a person is refused as unavailable.
func TestOnlyAStreamThatIsNotAPersonsNeedsTheKeyRegistry(t *testing.T) {
	f := newGoogleFixture()
	f.keys.err = errors.New("registry down")
	ctx := context.Background()
	for _, ws := range []string{"tea-on", "tea-google", "tea-both"} {
		for _, method := range streamMethods {
			if err := f.gate.Check(ctx, ws, stream("google-enrolled", method)); err != nil {
				t.Errorf("a compliant person's %s in %s = %v, want allowed", method, ws, err)
			}
		}
	}
	requireRefused(t, f.gate.Check(ctx, "tea-on", stream("human-unenrolled", core.MethodShell)), "tea-on")
	if f.keys.calls != 0 {
		t.Fatalf("a person's streams asked the key registry %d times, want never", f.keys.calls)
	}
	for _, ws := range []string{"tea-on", "tea-google"} {
		for _, method := range streamMethods {
			if err := f.gate.Check(ctx, ws, stream("key", method)); !errors.Is(err, core.ErrAuthzUnavailable) {
				t.Errorf("a key's %s in %s with the registry down = %v, want ErrAuthzUnavailable", method, ws, err)
			}
		}
	}
	// Where nothing is required, nothing is asked.
	f.keys.calls = 0
	if err := f.gate.Check(ctx, "tea-off", stream("key", core.MethodShell)); err != nil || f.keys.calls != 0 {
		t.Fatalf("a workspace that requires nothing = %v after %d registry calls", err, f.keys.calls)
	}
}

// An unstamped SSH key of a person is exempt from Google login. When Kratos
// cannot say who owns it, the key registry says it is no key.
func TestAPersonsUnstampedSSHKeyOutlivesAKratosOutage(t *testing.T) {
	f := newGoogleFixture()
	f.google.err = errors.New("kratos down")
	if err := f.gate.Check(context.Background(), "tea-google", stream("password-member", core.MethodSSH)); err != nil {
		t.Fatalf("err = %v, want the exemption kept", err)
	}
}
