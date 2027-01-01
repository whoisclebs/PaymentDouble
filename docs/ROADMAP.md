# PaymentDouble Roadmap

This document tracks what is already in place and what is still missing across the platform and each provider adapter. See the [README](../README.md) for current behavior, [ARCHITECTURE.md](ARCHITECTURE.md) for system design, and [ADMIN_API.md](ADMIN_API.md) for control plane endpoints.

## Current foundation

The core refactoring is complete:

- **HTTP transport:** migrated to Golpher (`net/http` compatible) with `GET /health`, audit logging for `/api/*`, and `http.ResponseController.Hijack()` support for dropped-connection chaos.
- **Canonical domain and state machine:** shared `Payment`, `Charge`, `Refund`, `Token`, `CardToken`, and webhook entities driven by `internal/core/engine` and `domain.ProviderPolicy`.
- **Unified isolated storage:** `MemoryStore` and `SQLiteStore` implementing `storage.Store`, partitioned by `RunID` (`X-PaymentDouble-Run-Id`) with independent reset.
- **Rule-based chaos and scenario engine:** 3-tier precedence (dynamic `/_admin` rules → `X-PaymentDouble-Scenario` header → classic card + cents rules), decoupled from HTTP.
- **Declarative GSM error tables:** per-provider `errors.yaml` files embedded via `go:embed`.
- **Embedded webhook dispatcher:** in-process worker supporting scheduled delays, duplicate delivery with shared event IDs, HMAC-SHA256 signatures, and manual replay.
- **Control plane and scaffolding:** `/_admin` API for runs, inspection, rules, and webhooks, plus `cmd/pdgen` to scaffold new provider adapters.

## Platform roadmap — what is missing

| Priority | Area | Missing work | Acceptance criteria |
| --- | --- | --- | --- |
| P1 | Contract & schema validation | Validate required fields, field types, value ranges, and provider-specific validation error payloads using OpenAPI specs or handwritten contract fixtures. | A malformed request returns the documented provider error shape and creates no transaction, charge, or refund record. |
| P2 | Provider-verified fixtures & compatibility matrix | Separate registered, locally tested, and provider-verified scenarios with verification dates and synthetic request/response fixtures. | Each supported scenario publishes a synthetic fixture, API version, and verification date alongside passing automated tests. |
| P3 | Additional payment methods | Add Pix (QR codes, copy-and-paste, expiration, settlement triggers), Boleto (barcode, digitable line, due date, settlement), Debit Card, 3DS / External Authentication, and Recurring / COF. | Checkout integrations can execute creation, lookup, expiration, and settlement transitions for Pix, Boleto, and Debit in isolated runs. |
| P4 | Provider-authentic webhook formats & signatures | Replace generic payloads with provider-native webhook schemas and signature headers (e.g., PagBank `x-authenticity-token`, Cielo `ChangeType`, Rede and Adiq native schemas), and honor per-request `notification_urls`. | Consumers verifying real provider headers and payload fields accept emulator webhooks without adapter-specific overrides. |
| P5 | Packaging & CI distribution | Add a versioned container image, prebuilt native binaries, a CI workflow running `go vet ./...` and `go test -race ./...`, and a runnable smoke-test demo. | A clean CI run builds the binary and container, starts the server, executes smoke scenarios against `/health` and provider APIs, and cleans up state. |
| P6 | New providers | Expand gateway coverage via `cmd/pdgen` (e.g., Pagar.me, Asaas, Mercado Pago, Stone, Stripe, Adyen) backed by synthetic fixtures and conformance tests. | Every new adapter passes the shared conformance suite in `internal/providers/providers_test.go` and documents unsupported cases. |

## Per-gateway gaps — what is missing per provider

### Rede (`v2`) — 7 routes registered

Already implemented: OAuth2 (`POST /oauth2/token`), authorization (`POST /v2/transactions`), lookup by `tid` and `?reference=...`, full/partial capture (`PUT /v2/transactions/:tid`), full/partial refund (`POST /v2/transactions/:tid/refunds`), refund listing (`GET /v2/transactions/:tid/refunds`), 41 exact error codes in `internal/providers/rede/errors.yaml`, and a basic `WebhookFormatter`.

Missing:

- [ ] Individual refund lookup (`GET /v2/transactions/:tid/refunds/:refundId`) and distinct pre-authorization void vs. post-capture refund semantics.
- [ ] Fix `EncodeListRefunds` to return `ExternalTID` instead of the internal `PaymentID` in `RefundResponse.Tid`.
- [ ] Strict OAuth validation (`grant_type=client_credentials`, token expiration, and documented OAuth error payloads).
- [ ] Additional payment methods: debit card, Pix, boleto, digital wallets, 3DS, and recurring/COF.
- [ ] Native Rede webhook payload format, headers, and refund/chargeback events.
- [ ] Contract validation (`links`, `brand`, `urls`, `storageCard`) and provider-verified fixtures for the 41 codes in `internal/providers/rede/errors.yaml`.

