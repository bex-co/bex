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

package main

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/bex-co/bex/lego/operator/internal/sniproxy"
)

// w6/m457: before, every database's external clients stopped at 64 per
// resource and 256 per workspace, and the 65th read a dropped connection. A
// route now admits twice its server's limit, so PostgreSQL itself refuses the
// client past its max_connections.

// sslBackend stands in for CNPG: it answers the proxied SSLRequest with 'S' and
// then holds the connection, counting every dial the proxy makes.
func sslBackend(t *testing.T) (addr string, dials *atomic.Int64) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	dials = new(atomic.Int64)
	var mu sync.Mutex
	var held []net.Conn
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			dials.Add(1)
			mu.Lock()
			held = append(held, conn)
			mu.Unlock()
			go func() {
				request := make([]byte, 8)
				if _, err := io.ReadFull(conn, request); err == nil {
					_, _ = conn.Write([]byte{sslByte})
				}
				_, _ = io.Copy(io.Discard, conn)
			}()
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		mu.Lock()
		defer mu.Unlock()
		for _, conn := range held {
			_ = conn.Close()
		}
	})
	return ln.Addr().String(), dials
}

// dialThroughProxy speaks the libpq preamble to the proxy up to the TLS
// ClientHello, after which the proxy either dials the backend or sheds.
func dialThroughProxy(t *testing.T, proxy, sni string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", proxy)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	sslRequest := make([]byte, 8)
	binary.BigEndian.PutUint32(sslRequest[0:4], uint32(sslRequestLen))
	binary.BigEndian.PutUint32(sslRequest[4:8], uint32(sslRequestMagic))
	if _, err := conn.Write(sslRequest); err != nil {
		t.Fatal(err)
	}
	reply := make([]byte, 1)
	_ = conn.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadFull(conn, reply); err != nil || reply[0] != sslByte {
		t.Fatalf("SSLRequest answer = %v, %v", reply, err)
	}
	_ = conn.SetReadDeadline(time.Time{})
	if _, err := conn.Write(buildClientHello(sni)); err != nil {
		t.Fatal(err)
	}
	return conn
}

// waitForDials waits until the backend has been dialed want times in all.
func waitForDials(t *testing.T, dials *atomic.Int64, want int64) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for dials.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("backend dials = %d, want %d: a client was shed, or its dial failed", dials.Load(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// requireShed reads the proxy's answer to a client it must shed: the
// connection closed at once (the stub backend never answers, so a relayed
// client would read nothing until the deadline).
func requireShed(t *testing.T, conn net.Conn) {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, err := conn.Read(make([]byte, 1))
	var timeout net.Error
	if errors.As(err, &timeout) && timeout.Timeout() {
		t.Fatal("the proxy relayed a client it should have shed")
	}
}

// routeEdge serves pg-sni-proxy for databases under limiter, every route
// ending at one stub backend whose dials it counts.
type routeEdge struct {
	addr     string
	router   *dbRouter
	backend  string
	dials    *atomic.Int64
	registry *prometheus.Registry
}

func newRouteEdge(t *testing.T, limiter *sniproxy.Limiter, databases ...*sniproxy.Database) routeEdge {
	t.Helper()
	edge := routeEdge{router: newRouter("db.bex.co"), registry: prometheus.NewRegistry()}
	edge.backend, edge.dials = sslBackend(t)
	for _, db := range databases {
		edge.set(t, db)
	}
	meter := sniproxy.NewByteMeter(edge.registry, "pg_proxy", "postgres")
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	edge.addr = ln.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(func() { cancel(); _ = ln.Close() })
	go sniproxy.Serve(ctx, ln, limiter, meter, sniproxy.Drain{}, func(conn net.Conn) {
		handleConn(conn, edge.router, meter, nil, limiter, nil, 0, 0, testLogger{})
	}, nil)
	return edge
}

// set applies db to the routing table, as its watch event does.
func (e routeEdge) set(t *testing.T, db *sniproxy.Database) {
	t.Helper()
	if err := e.router.Set(db); err != nil {
		t.Fatal(err)
	}
	e.router.mu.Lock()
	defer e.router.mu.Unlock()
	for _, routes := range e.router.hosts {
		for i := range routes {
			routes[i].backend = e.backend
		}
	}
}

// TestARouteAdmitsTwiceItsPlansLimitAndShedsOnlyBeyond drives a basic-256mb
// database (Render's 100 connections) through handleConn: 200 clients reach the
// backend, the 201st is shed without a dial and metered as reason=resource,
// the same database's pooled hostname and another tenant's database still
// admit, and a client that leaves frees its slot.
func TestARouteAdmitsTwiceItsPlansLimitAndShedsOnlyBeyond(t *testing.T) {
	// The shipped process caps, so the test also proves none of them binds
	// below a route's capacity for one client address.
	limiter := sniproxy.NewLimiter(defaultMaxConns, defaultMaxConnsPerSource)
	limiter.SetWorkspaceLimit(defaultMaxConnsPerWorkspace)
	limiter.SetHandshakeLimit(defaultMaxHandshakesPerNetwork)
	edge := newRouteEdge(t, limiter,
		&sniproxy.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "mydb", Namespace: "tea-one"},
			Spec:       sniproxy.DatabaseSpec{Public: true, Plan: "basic-256mb", Pooler: true},
		},
		&sniproxy.Database{
			ObjectMeta: metav1.ObjectMeta{Name: "other", Namespace: "tea-two"},
			Spec:       sniproxy.DatabaseSpec{Public: true, Plan: "basic-256mb"},
		},
	)
	proxy, dials := edge.addr, edge.dials

	const capacity = 200 // twice Render's 100 for basic-256mb
	admitted := make([]net.Conn, 0, capacity)
	for range capacity {
		admitted = append(admitted, dialThroughProxy(t, proxy, "mydb.db.bex.co"))
	}
	waitForDials(t, dials, capacity)
	requireShed(t, dialThroughProxy(t, proxy, "mydb.db.bex.co"))
	if got := dials.Load(); got != capacity {
		t.Fatalf("the shed client was dialed: backend dials = %d", got)
	}
	if got := rejectedCount(t, edge.registry, sniproxy.ScopeResource); got != 1 {
		t.Fatalf("resource rejections = %v, want 1", got)
	}
	for i, sni := range []string{"mydb-pool.db.bex.co", "other.db.bex.co"} {
		dialThroughProxy(t, proxy, sni)
		waitForDials(t, dials, capacity+int64(i)+1)
	}

	_ = admitted[0].Close()
	deadline := time.Now().Add(3 * time.Second)
	for {
		release, shed := limiter.AcquireRoute("tea-one", "tea-one/mydb/mydb", capacity)
		if shed == "" {
			release()
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a client that left still holds its route slot")
		}
		time.Sleep(10 * time.Millisecond)
	}
	dialThroughProxy(t, proxy, "mydb.db.bex.co")
	waitForDials(t, dials, capacity+3)
}

