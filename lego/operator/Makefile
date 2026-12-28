# Image URL to use all building/pushing image targets
IMG ?= controller:latest
# YEAR is the year in the generated code's license header: the one it was first committed with, never today's, which
# would leave the committed file stale, and CI red, from the first of January.
YEAR ?= 2026

# Get the currently used golang install path (in GOPATH/bin, unless GOBIN is set)
ifeq (,$(shell go env GOBIN))
GOBIN=$(shell go env GOPATH)/bin
else
GOBIN=$(shell go env GOBIN)
endif

# CONTAINER_TOOL defines the container tool to be used for building images.
# Be aware that the target commands are only tested with Docker which is
# scaffolded by default. However, you might want to replace it to use other
# tools. (i.e. podman)
CONTAINER_TOOL ?= docker

# Setting SHELL to bash allows bash commands to be executed by recipes.
# Options are set to exit when a recipe line exits non-zero or a piped command fails.
SHELL = /usr/bin/env bash -o pipefail
.SHELLFLAGS = -ec

.PHONY: all
all: build

##@ General

# The help target prints out all targets with their descriptions organized
# beneath their categories. The categories are represented by '##@' and the
# target descriptions by '##'. The awk command is responsible for reading the
# entire set of makefiles included in this invocation, looking for lines of the
# file as xyz: ## something, and then pretty-format the target and help. Then,
# if there's a line with ##@ something, that gets pretty-printed as a category.
# More info on the usage of ANSI control characters for terminal formatting:
# https://en.wikipedia.org/wiki/ANSI_escape_code#SGR_parameters
# More info on the awk command:
# http://linuxcommand.org/lc3_adv_awk.php

.PHONY: help
help: ## Display this help.
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_0-9-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ Development

# The codegen and the tests run with the workspace off, as CI does
# (operator-test.yml: GOWORK=off) and as the release image compiles the module
# (lego/Dockerfile has no go.work): the operator resolves standalone through its
# `replace …/lego/types => ../types`. With go.work on, controller-gen's ./...
# pattern fails on a Go 1.27 toolchain ("directory prefix . does not contain
# modules listed in go.work"), so `make test` stopped before testing anything.
manifests generate test: export GOWORK = off
test: export LC_ALL = C

.PHONY: manifests
manifests: controller-gen ## Generate WebhookConfiguration, ClusterRole and CustomResourceDefinition objects.
	"$(CONTROLLER_GEN)" rbac:roleName=manager-role crd webhook paths="./..." paths="../types/..." output:crd:artifacts:config=config/crd/bases

.PHONY: generate
generate: controller-gen ## Generate code containing DeepCopy, DeepCopyInto, and DeepCopyObject method implementations.
	"$(CONTROLLER_GEN)" object:headerFile="hack/boilerplate.go.txt",year=$(YEAR) paths="../types/..."

.PHONY: fmt
fmt: ## Run go fmt against code.
	go fmt ./...

.PHONY: vet
vet: ## Run go vet against code.
	go vet ./...

.PHONY: test
# The controller package is one long envtest binary; on the shared CI runners it
# grew from ~350s to past go test's default 10m package deadline (red main
# 2026-10-20), so the deadline is explicit and leaves room for runner load.
# However this run is stopped, its etcd and kube-apiserver stop with it
# (scripts/envtest_procs.py); $$PPID is make itself.
test: test-tool-download manifests generate fmt vet setup-envtest ## Run tests.
	KUBEBUILDER_ASSETS="$(shell "$(ENVTEST)" use $(ENVTEST_K8S_VERSION) --bin-dir "$(ENVTEST_ASSETS_DIR)" -p path)" $(HEAVY_LOCK) python3 -B "$(CURDIR)/../../scripts/envtest_procs.py" run $$PPID go test -timeout 30m $$(go list ./... | grep -v /e2e) -coverprofile cover.out

.PHONY: test-tool-download
test-tool-download: ## Test pinned tool download retries, and the generated header's year, without network access.
	bash hack/go-install.test.sh

# TODO(user): To use a different vendor for e2e tests, modify the setup under 'tests/e2e'.
# The default setup assumes Kind is pre-installed and builds/loads the Manager Docker image locally.
# kubectl kuberc is disabled by default for test isolation; enable with:
# - KUBECTL_KUBERC=true
# CertManager is installed by default; skip with:
# - CERT_MANAGER_INSTALL_SKIP=true
KIND_CLUSTER ?= control-plane-test-e2e

