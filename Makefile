.PHONY: build test lint clean install

BINARY=agent
VERSION=$(shell git describe --tags --always --dirty 2>/dev/null || echo "dev")
LDFLAGS=-ldflags "-X main.version=$(VERSION)"

build:
	go build $(LDFLAGS) -o $(BINARY) .

test:
	go test ./... -v -race -count=1

lint:
	go vet ./...

clean:
	rm -f $(BINARY)
	rm -rf .agent-state/

install: build
	cp $(BINARY) $(GOPATH)/bin/
