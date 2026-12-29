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

package postgres

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"errors"
	"log"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphql-go/graphql"
	"github.com/jackc/pgx/v5/pgproto3"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	"github.com/bex-co/bex/lego/backend/internal/id"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// tlsPostgresServer is a PostgreSQL that serves TLS: each connection is
// presented the next of its certificates, the last one from then on, and one
// that goes on is asked for its password and closed. It records what the
// clients sent.
type tlsPostgresServer struct {
	addr string

	mu          sync.Mutex
	certs       []tls.Certificate
	sslRequests int
	startups    int
	names       []string // the server name each session start asked for
	passwords   []string
}

func newTLSPostgresServer(t *testing.T, certs ...tls.Certificate) *tlsPostgresServer {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	s := &tlsPostgresServer{addr: listener.Addr().String(), certs: certs}
	var serving sync.WaitGroup
	t.Cleanup(func() {
		_ = listener.Close()
		serving.Wait()
	})
	serving.Go(func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			serving.Go(func() { s.serve(conn) })
		}
	})
	return s
}

func (s *tlsPostgresServer) serve(conn net.Conn) {
	defer func() { _ = conn.Close() }()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	message, err := pgproto3.NewBackend(conn, conn).ReceiveStartupMessage()
	if _, ok := message.(*pgproto3.SSLRequest); err != nil || !ok {
		return
	}
	s.mu.Lock()
	s.sslRequests++
	cert := s.certs[0]
	if len(s.certs) > 1 {
		s.certs = s.certs[1:]
	}
	s.mu.Unlock()
	if _, err := conn.Write([]byte{'S'}); err != nil {
		return
	}
	session := tls.Server(conn, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	backend := pgproto3.NewBackend(session, session)
	message, err = backend.ReceiveStartupMessage()
	if _, ok := message.(*pgproto3.StartupMessage); err != nil || !ok {
		return
	}
	s.mu.Lock()
	s.startups++
	s.names = append(s.names, session.ConnectionState().ServerName)
	s.mu.Unlock()
	backend.Send(&pgproto3.AuthenticationCleartextPassword{})
	if backend.Flush() != nil || backend.SetAuthType(pgproto3.AuthTypeCleartextPassword) != nil {
		return
	}
	if reply, err := backend.Receive(); err == nil {
		if password, ok := reply.(*pgproto3.PasswordMessage); ok {
			s.mu.Lock()
			s.passwords = append(s.passwords, password.Password)
			s.mu.Unlock()
		}
	}
}

// present makes cert the one the server has from now on.
func (s *tlsPostgresServer) present(cert tls.Certificate) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.certs = []tls.Certificate{cert}
}

// dials counts the connections that asked for TLS.
func (s *tlsPostgresServer) dials() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sslRequests
}

// refusedBeforeSignIn fails t unless the server was asked, and got neither a
// session start nor a password.
func (s *tlsPostgresServer) refusedBeforeSignIn(t *testing.T) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sslRequests == 0 || s.startups != 0 || len(s.passwords) != 0 {
		t.Errorf("the server saw %d SSLRequests, %d session starts and %d passwords; want at least one SSLRequest and nothing after it",
			s.sslRequests, s.startups, len(s.passwords))
	}
}

// signedInTo fails t unless a client sent its password in a session that asked
// for name ("" when it dialed an address).
func (s *tlsPostgresServer) signedInTo(t *testing.T, name string) {
	t.Helper()
	s.mu.Lock()
	defer s.mu.Unlock()
	if !slices.Contains(s.names, name) || !slices.Contains(s.passwords, "s3cret-pw") {
		t.Errorf("the server saw %d SSLRequests, session starts for %q and %d passwords; want a password sent to %q",
			s.sslRequests, s.names, len(s.passwords), name)
	}
}

// issued is a server's certificate for name that ca signed, sent with the
// intermediates given.
func issued(t *testing.T, ca *testCA, name string, usage x509.ExtKeyUsage, intermediates ...*testCA) tls.Certificate {
	t.Helper()
	leaf, key := ca.leaf(t, name, usage)
	cert := tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key}
	for _, intermediate := range intermediates {
		cert.Certificate = append(cert.Certificate, intermediate.cert.Raw)
	}
	return cert
}

