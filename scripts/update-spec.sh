#!/usr/bin/env bash
# Downloads Layer's current OpenAPI schema and regenerates the client.
set -euo pipefail

cd "$(dirname "$0")/.."

curl -fsSL https://app.layer.ai/backend/rest/openapi.json |
  python3 -c 'import json, sys; json.dump(json.load(sys.stdin), sys.stdout, indent=2); print()' > api/openapi.json

go generate ./...
go build ./...
GOOS=wasip1 GOARCH=wasm go build ./...

git --no-pager diff --stat -- api/
