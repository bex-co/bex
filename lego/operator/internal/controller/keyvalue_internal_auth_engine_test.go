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

package controller

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/bex-co/bex/lego/operator/internal/kvinternalauth"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestValkeyBehindAPlainPassthroughProxy puts kv-internal-proxy, as it fronts
// a store with internal authentication (w6/m463), before both pinned Valkey
// images started with a free store's own args (BEX_TEST_VALKEY=1):
//   - the proxy writes nothing of its own, so a client without the password
//     reads Valkey's NOAUTH and one that sends AUTH is served;
//   - the plan's 50 authenticated clients are admitted and the 51st reads
//     Valkey's refusal from the proxy;
//   - a client the server itself refuses, past its maxclients, reads the
//     server's own refusal through the proxy.
func TestValkeyBehindAPlainPassthroughProxy(t *testing.T) {
	if os.Getenv("BEX_TEST_VALKEY") != "1" {
		t.Skip("set BEX_TEST_VALKEY=1 to run pinned Valkey Docker internal-auth proxy tests")
	}
	for _, major := range []string{"7", "8"} {
		t.Run(major, func(t *testing.T) {
			e := startTLSSwitchEngine(t, major)
			free, _ := resolveKVPlan(appv1alpha1.KeyValueSpec{Plan: "free"})
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			serve := func(budget int) string {
				t.Helper()
				listener, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				go func() {
					_ = kvinternalauth.Serve(ctx, listener, kvinternalauth.Config{
						Upstream: e.hostPort("6379"), Password: fixturePassword,
						Mode: kvinternalauth.PlainPassthrough, Budget: kvinternalauth.NewBudget(budget),
					})
				}()
				return listener.Addr().String()
			}
			var held []net.Conn
			t.Cleanup(func() {
				for _, c := range held {
					_ = c.Close()
				}
			})
			// w9/m521: the client's own AUTH as the store's id user reaches
			// Valkey unchanged, as an internal-auth store's strings send it.
			named, replies := dialAuthPingAs(t, serve(1), "tls-engine")
			_ = named.Close()
			if replies != "+OK +PONG" {
				t.Fatalf("a client authenticating as the id user read %q", replies)
			}
			proxy := serve(int(free.ConnectionLimit))

			c, reply := dialPing(t, proxy)
			_ = c.Close()
			if reply != "-NOAUTH Authentication required." {
				t.Fatalf("a client without the password read %q, want Valkey's NOAUTH", reply)
			}
			for i := range int(free.ConnectionLimit) {
				c, replies := dialAuthPing(t, proxy)
				held = append(held, c)
				if replies != "+OK +PONG" {
					t.Fatalf("authenticated client %d of %d read %q", i+1, free.ConnectionLimit, replies)
				}
			}
			c, reply = dialPing(t, proxy)
			_ = c.Close()
			if reply != "-ERR max number of clients reached" {
				t.Fatalf("client %d read %q, want Valkey's refusal", free.ConnectionLimit+1, reply)
			}

			// A front whose budget is past the server's maxclients meets the
			// server's own refusal, and forwards it.
			wide := serve(1000)
			for admitted := 0; ; admitted++ {
				c, reply := dialPing(t, wide)
				held = append(held, c)
				if reply == "-NOAUTH Authentication required." {
					if admitted >= kvPlatformClientReserve {
						t.Fatalf("the server admitted %d past the plan's %d, more than its reserve", admitted+1, free.ConnectionLimit)
					}
					continue
				}
				if reply != "-ERR max number of clients reached" {
					t.Fatalf("past the server's maxclients a client read %q", reply)
				}
				break
			}
		})
	}
}

// dialAuthPing opens a client that authenticates as the default user and
// pings, and returns it with its two replies.
func dialAuthPing(t *testing.T, addr string) (net.Conn, string) {
	t.Helper()
	return dialAuthPingAs(t, addr, kvDefaultUser)
}

// dialAuthPingAs is dialAuthPing as user.
func dialAuthPingAs(t *testing.T, addr, user string) (net.Conn, string) {
	t.Helper()
	c, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	_ = c.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := fmt.Fprintf(c, "AUTH %s %s\r\nPING\r\n", user, fixturePassword); err != nil {
		return c, "write: " + err.Error()
	}
	r := bufio.NewReader(c)
	var replies [2]string
	for i := range replies {
		line, err := r.ReadString('\n')
		if err != nil {
			return c, "read: " + err.Error()
		}
		replies[i] = line[:len(line)-2]
	}
	return c, replies[0] + " " + replies[1]
}

