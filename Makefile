PROJECT=$(shell basename $(CURDIR))
VERSION ?= $(shell git describe --tags --abbrev=0 2>/dev/null || echo v0.0.0-dev)
LDFLAGS := -X paepcke.de/$(PROJECT)/internal/version.Version=$(VERSION)

.PHONY: all info build update push deps test vet run

all: info

info: 
	echo "$(PROJECT) $(VERSION)"

build:
	touch $(PROJECT) && rm $(PROJECT)
	go build -ldflags "$(LDFLAGS)" -o ./${PROJECT} ./cmd/$(PROJECT)

update: 
	git pull
	git pull --tags 

push: update
	git push 
	git push --tags

deps:
	rm -rf go.mod go.sum
	go mod init paepcke.de/$(PROJECT)
	go mod tidy -v
	git config core.fileMode false
test:
	CGO_ENABLED=0 go test ./...

vet:
	CGO_ENABLED=0 go vet ./...

run:
	CGO_ENABLED=0 go run -ldflags "$(LDFLAGS)" ./cmd/aiagent < example-email1.txt