// workspaceDatabase is a pooled database whose workspace label is workspace,
// or that has none.
func workspaceDatabase(name, namespace, workspace string) *sniproxy.Database {
	db := &sniproxy.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
		Spec:       sniproxy.DatabaseSpec{Public: true, Plan: "basic-256mb", Pooler: true},
	}
	if workspace != "" {
		db.Labels = map[string]string{"bex.co/tenant": workspace}
	}
	return db
}

// TestAWorkspaceAtItsCapLeavesOthersTheirs drives a process that takes 8
// connections and gives one workspace 4 of them. The workspace's databases
// share the 4, whichever hostname a client dials and with or without the
// workspace's label. The fifth client is shed without a dial, and another
// workspace's client is relayed.
func TestAWorkspaceAtItsCapLeavesOthersTheirs(t *testing.T) {
	const share = 4
	limiter := sniproxy.NewLimiter(2*share, 0)
	limiter.SetWorkspaceLimit(share)
	edge := newRouteEdge(t, limiter,
		workspaceDatabase("mydb", "tea-one", "tea-one"),
		workspaceDatabase("unlabeled", "tea-one", ""),
		workspaceDatabase("elsewhere", "default", "tea-one"),
		workspaceDatabase("other", "tea-two", "tea-two"),
	)
	for i, host := range []string{"mydb-pool", "mydb", "unlabeled", "elsewhere"} {
		dialThroughProxy(t, edge.addr, host+".db.bex.co")
		waitForDials(t, edge.dials, int64(i)+1)
	}
	for _, host := range []string{"mydb-pool", "mydb-pool", "mydb-pool", "mydb-pool", "unlabeled", "elsewhere"} {
		requireShed(t, dialThroughProxy(t, edge.addr, host+".db.bex.co"))
	}
	if got := edge.dials.Load(); got != share {
		t.Fatalf("a shed client was dialed: backend dials = %d, want %d", got, share)
	}
	if got := rejectedCount(t, edge.registry, sniproxy.ScopeWorkspace); got != 6 {
		t.Fatalf("workspace rejections = %v, want 6", got)
	}
	dialThroughProxy(t, edge.addr, "other.db.bex.co")
	waitForDials(t, edge.dials, share+1)
}

// TestAnOpenConnectionStaysWithTheWorkspaceItCameUnder: a database can move to
// another workspace while its connections are open. Those stay the first
// workspace's until they end, so the new one has its whole share, and an old
// connection that ends frees a slot of the first alone.
func TestAnOpenConnectionStaysWithTheWorkspaceItCameUnder(t *testing.T) {
	const share = 2
	limiter := sniproxy.NewLimiter(0, 0)
	limiter.SetWorkspaceLimit(share)
	edge := newRouteEdge(t, limiter, workspaceDatabase("mydb", "tea-one", "tea-one"))
	var old [share]net.Conn
	for i := range old {
		old[i] = dialThroughProxy(t, edge.addr, "mydb.db.bex.co")
	}
	waitForDials(t, edge.dials, share)

	edge.set(t, workspaceDatabase("mydb", "tea-one", "tea-two"))
	for range share {
		dialThroughProxy(t, edge.addr, "mydb.db.bex.co")
	}
	waitForDials(t, edge.dials, 2*share)

	_ = old[0].Close()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, shed := limiter.AcquireRoute("tea-one", "tea-one/probe", 0); shed == "" {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a connection that ended still holds a slot of the workspace it came under")
		}
		time.Sleep(10 * time.Millisecond)
	}
	if _, shed := limiter.AcquireRoute("tea-two", "tea-two/probe", 0); shed != sniproxy.ScopeWorkspace {
		t.Fatal("the connection that ended freed a slot of a workspace that never held it")
	}
}
