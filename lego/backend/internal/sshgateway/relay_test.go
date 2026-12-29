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

package sshgateway

import (
	"crypto/tls"
	"io"
	"net"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"testing/synctest"
	"time"
)

// tcpPair is both ends of a loopback connection.
func tcpPair(t *testing.T) (near, far *net.TCPConn) {
	t.Helper()
	l, err := net.ListenTCP("tcp", &net.TCPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	near, err = net.DialTCP("tcp", nil, l.Addr().(*net.TCPAddr))
	if err != nil {
		t.Fatal(err)
	}
	far, err = l.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = near.Close(), far.Close() })
	return near, far
}

func unsentBound(t *testing.T, conn *net.TCPConn) (bound int) {
	t.Helper()
	raw, err := conn.SyscallConn()
	if err != nil {
		t.Fatal(err)
	}
	if err := raw.Control(func(fd uintptr) {
		bound, err = syscall.GetsockoptInt(int(fd), syscall.IPPROTO_TCP, tcpNotsentLowat)
	}); err != nil {
		t.Fatal(err)
	}
	return bound
}

// A tunnel leaves the bytes a paused side has not taken with their sender, on
// both of its sockets and through the layers over them.
func TestSpliceBoundsWhatBothSocketsKeepUnsent(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("TCP_NOTSENT_LOWAT is set on Linux only")
	}
	client, clientPeer := tcpPair(t)
	upstream, upstreamPeer := tcpPair(t)
	layered := tls.Client(client, &tls.Config{ServerName: "unused.example.com"}) // read and written below TLS
	done := make(chan struct{})
	go func() {
		defer close(done)
		Splice(struct {
			net.Conn
			netConner
		}{client, layered}, client, upstream, upstream, time.Minute)
	}()
	go func() { _, _ = io.WriteString(upstreamPeer, "hello") }()
	if _, err := io.ReadFull(clientPeer, make([]byte, 5)); err != nil {
		t.Fatal(err)
	}
	for name, conn := range map[string]*net.TCPConn{"client": client, "upstream": upstream} {
		if got := unsentBound(t, conn); got != maxUnsent {
			t.Errorf("the %s socket keeps up to %d bytes unsent, want %d", name, got, maxUnsent)
		}
	}
	_ = upstreamPeer.Close()
	<-done
}

type netConner interface{ NetConn() net.Conn }

// Bytes read through the watch, or a Touch, put the idle timeout off; it
// expires one idle timeout after the last of them.
func TestIdleWatchExpiresOneIdleTimeoutAfterBytesLastMoved(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		expired := make(chan time.Duration, 2)
		watch := WatchIdle(time.Minute, func() { expired <- time.Since(start) })
		defer watch.Stop()
		reader := watch.Reader(strings.NewReader("ab"))

		time.Sleep(50 * time.Second)
		watch.Touch()
		time.Sleep(50 * time.Second)
		if _, err := io.ReadFull(reader, make([]byte, 1)); err != nil {
			t.Fatal(err)
		}
		time.Sleep(59 * time.Second)
		synctest.Wait()
		if len(expired) != 0 {
			t.Fatalf("expired at %s, while bytes moved within the idle timeout", <-expired)
		}
		// A read that returns no bytes is not traffic.
		_, _ = reader.Read(nil)
		if got := <-expired; got != 160*time.Second {
			t.Fatalf("expired at %s, want 2m40s (one minute after the read at 1m40s)", got)
		}
		time.Sleep(time.Hour)
		synctest.Wait()
		if len(expired) != 0 {
			t.Fatal("expired twice")
		}
	})
}

func TestIdleWatchStoppedNeverExpires(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		expired := false
		watch := WatchIdle(time.Second, func() { expired = true })
		time.Sleep(500 * time.Millisecond)
		watch.Stop()
		time.Sleep(time.Hour)
		synctest.Wait()
		if expired {
			t.Fatal("a stopped watch expired")
		}
	})
}
