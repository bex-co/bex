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

package kvinternalauth

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// w8-routine/623: a client of an InjectAuth listener stays logged in after
// RESET, as Valkey's default user without a password does. TestValkeyOpeningAuthParity
// (internal/controller) compares the same with the pinned Valkey images.

// fakeStore is a Valkey whose default user has testPassword, as far as the
// proxy depends on it: a connection is logged in by AUTH and out by RESET, and
// QUIT closes it once every reply is written. ECHO answers its argument, LEN
// its argument's length, and BLOCK waits for unblock. Everything a connection
// receives is kept.
type fakeStore struct {
	addr    string
	unblock chan struct{}
	// refusal, if set, answers every connection past the first, before it
	// reads anything.
	refusal string

	mu       sync.Mutex
	received []*bytes.Buffer
	open     int
}

func startFakeStore(t *testing.T, refusal ...string) *fakeStore {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	store := &fakeStore{addr: listener.Addr().String(), unblock: make(chan struct{}), refusal: strings.Join(refusal, "")}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			got := &bytes.Buffer{}
			store.mu.Lock()
			store.received = append(store.received, got)
			store.open++
			refused := store.refusal != "" && len(store.received) > 1
			store.mu.Unlock()
			go func() {
				defer func() {
					store.mu.Lock()
					store.open--
					store.mu.Unlock()
					_ = conn.Close()
				}()
				if refused {
					_, _ = io.WriteString(conn, store.refusal)
					return
				}
				store.serve(conn, got)
			}()
		}
	}()
	return store
}

// connections is what each connection received, in the order they came.
func (s *fakeStore) connections() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	all := make([]string, len(s.received))
	for i, got := range s.received {
		all[i] = got.String()
	}
	return all
}

func (s *fakeStore) openConnections() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.open
}

func (s *fakeStore) serve(conn net.Conn, got *bytes.Buffer) {
	// Like Valkey, it reads on while a command blocks, and drops a client
	// whose side has ended.
	commands, left := make(chan []string, 1<<16), make(chan struct{})
	go func() {
		defer close(left)
		reader := bufio.NewReader(conn)
		for {
			args, raw, err := readCommand(reader)
			s.mu.Lock()
			got.Write(raw)
			s.mu.Unlock()
			if err != nil {
				return
			}
			commands <- args
		}
	}()
	out := bufio.NewWriter(conn)
	loggedIn := false
	for {
		var args []string
		select {
		case args = <-commands:
		default:
			if out.Flush() != nil {
				return
			}
			select {
			case args = <-commands:
			case <-left:
				if len(commands) == 0 {
					return
				}
				continue
			}
		}
		name := strings.ToUpper(args[0])
		switch {
		case name == "AUTH" && len(args) == 3 && args[1] == "default" && args[2] == testPassword:
			loggedIn = true
			_, _ = out.WriteString("+OK\r\n")
		case name == "AUTH":
			_, _ = out.WriteString("-WRONGPASS invalid username-password pair or user is disabled.\r\n")
		case name == "RESET" && len(args) == 1:
			loggedIn = false
			_, _ = out.WriteString("+RESET\r\n")
		case name == "QUIT":
			_, _ = out.WriteString("+OK\r\n")
			_ = out.Flush()
			return
		case !loggedIn:
			_, _ = out.WriteString("-NOAUTH Authentication required.\r\n")
		case name == "ECHO":
			_, _ = fmt.Fprintf(out, "$%d\r\n%s\r\n", len(args[1]), args[1])
		case name == "LEN":
			_, _ = fmt.Fprintf(out, ":%d\r\n", len(args[1]))
		case name == "CLIENT":
			_, _ = out.WriteString("+OK\r\n")
		case name == "BLOCK":
			_ = out.Flush()
			select {
			case <-s.unblock:
				_, _ = out.WriteString("+UNBLOCKED\r\n")
			case <-left:
				return
			}
		default:
			_, _ = out.WriteString("-ERR unknown command\r\n")
		}
	}
}

