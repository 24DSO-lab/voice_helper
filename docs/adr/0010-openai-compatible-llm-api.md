# ADR-0010: Use an OpenAI-compatible Chat Completions API for LLM providers

- **Status:** In Progress
- **Date:** 2026-12-13
- **Deciders:** Project maintainers
- **Related:** [ADR-0003](0003-modular-monolith-architecture.md), [ADR-0009](0009-potential-question-detection.md)

## Context

The application will generate concise Russian-language candidate hints from detected interview questions. The project should be able to use different hosted and local LLM providers without coupling interview logic, prompt construction, or the UI to one vendor.

Several providers expose APIs compatible with the OpenAI Chat Completions request/response format. Compatibility is not necessarily complete or identical across vendors, so the integration must keep provider-specific configuration at the boundary and avoid assuming every optional API feature is universal.

Secrets must remain in the Go backend and must not be stored in frontend code, committed to the repository, or included in logs. Only the minimum context needed to answer a detected question should be sent to the configured external provider.

## Options considered

1. **Vendor-specific SDK and integration.** Convenient for one provider, but creates direct coupling and makes provider switching harder.
2. **OpenAI-compatible HTTP API.** Uses a common request/response format and allows different compatible hosted or local endpoints to be configured without adding a separate SDK for each provider. Compatibility differences still need to be handled and tested.
3. **Multiple provider adapters from the start.** Can accommodate non-compatible APIs, but adds abstractions and maintenance before the MVP requires them.
4. **Defer LLM integration.** Avoids immediate complexity but blocks the planned candidate-hint workflow.

## Decision

Use an application-owned Go `llm` module with a small provider interface. The first implementation will use a standard-library HTTP client for the OpenAI-compatible Chat Completions endpoint.

The initial provider configuration consists of:
- API base URL;
- API key (optional for local endpoints that do not require authentication);
- model identifier;
- request timeout;
- bounded generation settings such as temperature and maximum output tokens.

The client constructs the common Chat Completions request, sends it to the configured endpoint, and parses the assistant message from the response. The base URL and model are configuration, not hard-coded provider identities. Do not assume that all providers support every optional parameter; keep the initial request surface small and make compatibility behavior explicit.

The LLM module exposes an application-owned interface to the rest of the application. Question detection and interview orchestration must not depend on a vendor SDK, provider-specific response structures, or endpoint details.

For the MVP:
- use non-streaming Chat Completions requests;
- use HTTPS for remote endpoints; permit plain HTTP only when explicitly configured for a local development endpoint;
- keep API keys in Go-side runtime configuration/environment and redact credentials from errors and logs;
- apply request timeouts and context cancellation;
- cap response size and generated output;
- do not retry requests automatically unless a later decision defines safe retry semantics;
- do not persist prompts, transcripts, or model responses by default;
- send only the detected question and the minimum relevant profile/history context needed for the hint;
- make the configured provider and external data transmission visible to the user.

Provider-specific APIs that are not sufficiently compatible may be added later behind the same application-owned interface, in a separate decision if needed.

## Consequences

### Positive
- Switching between compatible hosted and local providers is primarily a configuration change.
- Interview logic and prompt policy remain independent of provider details.
- A standard-library HTTP client avoids adding one vendor SDK per provider.
- The same interface can support a future alternative adapter without changing callers.

### Negative / trade-offs
- “OpenAI-compatible” does not guarantee identical behavior across providers, models, or optional parameters.
- The initial implementation will not support provider-specific features or streaming responses.
- Users must supply a valid endpoint, model identifier, and credentials where required.
- Local endpoints may have different security properties; non-loopback HTTP endpoints must not be treated as trusted local services.

### Follow-up
- Implement the Go `llm` package, configuration validation, HTTP transport, response parsing, and mock-server tests.
- Generate hints only from finalized, deduplicated potential-question events; use an explicit user toggle, cancel stale requests, and enforce a minimum three-second interval between requests.
- Add a user-visible provider/transmission status before sending interview context externally.
- Define profile storage and deletion behavior separately before persisting candidate data.

## Implementation

- [x] Add the provider interface and OpenAI-compatible Chat Completions HTTP client.
- [x] Add validated runtime configuration for base URL, model, optional API key, timeout, and bounded generation parameters.
- [x] Add tests for successful responses, malformed responses, HTTP errors, timeouts, cancellation, response limits, and credential redaction.
- [x] Integrate question-triggered generation from finalized, deduplicated events with a three-second request interval and stale-request cancellation.
- [x] Add an explicit enable/disable control and user-visible provider/data-transmission status.

## Acceptance criteria

- [ ] The same application code can target at least two compatible endpoints by changing configuration only.
- [ ] No vendor-specific SDK or response type leaks outside the provider implementation.
- [ ] API keys never enter frontend bindings, logs, persisted settings, or repository files.
- [ ] Requests are bounded by timeout and output limits and respect context cancellation.
- [x] Only finalized, deduplicated potential questions can trigger hint generation.
- [x] Hints are concise Russian spoken-language suggestions and do not invent candidate experience or qualifications.
- [x] The user can enable/disable transmission and can see that only detected question text is sent while enabled; no interview context is transmitted while disabled.

## Verification

The provider-neutral interface, HTTP client, validated environment configuration, safe Russian prompt builder, and mock HTTP server tests are implemented. The application invokes generation only from finalized potential-question events. LLM transmission is disabled by default and requires an explicit UI action; only detected question text is sent. Requests are limited to one every three seconds, newer eligible requests cancel stale in-flight requests, and disabling LLM or stopping transcription cancels generation. Unit tests cover prompt policy, explicit enablement, rate limiting, and cancellation. CI verification is pending.
