WORKROOT := $(shell pwd)
OUTDIR   := $(WORKROOT)/output

PLATFORM_BINARIES = platformcenter jobmanager quotamanager
PLATFORM_BINARIES_SRCS = $(foreach bin,${PLATFORM_BINARIES},./cmd/${bin}/)

PLATFORM_DIST_DIR = ${OUTDIR}/platform

INFO = \033[1;33m[INFO]: \033[0;36m
EINFO = \033[0m

LOCAL_GOCACHE=${WORKROOT}/.cache/go-build
GO = GOCACHE=${LOCAL_GOCACHE} $(shell which go)
GOLINT = $(shell which golangci-lint)
GOBUILD = ${GO} build
GOTEST = ${GO} test -cover

REMOTE_COMMITID := $(shell GIT_SSH_COMMAND="ssh -o ConnectTimeout=3" git ls-remote --heads ssh://git@gitlab.bjuci.io:222/ai-platform/platform-be.git refs/heads/main 2>/dev/null | cut -f 1 || echo "")

BUF = $(if $(BUFTOKEN),BUF_TOKEN=$(BUFTOKEN) )buf
# Get OS architecture
OSARCH=$(shell uname -m)
UNAME_S=$(shell uname -s)
KERNEL_NAME=$(shell uname -s | tr  'A-Z' 'a-z')

# First determine the OS, then the architecture
ifeq ($(KERNEL_NAME),darwin)
# macOS platform
ifeq ($(OSARCH),x86_64)
REL_OSARCH=darwin/amd64
else ifeq ($(OSARCH),arm64)
REL_OSARCH=darwin/arm64
else
REL_OSARCH=darwin/$(OSARCH)
endif
else
# Linux platform
ifeq ($(OSARCH),x86_64)
REL_OSARCH=linux/amd64
else ifeq ($(OSARCH),x64)
REL_OSARCH=linux/amd64
else ifeq ($(OSARCH),aarch64)
REL_OSARCH=linux/arm64
else ifeq ($(OSARCH),aarch64_be)
REL_OSARCH=linux/arm64
else ifeq ($(OSARCH),armv8b)
REL_OSARCH=linux/arm64
else ifeq ($(OSARCH),armv8l)
REL_OSARCH=linux/arm64
else ifeq ($(OSARCH),i386)
REL_OSARCH=linux/x86
else ifeq ($(OSARCH),i686)
REL_OSARCH=linux/x86
else ifeq ($(OSARCH),arm)
REL_OSARCH=linux/arm
else
REL_OSARCH=linux/$(OSARCH)
endif
endif

##@ Development

local: lint ut pack_bins localfvt-smoke ## for local test

citest: lint ut pack_bins localfvt-all ## For ci test

ut: deps ut-nodeps ## Run unit tests

ut-nodeps: ## Run unit tests without PB generation & tidy
	@echo -e "${INFO}running unittests(go test)...${EINFO}"
	${GOTEST} ./...

clean: clean-localfvt clean-dist clean-build ## Remove generated files and directories
	@echo -e "${INFO}removing ${OUTDIR}/ directory...${EINFO}"
	@rm -rf ${WORKROOT}/output/

clean-build: ## Remove generated files during building
	@echo -e "${INFO}removing cached or generated files...${EINFO}"
	@rm -rf ${WORKROOT}/.cache ${WORKROOT}/bazel-*/ ${WORKROOT}/logs/ ${WORKROOT}/swagger/

	@find . -name "*.pb.go" | xargs --no-run-if-empty rm
	@find . -name "*.pb.gw.go" | xargs --no-run-if-empty rm
	@find . -name "*.pb.validate.go" | xargs --no-run-if-empty rm

clean-dist: ## Remove only packaging files
	@echo -e "${INFO}removing packaging files...${EINFO}"
	@rm -rf ${PLATFORM_DIST_DIR} ${OUTDIR}/bins.tar

clean-localfvt: ## Remove only localfvt generated files
	@echo -e "${INFO}removing files in ${OUTDIR}/localfvt-*...${EINFO}"
	@rm -rf ${OUTDIR}/localfvt-*

pbgen: ## Generate protobuf files
	@echo -e "${INFO}generating protobuf files...${EINFO}"
	cd ${WORKROOT}/proto && ${BUF} dep update
	${BUF} generate
	${BUF} generate buf.build/envoyproxy/protoc-gen-validate
	@find ${WORKROOT}/output/pb2_py -type d -exec touch {}/__init__.py \;

deps: pbgen ## Update dependencies and generate protobuf files
	@echo -e "${INFO}running the go mod tidy...${EINFO}"
	go mod tidy
	@echo -e "${INFO}running the go install...${EINFO}"
	go install github.com/grpc-ecosystem/grpc-health-probe@latest

fvt-deps: ## Update dependencies for local FVT
	@echo -e "${INFO}running pip installing...${EINFO}"
	python3 -m venv venv
	venv/bin/python -m pip install -r requirements.txt

lint-protobuf:  ## Run buf lint
	@echo -e "${INFO}running buf lint...${EINFO}"
	buf lint proto/

lint: pbgen lint-code ## Run golangci-lint and generate protobuf

lint-code: ## Run golangci-lint
	@echo -e "${INFO}running the golangci-lint (code only)...${EINFO}"
	@if [ -n "${REMOTE_COMMITID}" ]; then \
		echo "Running incremental lint check from ${REMOTE_COMMITID}"; \
		$(GOLINT) run --new-from-rev ${REMOTE_COMMITID} --timeout 5m || (echo "lint failed"; exit 1); \
	else \
		echo "Running full lint check (no remote commit ID available)"; \
		$(GOLINT) run || (echo "lint failed"; exit 1); \
	fi

cmd: pbgen deps ut ## Build platform binaries
	@echo -e "${INFO}building $@ file...${EINFO}"
	@mkdir -p ${OUTDIR}/platform/bin
	${GOBUILD} -o ${OUTDIR}/platform/bin/ $(PLATFORM_BINARIES_SRCS)

pack_bins: cmd ## Packing all platform binaries
	@echo -e "${INFO}packaging $@ file...${EINFO}"
	@mkdir -p ${PLATFORM_DIST_DIR}/configs ${PLATFORM_DIST_DIR}/database/platform/ ${PLATFORM_DIST_DIR}/meta

	@cp -r ./configs/platform/pgsql ./configs/platform/auth ${OUTDIR}/platform/configs
	@cp -r ./deploy/platform/schema ./deploy/platform/init ${OUTDIR}/platform/database/platform/
	@cp -r ./build/package/platform/* ./build/package/platform_pgsqld.yaml ${OUTDIR}/platform/meta/

	tar -cf ${OUTDIR}/bins.tar -C ${OUTDIR}/platform .

# LocalFVT test configuration
PYTEST_CMD = venv/bin/python -m pytest
PYTEST_LINUX = ${PYTEST_CMD} .
PYTEST_MAC = ${PYTEST_CMD} -c pytest.arm64.ini .

# Helper function for running pytest based on platform
define run_pytest
	@if [ ${REL_OSARCH} = linux/amd64 ]; then \
		$(1); \
	elif [ ${REL_OSARCH} = darwin/amd64 ]; then \
		$(2); \
	elif [ ${REL_OSARCH} = darwin/arm64 ]; then \
		$(2); \
	else \
		$(3); \
	fi
endef

localfvt-smoke: pack_bins fvt-deps ## smoke test
	@echo -e "\e[1;33m[localfvt/smoke]:\e[1;36m running localfvt smoke cases on $(UNAME_S) (${REL_OSARCH})...\e[1;0m"
	$(call run_pytest,${PYTEST_LINUX} -m smoke,${PYTEST_MAC} -m smoke,${PYTEST_CMD} -m smoke)

localfvt-all: pack_bins fvt-deps ## all fvt test
	@echo -e "\e[1;33m[localfvt/all]:\e[1;36m running all localfvt tests on $(UNAME_S) (${REL_OSARCH})...\e[1;0m"
	$(call run_pytest,${PYTEST_LINUX},${PYTEST_MAC},${PYTEST_CMD})

localfvt: ## smoke test without building
	@echo -e "\e[1;33m[localfvt/all]:\e[1;36m running all localfvt tests on $(UNAME_S) (${REL_OSARCH})...\e[1;0m"
	$(call run_pytest,${PYTEST_LINUX} -m smoke,${PYTEST_MAC} -m smoke,${PYTEST_CMD} -m smoke)

pre-pr: ut lint localfvt-all ## Run required checks before submitting pull request
	@echo -e "${INFO}running pre-pr checks...${EINFO}"

##@ Help

help: ## Display this help message
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

.PHONY: help local citest deps pbgen cmd ut ut-nodeps lint pack_bins localfvt localfvt-smoke localfvt-all clean clean-build clean-dist clean-localfvt
