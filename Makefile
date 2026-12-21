.PHONY: run build test zip

run:
	go run ./cmd/server

build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o daily-reader ./cmd/server

test:
	go test -v ./...