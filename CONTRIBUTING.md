# Contributing to PaymentDouble

Start with one provider and one reproducible scenario. Check [existing issues](https://github.com/whoisclebs/PaymentDouble/issues) before opening a new one.

## Good first contributions

- Add a Cielo test comparing a BRL 10.00 approval with a BRL 10.51 decline using the README card.
- Document a PagBank order lookup with a synthetic response and a link to the provider's API version.
- Test whether a Rede transaction lookup reflects a preceding capture.

## Pull request checklist

1. Include the provider, API version, endpoint and expected behavior. Cite the public contract where possible.
2. Use synthetic data and a temporary store. Exclude credentials, customer records, local database files and compiled binaries.
3. Keep request mapping in `internal/gateways/<provider>`. Shared scenarios belong in `internal/core/simulator`.
4. Run `go test ./...` from the repository root. Describe the assertion that covers the change and any unverified cases.
5. Update the README if the public behavior changes. Recount the registered routes before editing the static badges.

See the [roadmap](docs/ROADMAP.md) for proposed work.
