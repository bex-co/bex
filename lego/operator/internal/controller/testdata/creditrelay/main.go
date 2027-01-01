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

// Command creditrelay stands beside an edge container, in its network, for a
// test whose client reads nothing or slowly (unreadDialer). It reads from the
// edge only what the client has asked for, so nothing on the way from the
// container to the client, Docker's proxy among it, takes bytes the client has
// not.
//
//	creditrelay <listen address> <edge address>
//
// The client sends frames: 'w', a big-endian uint32 and that many bytes for
// the edge, or 'r' and a uint32, the bytes it will take from the edge.
// What the edge sends comes back as it is.
package main

import (
	"encoding/binary"
	"io"
	"log"
	"net"
	"os"
	"syscall"
)

func main() {
	l, err := net.Listen("tcp", os.Args[1])
	if err != nil {
		log.Fatal(err)
	}
	log.Print("listening")
	for {
		client, err := l.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go relay(client, os.Args[2])
	}
}

func relay(client net.Conn, addr string) {
	defer func() { _ = client.Close() }()
	// The socket holds little that is not read. The buffer is set before it
	// connects: a window it has offered is not taken back.
	small := net.Dialer{Control: func(_, _ string, raw syscall.RawConn) error {
		var err error
		if ctlErr := raw.Control(func(fd uintptr) {
			err = syscall.SetsockoptInt(int(fd), syscall.SOL_SOCKET, syscall.SO_RCVBUF, 16<<10)
		}); ctlErr != nil {
			return ctlErr
		}
		return err
	}}
	edge, err := small.Dial("tcp", addr)
	if err != nil {
		log.Print(err)
		return
	}
	defer func() { _ = edge.Close() }()
	credits := make(chan int64, 1<<16)
	go func() {
		defer func() { _ = edge.Close() }() // ends a read the client waits for no more
		defer close(credits)
		for {
			var frame [5]byte
			if _, err := io.ReadFull(client, frame[:]); err != nil {
				return
			}
			n := int64(binary.BigEndian.Uint32(frame[1:]))
			if frame[0] == 'r' {
				credits <- n
			} else if _, err := io.CopyN(edge, client, n); err != nil {
				return
			}
		}
	}()
	for n := range credits {
		// Plain reads: the kernel's splice would take more off the socket.
		if _, err := io.CopyN(struct{ io.Writer }{client}, struct{ io.Reader }{edge}, n); err != nil {
			return
		}
	}
}
