# Contributing to PaymentDouble

Start with one provider and one reproducible scenario. Check [existing issues](https://github.com/whoisclebs/PaymentDouble/issues) and the [roadmap](docs/ROADMAP.md) before opening a PR.

## Good first contributions

- Fix `EncodeListRefunds` in `internal/providers/rede/provider.go` so `RefundResponse.Tid` returns `ExternalTID` instead of internal `PaymentID`.
- Add Cielo capture (`PUT /1/sales/:paymentId/capture`), void (`PUT /1/sales/:paymentId/void`), or lookup by `MerchantOrderId`.
- Add Adiq payment lookup (`GET /v1/payments/:paymentId`) to enable post-timeout reconciliation.
- Expand `internal/providers/adiq/errors.yaml` with additional documented error codes and synthetic fixtures.
- Implement a provider-native `WebhookFormatter` for Cielo, PagBank, or Adiq.

## Adding or updating a provider

1. For a new provider, scaffold the package with:
   ```sh
   go run ./cmd/pdgen -name <provider> -version <api-version>
   ```
2. Keep wire DTOs, codecs, routes, and declarative status mappings (`errors.yaml`) inside `internal/providers/<provider>`.
3. Register `<provider>.New()` in `internal/app/app.go`.
4. Put shared lifecycle rules and state transitions in `internal/core/engine`, and scenario/chaos logic in `internal/core/chaos` (no HTTP framework imports inside `internal/core/`).
5. Ensure the provider implements every capability interface it declares in `Capabilities()`; the conformance test in `internal/providers/providers_test.go` verifies this automatically.

## Pull request checklist

1. State the provider, API version, endpoint, and expected behavior. Link public provider documentation where available.
2. Use synthetic data and temporary storage (`MemoryStore` or `t.TempDir()` SQLite). Never commit credentials, customer records, `.db` files, or compiled binaries.
3. Run `go vet ./...` and `go test -race ./...` from the repository root and describe what your tests assert (and any unverified cases).
4. Update `README.md`, `docs/ROADMAP.md`, and the static route badge (`docs/assets/routes.svg`) when public routes or gaps change.

See [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the package layout and [docs/ADMIN_API.md](docs/ADMIN_API.md) for the control plane API.
