# Python runtime container

Build from the repository root so the image can access both the runtime project
and the shared Protocol Buffers contract:

```sh
docker build -f runtime/Dockerfile -t kegryn/runtime .
```

The multi-stage build installs the runtime dependencies, generates Python gRPC
bindings from `proto/kegryn/runtime/v1/runtime.proto`, and copies only the runtime
environment and generated bindings into the final image. The final image runs
as the unprivileged `kegryn` user.

## Go control-plane interface

The runtime exposes the private `kegryn.runtime.v1.RuntimeService` gRPC
service on fixed container port `8090`. The protobuf schema is the source of
truth for the Go/Python contract. Python bindings are generated during the
container build and in CI. The Go server still needs its generated bindings and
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
