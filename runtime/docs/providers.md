# Provider Integrations

## Boundary

Provider adapters isolate vendor SDKs and provider-specific behavior from
runtime orchestration. The runtime should depend on provider-neutral contracts,
not concrete SDK clients or vendor response types.

Shared processor and provider interfaces live under
`processors/base.py` and `processors/contracts.py`. Provider-specific
implementations belong under `adapters/` and are supplied through explicit
construction or dependency-injection boundaries.

## Responsibilities

An adapter is responsible for:

- Translating runtime requests into provider requests.
- Translating provider responses and errors into runtime-level results.
- Defining and enforcing provider-operation timeouts and cancellation.
- Managing provider client resources within its documented lifecycle.
- Exposing capabilities through the shared contracts without leaking vendor
  types into pipeline or orchestration code.

The pipeline and processors are responsible for coordinating work using those
contracts. They should not construct provider clients implicitly or contain
provider-specific branching.

## Contract rules

- Keep interfaces small and focused on the operation being performed.
- Make asynchronous behavior and cancellation semantics explicit.
- Normalize provider errors at the adapter boundary.
- Avoid passing SDK objects through frames or session state.
- Inject adapters so tests can use deterministic fakes.
- Document capability differences where providers do not implement identical
  behavior.

## Testing

Test adapters against their contracts, including successful responses,
provider errors, timeout, cancellation, and resource cleanup. Processor tests
should use fakes implementing the same contracts; they should not require live
provider credentials.

The exact provider inventory and configuration are defined by the adapter
implementations and service composition. This guide intentionally does not
assume that every adapter is wired into the running service.
