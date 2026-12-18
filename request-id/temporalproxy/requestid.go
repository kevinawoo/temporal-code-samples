// This file can also be copied verbatim into temporal-proxy/internal/proxy.
package proxy

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const RequestIDHeader = "x-request-id"

// RequestIDDialOptions adds a request ID to each outbound gRPC call when the
// caller has not already supplied one. observe may be nil. The same options
// work on a Temporal SDK client connection or a Temporal Proxy upstream.
func RequestIDDialOptions(observe func(method, requestID string)) []grpc.DialOption {
	return []grpc.DialOption{
		grpc.WithChainUnaryInterceptor(requestIDUnaryInterceptor(observe)),
		grpc.WithChainStreamInterceptor(requestIDStreamInterceptor(observe)),
	}
}

func requestIDUnaryInterceptor(observe func(method, requestID string)) grpc.UnaryClientInterceptor {
	return func(
		ctx context.Context,
		method string,
		req, reply any,
		cc *grpc.ClientConn,
		invoker grpc.UnaryInvoker,
		opts ...grpc.CallOption,
	) error {
		ctx, requestID, err := withRequestID(ctx)
		if err != nil {
			return err
		}
		if observe != nil {
			observe(method, requestID)
		}
		return invoker(ctx, method, req, reply, cc, opts...)
	}
}

func requestIDStreamInterceptor(observe func(method, requestID string)) grpc.StreamClientInterceptor {
	return func(
		ctx context.Context,
		desc *grpc.StreamDesc,
		cc *grpc.ClientConn,
		method string,
		streamer grpc.Streamer,
		opts ...grpc.CallOption,
	) (grpc.ClientStream, error) {
		ctx, requestID, err := withRequestID(ctx)
		if err != nil {
			return nil, err
		}
		if observe != nil {
			observe(method, requestID)
		}
		return streamer(ctx, desc, cc, method, opts...)
	}
}

func withRequestID(ctx context.Context) (context.Context, string, error) {
	md, _ := metadata.FromOutgoingContext(ctx)
	if values := md.Get(RequestIDHeader); len(values) > 0 && values[0] != "" {
		return ctx, values[0], nil
	}

	id, err := uuid.NewRandom()
	if err != nil {
		return nil, "", fmt.Errorf("generate request ID: %w", err)
	}

	// Replace an empty value instead of appending a second x-request-id value.
	md = md.Copy()
	md.Set(RequestIDHeader, id.String())
	return metadata.NewOutgoingContext(ctx, md), id.String(), nil
}
