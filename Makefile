.PHONY: build test install publish-toolserver

include internal/services/makeconfig

VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS ?= -X github.com/Compustretch/devo/internal/cli.appVersion=$(VERSION)
GOTESTSUM_VERSION ?= v1.13.0
TOOLSERVER_IMAGE ?= ghcr.io/compustretch/toolserver:$(TOOLSERVER_VERSION)

# Build the Devo CLI and the standalone toolserver image used by generated projects.
build:
	mkdir -p bin
	go build -ldflags "$(LDFLAGS)" -o bin/devo ./cmd/devo
	docker build --build-arg TOOLSERVER_VERSION=$(TOOLSERVER_VERSION) -t $(TOOLSERVER_IMAGE) -f toolserver/Dockerfile toolserver

# Publish the image after authenticating with: docker login ghcr.io
publish-toolserver:
	docker push $(TOOLSERVER_IMAGE)

test:
	go run gotest.tools/gotestsum@$(GOTESTSUM_VERSION) --format=testname --no-color=false -- ./...

install:
	go install -ldflags "$(LDFLAGS)" ./cmd/devo
