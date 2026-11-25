# Runtime acceptance tests

These opt-in tests exercise real audio data, live BYOM providers, and a
configured tool gateway. They require provider accounts, network access, a
speech WAV fixture, and a deployed acceptance environment. They are separate
from the fast unit-test suite.

Run from the repository root:

```bash
cd runtime
uv sync --group dev
uv run pytest tests/acceptance -v
```

Tests skip when required environment variables are absent.

## Real audio + provider chain

Supply a short, clear speech recording as uncompressed PCM16 WAV (mono or
stereo). Do not commit private/customer recordings.

Required variables:

- `KEGRYN_ACCEPTANCE_AUDIO_WAV`: path to the WAV file
- `DEEPGRAM_API_KEY`: Deepgram speech recognition credentials
- `OPENAI_API_KEY`: OpenAI model credentials
- `KEGRYN_ACCEPTANCE_OPENAI_MODEL`: enabled Responses API model
- `CARTESIA_API_KEY`: Cartesia synthesis credentials
- `KEGRYN_ACCEPTANCE_CARTESIA_VOICE_ID`: voice available to the account

Optional `KEGRYN_ACCEPTANCE_EXPECTED_TRANSCRIPT` asserts that a known phrase
appears in the recognition result.

The test sends recorded PCM audio to Deepgram, sends recognized text to OpenAI,
then streams the generated response through Cartesia. Provider usage may incur
charges.

## Live tool authorization + execution

Required variables:

- `KEGRYN_ACCEPTANCE_CONTROL_PLANE_URL`: control-plane base URL
- `KEGRYN_ACCEPTANCE_CLIENT_CERT`: runtime mTLS client certificate
- `KEGRYN_ACCEPTANCE_CLIENT_KEY`: matching private key
- `KEGRYN_ACCEPTANCE_SERVER_CA`: CA for server certificate validation
- `KEGRYN_ACCEPTANCE_TOOL_GATEWAY_URL`: dedicated acceptance gateway endpoint

The control plane must implement
`POST /internal/runtime/v1/tool-authorizations`.

The configured gateway endpoint must accept the JSON invocation payload used by
the runtime gateway contract, validate and atomically consume the single-use
authorization token, then execute the registered `acceptance_echo` /
`echo` operation. It must return a JSON object containing the `nonce` from
the invocation arguments. The test exercises `ToolInvocationProcessor` and
asserts that the real gateway result is returned as a `ToolResultFrame`.

**Safety:** never point this test at production. The gateway must restrict the
operation to a harmless test action, validate call/agent/task/tool/operation
scope, and reject token replay. Do not commit or log credentials or tokens.

## Limitations

- No carrier call is placed.
- The audio is a real recorded WAV; no microphone or speaker device is opened.
- This does not verify live transport latency or barge-in against a physical
  media endpoint.
- The control plane and tool gateway are supplied by the acceptance environment;
  this test does not implement or deploy Go services.
