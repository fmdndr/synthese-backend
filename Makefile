# File: Makefile
# Convenience targets for local development and CI.

GOBIN ?= $(shell go env GOPATH)/bin
PROTOC ?= protoc
SERVICES := gateway nutrition vision
IMAGE_REGISTRY ?= ghcr.io/fmd
IMAGE_TAG ?= dev

.PHONY: proto tidy build test docker docker-% run-% clean

## Regenerate Go stubs from api/proto/synthese.proto
proto:
	@command -v $(PROTOC) >/dev/null || (echo "protoc not installed" && exit 1)
	@command -v $(GOBIN)/protoc-gen-go >/dev/null || go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
	@command -v $(GOBIN)/protoc-gen-go-grpc >/dev/null || go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
	PATH="$$PATH:$(GOBIN)" $(PROTOC) \
		--proto_path=api/proto \
		--go_out=api/proto/gen/synthesepb --go_opt=paths=source_relative \
		--go-grpc_out=api/proto/gen/synthesepb --go-grpc_opt=paths=source_relative \
		api/proto/synthese.proto

tidy:
	go mod tidy

build:
	go build ./...

test:
	go test ./...

## docker-gateway / docker-nutrition / docker-vision
docker-%:
	docker build -f deploy/Dockerfile \
		--build-arg SERVICE=$* \
		-t $(IMAGE_REGISTRY)/synthese-$*:$(IMAGE_TAG) .

docker: $(addprefix docker-,$(SERVICES))

## run-gateway / run-nutrition / run-vision (host process, env from shell)
run-%:
	go run ./cmd/$*

clean:
	rm -rf api/proto/gen/synthesepb/*.pb.go

