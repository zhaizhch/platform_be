# Image URL to use all building/pushing image targets
IMG_NAME ?= aipilot-platform
VERSION ?= 2.0.0

# Use GitLab CI variables if available, otherwise fallback to git commands
BRANCH := $(if $(CI_COMMIT_REF_NAME),$(CI_COMMIT_REF_NAME),$(shell git rev-parse --abbrev-ref HEAD))
COMMIT := $(if $(CI_COMMIT_SHA),$(shell echo $(CI_COMMIT_SHA) | cut -c1-8),$(shell git rev-parse --short HEAD))
BUILD_TIME := $(shell date -u +"%Y-%m-%dT%H:%M:%SZ")

BUILD_NO ?= $(if $(CI_PIPELINE_IID),$(CI_PIPELINE_IID),0.$(COMMIT))

# Build tags
BUILD_TAGS ?= exclude_graphdriver_btrfs containers_image_openpgp
ALL_BUILD_TAGS += ${BUILD_TAGS} test

WORKROOT := $(shell pwd)
OUTDIR   := $(WORKROOT)/output

I18NDIR := $(WORKROOT)/internal/i18n/locales

CACHE_ROOT ?= $(WORKROOT)/.cache
PYTHON_VENV_DIR ?= $(WORKROOT)/venv

LOCAL_GOCACHE ?= $(CACHE_ROOT)/go-build
export GOCACHE := $(LOCAL_GOCACHE)
PYTHON_BIN := $(PYTHON_VENV_DIR)/bin/python

PLATFORM_BINARIES = platformcenter jobmanager quotamanager infercenter imageworker traincenter
PLATFORM_BINARIES_SRCS = $(foreach bin,${PLATFORM_BINARIES},./cmd/${bin}/)

PLATFORM_DIST_DIR = ${OUTDIR}/platform

