# Add `x-request-id` to Temporal Cloud RPCs

This sample adds an `x-request-id` gRPC metadata header to outbound Temporal Cloud calls. Temporal can record the value so Support can correlate a call with your application or proxy logs. You can add the header when the Go SDK connects directly to Cloud or let [Temporal Proxy](https://github.com/temporalio/temporal-proxy) forward a header supplied by your application.

Use an opaque ID of 128 bytes or fewer so the complete value can be recorded. The sample generates a UUIDv4 when no ID is supplied; a caller-supplied ID does not need to be a UUID. Log the ID with the call in your application or proxy so you can share it during a support investigation.

[`requestid/requestid.go`](requestid/requestid.go) provides unary and stream gRPC client interceptors through `RequestIDDialOptions`. Supply a nonempty value in a call context with `metadata.AppendToOutgoingContext(ctx, "x-request-id", id)` if you already have an ID. If several values are present, the interceptor sends only the first nonempty one; if all are empty or absent, it generates a UUIDv4. The observer reports the single outbound `x-request-id` while leaving the caller's context unchanged. Values above 128 bytes may be truncated when recorded. SDK retries may produce another generated ID for the same operation, while a caller-supplied ID can be reused across attempts.

## Connect the Go SDK directly to Temporal Cloud

From this `request-id` directory, set your Cloud endpoint, namespace, and API key, then run:

```sh
export TEMPORAL_ADDRESS='<cloud-endpoint>:7233'
export TEMPORAL_NAMESPACE='<namespace>'
export TEMPORAL_API_KEY='<api-key>'
go run ./directcloud
```

[`directcloud/main.go`](directcloud/main.go) connects with TLS and API-key authentication, then calls `GetSystemInfo`. It logs the gRPC method and `x-request-id` for each outbound attempt. The SDK may also call `GetSystemInfo` while connecting, so more than one ID may appear.

## Run through Temporal Proxy locally

The included proxy config points to a local Temporal dev server. Start the server on `127.0.0.1:7233`:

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

The starter connects to the proxy on `localhost:7234` and calls `GetSystemInfo`. It logs the `x-request-id` assigned to each SDK gRPC attempt. Set `TEMPORAL_ADDRESS` and `TEMPORAL_NAMESPACE` if your proxy uses a different address or namespace.

Temporal Proxy forwards the client's `x-request-id` with the call. Its [`forwardContext`](https://github.com/temporalio/temporal-proxy/blob/main/internal/proxy/forward.go) copies incoming metadata to the outgoing call, so forwarding a client-set ID needs no proxy code change.

## Generate an ID in Temporal Proxy when the caller has none

To generate an ID for applications that do not supply one, install the interceptor on the proxy's outbound connection. This is an optional source-level example; the proxy has no YAML setting for generating `x-request-id`.

Copy [`requestid/requestid.go`](requestid/requestid.go) into a Temporal Proxy checkout as `internal/proxy/requestid.go`, and change its first line from `package requestid` to `package proxy`. In `internal/dataplane/upstreams.go`, immediately after the `dialOpts := proxy.TranslationDialOptions(p.Translator, binding.Wire)` line in `newUpstreamForwarder`, add:

```go
dialOpts = append(dialOpts, proxy.RequestIDDialOptions(func(method, id string) {
	p.Logger.Info("outbound request ID",
		tag.String("upstream", up.Name),
		tag.String("method", method),
		tag.String("x-request-id", id))
})...)
```

That position covers both Cloud and local upstreams. `upstreams.go` already imports `tag`. Run `go mod tidy` in the proxy checkout because copying the file makes `github.com/google/uuid` a direct dependency, then run `go test ./internal/proxy ./internal/dataplane`.

With this proxy change, `go run ./starter` supplies the ID and the proxy preserves it. To exercise proxy generation instead, run:

```sh
REQUEST_ID_SOURCE=proxy go run ./starter
```

The starter then omits its interceptor, and the proxy log reports the ID it generated for the outbound call. If your proxy connects to Temporal Cloud, that is the ID Cloud receives.

## Check the interceptor

```sh
go test ./...
```

The tests check UUIDv4 generation, preservation of an existing value, normalization of duplicate values for unary and stream calls, and that the original context is unchanged.
