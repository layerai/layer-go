package api

// The generator is pinned here rather than as a go.mod tool, so it stays out of
// the dependency graph of everyone who imports the SDK.
//go:generate go run github.com/oapi-codegen/oapi-codegen/v2/cmd/oapi-codegen@v2.9.0 -config oapi-codegen.yaml openapi.json
