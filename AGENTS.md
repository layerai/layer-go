# Working on layer-go

- `api/client.gen.go` is generated from `api/openapi.json`; never edit it. Update the schema with
  `scripts/update-spec.sh`, or change generation in `api/oapi-codegen.yaml`, then `go generate ./...`.
- Hand-written code lives in package `layer` at the root and stays small: configuration, errors, and
  helpers for flows that take several calls (run and wait, upload). Anything a single generated
  call does well needs no helper.
- Keep the module building for `GOOS=wasip1 GOARCH=wasm`.
- Tests use the fake API in `layer_test.go`, never the real one.
- Write American English, and never use an em dash. Sign off every commit (`git commit -s`) and
  title pull requests as Conventional Commits.
