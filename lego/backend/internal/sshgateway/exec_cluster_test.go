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
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/tools/clientcmd"
	"k8s.io/client-go/tools/remotecommand"

	"github.com/bex-co/bex/lego/backend/internal/apps"
)

// TestKubeExecutorRealCluster is an opt-in check of the exec transport against
// a real kube-apiserver and kubelet (w22/036, ADR104 D7). The caller supplies a
// disposable Running pod whose container has /bin/sh, stty and sha256sum, and a
// kubeconfig whose identity holds what the gateway's Role holds:
//
//	BEX_TEST_EXEC_KUBECONFIG   kubeconfig file
//	BEX_TEST_EXEC_POD          <namespace>/<pod>
//	BEX_TEST_EXEC_CONTAINER    container (default sandbox)
//	BEX_TEST_EXEC_TRANSPORT    the transport every stream must use (default websocket)
//	BEX_TEST_EXEC_HOLD         streams to hold for the per-stream cost (default 0: skip)
func TestKubeExecutorRealCluster(t *testing.T) {
	kubeconfig, pod := os.Getenv("BEX_TEST_EXEC_KUBECONFIG"), os.Getenv("BEX_TEST_EXEC_POD")
	namespace, podName, ok := strings.Cut(pod, "/")
	if kubeconfig == "" || !ok {
		t.Skip("set BEX_TEST_EXEC_KUBECONFIG and BEX_TEST_EXEC_POD=<namespace>/<pod> for the real-cluster exec check")
	}
	container := os.Getenv("BEX_TEST_EXEC_CONTAINER")
	if container == "" {
		container = "sandbox"
	}
	wantTransport := os.Getenv("BEX_TEST_EXEC_TRANSPORT")
	if wantTransport == "" {
		wantTransport = ExecTransportWebSocket
	}
	config, err := clientcmd.BuildConfigFromFlags("", kubeconfig)
	if err != nil {
		t.Fatal(err)
	}
	clientset, err := kubernetes.NewForConfig(config)
	if err != nil {
		t.Fatal(err)
	}
	metrics := NewMetrics(prometheus.NewRegistry())
	executor := &KubeExecutor{Config: config, Client: clientset, Metrics: metrics}
	target := apps.SSHInstanceTarget{PodName: podName, Namespace: namespace, Container: container}
	ctx := context.Background()
	streams := func(transport string) float64 {
		return testutil.ToFloat64(metrics.execStreams.WithLabelValues(transport))
	}

	t.Run("exit code and streams", func(t *testing.T) {
		var stdout, stderr bytes.Buffer
		code, err := executor.Execute(ctx, target, []string{"sh", "-c", "echo out; echo err >&2; exit 3"}, false, nil, nil, &stdout, &stderr)
		if err != nil || code != 3 || stdout.String() != "out\n" || stderr.String() != "err\n" {
			t.Fatalf("Execute = %d, %v, stdout %q, stderr %q; want exit 3 with each stream apart", code, err, stdout.String(), stderr.String())
		}
	})

	t.Run("stdin to EOF and a large output", func(t *testing.T) {
		payload := make([]byte, 16<<20)
		_, _ = rand.Read(payload)
		var stdout bytes.Buffer
		code, err := executor.Execute(ctx, target, []string{"sha256sum"}, false, nil, bytes.NewReader(payload), &stdout, io.Discard)
		if want := fmt.Sprintf("%x", sha256.Sum256(payload)); err != nil || code != 0 || !strings.HasPrefix(stdout.String(), want) {
			t.Fatalf("Execute = %d, %v, stdout %q; want %s", code, err, stdout.String(), want)
		}
		counted := &countingWriter{}
		code, err = executor.Execute(ctx, target, []string{"head", "-c", "33554432", "/dev/urandom"}, false, nil, nil, counted, io.Discard)
		if err != nil || code != 0 || counted.n != 32<<20 {
			t.Fatalf("Execute = %d, %v after %d bytes; want all 32 MiB and exit 0", code, err, counted.n)
		}
	})

	// The first stty waits a second: on either transport the initial size
	// lands just after the process starts.
	t.Run("terminal resize", func(t *testing.T) {
		resizeCtx, cancel := context.WithCancel(ctx)
		defer cancel()
		sizes := NewSizeQueue(resizeCtx, &remotecommand.TerminalSize{Width: 100, Height: 30})
		stdin, stdinWriter := io.Pipe()
		output := &signalWriter{seen: make(chan struct{}, 1)}
		go func() {
			<-output.seen // the first stty size printed: the shell waits on read
			sizes.Push(remotecommand.TerminalSize{Width: 120, Height: 40})
			time.Sleep(time.Second)
			_, _ = io.WriteString(stdinWriter, "\n")
		}()
		code, err := executor.Execute(resizeCtx, target, []string{"sh", "-c", "sleep 1; stty size; read x; stty size"}, true, sizes, stdin, output, nil)
		if got := output.String(); err != nil || code != 0 || !strings.Contains(got, "30 100") || !strings.Contains(got, "40 120") {
			t.Fatalf("Execute = %d, %v, output %q; want the initial 30x100 and the resized 40x120", code, err, got)
		}
	})

	t.Run("missing pod is terminal", func(t *testing.T) {
		missing := target
		missing.PodName = podName + "-missing"
		code, err := executor.Execute(ctx, missing, []string{"true"}, false, nil, nil, io.Discard, io.Discard)
		if code != 126 || !errors.Is(err, ErrTargetTerminated) {
			t.Fatalf("Execute = %d, %v; want 126 and ErrTargetTerminated", code, err)
		}
	})

	// Four streams were served; the missing pod's exec is refused before any
	// upgrade, so it ends on SPDY whatever the Role holds.
	wantStreams := map[string]float64{ExecTransportWebSocket: 0, ExecTransportSPDY: 1}
	wantStreams[wantTransport] += 4
	for transport, want := range wantStreams {
		if got := streams(transport); got != want {
			t.Errorf("%s streams = %v, want %v", transport, got, want)
		}
	}

	hold, _ := strconv.Atoi(os.Getenv("BEX_TEST_EXEC_HOLD"))
	if hold <= 0 {
		return
	}
	draining := DrainingExecutor{Executor: executor, Budget: NewDrainBudget(64<<20, 128<<20)}
	var cpu0 syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &cpu0)
	const execs = 200
	for range execs {
		if code, err := draining.Execute(ctx, target, []string{"true"}, false, nil, nil, io.Discard, io.Discard); err != nil || code != 0 {
			t.Fatalf("true = %d, %v", code, err)
		}
	}
	var cpu1 syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &cpu1)
	cpuPerExec := time.Duration(syscall.TimevalToNsec(cpu1.Utime)+syscall.TimevalToNsec(cpu1.Stime)-syscall.TimevalToNsec(cpu0.Utime)-syscall.TimevalToNsec(cpu0.Stime)) / execs

	before := liveMemory()
	goroutinesBefore := runtime.NumGoroutine()
	holdCtx, release := context.WithCancel(ctx)
	var ready, done sync.WaitGroup
	var ended atomic.Int32
	for range hold {
		ready.Add(1)
		done.Add(1)
		go func() {
			defer done.Done()
			once := &onceWriter{ready: ready.Done}
			_, _ = draining.Execute(holdCtx, target, []string{"sh", "-c", "echo held; exec sleep 3600"}, false, nil, nil, once, io.Discard)
			ended.Add(1)
			once.once.Do(ready.Done)
		}()
	}
	ready.Wait()
	held := liveMemory()
	goroutinesHeld := runtime.NumGoroutine()
	failed := ended.Load()
	release()
	done.Wait()
	if failed > 0 {
		t.Fatalf("%d of %d held streams ended before they were released", failed, hold)
	}
	t.Logf("%s: %d held streams, %.2f MiB heap and stack each, %.1f goroutines each; a true exec %v of CPU",
		wantTransport, hold, float64(held-before)/float64(hold)/(1<<20), float64(goroutinesHeld-goroutinesBefore)/float64(hold), cpuPerExec)
}

// liveMemory is the heap and stack in use after a collection.
func liveMemory() int64 {
	runtime.GC()
	runtime.GC()
	var stats runtime.MemStats
	runtime.ReadMemStats(&stats)
	return int64(stats.HeapInuse + stats.StackInuse)
}

type countingWriter struct{ n int }

func (w *countingWriter) Write(p []byte) (int, error) {
	w.n += len(p)
	return len(p), nil
}

// signalWriter collects terminal output and signals its first write.
type signalWriter struct {
	mu   sync.Mutex
	buf  bytes.Buffer
	seen chan struct{}
}

func (w *signalWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	select {
	case w.seen <- struct{}{}:
	default:
	}
	return w.buf.Write(p)
}

func (w *signalWriter) String() string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.buf.String()
}

// onceWriter calls ready on the first output: the held stream is established.
type onceWriter struct {
	once  sync.Once
	ready func()
}

func (w *onceWriter) Write(p []byte) (int, error) {
	w.once.Do(w.ready)
	return len(p), nil
}