.PHONY: setup-test-e2e
setup-test-e2e: ## Set up a Kind cluster for e2e tests if it does not exist
	@command -v $(KIND) >/dev/null 2>&1 || { \
		echo "Kind is not installed. Please install Kind manually."; \
		exit 1; \
	}
	@case "$$($(KIND) get clusters)" in \
		*"$(KIND_CLUSTER)"*) \
			echo "Kind cluster '$(KIND_CLUSTER)' already exists. Skipping creation." ;; \
		*) \
			echo "Creating Kind cluster '$(KIND_CLUSTER)'..."; \
			$(KIND) create cluster --name $(KIND_CLUSTER) ;; \
	esac

.PHONY: test-e2e
test-e2e: setup-test-e2e manifests generate fmt vet ## Run the e2e tests. Expected an isolated environment using Kind.
	KIND=$(KIND) KIND_CLUSTER=$(KIND_CLUSTER) go test -tags=e2e ./test/e2e/ -v -ginkgo.v
	$(MAKE) cleanup-test-e2e

.PHONY: cleanup-test-e2e
cleanup-test-e2e: ## Tear down the Kind cluster used for e2e tests
	@$(KIND) delete cluster --name $(KIND_CLUSTER)

# Live-verify the tenant-isolation reachability matrix against the current
# kubeconfig cluster. Needs a CNI that enforces NetworkPolicy (Cilium/Calico)
# and the operator + platform policies deployed. Idempotent + self-cleaning.
.PHONY: verify-tenant-isolation
verify-tenant-isolation:
	bash $(CURDIR)/../../scripts/ops/verify-tenant-isolation.sh

# golangci-lint over a module, deadcode and the envtest suite each take GBs: on
# one machine they run one at a time, and the next waits and says for what
# (scripts/heavy_lock.py, w22/m1221). hack/deadcode.sh takes the lock itself.
HEAVY_LOCK = python3 -B "$(CURDIR)/../../scripts/heavy_lock.py"

# go-lint.yml runs the two halves as jobs side by side.
.PHONY: lint
lint: ## Run lint, formatting and reachability checks over all Go modules; fails if any does
	@rc=0; \
	$(MAKE) --no-print-directory lint-golangci || rc=1; \
	$(MAKE) --no-print-directory lint-deadcode || rc=1; \
	exit $$rc

.PHONY: lint-golangci
lint-golangci: golangci-lint ## Run golangci-lint and the formatting check over all Go modules
	@rc=0; \
	$(MAKE) --no-print-directory fmt-check || rc=1; \
	$(HEAVY_LOCK) "$(GOLANGCI_LINT)" run || rc=1; \
	( cd ../backend && $(HEAVY_LOCK) "$(GOLANGCI_LINT)" run ) || rc=1; \
	( cd ../types && $(HEAVY_LOCK) "$(GOLANGCI_LINT)" run ) || rc=1; \
	( cd ../cli && $(HEAVY_LOCK) "$(GOLANGCI_LINT)" run ) || rc=1; \
	exit $$rc

.PHONY: lint-deadcode
lint-deadcode: deadcode ## Run the whole-program reachability checks over all Go modules
	@bash hack/deadcode.sh "$(DEADCODE)"

# Only the operator's golangci-lint config enables the gofmt and goimports
# formatters, so backend, types and cli drifted (w21/060); gofmt itself checks all four.
# gofmt is the lint toolchain's (GO_LINT_TOOLCHAIN), never PATH's: gofmt's output
# changes between Go releases, and an older PATH gofmt refused files CI's go lint
# had formatted (w7/066). scripts/ship-gates.sh takes it from the same go.mod.
.PHONY: fmt-check
fmt-check: ## Fail if gofmt would change any file in the four Go modules
	@gofmt="$$(GOTOOLCHAIN=$(GO_LINT_TOOLCHAIN) go env GOROOT)/bin/gofmt" || exit 1; \
	bad=$$("$$gofmt" -l . ../backend ../types ../cli) || exit 1; \
	if [ -n "$$bad" ]; then echo "gofmt would change these files (run $$gofmt -w on them):" >&2; echo "$$bad" >&2; exit 1; fi

.PHONY: lint-backend
lint-backend: golangci-lint ## Run golangci-lint over the backend module only (enforces the id convention, docs/ADR020-identifiers.md)
	cd ../backend && $(HEAVY_LOCK) "$(GOLANGCI_LINT)" run