// readCommand reads one RESP or unquoted inline command and its bytes.
func readCommand(reader *bufio.Reader) (args []string, raw []byte, err error) {
	line, err := reader.ReadString('\n')
	raw = append(raw, line...)
	if err != nil {
		return nil, raw, err
	}
	if line[0] != '*' {
		return strings.Fields(line), raw, nil
	}
	var argc int
	if _, err := fmt.Sscanf(line, "*%d\r\n", &argc); err != nil || argc < 1 {
		return nil, raw, errors.New("no command")
	}
	for range argc {
		head, err := reader.ReadString('\n')
		raw = append(raw, head...)
		if err != nil {
			return nil, raw, err
		}
		var size int
		if _, err := fmt.Sscanf(head, "$%d\r\n", &size); err != nil {
			return nil, raw, err
		}
		arg := make([]byte, size+2)
		n, err := io.ReadFull(reader, arg)
		raw = append(raw, arg[:n]...)
		if err != nil {
			return nil, raw, err
		}
		args = append(args, string(arg[:size]))
	}
	return args, raw, nil
}

func echoReply(text string) string { return fmt.Sprintf("$%d\r\n%s\r\n", len(text), text) }

// passwordStaysOut fails the test if the password is anywhere but in the login
// that opens each of the store's connections, or in what the client read.
func (s *fakeStore) passwordStaysOut(t *testing.T, clientRead string) {
	t.Helper()
	for i, got := range s.connections() {
		rest, loggedIn := strings.CutPrefix(got, authFrame())
		if !loggedIn || strings.Contains(rest, testPassword) {
			t.Errorf("connection %d has the password elsewhere than in its login: %q", i+1, got)
		}
	}
	if strings.Contains(clientRead, testPassword) {
		t.Errorf("the client read the password: %q", clientRead)
	}
}

func TestInjectAuthStaysLoggedInAfterReset(t *testing.T) {
	reset, auth := respCmd("RESET"), authFrame()
	a, b := respCmd("ECHO", "a"), respCmd("ECHO", "b")
	binary := "*1\r\n$5\r\nRESET\r\n+RESET\r\n+OK\r\nRESET\r\n"
	large := strings.Repeat("v", 3*relayBufferSize) + binary
	var queued, queuedReplies strings.Builder
	for i := range 10_000 {
		queued.WriteString(respCmd("ECHO", fmt.Sprint(i)))
		queuedReplies.WriteString(echoReply(fmt.Sprint(i)))
	}
	for _, c := range []struct {
		name, send, want string
		// upstream is what each connection to the store receives.
		upstream []string
	}{
		{
			"between two commands", a + reset + b,
			echoReply("a") + "+RESET\r\n" + echoReply("b"),
			[]string{auth + a + reset + quitCommand, auth + b},
		},
		{
			"as the first command, and twice in a row", reset + reset + a,
			"+RESET\r\n+RESET\r\n" + echoReply("a"),
			[]string{auth + reset + quitCommand, auth + reset + quitCommand, auth + a},
		},
		{
			"inline, in any case", "ECHO a\r\n reset \r\nECHO b\r\n",
			echoReply("a") + "+RESET\r\n" + echoReply("b"),
			[]string{auth + "ECHO a\r\n reset \r\n" + quitCommand, auth + "ECHO b\r\n"},
		},
		{
			"with 10,000 commands on either side", queued.String() + reset + queued.String(),
			queuedReplies.String() + "+RESET\r\n" + queuedReplies.String(),
			[]string{auth + queued.String() + reset + quitCommand, auth + queued.String()},
		},
		{
			"then AUTH and HELLO with any password",
			a + reset + respCmd("AUTH", "x") + a + respCmd("AUTH", "default", "x") + reset + respCmd("HELLO", "3", "AUTH", "u", "x"),
			echoReply("a") + "+RESET\r\n+OK\r\n" + echoReply("a") + "+OK\r\n+RESET\r\n-ERR unknown command\r\n",
			[]string{auth + a + reset + quitCommand, auth + a + laterAuthCommand + reset + quitCommand, auth + respCmd("HELLO", "3")},
		},
		{
			"with an argument, which is no RESET", a + respCmd("RESET", "x") + "RESET x\r\n" + b,
			echoReply("a") + "-ERR unknown command\r\n-ERR unknown command\r\n" + echoReply("b"),
			[]string{auth + a + respCmd("RESET", "x") + "RESET x\r\n" + b},
		},
		{
			"as data, which is no RESET", respCmd("ECHO", binary) + respCmd("ECHO", large) + reset + respCmd("ECHO", binary),
			echoReply(binary) + echoReply(large) + "+RESET\r\n" + echoReply(binary),
			[]string{auth + respCmd("ECHO", binary) + respCmd("ECHO", large) + reset + quitCommand, auth + respCmd("ECHO", binary)},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := startFakeStore(t)
			budget := NewBudget(1)
			addr, _ := startProxy(t, Config{Upstream: store.addr, Password: testPassword, Budget: budget})
			conn := dialProxy(t, addr)
			_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
			go func() {
				_, _ = io.WriteString(conn, c.send)
				_ = conn.(*net.TCPConn).CloseWrite()
			}()
			got, err := io.ReadAll(conn)
			if err != nil || string(got) != c.want {
				t.Fatalf("read %.300q (%v), want %.300q", got, err, c.want)
			}
			if got := store.connections(); !slices.Equal(got, c.upstream) {
				t.Fatalf("the store received %.300q, want %.300q", got, c.upstream)
			}
			store.passwordStaysOut(t, string(got))
		})
	}
}

