# Python runtime container

Build from the repository root so the image can access both the runtime project
and the shared Protocol Buffers contract:

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

The multi-stage build installs the runtime dependencies, generates Python gRPC
bindings from `proto/kegryn/runtime/runtime.proto`, and copies only the runtime
environment and generated bindings into the final image. The final image runs
as the unprivileged `kegryn` user.

## Python import conventions

Runtime implementation modules use package-relative imports for dependencies
inside the `runtime` package:

- Use `from .module import Name` for modules in the same package.
- Use `from ..package.module import Name` for sibling packages.
- Keep standard-library, third-party, and generated protocol imports absolute.
- Do not use `from runtime...` or `import runtime...` inside runtime
  implementation modules.

The import convention is enforced by
`runtime/tests/test_import_conventions.py` and runs with the runtime pytest
suite in CI. Tests are excluded from the rule so test modules can use explicit
package imports where useful.

## Processor packages

Pipeline stages are grouped by responsibility under `runtime.processors`:

- `processors.speech` contains audio, VAD, STT, TTS, and audio-output stages, plus TTS chunking and session-state helpers.
- `processors.language` contains language-model generation.
- `processors.tools` contains tool authorization and invocation.
- `processors.base` and `processors.contracts` define shared processor and provider interfaces.
- `processors.text` provides the shared text-frame processor base.

Transcript privacy remains in the existing `runtime.privacy` package. Its
`PIIAnonymizationProcessor` is implemented in `runtime.privacy.processor`
and is injected into the voice pipeline between STT and language generation.

## Go control-plane interface

The runtime exposes the private `kegryn.runtime.RuntimeService` gRPC
service on fixed container port `8090`. The protobuf schema is the source of
truth for the Go/Python contract. The Go server still needs its generated bindings and
server implementation wired into its process before the bidirectional contract
is operational end to end.

The runtime-facing RPCs are:

- `RuntimeService.GetRuntimeStatus` — reports runtime and media-bridge configuration state.
- `ControlPlaneService.AuthorizeTool` — authorizes one scoped tool operation. The Python bridge client uses this RPC over mutual TLS.

The standard gRPC health service is also enabled. Compose uses it for the
container healthcheck. The listener is not published to the host and is
reachable only on the dedicated internal `runtime_control` network. This
runtime-facing listener currently uses plaintext gRPC on that isolated network;
configure mTLS before allowing access from any untrusted network.

The current process is a transport foundation, not a completed voice-call
execution service. It deliberately reports `runtime_configured=false` and
`media_bridge_configured=false` until agent/provider/pipeline composition
and the RTPengine-to-runtime media bridge are implemented. Session lifecycle
RPCs will be added when those lifecycle semantics are defined.

## Configuration

The gRPC bind address (`0.0.0.0`) and port (`8090`) are fixed service
configuration. They are not deployment environment variables. Process log
verbosity uses the standard Python logging level and currently defaults to
`INFO`.

## Event loop

The runtime continues to use the standard `asyncio` programming interface.
On supported platforms, the service installs uvloop as the event-loop
implementation before calling `asyncio.run()`. This keeps coroutine and
asyncio primitive usage unchanged while using uvloop for event-loop and
network I/O scheduling. Windows uses the standard asyncio event loop because
uvloop does not support that platform.

Install uvloop only in the service entrypoint. Reusable runtime modules should
depend on asyncio interfaces and must not configure a process-wide event-loop
policy during import.

## Audio decoding

`runtime.audio.AudioDecoder` decodes complete compressed codec packets with
PyAV into interleaved signed 16-bit PCM. Keep one decoder instance per codec
stream and call `decode(None)` to flush delayed frames at end of stream.
The decoder does not parse RTP headers, assemble fragmented packets, or resample
audio. Existing PCM input should continue to use the PCM codecs directly.

## Transcript privacy

The optional Presidio-backed privacy stage belongs between STT and LLM
generation. Construct a `PrivacyConfig`, `PresidioAnalyzer`, and
`PresidioAnonymizer`, then inject a `PIIAnonymizationProcessor` into
`build_voice_pipeline(privacy_processor=...)`. The default configuration uses
the English spaCy `en_core_web_sm` model, detects configured entities including
URLs and IP addresses, and replaces detected entities with typed placeholders
such as `<PERSON>` and `<EMAIL_ADDRESS>`. `PrivacyConfig` also exposes
the `replace`, `mask`, `hash`, and `redact` Presidio operators. The replacement
format is configurable through `redaction_text`, which supports the
`{entity_type}` placeholder. The other operators use Presidio's operator
defaults.

The processor only transforms final user transcript frames. It passes other
frames and assistant text through unchanged. If analysis or anonymization fails,
the processor raises `PrivacyProcessingError` and withholds the original
transcript rather than forwarding it to downstream stages.

PII detection is probabilistic and depends on configured recognizers, language,
and model quality. It is not a guarantee that every sensitive value will be
detected. URL and IP detection are additional transcript hygiene controls;
they do not prevent SSRF or data exfiltration. Tool execution must independently
validate destinations, enforce authorization, and restrict network egress.
Deployments should validate entity coverage for their supported languages and
data, and should keep raw transcript logging disabled.