// expired is a server's certificate for name that ca signed and that ran out
// an hour ago.
func expired(t *testing.T, ca *testCA, name string) tls.Certificate {
	t.Helper()
	key := newTestKey(t)
	leaf := sign(t, &x509.Certificate{Subject: pkix.Name{CommonName: name}, DNSNames: []string{name},
		NotBefore: time.Now().Add(-2 * time.Hour), NotAfter: time.Now().Add(-time.Hour),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}, ca, key)
	return tls.Certificate{Certificate: [][]byte{leaf.Raw}, PrivateKey: key}
}

// The fixed reasons of Render's certificateFault, as its callers read them
// (render-mcp-server pkg/postgres/tools.go at 45c981a).
const (
	reasonOtherHost = "the certificate is for a different host."
	reasonUntrusted = "the certificate isn't signed by a trusted authority."
	reasonInvalid   = "the certificate has expired or is otherwise invalid."
)

// quickTrustRetry makes a refused dial ask again at once.
func quickTrustRetry(t *testing.T) {
	t.Helper()
	before := serverTrustRetryDelay
	serverTrustRetryDelay = time.Millisecond
	t.Cleanup(func() { serverTrustRetryDelay = before })
}

// replicaName is the host name of the read replica trustDatabase declares: the
// loopback address by name, where the primary has it by number, so that one
// server tells which of the two was dialed.
const replicaName = "localhost"

// trustDatabase is an available PostgreSQL 18 database at addr with a read
// replica, a logical publisher, and the server CA Secrets given (named by
// suffix).
func trustDatabase(t *testing.T, addr string, cas map[string]*testCA) (*Service, *appv1alpha1.Database) {
	t.Helper()
	d := publisherDatabase(id.New(id.Postgres))
	d.Spec.Public, d.Spec.Version = true, "18"
	d.Spec.LogicalReplication = &appv1alpha1.DatabaseLogicalReplication{PublisherRole: "cdc_reader", Schemas: []string{"public"}}
	d.Spec.ReadReplicas = []appv1alpha1.DatabaseReadReplica{{Name: "east"}}
	d.Status.Provisioned, d.Status.CurrentVersion = true, "18"
	d.Status.ReadReplicaStatuses = []appv1alpha1.DatabaseReadReplicaStatus{{Name: "east", InternalHost: replicaName}}
	objs := []client.Object{d, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: d.Status.SecretName, Namespace: d.Namespace},
		Data:       map[string][]byte{"uri": []byte("postgresql://app:s3cret-pw@" + addr + "/app")},
	}}
	for suffix, ca := range cas {
		objs = append(objs, caSecret(d.Name+suffix, ca))
	}
	svc, _ := newLogicalReplicationService(t, "pro", objs...)
	return svc, d
}

