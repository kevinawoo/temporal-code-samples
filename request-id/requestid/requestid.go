package requestid

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

const RequestIDHeader = "x-request-id"

// RequestIDDialOptions adds a request ID to each outbound gRPC attempt when
// the caller has not already supplied one. Multiple x-request-id values are
// reduced to the first nonempty value, so observe reports the outbound header.
// observe may be nil. The options work on Temporal SDK client connections and
// other outbound gRPC connections.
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
	values := md.Get(RequestIDHeader)
	for _, value := range values {
		if value != "" {
			if len(values) == 1 {
				return ctx, value, nil
			}
			// Forward one value so the observer reports the x-request-id sent on
			// this call.
			md = md.Copy()
			md.Set(RequestIDHeader, value)
			return metadata.NewOutgoingContext(ctx, md), value, nil
		}
	}

	id, err := uuid.NewRandom()
	if err != nil {
		return nil, "", fmt.Errorf("generate request ID: %w", err)
	}

	// Emit one generated value when the header is absent or all values are empty.
	md = md.Copy()
	md.Set(RequestIDHeader, id.String())
	return metadata.NewOutgoingContext(ctx, md), id.String(), nil
}
