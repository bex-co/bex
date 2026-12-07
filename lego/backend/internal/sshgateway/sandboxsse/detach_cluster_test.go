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

package sandboxsse

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/sandboxexec"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
)

// TestDetachedExecRealCluster is an opt-in check of w1/223 against a real
// container runtime, through the gateway's own handler, DrainingExecutor and
// KubeExecutor: a command that prints 5 MB after its client left runs to its
// end, and every line reaches the container's log. The caller supplies a
// disposable Running pod named <id>-0, as a sandbox's pod is, whose container
// "sandbox" has sh, awk and tee and execs as the user of its PID 1, and a
// kubeconfig that may exec into it and read its log:
//
//	BEX_TEST_EXEC_KUBECONFIG   kubeconfig file
//	BEX_TEST_EXEC_POD          <namespace>/<id>-0
func TestDetachedExecRealCluster(t *testing.T) {
	kubeconfig, pod := os.Getenv("BEX_TEST_EXEC_KUBECONFIG"), os.Getenv("BEX_TEST_EXEC_POD")
	namespace, podName, ok := strings.Cut(pod, "/")
	sandboxID, named := strings.CutSuffix(podName, "-0")
	if kubeconfig == "" || !ok || !named {
		t.Skip("set BEX_TEST_EXEC_KUBECONFIG and BEX_TEST_EXEC_POD=<namespace>/<id>-0 for the real-cluster detach check")
	}
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	// The gateway's own wiring (cmd/ssh-gateway).
	executor := sshgateway.DrainingExecutor{
		Executor: &sshgateway.KubeExecutor{Config: config, Client: clientset},
		Budget:   sshgateway.NewDrainBudget(64<<20, 128<<20),
	}
	target := apps.SSHInstanceTarget{PodName: podName, Namespace: namespace, Container: sandboxexec.SandboxContainer}
	run := func(script string) string {
		var out bytes.Buffer
		if _, err := executor.Execute(context.Background(), target, []string{"sh", "-c", script}, false, nil, nil, &out, io.Discard); err != nil {
			t.Fatalf("exec %q: %v", script, err)
		}
		return out.String()
	}

	// Once its client left, the command prints lines lines of 100 bytes on
	// stdout, then as many on stderr, each to the stream and to the
	// container's log through tee, as the exec wrapper copies them: when
	// nobody reads the stream, tee and the command block together, so the
	// log shows how far the command got.
	const lines = 25_000
	nonce := make([]byte, 6)
	_, _ = rand.Read(nonce)
	m := "w1-223-" + hex.EncodeToString(nonce)
	script := `m=$1 n=$2; echo first; while [ ! -e /tmp/$m.gone ]; do sleep 0.1; done
emit() { awk -v m="$m" -v s="$1" -v n="$n" 'BEGIN { p = sprintf("%67s", ""); gsub(/ /, "x", p); for (i = 0; i < n; i++) printf "%s %s %08d %s\n", m, s, i, p }'; }
emit o | tee -a /proc/1/fd/1
emit e | tee -a /proc/1/fd/1 >&2
touch /tmp/$m.end`

	secret := []byte("exec-secret")
	gw := &Server{Secret: secret, Executor: executor, Metrics: sshgateway.NewMetrics(prometheus.NewRegistry()), SessionTimeout: time.Hour}
	handler := gw.Handler()
	gone := make(chan struct{})
	var seen sync.Once
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		context.AfterFunc(r.Context(), func() { seen.Do(func() { close(gone) }) })
		handler.ServeHTTP(w, r)
	}))
	defer srv.Close()

	leaveExecAs(t, srv.URL, secret, sandboxexec.Claims{
		Subject: "id-a", SandboxID: sandboxID, Namespace: namespace,
		Command: []string{"sh", "-c", script, "sh", m, strconv.Itoa(lines)},
	}, true)
	select {
	case <-gone:
	case <-time.After(10 * time.Second):
		t.Fatal("the gateway never saw its client go")
	}
	run("touch /tmp/" + m + ".gone")
	defer run("rm -f /tmp/" + m + ".gone /tmp/" + m + ".end")
	ended := false
	for deadline := time.Now().Add(time.Minute); !ended && time.Now().Before(deadline); time.Sleep(time.Second) {
		ended = strings.TrimSpace(run("[ -e /tmp/"+m+".end ] && echo ended || true")) == "ended"
	}

	logged := map[string]int{}
	stream, err := clientset.CoreV1().Pods(namespace).GetLogs(podName, &corev1.PodLogOptions{Container: sandboxexec.SandboxContainer}).Stream(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	for scanner := bufio.NewScanner(stream); scanner.Scan(); {
		if fields := strings.Fields(scanner.Text()); len(fields) == 4 && fields[0] == m {
			logged[fields[1]]++
		}
	}
	t.Logf("after its client left, the command logged %d stdout and %d stderr lines of %d each; ended: %v", logged["o"], logged["e"], lines, ended)
	if !ended || logged["o"] != lines || logged["e"] != lines {
		t.Fatal("the command did not run to its end with every line in the log")
	}
}
