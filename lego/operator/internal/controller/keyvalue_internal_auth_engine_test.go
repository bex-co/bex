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
	"crypto/tls"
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
//     pipelined commands in order, and so do a later AUTH and HELLO 3 AUTH and
//     a RESET wherever it comes (w8-routine/623), as from the same server
//     while its default user has no password;
//   - in PlainPassthrough mode (internal auth required) and on the external TLS
//     path, the same wrong passwords fail with WRONGPASS, and RESET logs out.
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

			// The tenant may read the slow log, which then has every login.
			if err := e.platform.ConfigSet(ctx, "slowlog-log-slower-than", "0").Err(); err != nil {
				t.Fatal(err)
			}
			e.expectPasswordlessUser(t, injectAddr)
			e.expectResetLogsOut(t, plainAddr)
			slow, err := e.tenant.Do(ctx, "SLOWLOG", "GET", "-1").Result()
			if err != nil || !strings.Contains(fmt.Sprint(slow), "AUTH") || strings.Contains(fmt.Sprint(slow), fixturePassword) {
				t.Fatalf("the slow log must show the logins without their password (%v): %.2000v", err, slow)
			}
		})
	}
}

// expectPasswordlessUser asserts that a client of the InjectAuth proxy at addr
// reads what e's server answers directly while its default user has no password.
func (e *tlsSwitchEngine) expectPasswordlessUser(t *testing.T, addr string) {
	t.Helper()
	setDefaultUser := func(rules ...any) {
		t.Helper()
		if err := e.platform.Do(e.ctx, append([]any{"ACL", "SETUSER", kvDefaultUser}, rules...)...).Err(); err != nil {
			t.Fatal(err)
		}
	}
	setDefaultUser("nopass")
	for _, c := range passwordlessExchanges() {
		if got := exchange(t, dialTCP(t, e.hostPort("6379")), c.send, len(c.want)); got != c.want {
			t.Errorf("%s: a default user without a password reads %.200q, not %.200q", c.name, got, c.want)
		}
	}
	setDefaultUser("resetpass", ">"+fixturePassword)
	for _, c := range append(passwordlessExchanges(), struct{ name, send, want string }{
		// Valkey refuses this form to a user without a password; Render
		// takes it.
		"AUTH with a password alone", respCommand("PING") + respCommand("AUTH", "wrong") + respCommand("PING"), "+PONG\r\n+OK\r\n+PONG\r\n",
	}) {
		t.Run("InjectAuth/"+c.name, func(t *testing.T) {
			if got := exchange(t, dialTCP(t, addr), c.send, len(c.want)); got != c.want {
				t.Fatalf("read %.200q, want %.200q", got, c.want)
			}
		})
	}

	t.Run("InjectAuth/HELLO 3 AUTH after other commands and after RESET", func(t *testing.T) {
		conn := dialTCP(t, addr)
		hello := respCommand("HELLO", "3", "AUTH", "default", "wrong", "SETNAME", "late")
		if _, err := io.WriteString(conn, respCommand("PING")+hello+respCommand("RESET")+hello+respCommand("CLIENT", "GETNAME")); err != nil {
			t.Fatal(err)
		}
		r := bufio.NewReader(conn)
		for _, want := range []string{"+PONG", "%", "+RESET", "%", "$late"} {
			if got := readRESPValue(t, r); !strings.HasPrefix(got, want) {
				t.Fatalf("read %q, want %s", got, want)
			}
		}
	})

	t.Run("InjectAuth/RESET behind a blocked command", func(t *testing.T) {
		conn := dialTCP(t, addr)
		want := "+PONG\r\n"
		if got := exchange(t, conn, respCommand("PING")+respCommand("BLPOP", "queue", "0")+respCommand("RESET")+respCommand("PING"), len(want)); got != want {
			t.Fatalf("ahead of the blocked command read %q", got)
		}
		if err := e.tenant.RPush(e.ctx, "queue", "job").Err(); err != nil {
			t.Fatal(err)
		}
		want = "*2\r\n$5\r\nqueue\r\n$3\r\njob\r\n+RESET\r\n+PONG\r\n"
		if got := exchange(t, conn, "", len(want)); got != want {
			t.Fatalf("read %q, want %q", got, want)
		}
	})
}

// expectResetLogsOut asserts that where the client must log in, RESET logs it
// out and nothing but the password logs it in again, in plain text through the
// PlainPassthrough proxy at addr and over TLS.
func (e *tlsSwitchEngine) expectResetLogsOut(t *testing.T, addr string) {
	t.Helper()
	e.projectCertificate()
	e.switchTo("enable", true, true, false)
	external, _ := serveEngineProxy(t, kvinternalauth.Config{Upstream: e.tlsAddr, Password: fixturePassword, Mode: kvinternalauth.TLSPassthrough})
	for name, conn := range map[string]net.Conn{
		"PlainPassthrough": dialTCP(t, addr),
		"TLSPassthrough":   tls.Client(dialTCP(t, external), &tls.Config{RootCAs: e.roots, ServerName: "tls-engine.kv.example.test", MinVersion: tls.VersionTLS12}),
	} {
		t.Run(name+"/RESET logs out", func(t *testing.T) {
			const noAuth, wrongPass = "-NOAUTH Authentication required.\r\n", "-WRONGPASS invalid username-password pair or user is disabled.\r\n"
			// One at a time: Valkey 7 leaves out WRONGPASS behind a reply
			// it has not written yet.
			for _, step := range [][2]string{
				{respCommand("AUTH", "default", fixturePassword), "+OK\r\n"},
				{respCommand("PING") + respCommand("RESET") + respCommand("PING"), "+PONG\r\n+RESET\r\n" + noAuth},
				{respCommand("AUTH", "default", "wrong"), wrongPass},
				{respCommand("RESET"), "+RESET\r\n"},
				{respCommand("AUTH", "wrong"), wrongPass},
				{respCommand("PING"), noAuth},
			} {
				if got := exchange(t, conn, step[0], len(step[1])); got != step[1] {
					t.Fatalf("%q read %q, want %q", step[0], got, step[1])
				}
			}
		})
	}
}