// TestValkeyOpeningAuthParity (w6/m809, BEX_TEST_VALKEY=1) runs both pinned
// Valkey images behind InjectAuth and PlainPassthrough proxies to prove:
//   - in InjectAuth mode, opening AUTH (1-arg, default, store id) and
//     HELLO 3 AUTH with any password connect and answer subsequent and
//     pipelined commands in order, while mid-session AUTH still hits Valkey;
//   - in PlainPassthrough mode (internal auth required), the same wrong
//     passwords fail with WRONGPASS.
func TestValkeyOpeningAuthParity(t *testing.T) {
	if os.Getenv("BEX_TEST_VALKEY") != "1" {
		t.Skip("set BEX_TEST_VALKEY=1 to run pinned Valkey Docker internal-auth proxy tests")
	}
	for _, major := range []string{"7", "8"} {
		t.Run(major, func(t *testing.T) {
			e := startTLSSwitchEngine(t, major)
			ctx, cancel := context.WithCancel(context.Background())
			t.Cleanup(cancel)
			serve := func(mode kvinternalauth.Mode) string {
				t.Helper()
				listener, err := net.Listen("tcp", "127.0.0.1:0")
				if err != nil {
					t.Fatal(err)
				}
				go func() {
					_ = kvinternalauth.Serve(ctx, listener, kvinternalauth.Config{
						Upstream: e.hostPort("6379"), Password: fixturePassword, Mode: mode,
					})
				}()
				return listener.Addr().String()
			}
			injectAddr := serve(kvinternalauth.InjectAuth)
			plainAddr := serve(kvinternalauth.PlainPassthrough)

			// 1. Opening AUTH with any password succeeds in InjectAuth and fails
			// with WRONGPASS in PlainPassthrough.
			for _, tc := range []struct {
				name string
				auth string
			}{
				{"AUTH one-arg", "*2\r\n$4\r\nAUTH\r\n$5\r\nwrong\r\n"},
				{"AUTH default", "*3\r\n$4\r\nAUTH\r\n$7\r\ndefault\r\n$5\r\nwrong\r\n"},
				{"AUTH id user", "*3\r\n$4\r\nAUTH\r\n$10\r\ntls-engine\r\n$5\r\nwrong\r\n"},
				{"inline AUTH default", "AUTH default wrong\r\n"},
			} {
				t.Run("InjectAuth/"+tc.name, func(t *testing.T) {
					replies := sendAndReadLines(t, injectAddr, tc.auth+"*1\r\n$4\r\nPING\r\n", 2)
					if replies[0] != "+OK" || replies[1] != "+PONG" {
						t.Fatalf("got %q, want [+OK +PONG]", replies)
					}
				})
				t.Run("PlainPassthrough/"+tc.name, func(t *testing.T) {
					replies := sendAndReadLines(t, plainAddr, tc.auth, 1)
					if !strings.HasPrefix(replies[0], "-WRONGPASS") {
						t.Fatalf("got %q, want -WRONGPASS", replies[0])
					}
				})
			}

			// 2. HELLO 3 AUTH with wrong password switches to RESP3, preserves
			// SETNAME, and answers pipelined commands in order in InjectAuth;
			// PlainPassthrough refuses with WRONGPASS.
			t.Run("InjectAuth/HELLO 3 AUTH standalone", func(t *testing.T) {
				conn, err := net.DialTimeout("tcp", injectAddr, 5*time.Second)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = conn.Close() })
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				// Interactive (non-pipelined) HELLO 3 AUTH must receive its
				// map reply before the client sends the next command.
				if _, err := conn.Write([]byte("*5\r\n$5\r\nHELLO\r\n$1\r\n3\r\n$4\r\nAUTH\r\n$7\r\ndefault\r\n$5\r\nwrong\r\n")); err != nil {
					t.Fatal(err)
				}
				r := bufio.NewReader(conn)
				if got := readRESPValue(t, r); len(got) == 0 || got[0] != '%' {
					t.Fatalf("HELLO 3 reply = %q, want RESP3 map (%%...)", got)
				}
				if _, err := conn.Write([]byte("*1\r\n$4\r\nPING\r\n")); err != nil {
					t.Fatal(err)
				}
				if got := readRESPValue(t, r); got != "+PONG" {
					t.Fatalf("PING reply = %q, want +PONG", got)
				}
			})

			t.Run("InjectAuth/HELLO 3 AUTH pipeline", func(t *testing.T) {
				conn, err := net.DialTimeout("tcp", injectAddr, 5*time.Second)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = conn.Close() })
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				pipeline := "*3\r\n$4\r\nAUTH\r\n$7\r\ndefault\r\n$5\r\nwrong\r\n" +
					"*7\r\n$5\r\nHELLO\r\n$1\r\n3\r\n$4\r\nAUTH\r\n$10\r\ntls-engine\r\n$5\r\nwrong\r\n$7\r\nSETNAME\r\n$8\r\nm809-app\r\n" +
					"*3\r\n$3\r\nSET\r\n$8\r\nm809-key\r\n$3\r\nval\r\n" +
					"*2\r\n$3\r\nGET\r\n$8\r\nm809-key\r\n" +
					"*2\r\n$6\r\nCLIENT\r\n$7\r\nGETNAME\r\n" +
					"*1\r\n$4\r\nPING\r\n"
				if _, err := conn.Write([]byte(pipeline)); err != nil {
					t.Fatal(err)
				}
				r := bufio.NewReader(conn)
				if got := readRESPValue(t, r); got != "+OK" {
					t.Fatalf("AUTH reply = %q, want +OK", got)
				}
				if got := readRESPValue(t, r); len(got) == 0 || got[0] != '%' {
					t.Fatalf("HELLO 3 reply = %q, want RESP3 map (%%...)", got)
				}
				if got := readRESPValue(t, r); got != "+OK" {
					t.Fatalf("SET reply = %q, want +OK", got)
				}
				if got := readRESPValue(t, r); got != "$val" {
					t.Fatalf("GET reply = %q, want $val", got)
				}
				if got := readRESPValue(t, r); got != "$m809-app" {
					t.Fatalf("CLIENT GETNAME reply = %q, want $m809-app", got)
				}
				if got := readRESPValue(t, r); got != "+PONG" {
					t.Fatalf("PING reply = %q, want +PONG", got)
				}
			})

			t.Run("PlainPassthrough/HELLO 3 AUTH", func(t *testing.T) {
				hello := "*5\r\n$5\r\nHELLO\r\n$1\r\n3\r\n$4\r\nAUTH\r\n$7\r\ndefault\r\n$5\r\nwrong\r\n"
				replies := sendAndReadLines(t, plainAddr, hello, 1)
				if !strings.HasPrefix(replies[0], "-WRONGPASS") {
					t.Fatalf("got %q, want -WRONGPASS", replies[0])
				}
			})

			// 3. Mid-session AUTH after an ordinary command still hits Valkey.
			t.Run("InjectAuth/mid-session AUTH", func(t *testing.T) {
				conn, err := net.DialTimeout("tcp", injectAddr, 5*time.Second)
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() { _ = conn.Close() })
				_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
				r := bufio.NewReader(conn)
				if _, err := conn.Write([]byte("*1\r\n$4\r\nPING\r\n")); err != nil {
					t.Fatal(err)
				}
				if got := readRESPValue(t, r); got != "+PONG" {
					t.Fatalf("PING reply = %q, want +PONG", got)
				}
				if _, err := conn.Write([]byte("*3\r\n$4\r\nAUTH\r\n$7\r\ndefault\r\n$5\r\nwrong\r\n")); err != nil {
					t.Fatal(err)
				}
				if got := readRESPValue(t, r); !strings.HasPrefix(got, "-WRONGPASS") {
					t.Fatalf("mid-session AUTH reply = %q, want -WRONGPASS", got)
				}
			})
		})
	}
}

