.PHONY: run test build docker

run:
	go run ./cmd/sefaz-mock -addr :8099

test:
	go test -v ./...

build:
	go build -ldflags="-s -w" -o sefaz-simulador ./cmd/sefaz-mock

docker:
	docker build -t sefaz-simulador .
