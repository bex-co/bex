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

package deploys

import (
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/rest"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// fakeCluster is an API server that holds only Nodes, one per provider ID,
// and answers a list of them with listStatus. requests is what it was asked.
func fakeCluster(t *testing.T, listStatus int, providerIDs ...string) (url string, requests func() []string) {
	t.Helper()
	nodes := corev1.NodeList{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "NodeList"}}
	for i, id := range providerIDs {
		nodes.Items = append(nodes.Items, corev1.Node{
			ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("node-%d", i)},
			Spec:       corev1.NodeSpec{ProviderID: id},
		})
	}
	var mu sync.Mutex
	var asked []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		asked = append(asked, r.Method+" "+r.URL.Path)
		mu.Unlock()
		status, body := http.StatusNotFound, any(metav1.Status{
			TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"}, Status: metav1.StatusFailure, Code: http.StatusNotFound,
		})
		switch r.Method + " " + r.URL.Path {
		case "GET /api":
			status, body = http.StatusOK, metav1.APIVersions{TypeMeta: metav1.TypeMeta{Kind: "APIVersions"}, Versions: []string{"v1"}}
		case "GET /apis":
			status, body = http.StatusOK, metav1.APIGroupList{TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "APIGroupList"}}
		case "GET /api/v1":
			status, body = http.StatusOK, metav1.APIResourceList{
				TypeMeta: metav1.TypeMeta{Kind: "APIResourceList"}, GroupVersion: "v1",
				APIResources: []metav1.APIResource{{Name: "nodes", SingularName: "node", Kind: "Node", Verbs: metav1.Verbs{"list"}}},
			}
		case "GET /api/v1/nodes":
			status, body = listStatus, nodes
			if listStatus != http.StatusOK {
				body = metav1.Status{
					TypeMeta: metav1.TypeMeta{APIVersion: "v1", Kind: "Status"}, Status: metav1.StatusFailure, Code: int32(listStatus),
				}
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(body)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(asked)
	}
}

// fakeDatabase accepts connections, hangs up and counts them. connections
// stops it and returns the count.
func fakeDatabase(t *testing.T) (uri string, connections func() int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ln.Close() })
	accepted := make(chan int, 1)
	go func() {
		for n := 0; ; n++ {
			conn, err := ln.Accept()
			if err != nil {
				accepted <- n
				return
			}
			_ = conn.Close()
		}
	}()
	return fmt.Sprintf("postgres://nobody@%s/none?sslmode=disable", ln.Addr()), func() int {
		// The kernel may hold a connection Accept has not returned yet.
		_ = ln.(*net.TCPListener).SetDeadline(time.Now().Add(100 * time.Millisecond))
		return <-accepted
	}
}

