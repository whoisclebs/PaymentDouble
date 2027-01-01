# Control API (`/_admin`) & Chaos Reference

The Control API runs alongside provider routes so automated test suites can isolate runs, inject deterministic failures, inspect recorded requests and canonical payments, manage webhooks, and reset state cleanly.

## Control headers

Send these headers on requests to `/api/<provider>/...`:

| Header | Purpose |
| --- | --- |
| `X-PaymentDouble-Run-Id` | Isolates state into a named namespace. Defaults to `"default"` when omitted. |
| `X-PaymentDouble-Scenario` | Overrides the card + cents rule for that single request (lower precedence than dynamic rules created via `/_admin/runs/:runId/rules`). |

## Endpoints

### Health & discovery

| Method | Path | Description |
| --- | --- | --- |
| `GET` | `/health` | Returns `{"status":"ok","providers":4}`. |
| `GET` | `/_admin/providers` | Returns the live registry matrix (ID, API version, auth spec, `Policy`, `Capabilities`, and registered routes). |

### Runs & inspection

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/_admin/runs` | Creates a run ID. Accepts optional `{"runId":"..."}`; generates `run_<hex>` when omitted. Returns `201`. |
| `DELETE` | `/_admin/runs/:runId` | Clears all credentials, tokens, payments, charges, refunds, rules, logs, and webhooks for `:runId` without affecting other runs. |
| `GET` | `/_admin/runs/:runId/payments` | Lists canonical payments for `:runId` (with attached `charges` and `refunds`). Optional query: `?provider=<id>`. |
| `GET` | `/_admin/runs/:runId/requests` | Lists captured `/api/*` request/response audit logs for `:runId`. `Authorization` headers are redacted. Optional query: `?limit=100`. |

### Dynamic chaos & scenario rules

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/_admin/runs/:runId/rules` | Adds a rule overriding the scenario for matching requests in `:runId`. Returns `201`. |
| `GET` | `/_admin/runs/:runId/rules` | Lists active rules for `:runId`. |
| `DELETE` | `/_admin/runs/:runId/rules` | Deletes all rules for `:runId`. |

Rule payload fields:

```json
{
  "provider": "rede",
  "operation": "authorize",
  "reference": "ORDER-123",
  "cardNumber": "4111111111111111",
  "amount": 1500,
  "scenario": "ChaosInconclusive",
  "remainingUses": 1
}
```

All filter fields (`provider`, `operation`, `reference`, `cardNumber`, `amount`) are optional (`""` or `0` matches any value). When `remainingUses > 0`, the rule is automatically removed once consumed; `0` keeps it active until cleared.

### Webhooks

| Method | Path | Description |
| --- | --- | --- |
| `POST` | `/_admin/runs/:runId/webhooks/endpoints` | Registers a webhook target URL for `:runId`. Returns `201`. |
| `GET` | `/_admin/runs/:runId/webhooks` | Lists scheduled, delivered, and failed deliveries for `:runId`. |
| `POST` | `/_admin/runs/:runId/webhooks/:deliveryId/replay` | Re-sends an existing delivery immediately, preserving its `EventID`. |

Webhook endpoint payload fields:

```json
{
  "provider": "rede",
  "url": "http://localhost:9000/webhooks",
  "secret": "whsec_test_123",
  "events": ["payment.authorized", "payment.captured", "payment.refunded"],
  "delayMs": 100,
  "duplicateCount": 1
}
```

- Leaving `provider` empty or `"*"` matches all providers.
- Leaving `events` empty matches all event types.
- `duplicateCount: 1` delivers the event twice with the same `X-PaymentDouble-Event-Id`.
- Outbound webhook headers:
  - `X-PaymentDouble-Event-Id`
  - `X-PaymentDouble-Event-Type`
  - `X-PaymentDouble-Provider`
  - `X-PaymentDouble-Delivery-Id`
  - `X-PaymentDouble-Signature`: `sha256=<hex>` (HMAC-SHA256 of the raw JSON body when `secret` is set).

## Valid scenarios

### Payment scenarios

- `ScenarioApproved`
- `ScenarioTimeoutAuth`
- `ScenarioTimeoutCapture`
- `ScenarioNotFound`
- `ScenarioCancelFailed`
- `ScenarioInsufficientFunds`
- `ScenarioExpiredCard`
- `ScenarioNotPermitted`
- `ScenarioCommunicationError`
- `ScenarioGenericDenied`
- `ScenarioInvalidMerchant`
- `ScenarioPickUpCard`
- `ScenarioDoNotHonor`

### Chaos scenarios

| Scenario | Phase | Transport effect | Classic card `5555000055550000` cents |
| --- | --- | --- | --- |
| `ChaosInterrupted` | Pre | Hijacks and closes the TCP socket before processing. | `01–10` |
| `ChaosDeadlock` | Pre | Sleeps `60s` then returns `504 Gateway Timeout`. | `11–20` |
| `ChaosSlow` | Pre | Sleeps `5s` then processes normally. | `21–30` |
| `Chaos500` | Pre | Returns `500 Internal Server Error` without persisting. | `31–33` |
| `Chaos502` | Pre | Returns `502 Bad Gateway` without persisting. | `34–36` |
| `Chaos503` | Pre | Returns `503 Service Unavailable` without persisting. | `37–40` |
| `Chaos429` | Pre | Returns `429 Too Many Requests` with `Retry-After: 30`. | `41–50` |
| `ChaosInconclusive` | Post | Persists the transaction, then hijacks and closes the socket. | `51–60` |

## Recipes

### 1. Test inconclusive timeout + reconciliation without double charging

```sh
# 1. Create an isolated run
RUN_ID=$(curl -s -X POST http://localhost:8080/_admin/runs | jq -r '.runId')

# 2. Inject a one-shot post-persistence connection drop on Rede
curl -s -X POST "http://localhost:8080/_admin/runs/${RUN_ID}/rules" \
  -H 'Content-Type: application/json' \
  -d '{"provider":"rede","reference":"ORD-42","scenario":"ChaosInconclusive","remainingUses":1}'

# 3. Issue a Rede OAuth token in the same run
TOKEN=$(curl -s -X POST http://localhost:8080/api/rede/oauth2/token \
  -H "X-PaymentDouble-Run-Id: ${RUN_ID}" \
  -u demo:secret \
  -d 'grant_type=client_credentials' | jq -r '.access_token')

# 4. Call authorize (the server persists ORD-42 and then drops the TCP socket)
curl -i -X POST http://localhost:8080/api/rede/v2/transactions \
  -H "X-PaymentDouble-Run-Id: ${RUN_ID}" \
  -H "Authorization: Bearer ${TOKEN}" \
  -H 'Content-Type: application/json' \
  -d '{"capture":true,"kind":"credit","reference":"ORD-42","amount":1500,"cardNumber":"4111111111111111"}'

# 5. Reconcile by reference (recovers the stored transaction)
curl -s "http://localhost:8080/api/rede/v2/transactions?reference=ORD-42" \
  -H "X-PaymentDouble-Run-Id: ${RUN_ID}" \
  -H "Authorization: Bearer ${TOKEN}"

# 6. Clean up only this test run
curl -s -X DELETE "http://localhost:8080/_admin/runs/${RUN_ID}"
```

### 2. Replay a webhook delivery

```sh
curl -s "http://localhost:8080/_admin/runs/${RUN_ID}/webhooks"
curl -s -X POST "http://localhost:8080/_admin/runs/${RUN_ID}/webhooks/<deliveryId>/replay"
```
