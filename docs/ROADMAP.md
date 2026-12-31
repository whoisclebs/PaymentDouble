# PaymentDouble roadmap

Proposal for discussion. The [README](../README.md) describes current behavior.

**First milestone** — A checkout sends one authorization, loses the response, then reconciles the order without charging twice. Start with a provider that supports lookup by merchant reference. Verify its documented semantics before implementing the case.

| Order | Work | Acceptance test | Reference |
| --- | --- | --- | --- |
| 1 | Build a compatibility matrix by provider, version, operation and scenario. Separate registered, locally tested and provider-verified cases. | Run the Cielo example with 1000 and 1051. Assert HTTP status, return code and stored result. Publish the fixture and date of verification. | [Floci](https://github.com/floci-io/floci#readme) |
| 2 | Validate request types and required fields against versioned provider contracts. Start with handwritten fixtures where OpenAPI is unavailable. | A malformed amount returns the documented provider error and creates no transaction. | [stripe-mock](https://github.com/stripe/stripe-mock#readme) |
| 3 | Test state transitions across calls, including capture and refund on Rede. Distinguish failure before processing from a lost response after persistence. | After a simulated lost response, a lookup recovers the recorded transaction. A retry follows the provider's duplicate-order rules. | [localstripe](https://github.com/adrienverge/localstripe#readme) |
| 4 | Add isolated test runs, fixture loading, assertions and reset. | Two parallel runs reuse the same order reference. Resetting one leaves the other intact. | [Billtap](https://github.com/midagedev/billtap#readme) |
| 5 | Schedule webhook delivery for one supported event. Add replay, delay and duplicates with test signatures where applicable. | One event delivered twice retains its ID. The sample consumer fulfills the order once. | [Billtap](https://github.com/midagedev/billtap#readme) |
| 6 | Package a versioned container and native binary. Add a health check and a short recorded demo. | A clean CI job starts the emulator, runs the first two scenarios and removes its data. | [Floci](https://github.com/floci-io/floci#readme) |

## Adding the next provider

Start with a documented authorization, decline and lookup. Keep provider-specific formats in the adapter. Reuse shared behavior only when the provider's semantics match. Publish unsupported cases alongside passing fixtures. Choose the next adapter based on a contributor willing to supply synthetic fixtures and maintain its tests.