.PHONY: lint-fix
lint-fix: golangci-lint ## Run golangci-lint --fix over all modules (operator + backend + types + cli)
	$(HEAVY_LOCK) "$(GOLANGCI_LINT)" run --fix
	cd ../backend && $(HEAVY_LOCK) "$(GOLANGCI_LINT)" run --fix
	cd ../types && $(HEAVY_LOCK) "$(GOLANGCI_LINT)" run --fix
	cd ../cli && $(HEAVY_LOCK) "$(GOLANGCI_LINT)" run --fix

.PHONY: lint-config
lint-config: golangci-lint ## Verify all module configs allow concurrent lint runs
	@for module in . ../backend ../types ../cli; do \
		config="$$module/.golangci.yml"; \
		"$(GOLANGCI_LINT)" config verify --config "$$config" || exit 1; \
		grep -Eq '^[[:space:]]+allow-parallel-runners:[[:space:]]+true[[:space:]]*$$' "$$config" || \
			{ echo "$$config must allow parallel runners so checkouts can lint concurrently" >&2; exit 1; }; \
	done

##@ Build

.PHONY: build
build: manifests generate fmt vet ## Build manager binary.
	go build -o bin/manager ./cmd/manager

.PHONY: run
run: manifests generate fmt vet ## Run a controller from your host.
	go run ./cmd/manager

# If you wish to build the manager image targeting other platforms you can use the --platform flag.
# (i.e. docker build --platform linux/arm64). However, you must enable docker buildKit for it.
# More info: https://docs.docker.com/develop/develop-images/build_enhancements/
.PHONY: docker-build
docker-build: ## Build docker image with both binaries (root multi-module context).
	$(CONTAINER_TOOL) build -t ${IMG} -f ../Dockerfile ..

.PHONY: docker-push
docker-push: ## Push docker image with the manager.
	$(CONTAINER_TOOL) push ${IMG}

# PLATFORMS defines the target platforms for the manager image be built to provide support to multiple
# architectures. (i.e. make docker-buildx IMG=myregistry/mypoperator:0.0.1). To use this option you need to:
# - be able to use docker buildx. More info: https://docs.docker.com/build/buildx/
# - have enabled BuildKit. More info: https://docs.docker.com/develop/develop-images/build_enhancements/
# - be able to push the image to your registry (i.e. if you do not set a valid value via IMG=<myregistry/image:<tag>> then the export will fail)
# To adequately provide solutions that are compatible with multiple platforms, you should consider using this option.
PLATFORMS ?= linux/arm64,linux/amd64,linux/s390x,linux/ppc64le
.PHONY: docker-buildx
docker-buildx: ## Build and push docker image for the manager for cross-platform support
	# ../Dockerfile's builder already runs on $BUILDPLATFORM and cross-compiles.
	- $(CONTAINER_TOOL) buildx create --name control-plane-builder
	$(CONTAINER_TOOL) buildx use control-plane-builder
	- $(CONTAINER_TOOL) buildx build --push --platform=$(PLATFORMS) --tag ${IMG} -f ../Dockerfile ..
	- $(CONTAINER_TOOL) buildx rm control-plane-builder

.PHONY: build-installer
build-installer: manifests generate kustomize ## Generate a consolidated YAML with CRDs and deployment.
	mkdir -p dist
	@tmp="$$(mktemp -d config/.deploy.XXXXXX)"; trap 'rm -rf "$$tmp"' EXIT; \
		cp config/deploy/kustomization.yaml "$$tmp/kustomization.yaml"; \
		( cd "$$tmp" && "$(KUSTOMIZE)" edit set image controller=${IMG} kv-sni-proxy=${IMG} pg-sni-proxy=${IMG} static-server=${IMG} ); \
		"$(KUSTOMIZE)" build "$$tmp" > dist/install.yaml

##@ Deployment

ifndef ignore-not-found
  ignore-not-found = false
endif

.PHONY: install
install: manifests kustomize ## Install CRDs into the K8s cluster specified in ~/.kube/config.
	@out="$$( "$(KUSTOMIZE)" build config/crd 2>/dev/null || true )"; \
	if [ -n "$$out" ]; then echo "$$out" | "$(KUBECTL)" apply -f -; else echo "No CRDs to install; skipping."; fi

.PHONY: uninstall
uninstall: manifests kustomize ## Uninstall CRDs from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	@out="$$( "$(KUSTOMIZE)" build config/crd 2>/dev/null || true )"; \
	if [ -n "$$out" ]; then echo "$$out" | "$(KUBECTL)" delete --ignore-not-found=$(ignore-not-found) -f -; else echo "No CRDs to delete; skipping."; fi

