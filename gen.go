package accessmanager

//go:generate go run github.com/deepmap/oapi-codegen/v2/cmd/oapi-codegen@v2.2.0 -config api/oapi-codegen/server.yaml api/openapi.yml
//go:generate go run github.com/deepmap/oapi-codegen/v2/cmd/oapi-codegen@v2.2.0 -config api/oapi-codegen/spec.yaml api/openapi.yml
//go:generate go run github.com/deepmap/oapi-codegen/v2/cmd/oapi-codegen@v2.2.0 -config api/oapi-codegen/types.yaml api/openapi.yml
//go:generate go run github.com/deepmap/oapi-codegen/v2/cmd/oapi-codegen@v2.2.0 -config api/oapi-codegen/internal.yaml api/internal.yml
//go:generate go run github.com/lerenn/asyncapi-codegen/cmd/asyncapi-codegen@v0.65.1 -i api/asyncapi.yml -p events -g types -o internal/events/types.gen.go
