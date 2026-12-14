.PHONY: generate test check run-service run-api infra

generate:
	mkdir -p gen
	protoc -I api --go_out=gen --go_opt=paths=source_relative --go-grpc_out=gen --go-grpc_opt=paths=source_relative api/incident/v1/incident.proto

infra:
	docker compose up -d --wait

test:
	go test -race ./...

check:
	go vet ./...
	go test -race -count=1 -timeout=90s ./...

run-service:
	go run -race ./cmd/incident-service

run-api:
	go run -race ./cmd/incident-api