// Each reply reaches a client that waits for it before it sends more, on both
// sides of a RESET, and the client holds one budget slot and one connection
// throughout.
func TestInjectAuthAnswersEachCommandAroundReset(t *testing.T) {
	store := startFakeStore(t)
	budget := NewBudget(1)
	addr, _ := startProxy(t, Config{Upstream: store.addr, Password: testPassword, Budget: budget})
	conn := dialProxy(t, addr)
	for range 20 {
		for _, step := range [][2]string{
			{respCmd("ECHO", "a"), echoReply("a")}, {respCmd("RESET"), "+RESET\r\n"}, {respCmd("LEN", "abc"), ":3\r\n"}, {"AUTH x\r\n", "+OK\r\n"},
		} {
			write(t, conn, step[0])
			if err := readExact(conn, step[1]); err != nil {
				t.Fatal(err)
			}
		}
		if held, open := budget.held(), store.openConnections(); held != 1 || open != 1 {
			t.Fatalf("one client holds %d slots and %d connections", held, open)
		}
	}
}

// The listeners whose clients log themselves in, and the external one, pass a
// RESET and an AUTH on as they came: the proxy writes nothing of its own, and
// the one connection stays logged out.
func TestOnlyInjectAuthLogsInAfterReset(t *testing.T) {
	for _, mode := range []Mode{PlainPassthrough, TLSPassthrough} {
		t.Run(fmt.Sprint(mode), func(t *testing.T) {
			store := startFakeStore(t)
			addr, _ := startProxy(t, Config{Upstream: store.addr, Password: testPassword, Mode: mode})
			conn := dialProxy(t, addr)
			own := respCmd("ECHO", "a") + authFrame() + respCmd("ECHO", "a")
			after := "RESET\r\n" + respCmd("ECHO", "a") + respCmd("AUTH", "default", "wrong") + respCmd("RESET") + respCmd("AUTH", "wrong") + respCmd("ECHO", "a")
			write(t, conn, own+after)
			const noAuth, wrongPass = "-NOAUTH Authentication required.\r\n", "-WRONGPASS invalid username-password pair or user is disabled.\r\n"
			if err := readExact(conn, noAuth+"+OK\r\n"+echoReply("a")+"+RESET\r\n"+noAuth+wrongPass+"+RESET\r\n"+wrongPass+noAuth); err != nil {
				t.Fatal(err)
			}
			if got := store.connections(); len(got) != 1 || got[0] != own+after {
				t.Fatalf("the store received %q, want the client's own bytes on one connection", got)
			}
		})
	}
}

// A proxy told to stop may front a store that has come to require
// authentication, so it logs nothing in: the client reads its RESET's answer
// and is closed.
func TestADrainingProxyDoesNotLogInAfterReset(t *testing.T) {
	store := startFakeStore(t)
	addr, drain, served := drainingProxy(t, Config{Upstream: store.addr, Password: testPassword, DrainTimeout: time.Minute})
	conn := dialProxy(t, addr)
	write(t, conn, respCmd("ECHO", "a"))
	if err := readExact(conn, echoReply("a")); err != nil {
		t.Fatal(err)
	}
	drain()
	write(t, conn, respCmd("ECHO", "b"))
	if err := readExact(conn, echoReply("b")); err != nil {
		t.Fatalf("a command during the drain: %v", err)
	}
	write(t, conn, respCmd("RESET"))
	if got, err := io.ReadAll(conn); err != nil || string(got) != "+RESET\r\n" {
		t.Fatalf("read %q (%v), want RESET's reply and the close", got, err)
	}
	if n := len(store.connections()); n != 1 {
		t.Fatalf("the draining proxy opened %d connections, want the client's first alone", n)
	}
	select {
	case err := <-served:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the drain outlived its last client")
	}
}

