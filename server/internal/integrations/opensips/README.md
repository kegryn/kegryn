# OpenSIPS Management Interface integration

This package provides a JSON-RPC 2.0 client for the OpenSIPS Management
Interface (MI) over HTTP. It is intended for trusted, private control-plane
traffic.

## Client

```go
client, err := opensips.NewClient(opensips.Config{
    Endpoint: "http://172.30.8.10:8888/mi",
    Timeout:  5 * time.Second,
})
if err != nil {
    return err
}
defer client.Close()

ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
defer cancel()

if err := client.Ping(ctx); err != nil {
    return err
}

processes, err := client.GetProcesses(ctx)
if err != nil {
    return err
}

statistics, err := client.GetStatistics(ctx, "dialog:", "tm:")
if err != nil {
    return err
}
```

The endpoint is explicit. If only the host is supplied, the client defaults to
the OpenSIPS MI path `/mi`. The default request timeout is five seconds and
the default maximum response size is 4 MiB.

## Supported operations

- `Call`: execute a native MI command with positional or named parameters.
- `Ping`: verify that the core `ps` command is available.
- `GetProcesses`: return the process table from `ps`.
- `GetStatistics`: retrieve statistics through `get_statistics`.

The package does not invent custom MI commands. Higher-level operations should
only be added when the required OpenSIPS module and command are part of the
deployed configuration.

## OpenSIPS configuration

The container loads `httpd.so` before `mi_http.so`. The HTTP listener binds
only to the dedicated internal management-network address
`172.30.8.10:8888`; the JSON-RPC endpoint is `/mi`. Port 8888 is not
published on the host.

The Debian package `opensips-http-modules` supplies both modules. The Go
server reaches the listener over the Compose `opensips_control` network.

## Security boundary

OpenSIPS MI commands can perform privileged runtime operations. Keep the
listener on the dedicated internal control network, do not publish it through
the host or Caddy, and restrict network membership to the Go control plane and
OpenSIPS. The HTTP transport itself is not an authentication boundary; use a
protected network and authenticated TLS where traffic crosses a trust
boundary.

The client bounds request duration and response size, validates JSON-RPC
version and response IDs, and exposes typed HTTP and JSON-RPC errors.
