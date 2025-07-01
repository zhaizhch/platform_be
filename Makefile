WORKROOT := $(shell pwd)
OUTDIR   := $(WORKROOT)/output

PLATFORM_BINARIES = platformcenter jobmanager quotamanager
PLATFORM_BINARIES_SRCS = $(foreach bin,${PLATFORM_BINARIES},./cmd/${bin}/)

INFO = \033[1;33m[INFO]: \033[0;36m
EINFO = \033[0m

LOCAL_GOCACHE=${WORKROOT}/.cache/go-build
GO = GOCACHE=${LOCAL_GOCACHE} $(shell which go)
GOLINT = $(shell which golangci-lint)
GOBUILD = ${GO} build
GOTEST = ${GO} test

REMOTE_COMMITID := $(shell git ls-remote --heads ssh://git@gitlab.bjuci.io:222/ai-platform/platform-be.git refs/heads/main | cut -f 1)

LOCALFVT_PARALLEL := 8

BUF = $(if $(BUFTOKEN),BUF_TOKEN=$(BUFTOKEN) )buf
# Get OS architecture
OSARCH=$(shell uname -m)
UNAME_S=$(shell uname -s)
KERNEL_NAME=$(shell uname -s | tr  'A-Z' 'a-z')
ifeq ($(OSARCH),x86_64)
REL_OSARCH=linux/amd64
ifeq ($(KERNEL_NAME),darwin)
REL_OSARCH=darwin/amd64
endif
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

##@ Development

local: lint ut pack_bins localfvt-smoke ## for local test

citest: lint ut pack_bins localfvt-all ## For ci test

ut: pbgen deps ## Run unit tests
	@echo -e "${INFO}running unittests(go test)...${EINFO}"
	${GOTEST} ./...

ut-nodeps: ## Run unit tests without PB generation & tidy
	@echo -e "${INFO}running unittests(go test)...${EINFO}"
	${GOTEST} ./...

clean: ## Remove generated files and directories
	@echo -e "${INFO}removing ${OUTDIR}/ directory...${EINFO}"
	@rm -rf ${WORKROOT}/output/ ${WORKROOT}/.cache ${WORKROOT}/bazel-*/ ${WORKROOT}/logs/ ${WORKROOT}/swagger/
	@echo -e "${INFO}removing generated files...${EINFO}"
	@find . -name "*.pb.go" | xargs --no-run-if-empty rm
	@find . -name "*.pb.gw.go" | xargs --no-run-if-empty rm
	@find . -name "*.pb.validate.go" | xargs --no-run-if-empty rm

pbgen: ## Generate protobuf files
	@echo -e "${INFO}generating protobuf files...${EINFO}"
	cd ${WORKROOT}/proto && ${BUF} dep update
	${BUF} generate
	${BUF} generate buf.build/envoyproxy/protoc-gen-validate

deps: pbgen ## Update dependencies and generate protobuf files
	@echo -e "${INFO}running the go mod tidy...${EINFO}"
	go mod tidy
	@echo -e "${INFO}running the go install...${EINFO}"
	go install github.com/grpc-ecosystem/grpc-health-probe@latest

fvt-deps: ## Update dependencies for local FVT
	@echo -e "${INFO}running pip installing...${EINFO}"
	python3 -m venv venv
	venv/bin/python -m pip install -r requirements.txt

lint: pbgen ## Run golangci-lint
	@echo -e "${INFO}running the golangci-lint...${EINFO}"
	@set -e; $(GOLINT) run --new-from-rev ${REMOTE_COMMITID}|| (echo "lint failed"; exit 1)

cmd: pbgen deps ut ## Build platform binaries
	@echo -e "${INFO}building $@ file...${EINFO}"
	@mkdir -p ${OUTDIR}/platform/bin
	${GOBUILD} -o ${OUTDIR}/platform/bin/ $(PLATFORM_BINARIES_SRCS)

pack_bins: cmd ## Packing all platform binaries
	@echo -e "${INFO}packaging $@ file...${EINFO}"
	@mkdir -p ${OUTDIR}/platform/configs ${OUTDIR}/platform/database/platform/ ${OUTDIR}/platform/meta

	@cp -r ./configs/platform/pgsql ./configs/platform/auth ${OUTDIR}/platform/configs
	@cp -r ./deploy/platform/schema ./deploy/platform/init ${OUTDIR}/platform/database/platform/
	@cp -r ./build/package/platform/* ./build/package/platform_pgsqld.yaml ${OUTDIR}/platform/meta/

	tar -cf ${OUTDIR}/bins.tar -C ${OUTDIR}/platform .

localfvt-smoke: pack_bins fvt-deps ## smoke test
	@echo -e "\e[1;33m[localfvt/smoke]:\e[1;36m running localfvt smoke cases on $(UNAME_S)...\e[1;0m"
	if [ ${REL_OSARCH} = linux/amd64 ];then\
		venv/bin/python -m pytest . -m smoke -n $(LOCALFVT_PARALLEL);\
	elif [ ${REL_OSARCH} = linux/arm64 ] || [ ${REL_OSARCH} = darwin/amd64 ];then\
		venv/bin/python -m pytest -c pytest.arm64.ini . -m smoke;\
	fi

localfvt-all: pack_bins fvt-deps ## all fvt test
	@echo -e "\e[1;33m[localfvt/all]:\e[1;36m running all localfvt tests on $(UNAME_S)...\e[1;0m"
	if [ ${REL_OSARCH} = linux/amd64 ];then\
		venv/bin/python -m pytest . -n $(LOCALFVT_PARALLEL);\
	elif [ ${REL_OSARCH} = linux/arm64 ] || [ ${REL_OSARCH} = darwin/amd64 ];then\
		venv/bin/python -m pytest -c pytest.arm64.ini .;\
	fi


##@ Help

help: ## Display this help message
	@awk 'BEGIN {FS = ":.*##"; printf "\nUsage:\n  make \033[36m<target>\033[0m\n"} /^[a-zA-Z_-]+:.*?##/ { printf "  \033[36m%-15s\033[0m %s\n", $$1, $$2 } /^##@/ { printf "\n\033[1m%s\033[0m\n", substr($$0, 5) } ' $(MAKEFILE_LIST)

.PHONY: ut pack_bins clean pbgen deps lint cmd help localfvt-smoke localfvt-all citest local