// A store that does not log the proxy in again ends the client, which reads
// the store's maxclients refusal and nothing of any other answer.
func TestInjectAuthClosesWhenTheLoginAfterResetFails(t *testing.T) {
	for _, c := range []struct{ name, refusal, want string }{
		{"the store is full", maxClientsReply, maxClientsReply},
		{"the store refuses the login", "-WRONGPASS " + testPassword + "\r\n", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			store := startFakeStore(t, c.refusal)
			addr, _ := startProxy(t, Config{Upstream: store.addr, Password: testPassword})
			conn := dialProxy(t, addr)
			write(t, conn, respCmd("ECHO", "a")+respCmd("RESET")+respCmd("ECHO", "b"))
			if err := readExact(conn, echoReply("a")); err != nil {
				t.Fatal(err)
			}
			// The close may arrive as a reset while a command is unread.
			if got, _ := io.ReadAll(conn); string(got) != c.want {
				t.Fatalf("read %q, want %q", got, c.want)
			}
		})
	}
}

// A blocking command ahead of a RESET finishes first, and the replies before
// it do not wait for it.
func TestInjectAuthResetWaitsForABlockedCommand(t *testing.T) {
	store := startFakeStore(t)
	addr, _ := startProxy(t, Config{Upstream: store.addr, Password: testPassword})
	conn := dialProxy(t, addr)
	// The last reply before the block starts as RESET's does.
	write(t, conn, respCmd("ECHO", "a")+respCmd("AUTH", "x")+respCmd("BLOCK")+respCmd("RESET")+respCmd("ECHO", "b"))
	if err := readExact(conn, echoReply("a")+"+OK\r\n"); err != nil {
		t.Fatalf("the replies ahead of the blocked command: %v", err)
	}
	_ = conn.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	if n, err := conn.Read(make([]byte, 1)); n != 0 || err == nil {
		t.Fatal("a reply overtook the blocked command")
	}
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	close(store.unblock)
	if err := readExact(conn, "+UNBLOCKED\r\n+RESET\r\n"+echoReply("b")); err != nil {
		t.Fatal(err)
	}
}

// A client that leaves while a command blocks ahead of its RESET takes the
// command with it, and gives its slot back.
func TestInjectAuthClientLeavesBeforeItsReset(t *testing.T) {
	store := startFakeStore(t)
	budget := NewBudget(1)
	addr, _ := startProxy(t, Config{Upstream: store.addr, Password: testPassword, Budget: budget})
	conn := dialProxy(t, addr)
	write(t, conn, respCmd("ECHO", "a")+respCmd("BLOCK")+respCmd("RESET")+respCmd("ECHO", "b"))
	if err := readExact(conn, echoReply("a")); err != nil {
		t.Fatal(err)
	}
	_ = conn.Close()
	for deadline := time.Now().Add(2 * time.Second); budget.held() != 0 || store.openConnections() != 0; time.Sleep(5 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("after the client left, %d slots and %d connections are held", budget.held(), store.openConnections())
		}
	}
}

// What the proxy cannot read as a command reaches Valkey, whose protocol error
// it is, as it came: nothing behind it is taken for AUTH or RESET.
func TestInjectAuthPassesOnWhatItCannotRead(t *testing.T) {
	behind := respCmd("RESET") + respCmd("AUTH", "x")
	for _, bad := range []string{
		"*x\r\n", "*+1\r\n$5\r\nRESET\r\n", "*1\n$5\r\nRESET\r\n", "*2\r\n$4\r\nAUTH\r\n:1\r\n", "*1\r\n$-1\r\n", "*2\r\n$4\r\nECHO\r\n$x\r\n",
		strings.Repeat("x", relayBufferSize+1) + "\r\n",
	} {
		t.Run(fmt.Sprintf("%.24q", bad), func(t *testing.T) {
			want := respCmd("ECHO", "a") + bad + behind
			upstream, finish := scriptedUpstream(t, func(conn net.Conn) error {
				if err := readExact(conn, authFrame()); err != nil {
					return err
				}
				if _, err := io.WriteString(conn, "+OK\r\n"); err != nil {
					return err
				}
				return readExact(conn, want)
			})
			addr, _ := startProxy(t, Config{Upstream: upstream, Password: testPassword})
			write(t, dialProxy(t, addr), want)
			finish()
		})
	}
}

