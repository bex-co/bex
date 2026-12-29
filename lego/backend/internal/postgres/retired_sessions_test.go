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
	"context"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	"github.com/bex-co/bex/lego/backend/internal/core"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// shortenRetiredSessionsWait makes the delete's wait for the retirement fit a
// test: it polls every 50 ms, for at most timeout.
func shortenRetiredSessionsWait(t *testing.T, timeout time.Duration) {
	t.Helper()
	savedTimeout, savedInterval := retiredSessionsTimeout, retiredSessionsPollInterval
	retiredSessionsTimeout, retiredSessionsPollInterval = timeout, 50*time.Millisecond
	t.Cleanup(func() { retiredSessionsTimeout, retiredSessionsPollInterval = savedTimeout, savedInterval })
}

// retiredSessionsFixture is a tenant database on the test PostgreSQL with the
// role graph the operator projects (managedRoles): a create-time owner, a
// plain credential holding SELECT on the owner's table and, when rotated, a
// default credential that is a member of the owner.
type retiredSessionsFixture struct {
	t                      *testing.T
	base, dbname           string
	owner, reader, rotated string
	defaultRole            string
	passwords              map[string]string
	svc                    *Service
	db                     *appv1alpha1.Database
	mu                     sync.Mutex
	cnpgErrs               []error
	retireAt               chan struct{} // closed when CNPG may apply a retirement
}

func newRetiredSessionsFixture(t *testing.T, rotated bool) *retiredSessionsFixture {
	t.Helper()
	base := testDBURI(t)
	n := fmt.Sprintf("%d", time.Now().UnixNano()%1_000_000_000)
	f := &retiredSessionsFixture{
		t: t, base: base, dbname: "rs_db_" + n,
		owner: "rs_owner_" + n, reader: "rs_reader_" + n,
		passwords: map[string]string{},
		retireAt:  make(chan struct{}),
	}
	f.passwords[f.owner], f.passwords[f.reader] = "owner-pw", "reader-pw"
	f.defaultRole = f.owner
	statements := []string{
		fmt.Sprintf(`CREATE ROLE %s LOGIN CREATEDB PASSWORD 'owner-pw'`, f.owner),
		fmt.Sprintf(`GRANT pg_monitor TO %s`, f.owner),
		fmt.Sprintf(`CREATE ROLE %s LOGIN PASSWORD 'reader-pw'`, f.reader),
		fmt.Sprintf(`CREATE DATABASE %s OWNER %s`, f.dbname, f.owner),
	}
	if rotated {
		f.rotated = "rs_rotated_" + n
		f.passwords[f.rotated] = "rotated-pw"
		f.defaultRole = f.rotated
		statements = append(statements,
			fmt.Sprintf(`CREATE ROLE %s LOGIN CREATEDB PASSWORD 'rotated-pw'`, f.rotated),
			fmt.Sprintf(`GRANT %s TO %s`, f.owner, f.rotated))
	}
	execAs(t, base, statements...)
	t.Cleanup(func() {
		ctx := context.Background()
		conn, err := pgx.Connect(ctx, base)
		if err != nil {
			return
		}
		defer func() { _ = conn.Close(ctx) }()
		_, _ = conn.Exec(ctx, fmt.Sprintf(`DROP DATABASE IF EXISTS %s WITH (FORCE)`, f.dbname))
		for _, role := range []string{f.rotated, f.reader, f.owner} {
			if role != "" {
				_, _ = conn.Exec(ctx, fmt.Sprintf(`DROP ROLE IF EXISTS %s`, role))
			}
		}
	})
	execAs(t, f.uri(f.owner),
		`CREATE TABLE orders (id int PRIMARY KEY)`,
		`INSERT INTO orders VALUES (1)`,
		fmt.Sprintf(`GRANT SELECT ON orders TO %s`, f.reader))

	name := "dpg-rs-" + n
	f.db = &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "default", Generation: 1, Labels: map[string]string{core.LabelTenant: "tea-rs"}},
		Spec: appv1alpha1.DatabaseSpec{
			Name: name, Plan: "1c-2g", DatabaseName: f.dbname, DatabaseUser: f.owner,
			Users: []appv1alpha1.DatabaseUser{{Name: f.reader, SecretName: name + "-user-reader"}},
		},
		Status: appv1alpha1.DatabaseStatus{Phase: appv1alpha1.DBPhaseReady, Provisioned: true, Conditions: []metav1.Condition{{
			Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: appv1alpha1.ReasonProvisioned, ObservedGeneration: 1,
		}}},
	}
	if rotated {
		f.db.Spec.Users = append(f.db.Spec.Users, appv1alpha1.DatabaseUser{Name: f.rotated, SecretName: name + "-user-rotated", OwnerPrivileges: true})
		f.db.Spec.DefaultUser = f.rotated
	}
	f.db.Status.SecretName = f.db.ConnectionSecretName()
	objs := []client.Object{f.db, &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: f.db.Status.SecretName, Namespace: "default"},
		Data:       map[string][]byte{"uri": []byte(f.uri(f.defaultRole)), "password": []byte(f.passwords[f.defaultRole])},
	}}
	objs = append(objs, testDBCASecret(t, name))
	for _, u := range f.db.Spec.Users {
		objs = append(objs, newPostgresUserSecret("default", u.SecretName, u.Name, f.passwords[u.Name]))
	}
	f.svc = newGenerationService(objs...)
	f.svc.Authz = allowAllRelations{}
	return f
}

