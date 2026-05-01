# demo-go-consumer

Go HTTP service that consumes versioned configs published to Consul by `config-platform`.
Watches the manifest with a Consul blocking query, fetches and validates payloads through the
generated Go contracts, and serves the validated values over HTTP.

## Prerequisite: generate contracts

The Go module imports `github.com/demo/config-contracts-go/config` and resolves it via a
`replace` directive pointing at `../config-platform/packages/config-contracts/generated/go`.
That folder must exist before this service can build:

```sh
cd ../config-platform
yarn workspace @demo/config-contracts generate
```

Expected sibling layout:

```
config-platform/
demo-go-consumer/
```

## Run

```sh
go build ./...
CONSUL_ADDR=http://127.0.0.1:8500 HTTP_ADDR=:8080 go run .
```

Env vars:

- `CONSUL_ADDR` (default `http://127.0.0.1:8500`)
- `HTTP_ADDR`   (default `:8080`)

The contract version is **not** configurable — it is taken from `contracts.ContractVersion`
in the generated package. The service watches `configs/{ContractVersion}/manifest.json`.

## Manifest shape

A single Consul KV at `configs/{ContractVersion}/manifest.json`:

```json
{
  "contractVersion": "1.0.0",
  "publishedAt": "2026-05-01T00:00:00Z",
  "gitCommit": "abc123",
  "keys": ["assets", "workspaceSettings"]
}
```

For each entry in `keys`, the consumer fetches `configs/{ContractVersion}/{key}.json` and
validates it via `contracts.ParseAssets` / `contracts.ParseWorkspaceSettings`. If any step
fails (fetch error, JSON error, version mismatch, validation error) the cycle is aborted and
the previous snapshot is kept — last-known-good is never replaced by an invalid candidate.

## Endpoints

- `GET /runtime-config/status` — manifest metadata + load info
- `GET /runtime-config/assets` — validated assets
- `GET /runtime-config/workspace-settings` — validated workspace settings

All return `503` until the first snapshot is loaded.

## Local end-to-end

```sh
consul agent -dev &

consul kv put configs/1.0.0/manifest.json '{"contractVersion":"1.0.0","publishedAt":"2026-05-01T00:00:00Z","gitCommit":"abc","keys":["assets","workspaceSettings"]}'
consul kv put configs/1.0.0/assets.json @assets.json
consul kv put configs/1.0.0/workspaceSettings.json @workspaceSettings.json

go run .

curl localhost:8080/runtime-config/status
curl localhost:8080/runtime-config/assets
curl localhost:8080/runtime-config/workspace-settings
```

Update any of the three KVs and the manifest blocking query will fire; the service
fetches, validates, and atomically swaps the snapshot.
