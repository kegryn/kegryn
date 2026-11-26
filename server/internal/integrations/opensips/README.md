# OpenSIPS Management Interface integration

This package provides a JSON-RPC 2.0 client for the OpenSIPS Management
Interface (MI) over HTTP. It is intended for trusted, private control-plane
traffic.

## Client

```go
client, err := opensips.NewClient(opensips.Config{
    Endpoint: "http://opensips:8888/mi",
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

var processes map[string]any
if err := client.Call(ctx, "ps", nil, &processes); err != nil {
    return err
}
```

The endpoint is explicit; the package does not assume a global management
hostname or port. If only the host is supplied, the default MI path `/mi` is
used.

## Transport configuration

OpenSIPS exposes MI over HTTP when the `httpd` and `mi_http` modules are
loaded and configured. This Go integration does not modify OpenSIPS runtime
configuration or enable the HTTP management listener.

A custom `http.Client` can be supplied for TLS or mutual-TLS transport
configuration. Additional headers can be configured for a trusted reverse
proxy in front of MI. The default HTTP client refuses redirects.

## Security boundary

The OpenSIPS MI can execute privileged management commands, including
configuration and runtime operations. Keep the listener on a private control
network, restrict which services can reach it, and use authenticated TLS
termination where transport authentication is required. Do not publish the MI
listener through the public SIP or application edge.

The client bounds request duration and response size, validates JSON-RPC
version and response IDs, and returns OpenSIPS command errors as typed errors.
