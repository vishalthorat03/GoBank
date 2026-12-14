# GoBank

A two-account PostgreSQL simulator for reasoning about concurrent transfers and retries. Amounts are signed 64-bit integers in fictional minor units. Only positive transfers are accepted. Use synthetic data only. There is no connection to payment networks.

## Reproduce

From the repository root in PowerShell 7.2+ with Docker Compose v2, run `./verify.ps1`. The script creates a unique Compose project, supplies ephemeral credentials, seeds two balances of 100000, posts the same transfer twice and checks the sender balance. It then runs vet, module verification, race-enabled unit and PostgreSQL tests, a benchmark and a CPU profile. Finally it removes its disposable containers and volumes.

For local development use Go 1.26.12. Apply [the migration](migrations/001_ledger.sql) then [the seed](examples/seed.sql) to an empty local database using psql with ON_ERROR_STOP. Provide DATABASE_URL and separate random TOKEN_ONE and TOKEN_TWO values of at least 32 bytes each. `go run .` binds to loopback port 8090 unless LISTEN overrides it. Use `go test -v ./...` with TEST_DATABASE_URL set to a disposable database with schema creation privileges. Database tests skip when it is absent. The application never needs the test variable.

## API

Each token represents exactly one seeded account. Use `Authorization: Bearer <TOKEN_ONE>` or the second account token. GET /balance returns the authenticated account's ID and balance. POST /transfers requires a UUID Idempotency-Key header and a JSON object under 1 KiB. The sender is derived from authentication.

```http
POST /transfers HTTP/1.1
Authorization: Bearer <TOKEN_ONE>
Idempotency-Key: 8908c0ad-6a28-427f-b5f0-b882ec5ccead
Content-Type: application/json

{"to":2,"amount":500}
```

| Status | Meaning |
|---|---|
| 201 | Committed, replayed is false |
| 200 | Identical transfer already committed, replayed is true |
| 400 | Invalid request, missing account or self-transfer |
| 401 | Missing or incorrect credentials |
| 409 | Insufficient funds or an existing key with different valid terms |
| 503 | Unavailable or uncertain outcome. Retry the same request with the same key |

A failed transaction leaves no transfer record. A rejected request can succeed after a later deposit. Clients must keep their original key across timeouts.

## Architecture

```mermaid
flowchart LR
  A[Account one] --> H[Go HTTP API]
  B[Account two] --> H
  H --> P[pgx connection pool]
  P --> T[PostgreSQL transaction]
  T --> R[(Account balances)]
  T --> L[(Transfer history)]
```

The API can run in multiple processes since PostgreSQL owns the locks. The request context sets a three-second deadline. SIGTERM and Ctrl+C stop new requests and allow six seconds to drain. See [transaction reasoning](DESIGN.md) and [verification](CHECKPOINT.md).

## Deployment boundaries

The Compose demo uses a disposable local database owner and plaintext traffic on the private Docker network. Keep the random credentials temporary. For any shared environment use TLS, individual identities, a restricted database role and managed secrets. This learning project has no reconciliation service, audit hardening or access to real funds.

For a local Kubernetes cluster build `docker build -t gobank:local .` and import the image. Supply a Secret named gobank with TOKEN_ONE, TOKEN_TWO and DATABASE_URL for a reachable pre-migrated test database. Run `kubectl apply -f deploy/api.yaml` and `kubectl port-forward service/gobank 8090:8090`. The manifest covers the API only. The manual GitHub Actions workflow requires a private self-hosted runner with PowerShell 7, Docker Compose and Go setup support. It builds a local release image on tag dispatch.