func sendAndReadLines(t *testing.T, addr, payload string, wantLines int) []string {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	if _, err := conn.Write([]byte(payload)); err != nil {
		t.Fatal(err)
	}
	r := bufio.NewReader(conn)
	lines := make([]string, wantLines)
	for i := range wantLines {
		line, err := r.ReadString('\n')
		if err != nil {
			t.Fatalf("line %d: %v", i, err)
		}
		lines[i] = line[:len(line)-2]
	}
	return lines
}

// readRESPValue consumes one RESP2/RESP3 value (including nested maps/arrays
// returned by HELLO 3) and returns a compact summary for assertions.
func readRESPValue(t *testing.T, r *bufio.Reader) string {
	t.Helper()
	line, err := r.ReadString('\n')
	if err != nil {
		t.Fatal(err)
	}
	line = line[:len(line)-2]
	if len(line) == 0 {
		t.Fatal("empty RESP line")
	}
	switch line[0] {
	case '+', '-', ':':
		return line
	case '$':
		var n int
		if _, err := fmt.Sscanf(line[1:], "%d", &n); err != nil {
			t.Fatalf("bulk length %q: %v", line, err)
		}
		if n < 0 {
			return "$-1"
		}
		buf := make([]byte, n+2)
		if _, err := io.ReadFull(r, buf); err != nil {
			t.Fatal(err)
		}
		return "$" + string(buf[:n])
	case '*':
		var n int
		if _, err := fmt.Sscanf(line[1:], "%d", &n); err != nil {
			t.Fatalf("array length %q: %v", line, err)
		}
		for range n {
			readRESPValue(t, r)
		}
		return line
	case '%':
		var n int
		if _, err := fmt.Sscanf(line[1:], "%d", &n); err != nil {
			t.Fatalf("map length %q: %v", line, err)
		}
		for range n * 2 {
			readRESPValue(t, r)
		}
		return line
	default:
		t.Fatalf("unexpected RESP prefix %q", line)
		return ""
	}
}
