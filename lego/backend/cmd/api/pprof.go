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
	"log"
	"net/http"
	"net/http/pprof"

	"github.com/bex-co/bex/lego/backend/internal/serve"
)

// startPprofServer serves net/http/pprof on addr, the loopback address
// loadConfig accepted for BEX_PPROF_ADDR, on a server of its own (w22/m1089):
// pprof is unauthenticated, so it never joins a mux the Service, the Ingress
// or the pod IP reaches. net/http/pprof's init also registers its handlers on
// http.DefaultServeMux, which no bex-api listener serves.
//
// A listener that fails is logged and does not end the process: a debug aid
// never takes the API down. The profile and trace handlers extend the write
// deadline by the duration they are asked for, so a 60 s CPU profile outlives
// newHTTPServer's WriteTimeout.
func startPprofServer(ctx context.Context, addr string) {
	mux := http.NewServeMux()
	mux.HandleFunc("/debug/pprof/", pprof.Index)
	mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
	mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
	mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
	mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	srv := newHTTPServer(addr, mux)
	log.Printf("bex-api pprof on %s (loopback only; reach it with kubectl port-forward)", addr)
	go func() {
		if err := serve.UntilShutdown(ctx, srv, serve.Options{}); err != nil {
			log.Printf("bex-api pprof: %v", err)
		}
	}()
}
