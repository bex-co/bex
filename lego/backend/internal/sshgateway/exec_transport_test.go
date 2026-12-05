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
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/util/remotecommand"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	clientremotecommand "k8s.io/client-go/tools/remotecommand"
	"k8s.io/streaming/pkg/httpstream"
	"k8s.io/streaming/pkg/httpstream/spdy"
	"k8s.io/streaming/pkg/httpstream/wsstream"

	"github.com/bex-co/bex/lego/backend/internal/apps"
)

// fakeAPIServer is just enough kube-apiserver for KubeExecutor: the target
// Pod's GET, and pods/exec over WebSocket (v5.channel.k8s.io) or SPDY
// (v4.channel.k8s.io), running one of the fake commands in runFakeCommand.
type fakeAPIServer struct {
	pod *corev1.Pod
	// refuseWebSocket answers a WebSocket exec 403, as a v1.34 kube-apiserver
	// does when the caller holds create but not get on pods/exec.
	refuseWebSocket bool

	mu         sync.Mutex
	transports []string
	protocols  []string
}

func (f *fakeAPIServer) record(transport, protocol string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.transports = append(f.transports, transport)
	f.protocols = append(f.protocols, protocol)
}

func (f *fakeAPIServer) requests() ([]string, []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.transports), slices.Clone(f.protocols)
}

func (f *fakeAPIServer) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	if !strings.HasSuffix(req.URL.Path, "/exec") {
		writeStatus(w, f.podStatus())
		return
	}
	switch {
	case wsstream.IsWebSocketRequest(req):
		f.record(ExecTransportWebSocket, req.Header.Get("Sec-WebSocket-Protocol"))
		if req.Method != http.MethodGet {
			writeStatus(w, &metav1.Status{Code: http.StatusMethodNotAllowed})
			return
		}
		if f.refuseWebSocket {
			writeStatus(w, &metav1.Status{Status: metav1.StatusFailure, Reason: metav1.StatusReasonForbidden, Code: http.StatusForbidden,
				Message: `pods "pod" is forbidden: cannot get resource "pods/exec"`})
			return
		}
		serveWebSocketExec(w, req)
	case req.Method == http.MethodPost && httpstream.IsUpgradeRequest(req):
		f.record(ExecTransportSPDY, req.Header.Get(httpstream.HeaderProtocolVersion))
		serveSPDYExec(w, req)
	default:
		writeStatus(w, &metav1.Status{Code: http.StatusBadRequest})
	}
}

// podStatus answers the target classification's Pod GET.
func (f *fakeAPIServer) podStatus() any {
	if f.pod == nil {
		return &metav1.Status{TypeMeta: metav1.TypeMeta{Kind: "Status", APIVersion: "v1"}, Status: metav1.StatusFailure,
			Reason: metav1.StatusReasonNotFound, Code: http.StatusNotFound}
	}
	pod := f.pod.DeepCopy()
	pod.TypeMeta = metav1.TypeMeta{Kind: "Pod", APIVersion: "v1"}
	return pod
}