// newGenerationService is newService on a client that, as the API server does
// and the fake client does not, moves a Database to its next
// metadata.generation on each write that changes its spec. The write's answer
// is then a generation ahead of its Ready condition until the operator
// observes it, which is what a delete holds when it ends the sessions
// (w8-routine/476).
func newGenerationService(objs ...client.Object) *Service {
	cl := fake.NewClientBuilder().WithScheme(postgresResourceScheme()).WithObjects(objs...).WithInterceptorFuncs(interceptor.Funcs{
		Patch: func(ctx context.Context, c client.WithWatch, obj client.Object, patch client.Patch, opts ...client.PatchOption) error {
			d, ok := obj.(*appv1alpha1.Database)
			if !ok {
				return c.Patch(ctx, obj, patch, opts...)
			}
			var before appv1alpha1.Database
			if err := c.Get(ctx, client.ObjectKeyFromObject(d), &before); err != nil {
				return err
			}
			if err := c.Patch(ctx, d, patch, opts...); err != nil {
				return err
			}
			if apiequality.Semantic.DeepEqual(before.Spec, d.Spec) {
				return nil
			}
			d.Generation = before.Generation + 1
			return c.Update(ctx, d)
		},
	}).Build()
	return &Service{Base: &core.Base{Client: cl, Namespace: "default"}}
}

func (f *retiredSessionsFixture) uri(role string) string {
	return withRole(f.t, f.base, f.dbname, role, f.passwords[role])
}

// session opens a session as role and keeps it until the test ends.
func (f *retiredSessionsFixture) session(role string) *pgx.Conn {
	f.t.Helper()
	conn, err := pgx.Connect(context.Background(), f.uri(role))
	if err != nil {
		f.t.Fatalf("connect as %s: %v", role, err)
	}
	f.t.Cleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// operate plays the operator and CNPG until the test ends. Once retireAt is
// closed, each role in spec.deletedUsers is retired as managedRoles projects
// it: NOLOGIN with a NULL password and, unless it is the owner, which a
// rotated default already belongs to, a group of the default credential.
func (f *retiredSessionsFixture) operate() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	f.t.Cleanup(func() { cancel(); <-done })
	go func() {
		defer close(done)
		admin, err := pgx.Connect(ctx, f.base)
		if err != nil {
			f.fail(err)
			return
		}
		defer func() { _ = admin.Close(context.Background()) }()
		select {
		case <-ctx.Done():
			return
		case <-f.retireAt:
		}
		applied := map[string]bool{}
		for ctx.Err() == nil {
			var d appv1alpha1.Database
			if err := f.svc.Client.Get(ctx, client.ObjectKeyFromObject(f.db), &d); err == nil {
				for _, role := range d.Spec.DeletedUsers {
					if applied[role] {
						continue
					}
					statements := []string{fmt.Sprintf(`ALTER ROLE %s NOLOGIN PASSWORD NULL`, role)}
					if role != f.owner {
						statements = append(statements, fmt.Sprintf(`GRANT %s TO %s`, role, f.defaultRole))
					}
					for _, s := range statements {
						if _, err := admin.Exec(ctx, s); err != nil {
							f.fail(fmt.Errorf("%s: %w", s, err))
						}
					}
					applied[role] = true
				}
			}
			select {
			case <-ctx.Done():
			case <-time.After(50 * time.Millisecond):
			}
		}
	}()
}

