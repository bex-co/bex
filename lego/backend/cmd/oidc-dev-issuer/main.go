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

// Command oidc-dev-issuer serves, for a kind proof only, the two things
// bex-api serves for Managed OIDC's node driver (docs/ADR116-managed-oidc.md
// D9, w41/m9): a workspace issuer's discovery and JWKS, signed with a key
// that lives in its memory, and the driver's pod-token answer
// (managedoidc.PodTokens, bex-api's own handler) against the cluster it runs
// in. The kind proof (lego/operator/internal/oidccsi, TestKindProof) runs it
// as a Deployment on kind,
// where no control-plane database holds a key. It is in no image bex ships.
//
//	oidc-dev-issuer --issuer-url http://oidc-dev-issuer.bex-system.svc:8091
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"k8s.io/apimachinery/pkg/runtime"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/config"

	"github.com/bex-co/bex/lego/backend/internal/managedoidc"
	"github.com/bex-co/bex/lego/backend/internal/oidcissuer"
	"github.com/bex-co/bex/lego/backend/internal/store"
	appv1alpha1 "github.com/bex-co/bex/lego/types/v1alpha1"
)

func main() {
	listen := flag.String("listen", ":8091", "the address to serve the issuer and the pod-token answer on")
	issuerURL := flag.String("issuer-url", "", "the issuer origin a token's iss names, as the verifier reaches it")
	flag.Parse()
	if *issuerURL == "" || flag.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "usage: oidc-dev-issuer --issuer-url <origin> [--listen :8091]")
		os.Exit(2)
	}
	if err := run(*listen, *issuerURL); err != nil {
		log.Fatalf("oidc-dev-issuer: %v", err)
	}
}

func run(listen, issuerURL string) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		return err
	}
	if err := appv1alpha1.AddToScheme(scheme); err != nil {
		return err
	}
	cfg, err := config.GetConfig()
	if err != nil {
		return err
	}
	cl, err := client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		return err
	}
	keys := &oidcissuer.KeySet{Store: &memoryKeys{}}
	if err := keys.Load(ctx); err != nil {
		return err
	}
	go keys.Run(ctx)
	issuer, err := oidcissuer.New(issuerURL, keys)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("POST "+appv1alpha1.ManagedOIDCPodTokensPath, &managedoidc.PodTokens{Client: cl, Issuer: issuer})
	mux.Handle("/", issuer)
	srv := &http.Server{Addr: listen, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()
	log.Printf("oidc-dev-issuer: serving %s and %s on %s", issuerURL, appv1alpha1.ManagedOIDCPodTokensPath, listen)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		return err
	}
	return nil
}

// memoryKeys is a key store that lives as long as the process: the first
// load bootstraps one key, which signs until the process ends.
type memoryKeys struct {
	mu   sync.Mutex
	keys []store.OIDCSigningKey
}

func (m *memoryKeys) OIDCSigningKeys(context.Context) ([]store.OIDCSigningKey, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]store.OIDCSigningKey(nil), m.keys...), nil
}

func (m *memoryKeys) BootstrapOIDCSigningKey(_ context.Context, kid string, der []byte) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.keys) > 0 {
		return false, nil
	}
	now := time.Now()
	m.keys = append(m.keys, store.OIDCSigningKey{KID: kid, PrivateKey: der, CreatedAt: now, ActivatesAt: now})
	return true, nil
}

func (m *memoryKeys) DeleteOIDCSigningKeys(context.Context, []string) error { return nil }
