.PHONY: all build test vet lint fmt run

all: build test vet

build:
	CGO_ENABLED=0 go build ./...

test:
	CGO_ENABLED=0 go test ./...

vet:
	CGO_ENABLED=0 go vet ./...

lint: vet
	CGO_ENABLED=0 staticcheck ./...

fmt:
	gofmt -w -s .

run:
	CGO_ENABLED=0 go run ./cmd/aiagent < example-email1.txt