.PHONY: deploy
deploy: manifests kustomize ## Deploy controller to the K8s cluster specified in ~/.kube/config.
	@tmp="$$(mktemp -d config/.deploy.XXXXXX)"; trap 'rm -rf "$$tmp"' EXIT; \
		cp config/deploy/kustomization.yaml "$$tmp/kustomization.yaml"; \
		( cd "$$tmp" && "$(KUSTOMIZE)" edit set image controller=${IMG} kv-sni-proxy=${IMG} pg-sni-proxy=${IMG} static-server=${IMG} ); \
		"$(KUSTOMIZE)" build "$$tmp" | "$(KUBECTL)" apply -f -

.PHONY: undeploy
undeploy: kustomize ## Undeploy controller from the K8s cluster specified in ~/.kube/config. Call with ignore-not-found=true to ignore resource not found errors during deletion.
	"$(KUSTOMIZE)" build config/default | "$(KUBECTL)" delete --ignore-not-found=$(ignore-not-found) -f -

##@ Dependencies

## Location to install dependencies to
LOCALBIN ?= $(shell pwd)/bin
$(LOCALBIN):
	mkdir -p "$(LOCALBIN)"

## Tool Binaries
KUBECTL ?= kubectl
KIND ?= kind
KUSTOMIZE ?= $(LOCALBIN)/kustomize
CONTROLLER_GEN ?= $(LOCALBIN)/controller-gen
ENVTEST ?= $(LOCALBIN)/setup-envtest
# ENVTEST_ASSETS_DIR holds the downloaded control-plane binaries. setup-envtest
# reuses a version already on disk without contacting GitHub, so CI points it at
# a home cache restored from the Actions cache: a checkout wipes bin/, so every job
# re-downloaded from GitHub releases, whose 502/503s failed two deploys' test
# stages on 2026-11-08 (runs 42463190719 and 42471620968).
ENVTEST_ASSETS_DIR ?= $(LOCALBIN)
GOLANGCI_LINT = $(LOCALBIN)/golangci-lint
DEADCODE = $(LOCALBIN)/deadcode

## Tool Versions
KUSTOMIZE_VERSION ?= v5.8.1
CONTROLLER_TOOLS_VERSION ?= v0.20.1

#ENVTEST_VERSION is the controller-runtime version whose setup-envtest to install. The release branches stopped carrying tools/setup-envtest at release-0.24 (`go install ...@release-0.25` answers "does not contain package"), so the module's own tag is used: it resolves for the nested module (0.24 and later) and for the main module (earlier releases).
ENVTEST_VERSION ?= $(shell v='$(call gomodver,sigs.k8s.io/controller-runtime)'; \
  [ -n "$$v" ] || { echo "Set ENVTEST_VERSION manually (controller-runtime replace has no tag)" >&2; exit 1; }; \
  printf '%s\n' "$$v")

#ENVTEST_K8S_VERSION is the version of Kubernetes to use for setting up ENVTEST binaries (i.e. 1.34)
ENVTEST_K8S_VERSION ?= $(shell v='$(call gomodver,k8s.io/api)'; \
  [ -n "$$v" ] || { echo "Set ENVTEST_K8S_VERSION manually (k8s.io/api replace has no tag)" >&2; exit 1; }; \
  printf '%s\n' "$$v" | sed -E 's/^v?[0-9]+\.([0-9]+).*/1.\1/')

GOLANGCI_LINT_VERSION ?= v2.15.0
DEADCODE_VERSION ?= v0.50.0

# The lint toolchain follows the workspace's HIGHEST module Go version (lego/cli,
# on the 1.27 line since the pinned render-oss/cli moved there). golangci-lint's
# own go.mod targets 1.26, so a default GOTOOLCHAIN builds the custom binary with
# 1.26 — which then refuses to analyze the 1.27 cli module ("the Go language
# version used to build golangci-lint is lower than the targeted Go version").
# Pinning the build toolchain here keeps `make lint` working on a 1.26 developer
# machine as well as on CI (where 1.27 is already installed, so nothing downloads).
GO_LINT_TOOLCHAIN ?= go$(shell sed -n 's/^go //p' ../cli/go.mod)
.PHONY: kustomize
kustomize: $(KUSTOMIZE) ## Download kustomize locally if necessary.
$(KUSTOMIZE): $(LOCALBIN)
	$(call go-install-tool,$(KUSTOMIZE),sigs.k8s.io/kustomize/kustomize/v5,$(KUSTOMIZE_VERSION))