// runLiveAcceptance runs TestLiveAcceptance alone in a child process. It
// always sets KUBECONFIG and HOME itself, so the child never sees a cluster of
// the person running the tests.
func runLiveAcceptance(t *testing.T, optIn, dbURI, clusterURL string) (output string, passed bool) {
	t.Helper()
	home := t.TempDir()
	kubeconfig := ""
	if clusterURL != "" {
		kubeconfig = filepath.Join(home, "kubeconfig")
		if err := os.WriteFile(kubeconfig, fmt.Appendf(nil, `apiVersion: v1
kind: Config
clusters: [{name: fake, cluster: {server: %q}}]
users: [{name: fake, user: {}}]
contexts: [{name: fake, context: {cluster: fake, user: fake}}]
current-context: fake
`, clusterURL), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.CommandContext(t.Context(), exe, "-test.run=^TestLiveAcceptance$", "-test.v", "-test.timeout=1m")
	cmd.Env = append(os.Environ(), "HOME="+home, "KUBECONFIG="+kubeconfig, "BEX_TEST_DB_URI="+dbURI, "BEX_LIVE_ACCEPTANCE="+optIn)
	out, err := cmd.CombinedOutput()
	return string(out), err == nil
}

// A shell that runs the database tests with a kubeconfig exported has not
// asked for this one (w36/026): it skips and never contacts the cluster.
func TestLiveAcceptanceSkipsWithoutItsOwnVariable(t *testing.T) {
	cluster, requests := fakeCluster(t, http.StatusOK, "hcloud://1")
	db, connections := fakeDatabase(t)
	out, passed := runLiveAcceptance(t, "", db, cluster)
	if !passed || !strings.Contains(out, "--- SKIP: TestLiveAcceptance") || !strings.Contains(out, "BEX_LIVE_ACCEPTANCE=1") {
		t.Errorf("passed=%v, want a skip naming the variable:\n%s", passed, out)
	}
	if asked := requests(); len(asked) != 0 {
		t.Errorf("a skipped run asked the cluster %q, want nothing", asked)
	}
	if n := connections(); n != 0 {
		t.Errorf("a skipped run opened %d database connections, want none", n)
	}
}

// Asked for by name, it still fails before its first write, to the cluster
// or the database, when the cluster is not a mock one.
func TestLiveAcceptanceRefusesAClusterThatIsNotAMock(t *testing.T) {
	cluster, requests := fakeCluster(t, http.StatusOK, "hcloud://1", "hcloud://2")
	db, connections := fakeDatabase(t)
	out, passed := runLiveAcceptance(t, "1", db, cluster)
	if passed || !strings.Contains(out, "--- FAIL: TestLiveAcceptance") || !strings.Contains(out, "not a mock one") {
		t.Errorf("passed=%v, want a refusal of the cluster:\n%s", passed, out)
	}
	asked := requests()
	if !slices.Contains(asked, "GET /api/v1/nodes") {
		t.Errorf("the run asked the cluster %q, want its nodes read", asked)
	}
	for _, r := range asked {
		if !strings.HasPrefix(r, http.MethodGet+" ") {
			t.Errorf("the run sent %s to a cluster that is not a mock one", r)
		}
	}
	if n := connections(); n != 0 {
		t.Errorf("a refused run opened %d database connections, want none", n)
	}
}

// Without a KUBECONFIG, ctrl.GetConfig would take ~/.kube/config's cluster.
func TestLiveAcceptanceNeedsAnExplicitKubeconfig(t *testing.T) {
	db, connections := fakeDatabase(t)
	out, passed := runLiveAcceptance(t, "1", db, "")
	if passed || !strings.Contains(out, "an explicit KUBECONFIG is required") {
		t.Errorf("passed=%v, want a refusal to guess the cluster:\n%s", passed, out)
	}
	if n := connections(); n != 0 {
		t.Errorf("a refused run opened %d database connections, want none", n)
	}
}

func TestRequireMockCluster(t *testing.T) {
	const container = "docker:////bex-tenant-0-abcde"
	for name, tc := range map[string]struct {
		status      int
		providerIDs []string
		want        string // "" accepts the cluster
	}{
		"every node a container":     {http.StatusOK, []string{container, "docker:////bex-control-plane"}, ""},
		"Hetzner servers":            {http.StatusOK, []string{"hcloud://1", "hcloud://2"}, "2 of its 2 nodes"},
		"one server among many":      {http.StatusOK, []string{container, container, "hcloud://3"}, "1 of its 3 nodes"},
		"a node without provider ID": {http.StatusOK, []string{container, ""}, "1 of its 2 nodes"},
		"no nodes":                   {http.StatusOK, nil, "lists no nodes"},
		"nodes it may not list":      {http.StatusForbidden, []string{container}, "cannot tell"},
		"an API server that fails":   {http.StatusInternalServerError, []string{container}, "cannot tell"},
	} {
		t.Run(name, func(t *testing.T) {
			url, _ := fakeCluster(t, tc.status, tc.providerIDs...)
			cl, err := client.New(&rest.Config{Host: url}, client.Options{})
			if err != nil {
				t.Fatal(err)
			}
			err = requireMockCluster(t.Context(), cl)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("a mock cluster was refused: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("err = %v, want a refusal saying %q", err, tc.want)
			}
		})
	}
}