// TestEverySQLDialVerifiesTheServer (w3-routine/192) runs each way bex-api
// dials a managed database, or a read replica of it, against a server that has
// the database's own certificate and against one that has another CA's. The
// first is sent the password, which proves that the call reaches a dial with
// the database's roots; the second is not sent even a session start.
func TestEverySQLDialVerifiesTheServer(t *testing.T) {
	quickTrustRetry(t)
	own, stranger := newTestCA(t, "own", nil), newTestCA(t, "stranger", nil)
	type dial struct {
		name string
		host string // the server name asked for: "" for the primary
		// run answers the call's own error, nil for a call that only logs or
		// reports one.
		run func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error
	}
	replicaOf := func(d *appv1alpha1.Database) string { return core.ReadReplicaID(d.Name, "east") }
	uriOf := func(ctx context.Context, svc *Service, d *appv1alpha1.Database) (string, error) {
		return svc.databaseURI(ctx, d)
	}
	for _, tc := range []dial{
		{"query_render_postgres", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			_, err := svc.Query(ctx, d.Name, "SELECT 1")
			return err
		}},
		{"query_render_postgres on a read replica", replicaName, func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			_, err := svc.Query(ctx, replicaOf(d), "SELECT 1")
			return err
		}},
		{"the console, writing", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			_, err := svc.ExecuteQuery(ctx, d.Name, "SELECT 1", true)
			return err
		}},
		{"the console on a read replica", replicaName, func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			_, err := svc.ExecuteQuery(ctx, replicaOf(d), "SELECT 1", false)
			return err
		}},
		{"an insight of one statement", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			_, err := svc.Processes(ctx, d.Name)
			return err
		}},
		{"an insight of several, on a read replica", replicaName, func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			_, err := svc.Sizes(ctx, replicaOf(d))
			return err
		}},
		{"the upgrade page's extensions", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			if _, err := svc.DatabaseExtensions(ctx, d.Name); !errors.Is(err, core.ErrUnavailable) {
				t.Errorf("DatabaseExtensions = %v, want ErrUnavailable", err)
			}
			return nil
		}},
		{"a read replica's extensions", replicaName, func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			if _, err := svc.DatabaseExtensions(ctx, replicaOf(d)); !errors.Is(err, core.ErrUnavailable) {
				t.Errorf("DatabaseExtensions = %v, want ErrUnavailable", err)
			}
			return nil
		}},
		{"extensions in another database of the instance", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			uri, err := uriOf(ctx, svc, d)
			if err != nil {
				return err
			}
			other, err := uriAtDatabase(uri, "second")
			if err != nil {
				return err
			}
			_, err = svc.runInsightAt(ctx, d, other, installedExtensionsSQL, false)
			return err
		}},
		{"a deleted credential's sessions on the primary", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			svc.endRetiredSessions(ctx, d, "old_reader")
			return nil
		}},
		{"a deleted credential's sessions on a read replica", replicaName, func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			svc.endRetiredSessions(ctx, d, "old_reader")
			return nil
		}},
		{"logical replication, enabling", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			_, err := svc.SetLogicalReplication(ctx, LogicalReplicationRequest{Database: d.Name, Enable: true, PublisherRole: "cdc_reader", Schemas: []string{"public"}})
			return err
		}},
		{"logical replication, reading its state", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			uri, err := uriOf(ctx, svc, d)
			if err != nil {
				return err
			}
			if res := svc.readLogicalReplication(ctx, d, uri, d.Spec.LogicalReplication, nil); res.Message == "" {
				t.Error("reading the state reported no failure")
			}
			return nil
		}},
		{"a major upgrade's slot check", "", func(ctx context.Context, svc *Service, d *appv1alpha1.Database) error {
			if _, err := svc.upgradeLogicalSlotsNotice(ctx, d, 17, "18"); err == nil {
				t.Error("the slot check passed on a database it cannot read")
			}
			return nil
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			trusted := newTLSPostgresServer(t, issued(t, own, "dpg-rw", x509.ExtKeyUsageServerAuth))
			svc, d := trustDatabase(t, trusted.addr, map[string]*testCA{databasePrivateCASuffix: own})
			_ = tc.run(ctx, svc, d) // the server hangs up after the password
			trusted.signedInTo(t, tc.host)

			refused := newTLSPostgresServer(t, issued(t, stranger, "dpg-rw", x509.ExtKeyUsageServerAuth))
			svc, d = trustDatabase(t, refused.addr, map[string]*testCA{databasePrivateCASuffix: own})
			if err := tc.run(ctx, svc, d); err != nil && !errors.Is(err, errQueryConnClose) && !strings.HasPrefix(err.Error(), certificateNotVerified) {
				t.Errorf("a refused certificate answers %v", err)
			}
			refused.refusedBeforeSignIn(t)
		})
	}
}