.PHONY: controller-gen
controller-gen: $(CONTROLLER_GEN) ## Download controller-gen locally if necessary.
$(CONTROLLER_GEN): $(LOCALBIN)
	$(call go-install-tool,$(CONTROLLER_GEN),sigs.k8s.io/controller-tools/cmd/controller-gen,$(CONTROLLER_TOOLS_VERSION))

.PHONY: setup-envtest
setup-envtest: envtest ## Download the binaries required for ENVTEST in the local bin directory.
	@echo "Setting up envtest binaries for Kubernetes version $(ENVTEST_K8S_VERSION)..."
	@for attempt in 1 2 3 4 5; do \
		if "$(ENVTEST)" use $(ENVTEST_K8S_VERSION) --bin-dir "$(ENVTEST_ASSETS_DIR)" -p path; then exit 0; fi; \
		if [ "$$attempt" -eq 5 ]; then \
			echo "Error: Failed to set up envtest binaries for version $(ENVTEST_K8S_VERSION) after $$attempt attempts." >&2; \
			exit 1; \
		fi; \
		echo "Envtest setup attempt $$attempt failed; retrying in $$((attempt * 15))s..." >&2; \
		sleep $$((attempt * 15)); \
	done

.PHONY: envtest
envtest: $(ENVTEST) ## Download setup-envtest locally if necessary.
$(ENVTEST): $(LOCALBIN)
	$(call go-install-tool,$(ENVTEST),sigs.k8s.io/controller-runtime/tools/setup-envtest,$(ENVTEST_VERSION))

.PHONY: golangci-lint
golangci-lint: $(GOLANGCI_LINT) ## Download golangci-lint locally if necessary.
$(GOLANGCI_LINT): $(LOCALBIN)
	@[ -f "$(GOLANGCI_LINT)-$(GOLANGCI_LINT_VERSION)" ] || { \
		set -e; \
		echo "Downloading github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)"; \
		rm -f "$(GOLANGCI_LINT)"; \
		GOTOOLCHAIN=$(GO_LINT_TOOLCHAIN) GOBIN="$(LOCALBIN)" go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION); \
		mv "$(LOCALBIN)/golangci-lint" "$(GOLANGCI_LINT)-$(GOLANGCI_LINT_VERSION)"; \
	}
	@ln -sf "$$(realpath "$(GOLANGCI_LINT)-$(GOLANGCI_LINT_VERSION)")" "$(GOLANGCI_LINT)"
	@test -f .custom-gcl.yml && { \
		echo "Building custom golangci-lint with plugins..." && \
		GOTOOLCHAIN=$(GO_LINT_TOOLCHAIN) $(GOLANGCI_LINT) custom --destination $(LOCALBIN) --name golangci-lint-custom && \
		mv -f $(LOCALBIN)/golangci-lint-custom $(GOLANGCI_LINT); \
	} || true

# The analyzer type-checks the workspace against the standard library of the Go
# that `go list` runs (lego/go.work's), and one built by an older Go refuses it
# ("package requires newer Go version go1.27", w7/066). So it is built with the
# lint toolchain and cached per toolchain: a binary an older Go built is never reused.
.PHONY: deadcode
deadcode: $(DEADCODE) ## Download the whole-program unreachable-code analyzer.
$(DEADCODE): export GOTOOLCHAIN = $(GO_LINT_TOOLCHAIN)
$(DEADCODE): $(LOCALBIN)
	$(call go-install-tool,$(DEADCODE),golang.org/x/tools/cmd/deadcode,$(DEADCODE_VERSION),-$(GO_LINT_TOOLCHAIN))

# go-install-tool will 'go install' any package with custom target and name of binary, if it doesn't exist
# $1 - target path with name of binary
# $2 - package url which can be installed
# $3 - specific version of package
# $4 - optional suffix of the cached binary's name, for a build input other than the version
define go-install-tool
@[ -f "$(1)-$(3)$(4)" ] && [ "$$(readlink -- "$(1)" 2>/dev/null)" = "$(1)-$(3)$(4)" ] || { \
set -e; \
package=$(2)@$(3) ;\
echo "Downloading $${package}" ;\
rm -f "$(1)" ;\
GOBIN="$(LOCALBIN)" bash hack/go-install.sh "$${package}" ;\
mv "$(LOCALBIN)/$$(basename "$(1)")" "$(1)-$(3)$(4)" ;\
} ;\
ln -sf "$$(realpath "$(1)-$(3)$(4)")" "$(1)"
endef

define gomodver
$(shell go list -m -f '{{if .Replace}}{{.Replace.Version}}{{else}}{{.Version}}{{end}}' $(1) 2>/dev/null)
endef
