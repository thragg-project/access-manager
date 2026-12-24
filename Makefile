.PHONY: gen sqlcgen test integration lint format build docs
gen: sqlcgen
	go generate ./gen.go
sqlcgen:
	go run github.com/sqlc-dev/sqlc/cmd/sqlc@v1.30.0 generate -f sql/queries/sqlc.yaml
test:
	go test ./...
integration:
	@test -n "$$TEST_DATABASE_URL" || (echo 'Set TEST_DATABASE_URL to a disposable PostgreSQL database' && exit 1)
	go test -tags=integration -race -count=1 -v ./integration
lint:
	golangci-lint run
format:
	golangci-lint fmt
build:
	go build ./cmd/...
docs:
	go run ./cmd/docs

# Snapshot the service-owned declarations for standalone GitOps builds.
.PHONY: sync-permissions
sync-permissions:
	mkdir -p deploy/catalog
	cp ../user-manager/api/permissions.json deploy/catalog/user-manager.json
	cp ../rag-manager/api/permissions.json deploy/catalog/rag-manager.json
