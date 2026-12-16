.PHONY: build test test-integration vet fmt up down logs

build:
	go build ./...

test:
	go test ./...

test-integration:
	TEST_NATS_URL=nats://127.0.0.1:4222 \
	TEST_ORDERS_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:55432/orders?sslmode=disable' \
	TEST_PAYMENTS_DATABASE_URL='postgres://postgres:postgres@127.0.0.1:55432/payments?sslmode=disable' \
	go test ./... -count=1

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
