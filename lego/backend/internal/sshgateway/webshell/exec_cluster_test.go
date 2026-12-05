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

package webshell

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"

	"github.com/bex-co/bex/lego/backend/internal/apps"
	"github.com/bex-co/bex/lego/backend/internal/shellticket"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway"
	"github.com/bex-co/bex/lego/backend/internal/sshgateway/gatewaytest"
)

// TestWebShellRealKubernetesResize is an opt-in check that the browser's
// resize frames reach a real shell's terminal over the gateway's exec stream
// (w22/036): the web shell runs in process with KubeExecutor against the pod
// BEX_TEST_EXEC_POD (<namespace>/<pod>, container BEX_TEST_EXEC_CONTAINER,
// default sandbox) through BEX_TEST_EXEC_KUBECONFIG.
func TestWebShellRealKubernetesResize(t *testing.T) {
	kubeconfig, pod := os.Getenv("BEX_TEST_EXEC_KUBECONFIG"), os.Getenv("BEX_TEST_EXEC_POD")
	namespace, podName, ok := strings.Cut(pod, "/")
	if kubeconfig == "" || !ok {
		t.Skip("set BEX_TEST_EXEC_KUBECONFIG and BEX_TEST_EXEC_POD=<namespace>/<pod> for the real-cluster web shell resize")
	}
	container := os.Getenv("BEX_TEST_EXEC_CONTAINER")
	if container == "" {
		container = "sandbox"
	}
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	resolver := &gatewaytest.FakeResolver{Target: apps.SSHInstanceTarget{
		ID: "srv-abcdeabcdeabcdeabcde-smoke", ServiceID: "srv-abcdeabcdeabcdeabcde",
		OwnerID: "tea-smoke", Namespace: namespace, PodName: podName, Container: container,
	}}
	executor := &sshgateway.KubeExecutor{Config: config, Client: clientset}
	srv := httptest.NewServer(newWSGateway(t, &gatewaytest.FakeStore{}, resolver, executor).Handler())
	defer srv.Close()
	conn, _, err := dialWS(t, srv, mintWS(t, shellticket.Claims{Subject: "user-1", ServiceID: "srv-abcdeabcdeabcdeabcde"}))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	var output strings.Builder
	exitCode := -1
	readUntil := func(done func() bool) {
		t.Helper()
		_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
		for !done() {
			messageType, data, err := conn.ReadMessage()
			if err != nil {
				t.Fatalf("terminal output %q, then %v", output.String(), err)
			}
			var control serverControl
			switch {
			case messageType == websocket.BinaryMessage:
				output.Write(data)
			case json.Unmarshal(data, &control) == nil && control.Type == "error":
				t.Fatalf("gateway error frame: %s", control.Message)
			case control.Type == "exit":
				exitCode = control.Code
			}
		}
	}
	send := func(messageType int, data string) {
		t.Helper()
		if err := conn.WriteMessage(messageType, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}

	send(websocket.TextMessage, `{"type":"resize","cols":100,"rows":30}`)
	time.Sleep(time.Second) // the size lands just after the shell starts
	send(websocket.BinaryMessage, "stty size\n")
	readUntil(func() bool { return strings.Contains(output.String(), "30 100") })
	send(websocket.TextMessage, `{"type":"resize","cols":120,"rows":40}`)
	time.Sleep(time.Second)
	send(websocket.BinaryMessage, "stty size; exit 7\n")
	readUntil(func() bool { return exitCode >= 0 })
	if !strings.Contains(output.String(), "40 120") || exitCode != 7 {
		t.Fatalf("terminal output %q, exit %d; want the resized 40x120 and exit 7", output.String(), exitCode)
	}
}