// TestDatabaseServerTrust runs a query against each certificate a database's
// server may present through its life, and those it may not. Making it public or
// private moves it through the states with two CAs, with no restart between.
func TestDatabaseServerTrust(t *testing.T) {
	quickTrustRetry(t)
	own, stranger := newTestCA(t, "own", nil), newTestCA(t, "stranger", nil)
	root := newTestCA(t, "public root", nil)
	intermediate := newTestCA(t, "public intermediate", root)
	const domain = ".db.example.test"
	both := map[string]*testCA{databasePrivateCASuffix: own, databasePublicCASuffix: root}
	private := map[string]*testCA{databasePrivateCASuffix: own}
	server := x509.ExtKeyUsageServerAuth
	for _, tc := range []struct {
		name  string
		cas   map[string]*testCA
		cert  func(id string) tls.Certificate
		hosts func(d *appv1alpha1.Database)
		// refused is the reason the caller reads, "" when the database is
		// signed in to.
		refused string
	}{
		{name: "private", cas: private,
			cert: func(id string) tls.Certificate { return issued(t, own, id+"-rw", server) }},
		{name: "public, its issued certificate not served yet", cas: both,
			cert: func(id string) tls.Certificate { return issued(t, own, id+"-rw", server) }},
		{name: "public, its own issued certificate", cas: both,
			cert: func(id string) tls.Certificate {
				return issued(t, intermediate, id+domain, server, intermediate)
			}},
		{name: "public, the platform's wildcard certificate", cas: both,
			cert: func(string) tls.Certificate { return issued(t, intermediate, "*"+domain, server, intermediate) }},
		{name: "made private, its issued certificate still served", cas: both,
			hosts: func(d *appv1alpha1.Database) { d.Status.ExternalHost = "" },
			cert: func(id string) tls.Certificate {
				return issued(t, intermediate, id+domain, server, intermediate)
			}},

		{name: "another CA", cas: both, refused: reasonUntrusted,
			cert: func(id string) tls.Certificate { return issued(t, stranger, id+domain, server) }},
		{name: "a public certificate for another host", cas: both, refused: reasonOtherHost,
			cert: func(string) tls.Certificate {
				return issued(t, intermediate, "dpg-other"+domain, server, intermediate)
			}},
		{name: "a public certificate without its intermediate", cas: both, refused: reasonUntrusted,
			cert: func(id string) tls.Certificate { return issued(t, intermediate, id+domain, server) }},
		{name: "a public certificate, on a private database", cas: private, refused: reasonUntrusted,
			cert: func(id string) tls.Certificate {
				return issued(t, intermediate, id+domain, server, intermediate)
			}},
		{name: "a client certificate of the database's own CA", cas: private, refused: reasonInvalid,
			cert: func(id string) tls.Certificate { return issued(t, own, id+"-rw", x509.ExtKeyUsageClientAuth) }},
		{name: "a client certificate of the database's own CA, on a public database", cas: both, refused: reasonOtherHost,
			cert: func(id string) tls.Certificate { return issued(t, own, id+"-rw", x509.ExtKeyUsageClientAuth) }},
		{name: "its own certificate, expired", cas: private, refused: reasonInvalid,
			cert: func(id string) tls.Certificate { return expired(t, own, id+"-rw") }},
		{name: "its own issued certificate, expired", cas: both, refused: reasonInvalid,
			cert: func(id string) tls.Certificate { return expired(t, root, id+domain) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// The database's id is minted with it, so the server is given its
			// certificate after.
			pg := newTLSPostgresServer(t)
			svc, d := trustDatabase(t, pg.addr, tc.cas)
			pg.present(tc.cert(d.Name))
			d.Status.ExternalHost, d.Status.ReservedExternalHost = d.Name+domain, d.Name+domain
			if tc.hosts != nil {
				tc.hosts(d)
			}
			if err := svc.Client.Update(t.Context(), d); err != nil {
				t.Fatal(err)
			}
			_, err := svc.ExecuteQuery(t.Context(), d.Name, "SELECT 1", false)
			if tc.refused == "" {
				pg.signedInTo(t, "")
				return
			}
			if !errors.Is(err, core.ErrUnavailable) || !strings.HasSuffix(err.Error(), " Reason: "+tc.refused) {
				t.Errorf("ExecuteQuery = %v, want the reason %q", err, tc.refused)
			}
			pg.refusedBeforeSignIn(t)
		})
	}
}

