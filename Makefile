.PHONY: build test vet fmt up down logs

build:
	go build ./...

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l -w .

up:
	docker compose up --build

down:
	docker compose down

logs:
	docker compose logs -f