func writeStatus(w http.ResponseWriter, body any) {
	code := http.StatusOK
	if status, ok := body.(*metav1.Status); ok {
		code = int(status.Code)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(body)
}

// runFakeCommand plays the command the exec asked for and returns the status
// kube-apiserver writes on the error stream.
func runFakeCommand(command []string, stdin io.Reader, stdout, stderr io.Writer, resizes <-chan clientremotecommand.TerminalSize) metav1.Status {
	switch strings.Join(command, " ") {
	case "split-exit-3":
		_, _ = io.WriteString(stdout, "to stdout\n")
		_, _ = io.WriteString(stderr, "to stderr\n")
		return metav1.Status{Status: metav1.StatusFailure, Reason: remotecommand.NonZeroExitCodeReason,
			Details: &metav1.StatusDetails{Causes: []metav1.StatusCause{{Type: remotecommand.ExitCodeCauseType, Message: "3"}}}}
	case "cat":
		// Returns only once the client half-closes stdin, which is how a
		// file upload's tar learns the archive ended.
		_, _ = io.Copy(stdout, stdin)
	case "resize":
		for range 2 {
			size, ok := <-resizes
			if !ok {
				break
			}
			_, _ = fmt.Fprintf(stdout, "%dx%d\n", size.Width, size.Height)
		}
	default:
		return metav1.Status{Status: metav1.StatusFailure, Reason: metav1.StatusReasonInternalError,
			Message: "Internal error occurred: unable to upgrade connection: container not found"}
	}
	return metav1.Status{Status: metav1.StatusSuccess}
}

func serveWebSocketExec(w http.ResponseWriter, req *http.Request) {
	query := req.URL.Query()
	channel := func(requested bool, kind wsstream.ChannelType) wsstream.ChannelType {
		if requested {
			return kind
		}
		return wsstream.IgnoreChannel
	}
	channels := make([]wsstream.ChannelType, 5)
	channels[remotecommand.StreamStdIn] = channel(query.Get("stdin") == "true", wsstream.ReadChannel)
	channels[remotecommand.StreamStdOut] = channel(query.Get("stdout") == "true", wsstream.WriteChannel)
	channels[remotecommand.StreamStdErr] = channel(query.Get("stderr") == "true", wsstream.WriteChannel)
	channels[remotecommand.StreamErr] = wsstream.WriteChannel
	channels[remotecommand.StreamResize] = wsstream.ReadChannel
	conn := wsstream.NewConn(map[string]wsstream.ChannelProtocolConfig{
		remotecommand.StreamProtocolV5Name: {Binary: true, Channels: channels},
	})
	_, streams, err := conn.Open(w, req)
	if err != nil {
		return
	}
	defer conn.Close() //nolint:errcheck
	resizes := make(chan clientremotecommand.TerminalSize)
	go func() {
		defer close(resizes)
		decoder := json.NewDecoder(streams[remotecommand.StreamResize])
		for {
			var size clientremotecommand.TerminalSize
			if decoder.Decode(&size) != nil {
				return
			}
			select {
			case resizes <- size:
			case <-req.Context().Done():
				return
			}
		}
	}()
	status := runFakeCommand(query["command"], streams[remotecommand.StreamStdIn], streams[remotecommand.StreamStdOut], streams[remotecommand.StreamStdErr], resizes)
	body, _ := json.Marshal(status)
	_, _ = streams[remotecommand.StreamErr].Write(body)
}

func serveSPDYExec(w http.ResponseWriter, req *http.Request) {
	if _, err := httpstream.Handshake(req, w, []string{remotecommand.StreamProtocolV4Name}); err != nil {
		return
	}
	type created struct {
		stream    httpstream.Stream
		replySent <-chan struct{}
	}
	createdCh := make(chan created)
	conn := spdy.NewResponseUpgrader().UpgradeResponse(w, req, func(stream httpstream.Stream, replySent <-chan struct{}) error {
		createdCh <- created{stream, replySent}
		return nil
	})
	if conn == nil {
		return
	}
	defer conn.Close() //nolint:errcheck
	query := req.URL.Query()
	want := 1 // the error stream
	for _, name := range []string{"stdin", "stdout", "stderr"} {
		if query.Get(name) == "true" {
			want++
		}
	}
	streams := map[string]io.ReadWriter{}
	for len(streams) < want {
		select {
		case c := <-createdCh:
			<-c.replySent
			streams[c.stream.Headers().Get(corev1.StreamType)] = c.stream
		case <-time.After(10 * time.Second):
			return
		}
	}
	status := runFakeCommand(query["command"], streams[corev1.StreamTypeStdin], streams[corev1.StreamTypeStdout], streams[corev1.StreamTypeStderr], nil)
	body, _ := json.Marshal(status)
	_, _ = streams[corev1.StreamTypeError].Write(body)
}

func newFakeAPIExecutor(t *testing.T, server *fakeAPIServer) (*KubeExecutor, *Metrics) {
	t.Helper()
	httpServer := httptest.NewServer(server)
	t.Cleanup(httpServer.Close)
	config := &rest.Config{Host: httpServer.URL}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	metrics := NewMetrics(prometheus.NewRegistry())
	return &KubeExecutor{Config: config, Client: clientset, Metrics: metrics}, metrics
}

var fakeTarget = apps.SSHInstanceTarget{PodName: "pod", Namespace: "ns", Container: "sandbox"}

func TestKubeExecutorStreamsOverWebSocket(t *testing.T) {
	server := &fakeAPIServer{}
	executor, metrics := newFakeAPIExecutor(t, server)
	var stdout, stderr bytes.Buffer
	code, err := executor.Execute(context.Background(), fakeTarget, []string{"split-exit-3"}, false, nil, nil, &stdout, &stderr)
	if err != nil || code != 3 {
		t.Fatalf("Execute = %d, %v; want exit 3 and no error", code, err)
	}
	if stdout.String() != "to stdout\n" || stderr.String() != "to stderr\n" {
		t.Fatalf("stdout %q stderr %q, want each on its own stream", stdout.String(), stderr.String())
	}
	transports, protocols := server.requests()
	if !slices.Equal(transports, []string{ExecTransportWebSocket}) || protocols[0] != remotecommand.StreamProtocolV5Name {
		t.Fatalf("exec requests %v offering %q, want one WebSocket exec offering only %s", transports, protocols, remotecommand.StreamProtocolV5Name)
	}
	if got := testutil.ToFloat64(metrics.execStreams.WithLabelValues(ExecTransportWebSocket)); got != 1 {
		t.Fatalf("websocket streams = %v, want 1", got)
	}
	if got := testutil.ToFloat64(metrics.execStreams.WithLabelValues(ExecTransportSPDY)); got != 0 {
		t.Fatalf("spdy streams = %v, want 0", got)
	}
}

// A file upload ends when its tar reads EOF on stdin: v5's stream close is
// what carries that over a WebSocket, and why the executor offers only v5.
func TestKubeExecutorWebSocketClosesStdin(t *testing.T) {
	executor, _ := newFakeAPIExecutor(t, &fakeAPIServer{})
	var stdout, stderr bytes.Buffer
	code, err := executor.Execute(context.Background(), fakeTarget, []string{"cat"}, false, nil, strings.NewReader("archive bytes"), &stdout, &stderr)
	if err != nil || code != 0 || stdout.String() != "archive bytes" {
		t.Fatalf("Execute = %d, %v, stdout %q; want the stdin echoed and exit 0", code, err, stdout.String())
	}
}

// Native SSH and the web shell push window changes through a SizeQueue.
func TestKubeExecutorWebSocketResizesTerminal(t *testing.T) {
	executor, _ := newFakeAPIExecutor(t, &fakeAPIServer{})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	sizes := NewSizeQueue(ctx, &clientremotecommand.TerminalSize{Width: 80, Height: 24})
	sizes.Push(clientremotecommand.TerminalSize{Width: 120, Height: 40})
	var stdout bytes.Buffer
	stdin, stdinWriter := io.Pipe()
	defer stdinWriter.Close() //nolint:errcheck
	code, err := executor.Execute(ctx, fakeTarget, []string{"resize"}, true, sizes, stdin, &stdout, nil)
	if err != nil || code != 0 || stdout.String() != "80x24\n120x40\n" {
		t.Fatalf("Execute = %d, %v, stdout %q; want both terminal sizes delivered", code, err, stdout.String())
	}
}

func TestKubeExecutorWebSocketClassifiesTarget(t *testing.T) {
	oomKilled := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "pod", Namespace: "ns"}, Status: corev1.PodStatus{
		Phase: corev1.PodRunning,
		ContainerStatuses: []corev1.ContainerStatus{{Name: "sandbox", State: corev1.ContainerState{
			Terminated: &corev1.ContainerStateTerminated{Reason: "OOMKilled", ExitCode: 137},
		}}},
	}}
	for name, tc := range map[string]struct {
		pod  *corev1.Pod
		want error
	}{
		"terminated container": {pod: oomKilled, want: ErrTargetTerminated},
		"pod gone":             {want: ErrTargetTerminated},
		"pod not ready":        {pod: readyPod(corev1.ConditionFalse), want: ErrTargetNotReady},
	} {
		t.Run(name, func(t *testing.T) {
			if tc.pod != nil {
				tc.pod.Name, tc.pod.Namespace = "pod", "ns"
			}
			executor, _ := newFakeAPIExecutor(t, &fakeAPIServer{pod: tc.pod})
			code, err := executor.Execute(context.Background(), fakeTarget, []string{"container-gone"}, false, nil, nil, io.Discard, io.Discard)
			if code != 126 || !errors.Is(err, tc.want) {
				t.Fatalf("Execute = %d, %v; want 126 and %v", code, err, tc.want)
			}
			var terminated *TargetTerminatedError
			if tc.pod == oomKilled && (!errors.As(err, &terminated) || terminated.Reason != "OOMKilled" || terminated.ExitCode == nil || *terminated.ExitCode != 137) {
				t.Fatalf("err = %#v, want the container's OOMKilled exit 137", err)
			}
		})
	}
}

// A kube-apiserver that refuses the WebSocket upgrade still serves the exec
// over SPDY, with the same exit code and streams, and the stream counts as
// SPDY.
func TestKubeExecutorFallsBackToSPDY(t *testing.T) {
	server := &fakeAPIServer{refuseWebSocket: true}
	executor, metrics := newFakeAPIExecutor(t, server)
	var stdout, stderr bytes.Buffer
	code, err := executor.Execute(context.Background(), fakeTarget, []string{"split-exit-3"}, false, nil, nil, &stdout, &stderr)
	if err != nil || code != 3 || stdout.String() != "to stdout\n" || stderr.String() != "to stderr\n" {
		t.Fatalf("Execute = %d, %v, stdout %q, stderr %q; want exit 3 with each stream apart", code, err, stdout.String(), stderr.String())
	}
	if transports, _ := server.requests(); !slices.Equal(transports, []string{ExecTransportWebSocket, ExecTransportSPDY}) {
		t.Fatalf("exec requests %v, want the refused WebSocket then SPDY", transports)
	}
	if got := testutil.ToFloat64(metrics.execStreams.WithLabelValues(ExecTransportSPDY)); got != 1 {
		t.Fatalf("spdy streams = %v, want 1", got)
	}
}
