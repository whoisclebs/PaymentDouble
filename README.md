<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img src="docs/assets/logo-light.svg" alt="PaymentDouble" width="480">
  </picture>
</p>

<p align="center">
  <strong>The test double for payment infrastructure.</strong><br>
  Emulate payment APIs locally. No provider account required.
</p>

<p align="center">
  <img src="docs/assets/runtime.svg" alt="Go 1.23.3+"> <img src="docs/assets/providers.svg" alt="4 APIs"> <img src="docs/assets/routes.svg" alt="19 HTTP routes">
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> &nbsp;·&nbsp; <a href="#scenarios">Scenarios</a> &nbsp;·&nbsp; <a href="#providers">Providers</a> · <a href="docs/ROADMAP.md">Roadmap</a> · <a href="#contribute">Contribute</a>
</p>

## What is PaymentDouble?

**PaymentDouble** emulates selected APIs from **Cielo, Rede, PagBank and Adiq** on your machine. Test how your checkout handles approvals, declines and connection failures without charging a real card.

## Quick start

With Go 1.23.3 or later installed, start the emulator from the repository root.

```sh
go run ./cmd/gateway-emulator-api
```

In a second terminal, simulate a BRL 10.00 payment with Cielo. Use test data only.

```sh
curl -i http://localhost:8080/api/cielo/1/sales \
  -H 'MerchantId: demo' \
  -H 'MerchantKey: test' \
  -H 'Content-Type: application/json' \
  -d '{
    "Payment": {
      "Type": "CreditCard",
      "Amount": 1000,
      "CreditCard": { "CardNumber": "4551870000000181" }
    }
  }'
```

## Scenarios

For the test card above, the last two digits of `Amount` determine the response. Change the amount in cents and repeat the request.

| `Amount` | HTTP | `Payment.ReturnCode` | Result |
| ---: | --- | --- | --- |
| 1000 | 201 | `00` | Authorized |
| 1051 | 400 | `51` | Insufficient funds |

## Providers

| API | POST | Other operations | Routes |
| --- | --- | --- | ---: |
| Cielo | `/api/cielo/1/sales` | Lookup, zero auth, BIN | 4 |
| Rede | `/api/rede/v2/transactions` | OAuth, lookup, capture, refund and refund lookup | 6 |
| PagBank | `/api/pagbank/orders` | Order and charge lookup, capture and cancellation | 5 |
| Adiq | `/api/adiq/v1/payments` | Two OAuth routes and tokenization | 4 |

Counts reflect registered routes. Compatibility with the providers has not been measured.

## Integration

Set your Cielo test client’s base URL to `http://localhost:8080/api/cielo` and keep the `/1/sales` path. Each provider maps requests to a shared simulator and formats its own responses. The server stores state in `gateway_emu.db` (SQLite). Use synthetic data only.

## Contribute

Found a response the emulator doesn't reproduce yet? [Open an issue](https://github.com/whoisclebs/PaymentDouble/issues/new) with the provider, endpoint, a sample request and the expected response. Remove credentials and customer data.

[Contribution guide](CONTRIBUTING.md) · [Roadmap](docs/ROADMAP.md)
