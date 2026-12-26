.PHONY: build test vet lint check

build:
	go build ./cmd/tango-stack

test:
	go test ./...

vet:
	go vet ./...

lint:
	golangci-lint run

check: vet lint test
