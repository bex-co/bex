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
	"cmp"
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/client"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// Every connection bex-api opens to a managed database checks the server's
// certificate before it sends a session start or a password (w3-routine/192;
// docs/ADR009 § SQL connections require TLS), as Render's MCP server does
// (render-oss/render-mcp-server #305).

// The Secrets whose ca.crt may anchor a database's server certificate:
// CloudNativePG's own CA, and the roots of a public database's issued
// certificate, which the operator writes before the Cluster serves it
// (database_public_tls.go in the operator).
const (
	databasePrivateCASuffix = "-ca"
	databasePublicCASuffix  = "-public-ca"
)

// databaseServerTrust is what one database's instances, its read replicas'
// included, may present:
//
//   - A certificate its own CloudNativePG CA signed, whatever names it carries
//     (libpq's verify-ca). That CA signs for this database alone, so the chain
//     identifies it, also at a Pod IP, which is on no certificate.
//   - A certificate the public roots anchor, for publicHost only (verify-full).
//     Those roots sign for everyone. The certificate names the primary's
//     public host first, and a read replica serves the same one.
//
// Both are held at once because a database that is made public or private
// changes from one to the other without a restart, and either may be served
// meanwhile.
type databaseServerTrust struct {
	database     string // its id, for the platform's log
	privateRoots *x509.CertPool
	publicRoots  *x509.CertPool
	publicHost   string
}

func (t databaseServerTrust) usable() bool {
	return t.privateRoots != nil || (t.publicRoots != nil && t.publicHost != "")
}

// serverCertificateError is a server's certificate that failed its check, which
// stops the dial before sign-in.
type serverCertificateError struct {
	database string
	cause    error
}

func (e *serverCertificateError) Error() string {
	return "the certificate " + e.database + "'s server sent was refused: " + e.cause.Error()
}

func (e *serverCertificateError) Unwrap() error { return e.cause }

// Render's words for a certificate that failed its check (render-mcp-server
// pkg/postgres/tools.go at 45c981a, connectErrorResult), with bex support for
// Render support. The console's answer leaves out the advice about the
// allowlist, which it ignores, and about running an MCP server, which it isn't.
const (
	certificateNotVerified = "The database server's TLS certificate could not be verified, so no credentials or query were sent. "
	certificateAdviceMCP   = "Do not retry; changing the IP allowlist won't help. " +
		"If you run this MCP server yourself, update the root certificates on its machine. Otherwise report this to bex support."
	certificateAdviceConsole = "Do not retry. Report this to bex support."
)

// answer is what the caller reads for e under lim. dialDatabase logs e itself.
func (e *serverCertificateError) answer(lim queryLimits) error {
	advice := certificateAdviceConsole
	if lim.renderJSONBytes > 0 {
		advice = certificateAdviceMCP
	}
	return core.Unavailable(certificateNotVerified + advice + " Reason: " + e.fault())
}

// fault says why the check failed in Render's four fixed reasons
// (certificateFault), because the cause quotes the unverified certificate.
func (e *serverCertificateError) fault() string {
	var (
		host      x509.HostnameError
		authority x509.UnknownAuthorityError
		invalid   x509.CertificateInvalidError
	)
	switch {
	case errors.As(e.cause, &host):
		return "the certificate is for a different host."
	case errors.As(e.cause, &authority):
		return "the certificate isn't signed by a trusted authority."
	case errors.As(e.cause, &invalid):
		return "the certificate has expired or is otherwise invalid."
	}
	return "the certificate failed verification."
}

// verify is a tls.Config's VerifyPeerCertificate: it checks the chain the
// server sent, its own certificate first.
func (t databaseServerTrust) verify(raw [][]byte, _ [][]*x509.Certificate) error {
	if len(raw) == 0 {
		return &serverCertificateError{t.database, errors.New("it sent none")}
	}
	certs := make([]*x509.Certificate, len(raw))
	for i, der := range raw {
		cert, err := x509.ParseCertificate(der)
		if err != nil {
			return &serverCertificateError{t.database, err}
		}
		certs[i] = cert
	}
	intermediates := x509.NewCertPool()
	for _, cert := range certs[1:] {
		intermediates.AddCert(cert)
	}
	opts := x509.VerifyOptions{Intermediates: intermediates, KeyUsages: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}}
	refused := errors.New("no server CA to verify it with")
	if t.privateRoots != nil {
		opts.Roots = t.privateRoots
		if _, refused = certs[0].Verify(opts); refused == nil {
			return nil
		}
	}
	if t.publicRoots != nil && t.publicHost != "" {
		opts.Roots, opts.DNSName = t.publicRoots, t.publicHost
		if _, refused = certs[0].Verify(opts); refused == nil {
			return nil
		}
	}
	return &serverCertificateError{t.database, refused}
}

// serverTrustSource reads the trust one dial checks the server against. Each
// dial reads it anew, so a poll or a session that dials again follows a
// certificate that changed in between.
type serverTrustSource func(context.Context) (databaseServerTrust, error)

// serverTrust is the serverTrustSource of d and its read replicas.
func (s *Service) serverTrust(d *appv1alpha1.Database) serverTrustSource {
	return func(ctx context.Context) (databaseServerTrust, error) {
		return s.databaseServerTrust(ctx, d)
	}
}