INFO = \033[1;33m[INFO]: \033[0;36m
EINFO = \033[0m

GO := $(shell command -v go 2>/dev/null || which go 2>/dev/null)
GOLINT := $(shell command -v golangci-lint || which golangci-lint) run --allow-parallel-runners --build-tags "${ALL_BUILD_TAGS}"
GOBUILD = ${GO} build -tags "${BUILD_TAGS}"
GOTEST = ${GO} test -p 4 -cover -tags "${ALL_BUILD_TAGS}"

ifdef GITLAB_TOKEN
REMOTE_COMMITID := $(shell GIT_SSL_NO_VERIFY=true git ls-remote --heads "https://oauth2:${GITLAB_TOKEN}@gitlab.bjuci.io/ai-platform/platform-be.git" refs/heads/main 2>/dev/null | cut -f 1 || echo "")
else
REMOTE_COMMITID := $(shell GIT_SSH_COMMAND="ssh -o ConnectTimeout=3" git ls-remote --heads ssh://git@gitlab.bjuci.io:222/ai-platform/platform-be.git refs/heads/main 2>/dev/null | cut -f 1 || echo "")
endif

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

# Multi-architecture support
SUPPORTED_ARCHS := amd64 arm64

# Architecture selection logic
# 1. Use arch parameter if provided: make docker-build arch=arm64
# 2. Otherwise use current system architecture
ifdef arch
    TARGET_ARCH := $(arch)
else
    # set image arch for tag, using amd64 if x86_64
    TARGET_ARCH := $(OSARCH)
    ifeq ($(TARGET_ARCH), x86_64)
        TARGET_ARCH := amd64
    endif
endif

# Validate target architecture
ifeq ($(filter $(TARGET_ARCH),$(SUPPORTED_ARCHS)),)
    $(error Unsupported architecture: $(TARGET_ARCH). Supported: $(SUPPORTED_ARCHS))
endif

TAG := $(VERSION)-$(BUILD_NO)

# Dynamic image tags based on target architecture
IMG := $(IMG_NAME):$(TAG)-$(TARGET_ARCH)
LATEST_IMG := $(IMG_NAME):$(VERSION)-$(TARGET_ARCH)

# Architecture specific image tags
IMG_AMD64 := $(IMG_NAME):$(TAG)-amd64
IMG_ARM64 := $(IMG_NAME):$(TAG)-arm64
LATEST_IMG_AMD64 := $(IMG_NAME):$(VERSION)-amd64
LATEST_IMG_ARM64 := $(IMG_NAME):$(VERSION)-arm64

# override those varialbes to push into hub.bjuci.io/ai-platform in CI/CD
USE_PROD_REGISTRY ?= false
# Force USE_PROD_REGISTRY to false if BUILD_NO is 0
ifeq ($(BUILD_NO),0)
    USE_PROD_REGISTRY := false
endif
REGISTRY_URL ?= $(if $(filter true,$(USE_PROD_REGISTRY)),hub.bjuci.io/ai-platform,hub.bjuci.io/dev)
# REGISTRY account is required if Pushing image
REGISTRY_USER ?= demo
REGISTRY_TOKEN ?= demo

##@ Development

local: lint ut pack_bins localfvt-smoke ## for local test

quick: ## Quick build without lint, ut and localfvt (for development)
	@echo -e "${INFO}quick building...${EINFO}"
	@mkdir -p ${OUTDIR}/platform/bin ${OUTDIR}/platform/secrets
	${GOBUILD} -o ${OUTDIR}/platform/bin/ $(PLATFORM_BINARIES_SRCS)
	@mkdir -p ${PLATFORM_DIST_DIR}/configs ${PLATFORM_DIST_DIR}/template ${PLATFORM_DIST_DIR}/database/platform/  \
	${PLATFORM_DIST_DIR}/meta ${PLATFORM_DIST_DIR}/locales
	@cp -r ./configs/platform/* ${OUTDIR}/platform/configs
	@cp -r ./template/* ${OUTDIR}/platform/template
	@cp -r ./deploy/platform/* ${OUTDIR}/platform/database/platform/
	@cp -r ./build/package/platform/* ./build/package/platform_pgsqld.yaml ${OUTDIR}/platform/meta/
	@cp ./configs/platform/auth/key.sample ${OUTDIR}/platform/secrets/encryption.key
	@cp ./internal/i18n/locales/active.*.json ${OUTDIR}/platform/locales
	tar -cf ${OUTDIR}/bins.tar -C ${OUTDIR}/platform .

##@ Development serve
serve: pack_bins fvt-deps ## Start selected services and dependencies for local development
	@echo -e "${INFO}starting development services...${EINFO}"
	@if [ ! -x $(PYTHON_BIN) ]; then \
		echo -e "${INFO}python venv not found at $(PYTHON_VENV_DIR). Run 'make fvt-deps' first.${EINFO}"; \
		exit 1; \
	fi
	@$(PYTHON_BIN) ./script/serve $(SERVICES)

build: ## Build with optional tests (use test=true to enable tests)
	@if [ "$(test)" = "true" ]; then \
		echo -e "${INFO}building with tests...${EINFO}"; \
		$(MAKE) cmd pack_bins; \
	else \
		echo -e "${INFO}building without tests...${EINFO}"; \
		$(MAKE) pbgen; \
		$(MAKE) quick; \
	fi

citest: lint ut pack_bins localfvt-all ## For ci test

ut: deps ut-nodeps ## Run unit tests

ut-nodeps: ## Run unit tests without PB generation & tidy
	@echo -e "${INFO}running unittests(go test)...${EINFO}"
	${GOTEST} ./internal/...  ## Only test code under /internal directory

pbgen: ## Generate protobuf files
	@echo -e "${INFO}generating protobuf files...${EINFO}"
	cd ${WORKROOT}/proto && ${BUF} dep update
	${BUF} generate
	${BUF} generate buf.build/envoyproxy/protoc-gen-validate
	@find ${WORKROOT}/output/pb2_py -type d -exec touch {}/__init__.py \;

deps: pbgen ## Update dependencies and generate protobuf files
	@echo -e "${INFO}running the go mod tidy...${EINFO}"
	@mkdir -p $(LOCAL_GOCACHE) $(LOCAL_GOMODCACHE)
	$(GO) mod tidy
	@echo -e "${INFO}running the go install...${EINFO}"
	$(GO) install github.com/grpc-ecosystem/grpc-health-probe@latest
	$(GO) install github.com/nicksnyder/go-i18n/v2/goi18n@latest

fvt-deps: ## Update dependencies for local FVT
	@echo -e "${INFO}running pip installing...${EINFO}"
	@if [ ! -d $(PYTHON_VENV_DIR) ]; then \
		echo -e "${INFO}initializing python venv at $(PYTHON_VENV_DIR)...${EINFO}"; \
		mkdir -p $(dir $(PYTHON_VENV_DIR)); \
		python3 -m venv $(PYTHON_VENV_DIR); \
	else \
		echo -e "${INFO}using existing python venv at $(PYTHON_VENV_DIR)...${EINFO}"; \
	fi
	@echo -e "${INFO}activating python venv at $(PYTHON_VENV_DIR)...${EINFO}"
	@. $(PYTHON_VENV_DIR)/bin/activate; \
		pip config set global.index-url https://pypi.tuna.tsinghua.edu.cn/simple; \
		pip config set global.trusted-host pypi.tuna.tsinghua.edu.cn; \
		time pip install -r requirements.txt || (echo "pip install failed"; exit 1);

lint-protobuf:  ## Run buf lint
	@echo -e "${INFO}running buf lint...${EINFO}"
	buf lint proto/

lint: pbgen lint-code ## Run golangci-lint and generate protobuf

lint-code: ## Run golangci-lint
	@echo -e "${INFO}running the golangci-lint (code only)...${EINFO}"
	time $(GOLINT) || (echo "lint failed"; exit 1);

cmd: pbgen deps ut ## Build platform binaries
	@echo -e "${INFO}building $@ file...${EINFO}"
	@mkdir -p ${OUTDIR}/platform/bin
	${GOBUILD} -o ${OUTDIR}/platform/bin/ $(PLATFORM_BINARIES_SRCS)

pack_bins: cmd ## Packing all platform binaries
	@echo -e "${INFO}packaging $@ file...${EINFO}"
	@mkdir -p ${PLATFORM_DIST_DIR}/configs ${PLATFORM_DIST_DIR}/template ${PLATFORM_DIST_DIR}/database/platform/ \
	${PLATFORM_DIST_DIR}/meta ${PLATFORM_DIST_DIR}/secrets ${PLATFORM_DIST_DIR}/locales

	@cp -r ./configs/platform/* ${OUTDIR}/platform/configs
	@cp -r ./template/* ${OUTDIR}/platform/template
	@cp -r ./deploy/platform/* ${OUTDIR}/platform/database/platform/
	@cp -r ./build/package/platform/* ./build/package/platform_pgsqld.yaml ${OUTDIR}/platform/meta/
	@cp ./configs/platform/auth/key.sample ${OUTDIR}/platform/secrets/encryption.key
	@cp ./internal/i18n/locales/active.*.json ${OUTDIR}/platform/locales

	tar -cf ${OUTDIR}/bins.tar -C ${OUTDIR}/platform .

# LocalFVT test configuration
PYTEST_CMD = $(PYTHON_BIN) -m pytest -v -s
PYTEST_LINUX = ${PYTEST_CMD} test/localfvt
PYTEST_MAC = ${PYTEST_CMD} -c pytest.arm64.ini test/localfvt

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
	$(call run_pytest,${PYTEST_LINUX} -m "not manual",${PYTEST_MAC} -m "not manual",${PYTEST_CMD} -m "not manual")

localfvt: ## smoke test without building
	@echo -e "\e[1;33m[localfvt/all]:\e[1;36m running all localfvt tests on $(UNAME_S) (${REL_OSARCH})...\e[1;0m"
	$(call run_pytest,${PYTEST_LINUX} -m smoke,${PYTEST_MAC} -m smoke,${PYTEST_CMD} -m smoke)

manual: pack_bins fvt-deps ## run manual test cases only
	@echo -e "\e[1;33m[localfvt/manual]:\e[1;36m running manual test cases on $(UNAME_S) (${REL_OSARCH})...\e[1;0m"
	$(call run_pytest,${PYTEST_LINUX} -m manual,${PYTEST_MAC} -m manual,${PYTEST_CMD} -m manual)

pre-pr: ut lint localfvt-all ## Run required checks before submitting pull request
	@echo -e "${INFO}running pre-pr checks...${EINFO}"

##@ Docker Multi-Architecture Support

## Usage Examples:
## make docker-build                    # Build for current platform
## make docker-build arch=amd64         # Build for amd64
## make docker-build arch=arm64         # Build for arm64
## make docker-build-all                # Build for both amd64 and arm64
## make docker-push arch=arm64          # Push arm64 image
## make docker-push-all                 # Push both architectures

docker-build: ## Build docker image for specified architecture (use arch=xxx to specify, defaults to current platform).
	@echo -e "${INFO}running docker-build for $(TARGET_ARCH)...${EINFO}"
	docker buildx build --platform linux/$(TARGET_ARCH) --rm -t ${IMG} -f build/Dockerfile . \
		--build-arg BUILD_TIME=${BUILD_TIME} \
		--build-arg VERSION=${VERSION} \
		--build-arg BUILD_NO=${BUILD_NO} \
		--build-arg COMMIT=${COMMIT}

docker-build-amd64: ## Build docker image for amd64 architecture.
	@echo -e "${INFO}running docker-build for amd64...${EINFO}"
	docker buildx build --platform linux/amd64 --rm -t ${IMG_AMD64} -f build/Dockerfile . \
		--build-arg BUILD_TIME=${BUILD_TIME} \
		--build-arg VERSION=${VERSION} \
		--build-arg BUILD_NO=${BUILD_NO} \
		--build-arg COMMIT=${COMMIT}

docker-build-arm64: ## Build docker image for arm64 architecture.
	@echo -e "${INFO}running docker-build for arm64...${EINFO}"
	docker buildx build --platform linux/arm64 --rm -t ${IMG_ARM64} -f build/Dockerfile . \
		--build-arg BUILD_TIME=${BUILD_TIME} \
		--build-arg VERSION=${VERSION} \
		--build-arg BUILD_NO=${BUILD_NO} \
		--build-arg COMMIT=${COMMIT}

docker-build-all: docker-build-amd64 docker-build-arm64 ## Build docker images for both amd64 and arm64 architectures simultaneously.

docker-push: ## Push docker image for specified architecture to internal registry (use arch=xxx to specify, defaults to current platform).
	@echo -e "${INFO}running docker-push for $(TARGET_ARCH)...${EINFO}"
	-docker login ${REGISTRY_URL} -u ${REGISTRY_USER} -p ${REGISTRY_TOKEN}
	docker tag ${IMG} ${REGISTRY_URL}/${IMG}
	docker push ${REGISTRY_URL}/${IMG} && docker rmi ${REGISTRY_URL}/${IMG}
ifeq ($(USE_PROD_REGISTRY),true)
	docker tag ${IMG} ${REGISTRY_URL}/${LATEST_IMG}
	docker push ${REGISTRY_URL}/${LATEST_IMG} && docker rmi ${REGISTRY_URL}/${LATEST_IMG}
endif

docker-push-amd64: ## Push amd64 docker image to internal registry.
	@echo -e "${INFO}running docker-push for amd64...${EINFO}"
	-docker login ${REGISTRY_URL} -u ${REGISTRY_USER} -p ${REGISTRY_TOKEN}
	docker tag ${IMG_AMD64} ${REGISTRY_URL}/${IMG_AMD64}
	docker push ${REGISTRY_URL}/${IMG_AMD64} && docker rmi ${REGISTRY_URL}/${IMG_AMD64}
ifeq ($(USE_PROD_REGISTRY),true)
	docker tag ${IMG_AMD64} ${REGISTRY_URL}/${LATEST_IMG_AMD64}
	docker push ${REGISTRY_URL}/${LATEST_IMG_AMD64} && docker rmi ${REGISTRY_URL}/${LATEST_IMG_AMD64}
endif

docker-push-arm64: ## Push arm64 docker image to internal registry.
	@echo -e "${INFO}running docker-push for arm64...${EINFO}"
	-docker login ${REGISTRY_URL} -u ${REGISTRY_USER} -p ${REGISTRY_TOKEN}
	docker tag ${IMG_ARM64} ${REGISTRY_URL}/${IMG_ARM64}
	docker push ${REGISTRY_URL}/${IMG_ARM64} && docker rmi ${REGISTRY_URL}/${IMG_ARM64}
ifeq ($(USE_PROD_REGISTRY),true)
	docker tag ${IMG_ARM64} ${REGISTRY_URL}/${LATEST_IMG_ARM64}
	docker push ${REGISTRY_URL}/${LATEST_IMG_ARM64} && docker rmi ${REGISTRY_URL}/${LATEST_IMG_ARM64}
endif

docker-push-all: docker-push-amd64 docker-push-arm64 ## Push docker images for both amd64 and arm64 architectures.

##@ Clean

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

##@ Help

help: ## Display this help message
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

##@ i18n
i18n-extract: ## Extract active en msg into translation zh msg file
	@echo -e "${INFO}i18n extract en msg${EINFO}"
	@goi18n extract -outdir=${I18NDIR} -format=json
	@echo -e "${INFO}i18n generate msg for translating${EINFO}"
	@goi18n merge -outdir=${I18NDIR} -format=json ${I18NDIR}/active.*.json

i18n-merge: ## Merge zh msg file into active zh file
	@echo -e "${INFO}i18n merge zh translated msg into active zh file${EINFO}"
	@goi18n merge -outdir=${I18NDIR} -format=json ${I18NDIR}/active.*.json ${I18NDIR}/translate.*.json

.PHONY: help local quick build citest deps pbgen cmd ut ut-nodeps lint pack_bins localfvt localfvt-smoke localfvt-all manual clean clean-build clean-dist clean-localfvt docker-build docker-build-amd64 docker-build-arm64 docker-build-all docker-push docker-push-amd64 docker-push-arm64 docker-push-all docker-build-push-amd64 docker-build-push-arm64 docker-build-push-all
