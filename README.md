# Layer Go SDK

[![ci](https://github.com/layerai/layer-go/actions/workflows/ci.yml/badge.svg)](https://github.com/layerai/layer-go/actions/workflows/ci.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/layerai/layer-go.svg)](https://pkg.go.dev/github.com/layerai/layer-go)
[![License: Apache-2.0](https://img.shields.io/badge/license-Apache--2.0-blue.svg)](LICENSE)

The Go SDK for [Layer](https://layer.ai)'s REST API: AI asset generation for games and brands.
It reaches the same models, workspaces and Creative Unit balance as the app.

> Status: early. The client is generated from Layer's OpenAPI schema and tracks it; the helpers'
> API may change before 1.0.

## Install

```sh
go get github.com/layerai/layer-go
```

Go 1.26 or newer.

## Authenticate

Create a Personal Access Token in the app under **Settings, Personal Access Tokens**, then pass it
or leave it in `LAYER_API_KEY`:

```go
client, err := layer.New(layer.WithAPIKey(os.Getenv("LAYER_API_KEY")))
```

## Generate an image

```go
import (
	"github.com/oapi-codegen/nullable"

	layer "github.com/layerai/layer-go"
	"github.com/layerai/layer-go/api"
)

run, err := client.RunInference(ctx, workspaceID, api.ExecuteInferenceV2Request{
	Prompt: nullable.NewNullableWithValue("a white yeti at a lantern festival, night"),
}, layer.WithIdempotencyKey(uuid.NewString()))

done, err := client.WaitInference(ctx, workspaceID, run.InferenceId)

outputs, _ := done.Outputs.Get()
fmt.Println(outputs[0].Url)
```

`WaitInference` returns a `*layer.RunError` when the run fails, with the API's `error_code`
(`INSUFFICIENT_BALANCE`, `CONTENT_POLICY_VIOLATION`, ...). An error response from the API is a
`*layer.Error`, with the problem document's `ErrorCode` and the `Retry-After` delay.

Send an idempotency key with every run: a retry with the same key returns the first run instead of
starting, and paying for, another.

## Upload a file

```go
fileID, err := client.UploadFile(ctx, workspaceID, "yeti.png", "image/png", size, f)
```

Use the file ID as a guidance file or reference set input. `StartUpload` does the first half for
callers that send the content themselves.

To find content by hash later, name its SHA-256 and, optionally, the project to file it in. Layer
checks the bytes against the hash once they arrive, and `LookupFilesV2WithResponse` then finds the
file, with its URL, among the hashes you ask about:

```go
fileID, err := client.UploadFile(ctx, workspaceID, "yeti.png", "image/png", size, f,
	layer.WithSHA256(sum), layer.WithProject(projectID))
```

## The whole API

`client.API` is the generated client, with a method for every operation in the
[API reference](https://layer.ai/docs), and package `api` has every request and response type.
Fields that can be null are `nullable.Nullable[T]`: unset fields are left out of the request,
and `null` is sent only when you set it, which on update endpoints clears the field.

```go
resp, err := client.API.GetBaseModelDefaultsWithResponse(ctx, workspaceID, &api.GetBaseModelDefaultsParams{})
if err := layer.CheckResponse(resp.HTTPResponse, resp.Body); err != nil {
	return err
}
fmt.Println(resp.JSON200.FeaturedByModality)
```

## Custom transports

`layer.WithHTTPClient` takes anything with an `http.Client`'s `Do` method. With
`layer.WithoutAPIKey`, the client sends no credentials, for a transport that adds its own. The
[ORC plugin for Layer](https://github.com/layerai/orc-plugin-layer) uses this from inside
WebAssembly, where requests go through the plugin host. The SDK builds for `GOOS=wasip1`.

## Updating the client

`api/openapi.json` is a copy of Layer's published schema. `scripts/update-spec.sh` downloads the
current one and regenerates `api/client.gen.go` with a pinned oapi-codegen. CI fails when the
generated code does not match the schema.

## Contributing

Read [CONTRIBUTING.md](CONTRIBUTING.md). Every commit needs a DCO sign-off (`git commit -s`), and
everyone follows the [Code of Conduct](CODE_OF_CONDUCT.md). Report security issues privately, as
[SECURITY.md](SECURITY.md) describes.

## License

[Apache License 2.0](LICENSE). Copyright 2026 Layer AI, Inc.
