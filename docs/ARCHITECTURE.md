# Architecture

PaymentDouble is structured as an **inverted gateway orchestrator**: instead of exposing one unified API and fanning out to many real acquirers, it exposes **many native provider APIs** and funnels them through thin codecs into **one canonical core engine**.

This separation keeps provider-specific request/response formats isolated in `internal/providers/<id>` while state transitions, idempotency, chaos injection, storage scoping, and webhook scheduling live in a single testable core.

## Request pipeline

```text
HTTP Request (e.g. POST /api/rede/v2/transactions)
  │
  ▼
[Golpher HTTP Server]  Recover + RunID extraction (X-PaymentDouble-Run-Id) + audit log
  │
  ▼
[Auth Middleware]      Declarative AuthSpec (none | bearer_store | bearer_any | headers_auto_provision)
  │
  ▼
[Provider Codec]       Decode* converts native wire DTO -> canonical domain input
  │
  ▼
[Core Engine]          1. Chaos Engine evaluates dynamic rule -> header -> classic card+cents
  │                    2. Pre-chaos short-circuits (drop socket, delay, 500/502/503/429)
  │                    3. State machine + ProviderPolicy validate duplicates and transitions
  │                    4. Store persists canonical Payment / Charge / Refund scoped by RunID
  │                    5. Webhook Dispatcher enqueues event deliveries (delay, duplicates)
  │                    6. Post-chaos executes (ChaosInconclusive drops socket after persistence)
  ▼
[GSM Table]            Declarative errors.yaml maps (scenario, amount, cents, isCapture)
  │
  ▼
[Provider Codec]       Encode* converts canonical result + GSMEntry -> native HTTP response
```

## Package layout

| Path | Responsibility |
| --- | --- |
| `cmd/gateway-emulator-api` | Binary entrypoint parsing flags/env (`-port`, `-storage`, `-dsn`, `-docs`) with graceful shutdown. |
| `cmd/pdgen` | CLI scaffolder generating `errors.yaml`, `models.go`, `codec.go`, and `provider.go` for new adapters. |
| `internal/app` | Composition root wiring storage, provider registry, chaos engine, webhook dispatcher, core engine, and Golpher server. |
| `internal/core/domain` | Framework-agnostic domain models (`Payment`, `Charge`, `Refund`, `Token`, `CardToken`, webhooks), `Scenario` enum, `DomainError`, `ProviderPolicy`, and `RunID` helpers. |
| `internal/core/chaos` | 3-tier scenario and chaos resolver returning pure `Action` values with zero HTTP framework imports. |
| `internal/core/storage` | Unified `Store` interface with `MemoryStore` and `SQLiteStore`, scoped by `(run_id, provider, ...)`. |
| `internal/core/webhook` | In-process worker goroutine delivering scheduled webhooks with duplicates, `HMAC-SHA256` signatures, and replay. |
| `internal/core/engine` | Canonical flows and pure state-machine validators (`CanCapture`, `CanRefund`, `CanCancelCharge`). |
| `internal/provider` | `Provider` base contract, optional capability interfaces, declarative `GSMTable` YAML loader, and `Registry`. |
| `internal/providers/*` | Isolated gateway adapters (`rede`, `cielo`, `pagbank`, `adiq`), each with its embedded `errors.yaml`, DTOs, and codecs. |
| `internal/transport/http` | Golpher HTTP server, `/health`, `/_admin` control plane, auth middleware, operation bridge, and `Hijack()`-based chaos executor. |

## Capability interfaces & policies

Every adapter implements the base `provider.Provider` interface (`ID`, `DisplayName`, `APIVersion`, `Policy`, `Capabilities`, `AuthSpec`, `Routes`, `GSM`, `EncodeError`) and opts into only the flows the provider supports:

- `OAuthProvider` (`OpOAuthToken`)
- `Authorizer` (`OpAuthorize`)
- `LookupProvider` (`OpLookup`)
- `Capturer` (`OpCapture`)
- `Refunder` (`OpRefund`)
- `RefundLister` (`OpListRefunds`)
- `ChargeProvider` (`OpGetCharge`, `OpCaptureCharge`, `OpCancelCharge`)
- `Tokenizer` (`OpTokenize`)
- `ZeroAuther` (`OpZeroAuth`)
- `CardBinProvider` (`OpCardBin`)
- `WebhookFormatter` (formats outbound webhook payloads for the provider)

Provider semantic differences are configured declaratively via `domain.ProviderPolicy`:

| Field | Effect |
| --- | --- |
| `PersistDeclined` | Persist declined authorizations (e.g. `true` for Cielo and Adiq, `false` for Rede and PagBank). |
| `AllowPartialCapture` | Allow capturing less than the remaining authorized amount. |
| `AllowPartialRefund` | Allow refunding less than the remaining refundable amount. |
| `AutoCaptureDefault` | Default capture mode when requests omit an explicit capture flag. |
| `DuplicateReferenceError` | Return `ErrDuplicateReference` if the same reference already exists inside `(runID, provider)`. |

## Declarative GSM (`errors.yaml`)

Each provider embeds its Global Status Mapping table via `//go:embed errors.yaml`:

```yaml
provider: example
api_version: v1

default_decline:
  code: "%02d"
  message: "Generic decline"
  http_status: 400
  provider_status: "Denied"

success:
  authorized:
    code: "00"
    message: "Authorized"
    http_status: 201
    provider_status: "Authorized"
  captured:
    code: "00"
    message: "Captured"
    http_status: 201
    provider_status: "Captured"

scenarios:
  ScenarioInsufficientFunds:
    code: "51"
    message: "Insufficient funds"
    http_status: 400
    provider_status: "Denied"
    extra:
      status_code: 3

exact_amounts:
  3025:
    code: "3025"
    message: "Provider-specific exact amount code"
    http_status: 400
    provider_status: "Denied"
```

Resolution order in `GSMTable.Resolve`:

1. `exact_amounts[amount]` (when the scenario is not a chaos scenario).
2. `success.captured` or `success.authorized` for approved, `ChaosSlow`, and `ChaosInconclusive` outcomes.
3. `scenarios[scenario]`.
4. `default_decline` (formatting `%` verbs with cents if present).

The optional `extra` map carries provider-specific flags (such as Cielo's numeric `status_code` or Adiq's `is_array_host` and `is_504`).

## Storage & run isolation

Both `MemoryStore` and `SQLiteStore` satisfy the same `storage.Store` interface and pass a shared contract suite (`internal/core/storage/store_test.go`).

- Every record is scoped by `runID` (header `X-PaymentDouble-Run-Id`, defaulting to `"default"`).
- Two parallel test suites can submit the exact same order reference or payment ID under different `runID` values without collision.
- `SQLiteStore` uses a single pooled connection (`SetMaxOpenConns(1)`) with `PRAGMA busy_timeout = 5000` to avoid locking errors under concurrent requests.
- `DELETE /_admin/runs/:runId` removes all records belonging only to that run.

## Scaffolding a new provider

1. Generate the starter package:
   ```sh
   go run ./cmd/pdgen -name pagarme -version v5
   ```
2. Edit the generated files under `internal/providers/<id>/` (`errors.yaml`, `models.go`, `codec.go`, `provider.go`).
3. Register `<id>.New()` in `internal/app/app.go`.
4. Add tests under `internal/providers/providers_test.go` (the conformance test validates capabilities and GSM automatically for every registered provider).
5. Run `go vet ./... && go test -race ./...`.