// databaseServerTrust reads d's server CA Secrets, and fails when neither
// gives a usable root. ReservedExternalHost keeps the public host after d is
// made private, for as long as its instances still serve the issued
// certificate.
func (s *Service) databaseServerTrust(ctx context.Context, d *appv1alpha1.Database) (databaseServerTrust, error) {
	trust := databaseServerTrust{database: d.Name, publicHost: cmp.Or(d.Status.ExternalHost, d.Status.ReservedExternalHost)}
	var err error
	if trust.privateRoots, err = s.serverCA(ctx, d, databasePrivateCASuffix); err != nil {
		return databaseServerTrust{}, err
	}
	if trust.publicRoots, err = s.serverCA(ctx, d, databasePublicCASuffix); err != nil {
		return databaseServerTrust{}, err
	}
	if !trust.usable() {
		return databaseServerTrust{}, fmt.Errorf("%s has no server CA to verify its instances with", d.Name)
	}
	return trust, nil
}

// serverCA is the roots of one of d's server CA Secrets, nil when d has no such
// Secret or it holds no certificate.
func (s *Service) serverCA(ctx context.Context, d *appv1alpha1.Database, suffix string) (*x509.CertPool, error) {
	var ca corev1.Secret
	err := s.Client.Get(ctx, client.ObjectKey{Namespace: d.Namespace, Name: d.Name + suffix}, &ca)
	if apierrors.IsNotFound(err) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read the server CA %s: %w", d.Name+suffix, err)
	}
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(ca.Data["ca.crt"]) {
		return nil, nil
	}
	return roots, nil
}

// serverTrustRetryDelay is how long a dial waits before it asks a server whose
// certificate was refused once more. A database made private stops serving its
// issued certificate a moment after its Cluster stops naming it, and the
// operator may delete the roots in between (settlePublicTLS). Nothing was sent
// to the server by then, so asking again costs only the wait. A var for tests.
var serverTrustRetryDelay = 2 * time.Second

// dialDatabase connects to a database's instance at connString, with the
// session rails of buildQueryConnConfig. A certificate refused twice, each time
// against the roots as they were then, is logged here, since a caller's answer
// gives only its fixed reason.
func dialDatabase(ctx context.Context, connString string, trust serverTrustSource, lim queryLimits, readOnly bool) (*pgx.Conn, error) {
	var refused *serverCertificateError
	conn, err := dialDatabaseOnce(ctx, connString, trust, lim, readOnly)
	if !errors.As(err, &refused) {
		return conn, err
	}
	select {
	case <-ctx.Done():
	case <-time.After(serverTrustRetryDelay):
		conn, err = dialDatabaseOnce(ctx, connString, trust, lim, readOnly)
	}
	if errors.As(err, &refused) {
		slog.ErrorContext(ctx, "postgres: a database was not signed in to", "err", refused)
	}
	return conn, err
}

func dialDatabaseOnce(ctx context.Context, connString string, trust serverTrustSource, lim queryLimits, readOnly bool) (*pgx.Conn, error) {
	roots, err := trust(ctx)
	if err != nil {
		slog.ErrorContext(ctx, "postgres: a database was not dialed", "err", err)
		// Not the database's answer, so nothing for mapQueryConnectError to
		// read a cause in.
		return nil, fmt.Errorf("the server's certificate cannot be checked: %v", err)
	}
	cfg, err := buildQueryConnConfig(connString, roots, lim, readOnly)
	if err != nil {
		return nil, err
	}
	return pgx.ConnectConfig(ctx, cfg)
}

// requireVerifiedTLS leaves cfg with connection attempts that are encrypted and
// check the server's certificate against trust, whatever sslmode the connection
// string or PGSSLMODE names. CloudNativePG's application Secret carries a uri
// with no sslmode, which pgx reads as libpq's prefer: TLS with any certificate,
// then the same host again in plaintext, password included.
func requireVerifiedTLS(cfg *pgx.ConnConfig, trust databaseServerTrust) {
	attempts := append([]*pgconn.FallbackConfig{{Host: cfg.Host, Port: cfg.Port, TLSConfig: cfg.TLSConfig}}, cfg.Fallbacks...)
	encrypted := func(a *pgconn.FallbackConfig) bool { return a.TLSConfig != nil }
	if slices.ContainsFunc(attempts, encrypted) {
		attempts = slices.DeleteFunc(attempts, func(a *pgconn.FallbackConfig) bool { return !encrypted(a) })
	}
	for _, a := range attempts {
		a.TLSConfig = verifiedTLS(a.Host, trust)
	}
	cfg.Host, cfg.Port, cfg.TLSConfig, cfg.Fallbacks = attempts[0].Host, attempts[0].Port, attempts[0].TLSConfig, attempts[1:]
}

func verifiedTLS(host string, trust databaseServerTrust) *tls.Config {
	cfg := &tls.Config{
		MinVersion: tls.VersionTLS12,
		// trust.verify checks the chain, and the name where one is due: the
		// host dialed is a Service or a Pod IP, which the issued public
		// certificate does not name.
		InsecureSkipVerify:    true,
		VerifyPeerCertificate: trust.verify,
	}
	if net.ParseIP(host) == nil {
		cfg.ServerName = host // SNI is for names only (RFC 6066)
	}
	return cfg
}