// Whatever the commands and however their bytes are split on the way, the
// store receives each command once, in order, as the client sent it, and the
// client each reply.
func TestInjectAuthReadsCommandsHoweverTheyAreSplit(t *testing.T) {
	seed := uint64(time.Now().UnixNano())
	random := rand.New(rand.NewPCG(seed, 0))
	t.Logf("seed %d", seed)
	for range 40 {
		var send, want strings.Builder
		upstream := []string{authFrame()}
		sent := false
		for range 1 + random.IntN(40) {
			command, reply := "", ""
			switch random.IntN(8) {
			case 0:
				command, reply = respCmd("RESET"), "+RESET\r\n"
				upstream[len(upstream)-1] += command + quitCommand
				upstream = append(upstream, authFrame())
				sent = false
			case 1:
				command, reply = respCmd("AUTH", "default", strings.Repeat("p", random.IntN(100))), "+OK\r\n"
				if sent {
					upstream[len(upstream)-1] += laterAuthCommand
				}
			case 2:
				command = []string{"\r\n", "*0\r\n", "  \r\n"}[random.IntN(3)]
			case 3:
				command, reply = "ECHO inline\n", echoReply("inline")
				upstream[len(upstream)-1] += command
				sent = true
			default:
				value := strings.Repeat("*1\r\n$5\r\nRESET\r\n", random.IntN(5))
				if random.IntN(10) == 0 {
					value = strings.Repeat("v", random.IntN(5*relayBufferSize))
				}
				command, reply = respCmd("LEN", value), fmt.Sprintf(":%d\r\n", len(value))
				upstream[len(upstream)-1] += command
				sent = true
			}
			send.WriteString(command)
			want.WriteString(reply)
		}
		store := startFakeStore(t)
		addr, _ := startProxy(t, Config{Upstream: store.addr, Password: testPassword})
		conn := dialProxy(t, addr)
		_ = conn.SetDeadline(time.Now().Add(30 * time.Second))
		go func() {
			for rest := send.String(); rest != ""; {
				n := min(len(rest), 1+random.IntN([]int{3, 200, 40_000}[random.IntN(3)]))
				_, _ = io.WriteString(conn, rest[:n])
				rest = rest[n:]
			}
			_ = conn.(*net.TCPConn).CloseWrite()
		}()
		got, err := io.ReadAll(conn)
		if err != nil || string(got) != want.String() {
			t.Fatalf("read %.300q (%v), want %.300q", got, err, want.String())
		}
		if got := store.connections(); !slices.Equal(got, upstream) {
			t.Fatalf("the store received %.300q, want %.300q", got, upstream)
		}
	}
}

// Only RESET's and QUIT's replies at the very end are kept from the client,
// however the replies are split.
func TestCopyUntilReset(t *testing.T) {
	for _, c := range []struct {
		replies, want string
		reset         bool
	}{
		{"+RESET\r\n+OK\r\n", "", true},
		{"$3\r\nabc\r\n+RESET\r\n+OK\r\n", "$3\r\nabc\r\n", true},
		{"$15\r\n+RESET\r\n+OK\r\n\r\n+RESET\r\n+OK\r\n", "$15\r\n+RESET\r\n+OK\r\n\r\n", true},
		{"+RESET\r\n+RESET\r\n+OK\r\n", "+RESET\r\n", true},
		// The store ended before it came to the RESET: the client reads what
		// there is, and is closed.
		{"", "", false},
		{"+OK\r\n", "+OK\r\n", false},
		{"+RESET\r\n", "+RESET\r\n", false},
		{"-ERR can only reset normal client connections\r\n+OK\r\n", "-ERR can only reset normal client connections\r\n+OK\r\n", false},
	} {
		for size := 1; size <= max(1, len(c.replies)); size++ {
			var got strings.Builder
			if reset := copyUntilReset(&got, &chunks{data: c.replies, size: size}); reset != c.reset || got.String() != c.want {
				t.Fatalf("%q in reads of %d: client read %q, reset=%v", c.replies, size, got.String(), reset)
			}
		}
	}
}

// chunks reads data at most size bytes at a time.
type chunks struct {
	data string
	size int
}

func (c *chunks) Read(p []byte) (int, error) {
	if c.data == "" {
		return 0, io.EOF
	}
	n := copy(p[:min(len(p), c.size)], c.data)
	c.data = c.data[n:]
	return n, nil
}
