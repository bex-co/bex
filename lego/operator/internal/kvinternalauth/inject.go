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
	"context"
	"errors"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

// A client of an InjectAuth listener is Valkey's default user without a
// password (w6/m809, w8-routine/623), though the store's own has one. So the
// proxy reads the client's commands, by their lengths alone, for the three
// that tell the two apart:
//
//   - AUTH, with any credentials, answers +OK;
//   - HELLO … AUTH goes on without its AUTH option;
//   - RESET logs the store's connection out, so the proxy goes on over a new
//     one, which is in the state RESET asks for.
//
// The password is written only by connect, as the first bytes of a connection
// the client has sent nothing on. It never goes in among the client's own
// bytes: if the proxy and Valkey ever disagreed there on where a command ends,
// Valkey would store it as the client's data.

const (
	// laterAuthCommand takes the place of an AUTH that follows other commands,
	// so that Valkey answers +OK in its turn among the replies, and +QUEUED in
	// a MULTI. It turns off what is off unless the client asked for it. Valkey
	// has it since 7.2.
	laterAuthCommand = "*3\r\n$6\r\nCLIENT\r\n$8\r\nNO-TOUCH\r\n$3\r\nOFF\r\n"
	quitCommand      = "*1\r\n$4\r\nQUIT\r\n"

	okReply    = "+OK\r\n"
	resetReply = "+RESET\r\n"
	// resetEnding is how a store ends a connection that sent RESET and QUIT.
	resetEnding = resetReply + okReply
)

// relayBufferSize is the size of each of a relayBuffer's two buffers.
const relayBufferSize = 16 << 10

// relayBuffer is what a client's commands pass through. An idle client holds
// none: the proxy's memory limit leaves no room for one each
// (kvInternalProxyMemoryLimit).
type relayBuffer struct {
	in  *bufio.Reader
	out *bufio.Writer
	// raw is what was read of a command and not yet written to out.
	raw bytes.Buffer
}

var relayBuffers = sync.Pool{New: func() any {
	return &relayBuffer{in: bufio.NewReaderSize(nil, relayBufferSize), out: bufio.NewWriterSize(nil, relayBufferSize)}
}}

// injected is one client of an InjectAuth listener and the upstream
// connection it is on.
type injected struct {
	client   net.Conn
	upstream net.Conn
	// sent is whether this upstream has been sent any of the client's
	// commands, and so may owe a reply.
	sent bool
	*relayBuffer
	// first is the byte that ended the client's idle wait, until Read.
	first  [1]byte
	unread bool
}

// relayInjected relays client over upstream, and over a new logged-in
// connection after each RESET. RESET is answered once that connection is
// there. A draining proxy logs nothing in, since the store may have come to
// require authentication (cutStaleKeyValueProxyClients): it answers the RESET
// and closes the client, which has nothing else under way.
func relayInjected(ctx context.Context, client, upstream net.Conn, config Config) {
	c := &injected{client: client}
	defer c.release()
	for c.relay(ctx, upstream) {
		if draining(config.Drain) {
			_, _ = io.WriteString(client, resetReply)
			return
		}
		if upstream = connectFor(ctx, client, config); upstream == nil {
			return
		}
		if _, err := io.WriteString(client, resetReply); err != nil {
			_ = upstream.Close()
			return
		}
	}
}

// relay relays the client over upstream until either ends, which closes both,
// or until the client's RESET, when it returns true. The client then has every
// reply but RESET's own.
func (c *injected) relay(ctx context.Context, upstream net.Conn) bool {
	c.upstream, c.sent = upstream, false
	defer func() { _ = upstream.Close() }()
	stop := context.AfterFunc(ctx, func() { _ = upstream.Close() })
	defer stop()
	holding, done := make(chan struct{}), make(chan struct{})
	hold := sync.OnceFunc(func() { close(holding) })
	go func() {
		defer close(done)
		c.commands(holding)
	}()
	_, err := io.Copy(c.client, upstream)
	reset := false
	// Only commands sets a read deadline, before it sends a RESET.
	if errors.Is(err, os.ErrDeadlineExceeded) {
		_ = upstream.SetReadDeadline(time.Time{})
		hold()
		reset = copyUntilReset(c.client, upstream)
	}
	if !reset {
		_ = c.client.Close()
		_ = upstream.Close()
		hold()
		<-done
		return false
	}
	// commands is reading ahead: call it back.
	_ = c.client.SetReadDeadline(time.Unix(1, 0))
	<-done
	_ = c.client.SetReadDeadline(time.Time{})
	return true
}

