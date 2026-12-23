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
	"context"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/client-go/tools/clientcmd"
	"sigs.k8s.io/controller-runtime/pkg/client"

	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

// TestRetiredCredentialsOnCNPG proves on a real CloudNativePG that the roles
// managedRoles projects do what deleting and rotating a credential promise: a
// deleted login stops authenticating whatever it owns or was granted (w4/m179;
// CNPG's own `ensure: absent` is a DROP ROLE PostgreSQL refuses then, and the
// login goes on working), and the current default credential reaches every
// table an earlier one left (w5/m265). Every login is a fresh connection.
// Opt-in: scripts/cnpg-operator-qualify.sh runs it.
func TestRetiredCredentialsOnCNPG(t *testing.T) {
	kubeconfig := os.Getenv("BEX_CNPG_KUBECONFIG")
	if kubeconfig == "" {
		t.Skip("set BEX_CNPG_KUBECONFIG to a cluster running CloudNativePG")
	}
	cfg, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	cl, err := client.New(cfg, client.Options{})
	if err != nil {
		t.Fatal(err)
	}
	major := os.Getenv("BEX_CNPG_MAJORS")
	if major == "" {
		major = "18"
	}
	ctx := context.Background()
	const dbname, owner = "orders_prod", "orders_app"
	ns, asOwner := startCNPGDatabase(t, cl, kubeconfig, "bex-credentials", major, dbname, owner, nil)

	// issue makes the Secret bex-api makes for a credential.
	issue := func(user, secret, password string) {
		t.Helper()
		if err := cl.Create(ctx, &corev1.Secret{
			ObjectMeta: metav1.ObjectMeta{Name: secret, Namespace: ns},
			Type:       corev1.SecretTypeBasicAuth,
			StringData: map[string]string{"username": user, "password": password},
		}); err != nil {
			t.Fatal(err)
		}
	}
	project := func(users []appv1alpha1.DatabaseUser, deleted ...string) {
		t.Helper()
		cluster := &unstructured.Unstructured{}
		cluster.SetGroupVersionKind(cnpgClusterGVK)
		if err := cl.Get(ctx, client.ObjectKey{Namespace: ns, Name: "pg"}, cluster); err != nil {
			t.Fatal(err)
		}
		before := cluster.DeepCopy()
		if err := unstructured.SetNestedSlice(cluster.Object, managedRoles(owner, users, deleted), "spec", "managed", "roles"); err != nil {
			t.Fatal(err)
		}
		if err := cl.Patch(ctx, cluster, client.MergeFrom(before)); err != nil {
			t.Fatal(err)
		}
	}
	as := func(user, password string) func(string) (string, error) {
		return func(sql string) (string, error) {
			cmd := exec.Command("kubectl", "--kubeconfig", kubeconfig, "-n", ns, "exec", "-i", "pg-1", "-c", "postgres", "--",
				"env", "PGPASSWORD="+password, "psql", "-X", "-q", "-v", "ON_ERROR_STOP=1", "-At", "-h", "localhost", "-U", user, "-d", dbname)
			cmd.Stdin = strings.NewReader(sql)
			out, err := cmd.CombinedOutput()
			return strings.TrimSpace(string(out)), err
		}
	}
	admits := func(what string, login func(string) (string, error)) {
		t.Helper()
		waitFor(t, 2*time.Minute, what+" to log in", func() bool {
			out, err := login("SELECT 'in'")
			return err == nil && out == "in"
		})
	}
	// refuses waits for PostgreSQL's own refusal: a failed kubectl is none.
	refuses := func(what string, login func(string) (string, error)) {
		t.Helper()
		waitFor(t, 2*time.Minute, what+" to be refused", func() bool {
			out, err := login("SELECT 'in'")
			return err != nil && (strings.Contains(out, "is not permitted to log in") || strings.Contains(out, "password authentication failed"))
		})
	}
	want := func(login func(string) (string, error), sql, want string) {
		t.Helper()
		if out, err := login(sql); err != nil || out != want {
			t.Fatalf("%s = %v %q, want %q", sql, err, out, want)
		}
	}
	superuser := func(sql string) (string, error) { return execCNPGSuperuserSQL(kubeconfig, ns, dbname, sql) }

	// A granted auxiliary login, deleted.
	if out, err := asOwner("CREATE TABLE probe (id int PRIMARY KEY, marker text); INSERT INTO probe VALUES (1, 'persist')"); err != nil {
		t.Fatalf("owner's table: %v %s", err, out)
	}
	issue("reports", "reports-1", "reports-first")
	reports := []appv1alpha1.DatabaseUser{{Name: "reports", SecretName: "reports-1"}}
	project(reports)
	reportsFirst := as("reports", "reports-first")
	admits("the auxiliary login", reportsFirst)
	if out, err := asOwner("GRANT SELECT ON probe TO reports; GRANT CREATE ON SCHEMA public TO reports"); err != nil {
		t.Fatalf("grant: %v %s", err, out)
	}
	want(reportsFirst, "SELECT marker FROM probe", "persist")
	project(nil, "reports")
	refuses("the deleted login", reportsFirst)
	want(superuser, "SELECT rolcanlogin, rolpassword IS NULL, has_table_privilege('reports', 'probe', 'SELECT') FROM pg_authid WHERE rolname = 'reports'", "f|t|t")
	want(asOwner, "SELECT marker FROM probe", "persist")

	// The same name reissued takes only its new password.
	issue("reports", "reports-2", "reports-second")
	reports[0].SecretName = "reports-2"
	project(reports)
	reportsSecond := as("reports", "reports-second")
	admits("the reissued login", reportsSecond)
	refuses("the reissued login's old password", reportsFirst)

	// Deleted again, now owning a table: refused, and the owner reaches it.
	want(reportsSecond, "CREATE TABLE reports_owned (x int); INSERT INTO reports_owned VALUES (7); SELECT 'ok'", "ok")
	project(nil, "reports")
	refuses("the deleted login that owns a table", reportsSecond)
	want(superuser, "SELECT tableowner FROM pg_tables WHERE tablename = 'reports_owned'", "reports")
	waitFor(t, 2*time.Minute, "the owner to reach the deleted login's table", func() bool {
		out, err := asOwner("SELECT x FROM reports_owned")
		return err == nil && out == "7"
	})

	// A rotation, then the original owner deleted.
	issue("second", "second-1", "second-password")
	issue("third", "third-1", "third-password")
	second := appv1alpha1.DatabaseUser{Name: "second", SecretName: "second-1", OwnerPrivileges: true}
	third := appv1alpha1.DatabaseUser{Name: "third", SecretName: "third-1", OwnerPrivileges: true}
	project([]appv1alpha1.DatabaseUser{second}, "reports")
	asSecond, asThird := as("second", "second-password"), as("third", "third-password")
	admits("the second default", asSecond)
	admits("the owner until it is deleted", asOwner)
	want(asSecond, "INSERT INTO probe VALUES (2, 'second'); CREATE TABLE after_rotation (x int); SELECT count(*) FROM probe", "2")
	project([]appv1alpha1.DatabaseUser{second}, "reports", owner)
	refuses("the deleted owner", asOwner)
	want(asSecond, "SELECT count(*) FROM probe", "2")
	want(superuser, "SELECT tableowner FROM pg_tables WHERE tablename = 'probe'", owner)

	// A second rotation, then the credential between them deleted.
	project([]appv1alpha1.DatabaseUser{second, third}, "reports", owner)
	admits("the third default", asThird)
	project([]appv1alpha1.DatabaseUser{third}, "reports", owner, "second")
	refuses("the deleted second default", asSecond)
	want(asThird, "INSERT INTO after_rotation VALUES (3); SELECT (SELECT count(*) FROM after_rotation), (SELECT count(*) FROM probe), (SELECT x FROM reports_owned)", "1|2|7")
}