### Cielo (`1` / E-Commerce API 3.0) — 4 routes registered

Already implemented: `MerchantId`/`MerchantKey` auth auto-provisioning, sale creation (`POST /1/sales`), sale lookup by `PaymentId` (`GET /1/sales/:paymentId`), `ZeroAuth` (`POST /1/zeroauth`), `CardBin` (`GET /1/cardBin/:bin`), declined-transaction persistence, and duplicate `MerchantOrderId` rejection (`409`).

Missing:

- [ ] Capture (`PUT /1/sales/:paymentId/capture`, full and partial) and Void/Cancel (`PUT /1/sales/:paymentId/void`, full and partial), updating `ProviderPolicy`.
- [ ] Lookup by `MerchantOrderId` (`GET /1/sales?merchantOrderId=...`) to enable post-timeout reconciliation.
- [ ] Card tokenization (`POST /1/card`).
- [ ] Additional payment methods: `DebitCard`, `Pix`, `Boleto`, `EletronicTransfer`, `Wallet`, `RecurrentPayment`, and 3DS (`ExternalAuthentication`).
- [ ] Official Cielo validation error format (`[{"Code": ..., "Message": ...}]`), full status enum (`0..13`, including `10`/`11` Voided/Refunded and `12` Pending), `CapturedAmount`, `VoidedAmount`, `ReceivedDate`, `CapturedDate`, and full HATEOAS `Links` (`capture`, `void`).
- [ ] `WebhookFormatter` implementing Cielo status-change notifications (`PaymentId`, `ChangeType`).
- [ ] Provider-verified fixtures for ABECS codes and HTTP status semantics in `internal/providers/cielo/errors.yaml`.

### PagBank (`orders-v4`) — 5 routes registered

Already implemented: Bearer auth (accepts any token), order creation (`POST /orders`) with canonical child `Charge` entities, order lookup (`GET /orders/:id`) synced with charge state, charge lookup (`GET /charges/:id`), charge capture (`POST /charges/:id/capture`), and charge cancellation (`POST /charges/:id/cancel`).

Missing:

- [ ] Independent scenario evaluation per charge in multi-charge orders (currently `charges[0]` drives all charges).
- [ ] Order lookup by `reference_id`, order/charge listing, public-keys/checkout endpoints, and disputes/chargebacks.
- [ ] Additional payment methods: Pix (`qr_codes`, expiration, settlement), Boleto (`bar_code`, digitable line, due date), `DEBIT_CARD`, encrypted cards/3DS, and automatic registration of per-request `notification_urls`.
- [ ] Optional strict Bearer token validation, official `error_messages` schema (`code`, `description`, `parameter_name`), full statuses (`WAITING`, `IN_ANALYSIS`, `DECLINED`, `PAID`, `CANCELED`), `summary` (`total`, `paid`, `refunded`), and HATEOAS `links` (`SELF`, `PAY`, `CANCEL`).
- [ ] `WebhookFormatter` with `x-authenticity-token` (SHA-256 signature) and Orders v4 payload structure.
- [ ] Provider-verified fixtures for codes `20000`–`40004` and HTTP status semantics (`402` vs. `400` vs. `201`).

### Adiq (`v1`) — 4 routes registered

Already implemented: OAuth (`POST /v1/oauth` and `POST /oauth2/token`), persisted card tokenization (`POST /v1/tokens`, resolved via `numberToken` on payment), payment authorization (`POST /v1/payments`), host error array encoding (`[]ErrorItem`), and `504` timeout handling.

Missing:

- [ ] Payment lookup (`GET /v1/payments/:paymentId` and lookup by reference) to enable post-timeout reconciliation.
- [ ] Capture (`PUT /v1/payments/:paymentId/capture`), Cancel/Void (`PUT /v1/payments/:paymentId/cancel`), Refund, and duplicate-reference idempotency (`DuplicateReferenceError`).
- [ ] Additional payment methods: debit card, Pix, boleto, 3DS, recurring, and digital wallets.
- [ ] Expand `internal/providers/adiq/errors.yaml` beyond the current 6 mapped scenarios, validate required blocks (`sellerInfo`, `order`, `customer`, `payment.captureType`), enrich `paymentAuthorization` (`tid`, `nsu`, `status`, `releaseAt`), and verify `expiresIn` type and `401` error schema.
- [ ] `WebhookFormatter` and status-notification delivery.
- [ ] Provider-verified fixtures for Adiq v1 success responses and error arrays.

## Adding a new provider

1. Scaffold the adapter: `go run ./cmd/pdgen -name <id> -version <api-version>`.
2. Implement only the capability interfaces the provider supports (see [ARCHITECTURE.md](ARCHITECTURE.md)).
3. Populate `internal/providers/<id>/errors.yaml` and wire the provider in `internal/app/app.go`.
4. Add integration tests and synthetic fixtures, verify unsupported cases are documented, and run `go test -race ./...`.