// commands sends the client's commands to the upstream until the client ends
// or sends RESET. Behind a RESET it sends QUIT, and nothing more: Valkey closes
// the connection once it has written every reply up to QUIT's, however long a
// blocking command ahead of the RESET takes. Closing the writing side instead
// would make it drop the replies it has not written yet. The two go out once
// holding is closed, when relay looks for their replies.
func (c *injected) commands(holding <-chan struct{}) {
	reset, err := c.forward()
	if reset {
		_ = c.upstream.SetReadDeadline(time.Unix(1, 0))
		<-holding
		if _, err = io.WriteString(c.upstream, c.raw.String()+quitCommand); err == nil {
			err = c.readAhead()
		}
		if err == nil {
			return
		}
	}
	endCommands(c.upstream, err)
}

// readAhead reads what the client sends behind its RESET, as far as the buffer
// holds it, and returns nil once that is full or relay calls it back. It is
// there to see the client leave, which ends a command that blocks ahead of the
// RESET.
func (c *injected) readAhead() error {
	for {
		_, err := c.in.Peek(c.in.Buffered() + 1)
		if errors.Is(err, bufio.ErrBufferFull) || errors.Is(err, os.ErrDeadlineExceeded) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

// forward sends the client's commands to the upstream until the client ends or
// sends RESET, which is left in raw.
func (c *injected) forward() (reset bool, err error) {
	c.acquire()
	for {
		if err := c.await(); err != nil {
			return false, err
		}
		args, err := c.next()
		if err != nil {
			// The client ended, or sent what Valkey must judge: the rest goes
			// on as it comes.
			if err := c.sendRaw(); err != nil {
				return false, err
			}
			if err := c.out.Flush(); err != nil {
				return false, err
			}
			_, err := io.Copy(c.upstream, c.in)
			return false, err
		}
		if args == nil {
			continue
		}
		switch name := strings.ToUpper(string(args[0])); {
		case name == "AUTH" && (len(args) == 2 || len(args) == 3):
			if c.sent {
				err = c.send([]byte(laterAuthCommand))
			} else {
				// No reply is on its way, so this one is in its turn.
				_, err = io.WriteString(c.client, okReply)
			}
		case name == "RESET" && len(args) == 1:
			return true, c.out.Flush()
		default:
			if rewritten, ok := stripHelloAuth(args); ok {
				err = c.send(encodeRESPCommand(rewritten))
			} else {
				err = c.sendRaw()
			}
		}
		if err != nil {
			return false, err
		}
	}
}

// next reads the client's next command. AUTH, HELLO and RESET are returned,
// with their bytes in raw. Any other is sent on as it is read, and an empty
// one dropped, since Valkey answers none; both return nil. After an error, raw
// and in hold what was read and not sent.
func (c *injected) next() ([][]byte, error) {
	c.raw.Reset()
	first, err := c.in.Peek(1)
	if err != nil {
		return nil, err
	}
	if first[0] != '*' {
		return c.inline()
	}
	argc, err := c.length('*')
	if err != nil {
		return nil, err
	}
	if argc <= 0 {
		c.raw.Reset()
		return nil, nil
	}
	var args [][]byte
	// Past Valkey's own bounds for a client that has not authenticated, AUTH
	// and HELLO are Valkey's to answer too.
	ordinary := argc > maxRefusedArgs
	for i := range argc {
		size, err := c.length('$')
		if err != nil {
			return nil, err
		}
		if i == 0 && size <= len("RESET") {
			name, err := c.in.Peek(size)
			if err != nil {
				return nil, err
			}
			ordinary = ordinary || !readsCommand(name)
		} else if i == 0 || size > maxRefusedArgBytes {
			ordinary = true
		}
		if ordinary {
			args = nil
			if err := c.sendRaw(); err != nil {
				return nil, err
			}
			if err := c.sendNext(size + len("\r\n")); err != nil {
				return nil, err
			}
			continue
		}
		arg := make([]byte, size+len("\r\n"))
		n, err := io.ReadFull(c.in, arg)
		c.raw.Write(arg[:n])
		if err != nil {
			return nil, err
		}
		args = append(args, arg[:size])
	}
	return args, nil
}

// inline is next for an inline command.
func (c *injected) inline() ([][]byte, error) {
	line, err := c.line()
	if err != nil {
		return nil, err
	}
	args, err := splitInlineArgs(line)
	switch {
	case err == nil && len(args) == 0:
		c.raw.Reset()
		return nil, nil
	case err == nil && readsCommand(args[0]):
		return args, nil
	}
	return nil, c.sendRaw()
}

// readsCommand reports whether the proxy reads the command named name rather
// than sending it on.
func readsCommand(name []byte) bool {
	return bytes.EqualFold(name, []byte("AUTH")) || bytes.EqualFold(name, []byte("HELLO")) || bytes.EqualFold(name, []byte("RESET"))
}

// length reads the line of a RESP command that gives a count or a size after
// kind, as strictly as Valkey does.
func (c *injected) length(kind byte) (int, error) {
	line, err := c.line()
	if err != nil {
		return 0, err
	}
	digits, ended := bytes.CutSuffix(line, []byte("\r\n"))
	if !ended || len(digits) < 2 || digits[0] != kind || digits[1] == '+' {
		return 0, errRefusedCommand
	}
	n, err := strconv.Atoi(string(digits[1:]))
	if err != nil || n < 0 && kind == '$' {
		return 0, errRefusedCommand
	}
	return n, nil
}

// line reads one line into raw and returns it until the next read.
func (c *injected) line() ([]byte, error) {
	line, err := c.in.ReadSlice('\n')
	c.raw.Write(line)
	if errors.Is(err, bufio.ErrBufferFull) {
		return nil, errRefusedCommand
	}
	return line, err
}

func (c *injected) send(data []byte) error {
	c.sent = true
	_, err := c.out.Write(data)
	return err
}

func (c *injected) sendRaw() error {
	if c.raw.Len() == 0 {
		return nil
	}
	err := c.send(c.raw.Bytes())
	c.raw.Reset()
	return err
}

// sendNext sends the client's next n bytes on as they come. What is not read
// yet of a large value goes from socket to socket.
func (c *injected) sendNext(n int) error {
	for n > 0 {
		if c.in.Buffered() == 0 && n > relayBufferSize {
			if err := c.out.Flush(); err != nil {
				return err
			}
			_, err := io.CopyN(c.upstream, c.client, int64(n))
			return err
		}
		chunk, err := c.in.Peek(min(n, max(1, c.in.Buffered())))
		if err != nil {
			return err
		}
		if err := c.send(chunk); err != nil {
			return err
		}
		n -= len(chunk)
		_, _ = c.in.Discard(len(chunk))
	}
	return nil
}

// await returns once the client has sent something more. Until then it holds
// no buffer.
func (c *injected) await() error {
	if c.in.Buffered() > 0 {
		return nil
	}
	if err := c.out.Flush(); err != nil {
		return err
	}
	c.release()
	_, err := c.client.Read(c.first[:])
	c.acquire()
	c.unread = err == nil
	return err
}

// Read is the source of in: the client, once it has every command read so far.
func (c *injected) Read(p []byte) (int, error) {
	if c.unread {
		c.unread = false
		return copy(p, c.first[:]), nil
	}
	if err := c.out.Flush(); err != nil {
		return 0, err
	}
	return c.client.Read(p)
}

// acquire gives the client a buffer writing to its upstream. One it holds
// keeps the commands read behind a RESET.
func (c *injected) acquire() {
	if c.relayBuffer == nil {
		c.relayBuffer = relayBuffers.Get().(*relayBuffer)
		c.in.Reset(c)
	}
	c.out.Reset(c.upstream)
}

func (c *injected) release() {
	if c.relayBuffer == nil {
		return
	}
	// A pooled buffer refers to no client, and keeps no oversized raw.
	c.in.Reset(nil)
	c.out.Reset(nil)
	if c.raw.Cap() > relayBufferSize {
		c.raw = bytes.Buffer{}
	}
	relayBuffers.Put(c.relayBuffer)
	c.relayBuffer = nil
}

// copyUntilReset copies the replies upstream still owes to client, and reports
// whether they ended as RESET and QUIT do. The client gets neither of those
// two: RESET's is relayInjected's to give, and it never sent the QUIT. Any
// other reply it gets as it comes, since one behind it may be blocked.
func copyUntilReset(client io.Writer, upstream io.Reader) bool {
	buf := make([]byte, relayBufferSize)
	held := 0
	for {
		n, err := upstream.Read(buf[held:])
		n += held
		held = endingLength(buf[:n])
		ended := errors.Is(err, io.EOF) && held == len(resetEnding)
		if err != nil && !ended {
			held = 0
		}
		if _, err := client.Write(buf[:n-held]); err != nil {
			return false
		}
		if err != nil {
			return ended
		}
		copy(buf, buf[n-held:n])
	}
}

// endingLength is the length of the longest start of resetEnding that data
// ends with.
func endingLength(data []byte) int {
	for n := min(len(data), len(resetEnding)); n > 0; n-- {
		if bytes.HasSuffix(data, []byte(resetEnding[:n])) {
			return n
		}
	}
	return 0
}