// TestARefusedCertificateAnswersInRendersWords (w6/292) runs a query on each
// surface against a server whose certificate fails the check. The caller reads
// Render's sentence and one of its fixed reasons, never what the certificate
// holds; bex-api's log has the cause; and neither of the two dials sends the
// server a session start or a password.
func TestARefusedCertificateAnswersInRendersWords(t *testing.T) {
	quickTrustRetry(t)
	own, stranger, root := newTestCA(t, "own", nil), newTestCA(t, "stranger", nil), newTestCA(t, "public root", nil)
	const domain = ".db.example.test"
	const mcpWords = "The database server's TLS certificate could not be verified, so no credentials or query were sent. " +
		"Do not retry; changing the IP allowlist won't help. " +
		"If you run this MCP server yourself, update the root certificates on its machine. Otherwise report this to bex support. Reason: "
	const consoleWords = "The database server's TLS certificate could not be verified, so no credentials or query were sent. " +
		"Do not retry. Report this to bex support. Reason: "

	surfaces := map[string]func(t *testing.T, svc *Service, id string) (answer, words string){
		"MCP": func(t *testing.T, svc *Service, id string) (string, string) {
			res := mcpQueryWire(t, svc, `{"postgresId":"`+id+`","sql":"SELECT 1"}`)
			if string(res["isError"]) != "true" {
				t.Errorf("isError = %s, want true", res["isError"])
			}
			return mcpQueryText(t, res), mcpWords
		},
		"REST": func(t *testing.T, svc *Service, id string) (string, string) {
			mux := http.NewServeMux()
			svc.RegisterREST(mux)
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/v1/postgres/"+id+"/query", strings.NewReader(`{"sql":"SELECT 1"}`)))
			var body struct{ Error, Message string }
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusServiceUnavailable || body.Error != body.Message {
				t.Errorf("REST => %d %s (%v), want a 503", rec.Code, rec.Body, err)
			}
			return body.Message, consoleWords
		},
		"GraphQL": func(t *testing.T, svc *Service, id string) (string, string) {
			schema, err := pgGQLSchema(svc)
			if err != nil {
				t.Fatal(err)
			}
			res := graphql.Do(graphql.Params{Schema: schema, Context: t.Context(),
				RequestString: `mutation { executeDatabaseQuery(id:"` + id + `", sql:"SELECT 1") { rowCount } }`})
			if len(res.Errors) != 1 {
				t.Fatalf("GraphQL errors = %v, want one", res.Errors)
			}
			return res.Errors[0].Message, consoleWords
		},
	}
	for _, tc := range []struct {
		name, reason, logged string
		cert                 func(id string) tls.Certificate
	}{
		{"another host", reasonOtherHost, "dpg-other" + domain, func(string) tls.Certificate {
			return issued(t, root, "dpg-other"+domain, x509.ExtKeyUsageServerAuth)
		}},
		{"another CA", reasonUntrusted, "unknown authority", func(id string) tls.Certificate {
			return issued(t, stranger, id+domain, x509.ExtKeyUsageServerAuth)
		}},
		{"expired", reasonInvalid, "expired", func(id string) tls.Certificate { return expired(t, root, id+domain) }},
	} {
		for surface, ask := range surfaces {
			t.Run(tc.name+" on "+surface, func(t *testing.T) {
				var logged bytes.Buffer
				log.SetOutput(&logged)
				t.Cleanup(func() { log.SetOutput(os.Stderr) })
				pg := newTLSPostgresServer(t)
				svc, d := trustDatabase(t, pg.addr, map[string]*testCA{databasePrivateCASuffix: own, databasePublicCASuffix: root})
				pg.present(tc.cert(d.Name))
				d.Status.ExternalHost = d.Name + domain
				if err := svc.Client.Update(t.Context(), d); err != nil {
					t.Fatal(err)
				}
				if got, words := ask(t, svc, d.Name); got != words+tc.reason {
					t.Errorf("answered\n %s\nwant\n %s", got, words+tc.reason)
				}
				pg.refusedBeforeSignIn(t)
				if n := pg.dials(); n != 2 {
					t.Errorf("dialed %d times, want 2", n)
				}
				if line := logged.String(); !strings.Contains(line, d.Name) || !strings.Contains(line, tc.logged) || strings.Contains(line, "s3cret-pw") {
					t.Errorf("logged %q, want the database and the cause %q", line, tc.logged)
				}
			})
		}
	}
}

// A certificate that cannot be read, and any cause Render has no reason for,
// answers its last one.
func TestACertificateRefusedForAnotherCause(t *testing.T) {
	roots := x509.NewCertPool()
	for _, raw := range [][][]byte{nil, {[]byte("no certificate")}} {
		var refused *serverCertificateError
		if err := (databaseServerTrust{privateRoots: roots}).verify(raw, nil); !errors.As(err, &refused) || refused.fault() != "the certificate failed verification." {
			t.Errorf("verify(%q) = %v, want the last reason", raw, err)
		}
	}
}

