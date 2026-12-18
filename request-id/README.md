# `x-request-id` through Temporal Proxy

This example puts an `x-request-id` gRPC metadata value on calls made by the Temporal Go SDK. [Temporal Proxy](https://github.com/temporalio/temporal-proxy) already forwards this incoming metadata to its upstream. The same interceptor can optionally be installed on the proxy's upstream connection to generate an ID when the caller did not send one.

The two IDs in the current Temporal Cloud ingress path have different meanings:

- **Incoming `x-request-id`:** the value that a caller or customer proxy sent to Temporal's edge. This example generates a UUIDv4 when none is supplied and preserves an existing value.
- **Temporal ingress `request_id`:** the edge Envoy's own `x-request-id` after its request ID handling. Temporal's edge currently replaces external IDs, so this field cannot be assumed to equal the incoming value. Recording the incoming value requires a separate edge logging field.

The proposed `customer_x_request_id` ingress field treats the incoming value as opaque text, with a 128-character limit. A longer ID would be truncated there. UUIDv4 is only this example's choice when generating a new ID; a value supplied by the caller is kept as-is and should not be assumed to be a UUID.

An ID here is intended to identify a gRPC call. It is not a Workflow ID or the protobuf `RequestId` idempotency key. When no ID is already present, the interceptor generates one for each logical call. An application can intentionally reuse an ID by supplying it in the call context. gRPC transport retries may also reuse the same ID.

## Run with the client interceptor

Start a local Temporal dev server on `127.0.0.1:7233`:

```sh
temporal server start-dev --headless --ip 127.0.0.1 --port 7233
```

In another terminal, from a checkout of `temporalio/temporal-proxy`, start the proxy using this sample's config file:

```sh
go run ./cmd/proxy serve -c /path/to/temporal-code-samples/request-id/proxy-config.yaml
```

In this directory, run:

```sh
go run ./starter
```

The starter connects to the proxy on `localhost:7234` and makes a `GetSystemInfo` call. Its log shows the `x-request-id` assigned to each SDK gRPC call. The SDK may also make a `GetSystemInfo` call while dialing, so more than one ID may appear. Set `TEMPORAL_ADDRESS` and `TEMPORAL_NAMESPACE` if your proxy uses a different address or namespace.

[`temporalproxy/requestid.go`](temporalproxy/requestid.go) supplies both unary and stream client interceptors through `RequestIDDialOptions`. It keeps any nonempty outbound `x-request-id` already in the call context. For example, an application can supply its own value with `metadata.AppendToOutgoingContext(ctx, "x-request-id", id)`. If there is no value, it generates a UUIDv4. The interceptor reports the chosen value to the sample's logger without changing the caller's context.

Temporal Proxy's [`forwardContext`](https://github.com/temporalio/temporal-proxy/blob/main/internal/proxy/forward.go) copies incoming metadata to the outgoing call except for transport and reserved headers. `x-request-id` is not in those exclusions, so the client-set value passes through the proxy without a proxy code change.

## Generate an ID in Temporal Proxy when the caller has none

This is an optional source-level example for the proxy's outbound connection. Temporal Proxy has no YAML setting for a generated `x-request-id`; the interceptor must be installed where upstream dial options are assembled.

Copy [`temporalproxy/requestid.go`](temporalproxy/requestid.go) into a Temporal Proxy checkout as `internal/proxy/requestid.go`. Its `package proxy` declaration already matches that destination. In `internal/dataplane/upstreams.go`, immediately after the `dialOpts := proxy.TranslationDialOptions(p.Translator, binding.Wire)` line in `newUpstreamForwarder`, add:

```go
dialOpts = append(dialOpts, proxy.RequestIDDialOptions(func(method, id string) {
	p.Logger.Info("outbound request ID",
		tag.String("upstream", up.Name),
		tag.String("method", method),
		tag.String("request_id", id))
})...)
```

That position covers both Cloud and local upstreams. `upstreams.go` already imports `tag`. Run `go mod tidy` in the proxy checkout because copying the file makes `github.com/google/uuid` a direct dependency, then run `go test ./internal/proxy ./internal/dataplane`.

With this proxy change, `go run ./starter` supplies the ID and the proxy preserves it. To exercise proxy generation instead, run:

```sh
REQUEST_ID_SOURCE=proxy go run ./starter
```

The starter then omits its interceptor, and the proxy log reports the ID it generated for the outbound call. A proxy-generated value is the value Temporal's edge receives; it is distinct from an ID supplied by the original customer application.

## Check the interceptor

```sh
go test ./...
```

The tests check a UUIDv4 per call, preservation of an existing value, stream calls, and that the original context is unchanged.