// passwordlessExchanges are commands a client sends at once to a default user
// without a password, and the replies it reads.
func passwordlessExchanges() []struct{ name, send, want string } {
	ping, reset := respCommand("PING"), respCommand("RESET")
	big := strings.Repeat("v", 8<<20)
	var sets, gets, setReplies, getReplies strings.Builder
	for i := range 2000 {
		key := fmt.Sprintf("key:%04d", i)
		sets.WriteString(respCommand("SET", key, key))
		gets.WriteString(respCommand("GET", key))
		setReplies.WriteString("+OK\r\n")
		getReplies.WriteString("$8\r\n" + key + "\r\n")
	}
	return []struct{ name, send, want string }{
		{"RESET", ping + reset + ping, "+PONG\r\n+RESET\r\n+PONG\r\n"},
		{"RESET inline and twice", "PING\r\nreset\r\nRESET\r\nPING\r\n", "+PONG\r\n+RESET\r\n+RESET\r\n+PONG\r\n"},
		{"RESET with an argument", respCommand("RESET", "x") + ping, "-ERR wrong number of arguments for 'reset' command\r\n+PONG\r\n"},
		{"RESET inside a pipeline", sets.String() + reset + gets.String(), setReplies.String() + "+RESET\r\n" + getReplies.String()},
		{"RESET behind a large reply", respCommand("SET", "big", big) + respCommand("GET", "big") + reset + ping,
			"+OK\r\n$8388608\r\n" + big + "\r\n+RESET\r\n+PONG\r\n"},
		{"RESET inside MULTI", respCommand("DEL", "multi") + respCommand("MULTI") + respCommand("SET", "multi", "1") + reset + respCommand("GET", "multi") + respCommand("EXEC"),
			":0\r\n+OK\r\n+QUEUED\r\n+RESET\r\n$-1\r\n-ERR EXEC without MULTI\r\n"},
		{"RESET ends WATCH", respCommand("WATCH", "watched") + respCommand("SET", "watched", "1") + reset + respCommand("MULTI") + ping + respCommand("EXEC"),
			"+OK\r\n+OK\r\n+RESET\r\n+OK\r\n+QUEUED\r\n*1\r\n+PONG\r\n"},
		{"RESET ends subscriptions", respCommand("SUBSCRIBE", "c") + respCommand("PSUBSCRIBE", "p*") + reset + respCommand("PUBLISH", "c", "m") + ping,
			"*3\r\n$9\r\nsubscribe\r\n$1\r\nc\r\n:1\r\n*3\r\n$10\r\npsubscribe\r\n$2\r\np*\r\n:2\r\n+RESET\r\n:0\r\n+PONG\r\n"},
		{"RESET undoes SELECT, the name and CLIENT REPLY", respCommand("SELECT", "1") + respCommand("SET", "in-1", "x") + respCommand("CLIENT", "SETNAME", "n") +
			respCommand("CLIENT", "REPLY", "OFF") + ping + reset + respCommand("GET", "in-1") + respCommand("CLIENT", "GETNAME"),
			"+OK\r\n+OK\r\n+OK\r\n+RESET\r\n$-1\r\n$-1\r\n"},
		{"AUTH after other commands", ping + respCommand("AUTH", "default", "wrong") + ping, "+PONG\r\n+OK\r\n+PONG\r\n"},
		{"AUTH after RESET", ping + reset + respCommand("AUTH", "default", "wrong") + ping, "+PONG\r\n+RESET\r\n+OK\r\n+PONG\r\n"},
		{"AUTH inside MULTI", respCommand("MULTI") + respCommand("AUTH", "default", "wrong") + ping + respCommand("EXEC"),
			"+OK\r\n+QUEUED\r\n+QUEUED\r\n*2\r\n+OK\r\n+PONG\r\n"},
	}
}

func respCommand(args ...string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, arg := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(arg), arg)
	}
	return b.String()
}

func dialTCP(t *testing.T, addr string) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	return conn
}

// exchange sends send and returns the next n bytes the client reads, or as
// many as come before the connection ends.
func exchange(t *testing.T, conn net.Conn, send string, n int) string {
	t.Helper()
	sent := make(chan error, 1)
	go func() {
		_, err := io.WriteString(conn, send)
		sent <- err
	}()
	got := make([]byte, n)
	read, _ := io.ReadFull(conn, got)
	if err := <-sent; err != nil {
		t.Logf("send: %v", err)
	}
	return string(got[:read])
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
