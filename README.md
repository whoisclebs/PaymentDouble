<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <img src="docs/assets/logo-light.svg" alt="PaymentDouble" width="480">
  </picture>
</p>

<p align="center">
  <strong>The test double for payment infrastructure.</strong><br>
  Emulate payment APIs locally with isolated runs, chaos injection, and webhooks. No provider account required.
</p>

<p align="center">
  <img src="docs/assets/runtime.svg" alt="Go 1.23.6+"> <img src="docs/assets/providers.svg" alt="4 APIs"> <img src="docs/assets/routes.svg" alt="20 HTTP routes">
</p>

<p align="center">
  <a href="#quick-start">Quick start</a> &nbsp;·&nbsp; <a href="#providers">Providers</a> &nbsp;·&nbsp; <a href="#scenarios--chaos">Scenarios &amp; chaos</a> &nbsp;·&nbsp; <a href="docs/ARCHITECTURE.md">Architecture</a> &nbsp;·&nbsp; <a href="docs/ADMIN_API.md">Control API</a> &nbsp;·&nbsp; <a href="docs/ROADMAP.md">Roadmap</a> &nbsp;·&nbsp; <a href="#contribute">Contribute</a>
</p>

## What is PaymentDouble?

**PaymentDouble** emulates selected APIs from **Cielo, Rede, PagBank, and Adiq** inside a single Go binary built on [Golpher](https://github.com/go-golpher/golpher) (`net/http`). It funnels native provider APIs through thin adapters into one canonical core engine so you can test approvals, declines, retries, connection drops, reconciliation, and webhook idempotency without flaky provider sandboxes.

- **Single binary, zero external infra:** runs with SQLite (default) or in-memory storage. No Redis, Postgres, or Docker Compose required.
- **Isolated test runs:** pass `X-PaymentDouble-Run-Id` to run parallel test suites with colliding order references and reset each run independently.
- **Built-in chaos & webhooks:** trigger pre-processing outages (`500`/`502`/`503`/`429`/socket drop), post-persistence inconclusive drops (`ChaosInconclusive`), delayed/duplicate webhooks, HMAC-SHA256 signatures, and manual replay.

## Quick start

With Go 1.23.6 or later installed, start the server from the repository root:

```sh
go run ./cmd/gateway-emulator-api
```

### Runtime flags and environment variables

| Flag | Env var | Default | Description |
| --- | --- | --- | --- |
| `-port` | `PORT` | `8080` | HTTP listen port. |
| `-storage` | `STORAGE` | `sqlite` | Storage backend: `sqlite` or `memory`. |
| `-dsn` | `DB_DSN` | `gateway_emu.db` | SQLite database file path. |
| `-docs` | — | `./docs/build` | Optional static documentation directory served under `/docs`. |

Check server health and inspect the live provider capability matrix:

```sh
curl -s http://localhost:8080/health
curl -s http://localhost:8080/_admin/providers
```

Simulate a BRL 10.00 payment with Cielo (use synthetic test data only):

```sh
curl -i http://localhost:8080/api/cielo/1/sales \
  -H 'MerchantId: demo' \
  -H 'MerchantKey: test' \
  -H 'Content-Type: application/json' \
  -d '{
    "MerchantOrderId": "demo-order-1",
    "Payment": {
      "Type": "CreditCard",
      "Amount": 1000,
      "CreditCard": { "CardNumber": "4551870000000181" }
    }
  }'
```

Set your client's base URL to `http://localhost:8080/api/<provider>` and keep the provider's native path (for example `/1/sales` for Cielo or `/v2/transactions` for Rede).

## Providers

| Provider | Version | Auth | Primary endpoint | Other operations | Routes |
| --- | --- | --- | --- | --- | ---: |
| **Cielo** | `1` | `MerchantId` + `MerchantKey` headers | `POST /api/cielo/1/sales` | Sale lookup, zero auth, card BIN | 4 |
| **Rede** | `v2` | OAuth2 → `Bearer` token | `POST /api/rede/v2/transactions` | OAuth, lookup by `tid` and `?reference=`, capture, refund, refund list | 7 |
| **PagBank** | `orders-v4` | `Bearer` token (any non-empty token) | `POST /api/pagbank/orders` | Order lookup, charge lookup, charge capture, charge cancel | 5 |
| **Adiq** | `v1` | OAuth2 → `Bearer` token | `POST /api/adiq/v1/payments` | Two OAuth routes (`/v1/oauth`, `/oauth2/token`) and card tokenization | 4 |

Counts reflect the 20 registered provider routes (excluding `/health` and `/_admin/*`). Provider compatibility fixtures are tracked in [docs/ROADMAP.md](docs/ROADMAP.md).

## Scenarios & chaos

Scenarios are resolved in strict precedence order:

1. **Dynamic rules** created via `POST /_admin/runs/:runId/rules` (supports one-shot rules via `remainingUses`).
2. **Per-request header** `X-PaymentDouble-Scenario` (for example `ScenarioInsufficientFunds` or `ChaosInconclusive`).
3. **Classic card + cents rules** for zero-config tests:
   - Test cards (`4551870000000181`, `4024007197692931`, `1234123412341231`): last two digits of `Amount` select the outcome.
   - Chaos card (`5555000055550000`): last two digits inject transport failures (`01–10` drop, `11–20` deadlock `504`, `21–30` slow, `31–33` `500`, `34–36` `502`, `37–40` `503`, `41–50` `429`, `51–60` inconclusive post-persistence drop).

| `Amount` (test card) | HTTP (Cielo) | `Payment.ReturnCode` | Result |
| ---: | --- | --- | --- |
| `1000` | `201` | `00` | Authorized |
| `1051` | `400` | `51` | Insufficient funds |
| `1054` | `400` | `54` | Expired card |
| `1057` | `400` | `57` | Not permitted |

See the full list of scenarios and recipes in [docs/ADMIN_API.md](docs/ADMIN_API.md).

## Control API & isolated test runs

Isolate parallel test runs by sending `X-PaymentDouble-Run-Id: <run-id>`, inspect recorded payments and audit logs, schedule webhooks, or reset a single run:

```sh
RUN_ID=$(curl -s -X POST http://localhost:8080/_admin/runs | jq -r '.runId')
curl -s "http://localhost:8080/_admin/runs/${RUN_ID}/payments"
curl -s "http://localhost:8080/_admin/runs/${RUN_ID}/requests"
curl -s -X DELETE "http://localhost:8080/_admin/runs/${RUN_ID}"
```

Full reference: [docs/ADMIN_API.md](docs/ADMIN_API.md).

## Architecture & adding providers

PaymentDouble funnels native provider routes through thin codecs and declarative `errors.yaml` tables into one canonical engine (`internal/core/engine`). Read [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) for the request pipeline, capability interfaces, and storage design.

Scaffold a new provider adapter with `pdgen`:

```sh
go run ./cmd/pdgen -name pagarme -version v5
```

Then register `<provider>.New()` in `internal/app/app.go` and run:

```sh
go vet ./...
go test -race ./...
```

## Documentation

- [Architecture](docs/ARCHITECTURE.md) — request pipeline, capability interfaces, GSM YAML schema, and storage isolation.
- [Control API & Chaos Reference](docs/ADMIN_API.md) — `/_admin` endpoints, scenarios, webhook signing, and recipes.
- [Roadmap](docs/ROADMAP.md) — platform roadmap and missing work per gateway.
- [Contributing](CONTRIBUTING.md) — contributor workflow and PR checklist.

## Contribute

Found a contract mismatch or want to add a missing scenario or provider? [Open an issue](https://github.com/whoisclebs/PaymentDouble/issues/new) with the provider, API version, endpoint, synthetic request, and expected response. Exclude real credentials and customer data.
