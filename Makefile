.PHONY: gen sqlcgen test integration lint format build docs
gen: sqlcgen
	go generate ./gen.go
sqlcgen:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0 generate -f sql/queries/sqlc.yaml
test:
	go test ./...
integration:
	@test -n "$$TEST_DATABASE_URL" || (echo 'Set TEST_DATABASE_URL to a disposable PostgreSQL database' && exit 1)
	go test -race -count=1 -v ./integration
lint:
	golangci-lint run
format:
	golangci-lint fmt
build:
	go build ./cmd/...
docs:
	go run ./cmd/docs