// A database with no usable server CA is not dialed at all: neither with no CA
// Secret, nor with public roots and no public host to hold them to.
func TestADatabaseWithNoServerCAIsNotDialed(t *testing.T) {
	quickTrustRetry(t)
	root := newTestCA(t, "public root", nil)
	for name, cas := range map[string]map[string]*testCA{
		"no CA Secret":                    nil,
		"a CA Secret with no certificate": {databasePrivateCASuffix: {pem: []byte("none")}},
		"public roots and no public host": {databasePublicCASuffix: root},
	} {
		t.Run(name, func(t *testing.T) {
			pg := newTLSPostgresServer(t, issued(t, root, "dpg-x", x509.ExtKeyUsageServerAuth))
			svc, d := trustDatabase(t, pg.addr, cas)
			d.Status.ExternalHost = ""
			if err := svc.Client.Update(t.Context(), d); err != nil {
				t.Fatal(err)
			}
			if _, err := svc.ExecuteQuery(t.Context(), d.Name, "SELECT 1", false); !errors.Is(err, errQueryConnClose) {
				t.Errorf("ExecuteQuery = %v, want errQueryConnClose", err)
			}
			if n := pg.dials(); n != 0 {
				t.Errorf("the server was dialed %d times", n)
			}
		})
	}
}

// A database made private stops serving its issued certificate a moment after
// the roots of it may be gone, and a CA can be replaced between the read and
// the dial. Asked once more, with the roots read again, both are signed in to.
func TestARefusedCertificateIsAskedForOnceMore(t *testing.T) {
	quickTrustRetry(t)
	own, root := newTestCA(t, "own", nil), newTestCA(t, "public root", nil)
	ownCert := issued(t, own, "dpg-rw", x509.ExtKeyUsageServerAuth)

	t.Run("the server's certificate changed", func(t *testing.T) {
		pg := newTLSPostgresServer(t, issued(t, root, "dpg-x.db.example.test", x509.ExtKeyUsageServerAuth), ownCert)
		svc, d := trustDatabase(t, pg.addr, map[string]*testCA{databasePrivateCASuffix: own})
		_, _ = svc.ExecuteQuery(t.Context(), d.Name, "SELECT 1", false)
		pg.signedInTo(t, "")
		if n := pg.dials(); n != 2 {
			t.Errorf("dialed %d times, want 2", n)
		}
	})
	t.Run("the roots changed", func(t *testing.T) {
		pg := newTLSPostgresServer(t, ownCert)
		reads := 0
		trust := func(context.Context) (databaseServerTrust, error) {
			reads++
			roots := x509.NewCertPool()
			roots.AddCert(map[bool]*testCA{true: root, false: own}[reads == 1].cert)
			return databaseServerTrust{privateRoots: roots}, nil
		}
		_, _ = dialDatabase(t.Context(), "postgresql://app:s3cret-pw@"+pg.addr+"/app", trust, consoleQueryLimits, true)
		pg.signedInTo(t, "")
	})
	t.Run("neither did", func(t *testing.T) {
		pg := newTLSPostgresServer(t, issued(t, root, "dpg-rw", x509.ExtKeyUsageServerAuth))
		svc, d := trustDatabase(t, pg.addr, map[string]*testCA{databasePrivateCASuffix: own})
		if _, err := svc.ExecuteQuery(t.Context(), d.Name, "SELECT 1", false); err == nil || !strings.HasSuffix(err.Error(), reasonUntrusted) {
			t.Errorf("ExecuteQuery = %v, want the reason %q", err, reasonUntrusted)
		}
		pg.refusedBeforeSignIn(t)
		if n := pg.dials(); n != 2 {
			t.Errorf("dialed %d times, want 2", n)
		}
	})
}

// Every connection the package opens is configured by buildQueryConnConfig, so
// a new dial cannot leave the certificate unchecked.
func TestOnlyBuildQueryConnConfigConfiguresADial(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	calls := map[string]int{}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		source, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		for _, call := range []string{"pgx.ParseConfig(", "pgx.Connect(", "pgconn.ParseConfig(", "pgconn.Connect(", "pgxpool.New", "sql.Open("} {
			calls[call] += bytes.Count(source, []byte(call))
		}
	}
	for call, n := range calls {
		want := 0
		if call == "pgx.ParseConfig(" {
			want = 1 // buildQueryConnConfig
		}
		if n != want {
			t.Errorf("%s) is called %d times outside tests, want %d: dial through dialDatabase", call, n, want)
		}
	}
}