func (f *retiredSessionsFixture) fail(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cnpgErrs = append(f.cnpgErrs, err)
}

func (f *retiredSessionsFixture) checkCNPG() {
	f.t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, err := range f.cnpgErrs {
		f.t.Errorf("simulated CNPG: %v", err)
	}
}

func alive(conn *pgx.Conn) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var n int
	return conn.QueryRow(ctx, `SELECT count(*) FROM orders`).Scan(&n) == nil
}

func connectRefused(t *testing.T, uri string) bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, uri)
	if err == nil {
		_ = conn.Close(ctx)
	}
	return err != nil
}

// DoD 3: deleting a credential ends the sessions it already holds, once the
// operator has retired it (not before: a pooled client would reconnect with
// the password CNPG had not cleared yet), and leaves every other login's.
// On the code before w5/m384 t003 the reader keeps reading after the delete.
func TestDeletingACredentialEndsItsOpenSessions(t *testing.T) {
	shortenRetiredSessionsWait(t, 15*time.Second)
	f := newRetiredSessionsFixture(t, false)
	f.operate()
	reader, owner := f.session(f.reader), f.session(f.owner)
	if !alive(reader) || !alive(owner) {
		t.Fatal("the sessions do not read the owner's table before the delete")
	}

	result := make(chan error, 1)
	go func() {
		_, err := f.svc.DeleteCredential(ctxAsCaller(), f.db.Name, f.reader)
		result <- err
	}()
	time.Sleep(500 * time.Millisecond)
	select {
	case err := <-result:
		t.Fatalf("DeleteCredential answered (%v) before the retirement was applied", err)
	default:
	}
	if !alive(reader) {
		t.Fatal("the reader's session ended before CNPG retired the login")
	}
	close(f.retireAt)
	select {
	case err := <-result:
		if err != nil {
			t.Fatalf("DeleteCredential: %v", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("DeleteCredential did not answer")
	}
	f.checkCNPG()
	if alive(reader) {
		t.Fatal("the deleted credential's session still reads the owner's table")
	}
	if !connectRefused(t, f.uri(f.reader)) {
		t.Fatal("the deleted credential still logs in")
	}
	if !alive(owner) {
		t.Fatal("the owner's session ended with the deleted credential's")
	}
}

// Deleting the original owner (Render's "delete the original user") retires
// it and ends its sessions; the rotated default, a member of the owner, keeps
// its own.
func TestRetiringTheOriginalOwnerEndsItsSessions(t *testing.T) {
	shortenRetiredSessionsWait(t, 15*time.Second)
	f := newRetiredSessionsFixture(t, true)
	close(f.retireAt)
	f.operate()
	owner, def := f.session(f.owner), f.session(f.rotated)
	if _, err := f.svc.DeleteCredential(ctxAsCaller(), f.db.Name, f.owner); err != nil {
		t.Fatalf("DeleteCredential(owner): %v", err)
	}
	f.checkCNPG()
	if alive(owner) {
		t.Fatal("the retired owner's session still reads its table")
	}
	if !alive(def) {
		t.Fatal("the default credential's session ended with the owner's")
	}
}

// A retirement that does not reach the instance within the bound leaves the
// delete answering: it has committed, and the operator applies it later.
func TestADeleteAnswersWhenTheRetirementIsLate(t *testing.T) {
	shortenRetiredSessionsWait(t, 300*time.Millisecond)
	f := newRetiredSessionsFixture(t, false)
	f.operate() // retireAt stays open: CNPG never applies it
	reader := f.session(f.reader)
	start := time.Now()
	if _, err := f.svc.DeleteCredential(ctxAsCaller(), f.db.Name, f.reader); err != nil {
		t.Fatalf("DeleteCredential: %v", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("DeleteCredential took %s, want the 300ms bound", took)
	}
	if !alive(reader) {
		t.Fatal("a session ended although its login was never retired")
	}
}

// endRetiredSessions asks the primary until it reports the retirement, then
// each read replica with an internal host, and dials nothing for a database
// that holds no session or a role bex never projects. The database it is
// handed is the delete's own write, a generation ahead of its Ready
// condition, which reads as restarting: that still holds sessions to end
// (w8-routine/476).
func TestEndRetiredSessionsAsksThePrimaryThenEachReplica(t *testing.T) {
	shortenRetiredSessionsWait(t, 5*time.Second)
	db := &appv1alpha1.Database{
		ObjectMeta: metav1.ObjectMeta{Name: "dpg-rs", Namespace: "default", Generation: 2},
		Spec:       appv1alpha1.DatabaseSpec{Plan: "1c-2g"},
		Status: appv1alpha1.DatabaseStatus{
			Phase: appv1alpha1.DBPhaseReady, Provisioned: true, SecretName: "dpg-rs-app",
			Conditions: []metav1.Condition{{
				Type: appv1alpha1.ConditionReady, Status: metav1.ConditionTrue, Reason: appv1alpha1.ReasonProvisioned, ObservedGeneration: 1,
			}},
			ReadReplicaStatuses: []appv1alpha1.DatabaseReadReplicaStatus{
				{Name: "a", InternalHost: "dpg-rs-ro-a.default.svc"},
				{Name: "b"}, // not provisioned: no host yet
			},
		},
	}
	sec := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "dpg-rs-app", Namespace: "default"},
		Data: map[string][]byte{"uri": []byte("postgresql://app:pw@dpg-rs-a:5432/app")}}
	svc, _ := newService(db, sec)
	var hosts []string
	primaryPolls := 0
	svc.queryExecutor = func(_ context.Context, uri, sql string, _ queryLimits, readOnly bool) (QueryResult, error) {
		u, err := url.Parse(uri)
		if err != nil {
			t.Fatalf("dialed %q", uri)
		}
		hosts = append(hosts, u.Host)
		if !readOnly || !strings.Contains(sql, "r.rolname = 'reader'") || !strings.Contains(sql, insightsTag) {
			t.Fatalf("ran readOnly=%v %s", readOnly, sql)
		}
		state, ended := loginRetired, int64(0)
		if u.Hostname() == "dpg-rs-a.default.svc" {
			if primaryPolls++; primaryPolls < 3 {
				state = loginPending
			} else {
				ended = 2
			}
		}
		return QueryResult{Rows: [][]any{{state, ended}}}, nil
	}

	svc.endRetiredSessions(context.Background(), db, "reader")
	want := []string{"dpg-rs-a.default.svc:5432", "dpg-rs-a.default.svc:5432", "dpg-rs-a.default.svc:5432", "dpg-rs-ro-a.default.svc:5432"}
	if strings.Join(hosts, " ") != strings.Join(want, " ") {
		t.Fatalf("dialed %v, want %v", hosts, want)
	}

	for name, tc := range map[string]struct {
		mutate func(*appv1alpha1.Database)
		role   string
	}{
		"a suspended database": {mutate: func(d *appv1alpha1.Database) { d.Spec.Suspended = true }, role: "reader"},
		"a database being created": {mutate: func(d *appv1alpha1.Database) {
			d.Status.Phase, d.Status.Provisioned = appv1alpha1.DBPhaseProvisioning, false
		}, role: "reader"},
		"a database that failed to provision": {mutate: func(d *appv1alpha1.Database) {
			d.Status.Phase, d.Status.Provisioned = appv1alpha1.DBPhaseFailed, false
		}, role: "reader"},
		"a reserved role":       {role: "streaming_replica"},
		"an invalid identifier": {role: "Reader'; --"},
	} {
		hosts = nil
		d := db.DeepCopy()
		if tc.mutate != nil {
			tc.mutate(d)
		}
		svc.endRetiredSessions(context.Background(), d, tc.role)
		if len(hosts) != 0 {
			t.Errorf("%s: dialed %v, want nothing", name, hosts)
		}
	}
}
