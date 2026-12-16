# Contributing to the Layer Go SDK

This repository follows the [ORC contributing guide](https://github.com/layerai/orc/blob/main/CONTRIBUTING.md)
for its process: the same Code of Conduct, pull request flow, Conventional Commit titles (release-please
builds releases and the changelog from them) and [DCO](https://developercertificate.org/) sign-off
(`git commit -s`). What is specific here:

- **Never edit `api/client.gen.go` by hand.** It is generated from `api/openapi.json`. To pick up
  API changes, run `scripts/update-spec.sh`; to change how code is generated, edit
  `api/oapi-codegen.yaml` and run `go generate ./...`. CI fails when the generated code and the
  schema disagree.
- **Hand-written helpers** (`layer.go`, `inferences.go`, `files.go`, `errors.go`) cover common
  flows on top of the generated client. Each comes with a test against the fake API in
  `layer_test.go`; tests never call the real API.
- **The SDK must keep building for `GOOS=wasip1 GOARCH=wasm`**: ORC plugins use it from inside
  WebAssembly. Do not add dependencies that need cgo or a real network stack at import time.
- Never commit API keys, workspace IDs or files from a real workspace.

## Development

Tool versions are pinned in `mise.toml`:

```sh
mise install
go test ./...
golangci-lint run
GOOS=wasip1 GOARCH=wasm go build ./...
```

## License

By contributing, you agree that your contributions are licensed under the [Apache License 2.0](LICENSE).
