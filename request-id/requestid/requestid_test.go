package requestid

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"
	"google.golang.org/grpc"
	"google.golang.org/grpc/metadata"
)

func TestUnaryAddsDistinctIDsWithoutChangingCallerContext(t *testing.T) {
	ctx := metadata.AppendToOutgoingContext(context.Background(), "x-customer", "acme")
	var got []string
	interceptor := requestIDUnaryInterceptor(func(method, id string) {
		if method != "/test.Service/Call" {
			t.Fatalf("unexpected method %q", method)
		}
		got = append(got, id)
	})
	invoker := func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
		md, ok := metadata.FromOutgoingContext(ctx)
		if !ok || len(md.Get(RequestIDHeader)) != 1 {
			t.Fatalf("expected one request ID, got %v", md.Get(RequestIDHeader))
		}
		if md.Get("x-customer")[0] != "acme" {
			t.Fatalf("other metadata was lost: %v", md)
		}
		if md.Get(RequestIDHeader)[0] != got[len(got)-1] {
			t.Fatalf("observer and outgoing metadata disagree")
		}
		return nil
	}

	for range 2 {
		if err := interceptor(ctx, "/test.Service/Call", nil, nil, nil, invoker); err != nil {
			t.Fatal(err)
		}
	}
	if got[0] == got[1] {
		t.Fatalf("two calls used the same request ID: %q", got[0])
	}
	for _, id := range got {
		parsed, err := uuid.Parse(id)
		if err != nil || parsed.Version() != 4 {
			t.Fatalf("expected a UUIDv4, got %q (%v)", id, err)
		}
	}
	original, _ := metadata.FromOutgoingContext(ctx)
	if len(original.Get(RequestIDHeader)) != 0 {
		t.Fatalf("interceptor changed caller context: %v", original)
	}
}

func TestUnaryKeepsExistingRequestID(t *testing.T) {
	const supplied = "customer-proxy-id-123"
	ctx := metadata.AppendToOutgoingContext(context.Background(), RequestIDHeader, supplied)
	var observed string
	interceptor := requestIDUnaryInterceptor(func(_ string, id string) { observed = id })
	err := interceptor(ctx, "/test.Service/Call", nil, nil, nil,
		func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
			md, _ := metadata.FromOutgoingContext(ctx)
			if values := md.Get(RequestIDHeader); len(values) != 1 || values[0] != supplied {
				t.Fatalf("supplied ID changed: %v", values)
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
	if observed != supplied {
		t.Fatalf("observed %q, want %q", observed, supplied)
	}
}

func TestUnaryNormalizesMultipleRequestIDs(t *testing.T) {
	for _, test := range []struct {
		name          string
		values        []string
		want          string
		wantGenerated bool
	}{
		{name: "two nonempty values", values: []string{"first", "second"}, want: "first"},
		{name: "empty then nonempty", values: []string{"", "second"}, want: "second"},
		{name: "nonempty then empty", values: []string{"first", ""}, want: "first"},
		{name: "all empty", values: []string{"", ""}, wantGenerated: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := metadata.AppendToOutgoingContext(context.Background(), "x-customer", "acme")
			for _, value := range test.values {
				ctx = metadata.AppendToOutgoingContext(ctx, RequestIDHeader, value)
			}
			var observed string
			invoked := 0
			interceptor := requestIDUnaryInterceptor(func(_, id string) { observed = id })
			err := interceptor(ctx, "/test.Service/Call", nil, nil, nil,
				func(outgoing context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
					invoked++
					md, _ := metadata.FromOutgoingContext(outgoing)
					if got := md.Get(RequestIDHeader); !slices.Equal(got, []string{observed}) {
						t.Fatalf("outbound request ID %v differs from observed %q", got, observed)
					}
					if got := md.Get("x-customer"); !slices.Equal(got, []string{"acme"}) {
						t.Fatalf("other metadata changed: %v", got)
					}
					return nil
				})
			if err != nil {
				t.Fatal(err)
			}
			if invoked != 1 {
				t.Fatalf("invoked %d times, want one", invoked)
			}
			if test.wantGenerated {
				parsed, err := uuid.Parse(observed)
				if err != nil || parsed.Version() != 4 {
					t.Fatalf("expected generated UUIDv4, got %q (%v)", observed, err)
				}
			} else if observed != test.want {
				t.Fatalf("observed %q, want %q", observed, test.want)
			}
			md, _ := metadata.FromOutgoingContext(ctx)
			if got := md.Get(RequestIDHeader); !slices.Equal(got, test.values) {
				t.Fatalf("caller metadata changed: got %v, want %v", got, test.values)
			}
		})
	}
}

func TestUnaryGeneratesWithoutOutgoingMetadata(t *testing.T) {
	interceptor := requestIDUnaryInterceptor(nil)
	err := interceptor(context.Background(), "/test.Service/Call", nil, nil, nil,
		func(ctx context.Context, _ string, _, _ any, _ *grpc.ClientConn, _ ...grpc.CallOption) error {
			md, ok := metadata.FromOutgoingContext(ctx)
			if !ok || len(md.Get(RequestIDHeader)) != 1 {
				t.Fatalf("missing request ID: %v", md)
			}
			return nil
		})
	if err != nil {
		t.Fatal(err)
	}
}

func TestStreamAddsIDAndReplacesEmptyValue(t *testing.T) {
	ctx := metadata.AppendToOutgoingContext(context.Background(), RequestIDHeader, "")
	var observed string
	interceptor := requestIDStreamInterceptor(func(_ string, id string) { observed = id })
	_, err := interceptor(ctx, &grpc.StreamDesc{}, nil, "/test.Service/Stream",
		func(ctx context.Context, _ *grpc.StreamDesc, _ *grpc.ClientConn, _ string, _ ...grpc.CallOption) (grpc.ClientStream, error) {
			md, _ := metadata.FromOutgoingContext(ctx)
			if values := md.Get(RequestIDHeader); len(values) != 1 || values[0] != observed {
				t.Fatalf("stream request ID: got %v, observed %q", values, observed)
			}
			return nil, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := uuid.Parse(observed)
	if err != nil || parsed.Version() != 4 {
		t.Fatalf("expected a UUIDv4, got %q (%v)", observed, err)
	}
}

func TestStreamNormalizesMultipleRequestIDs(t *testing.T) {
	for _, test := range []struct {
		name          string
		values        []string
		want          string
		wantGenerated bool
	}{
		{name: "two nonempty values", values: []string{"first", "second"}, want: "first"},
		{name: "empty then nonempty", values: []string{"", "second"}, want: "second"},
		{name: "all empty", values: []string{"", ""}, wantGenerated: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := metadata.AppendToOutgoingContext(context.Background(), "x-customer", "acme")
			for _, value := range test.values {
				ctx = metadata.AppendToOutgoingContext(ctx, RequestIDHeader, value)
			}
			var observed string
			invoked := 0
			interceptor := requestIDStreamInterceptor(func(_, id string) { observed = id })
			_, err := interceptor(ctx, &grpc.StreamDesc{}, nil, "/test.Service/Stream",
				func(outgoing context.Context, _ *grpc.StreamDesc, _ *grpc.ClientConn, _ string, _ ...grpc.CallOption) (grpc.ClientStream, error) {
					invoked++
					md, _ := metadata.FromOutgoingContext(outgoing)
					if got := md.Get(RequestIDHeader); !slices.Equal(got, []string{observed}) {
						t.Fatalf("outbound request ID %v differs from observed %q", got, observed)
					}
					if got := md.Get("x-customer"); !slices.Equal(got, []string{"acme"}) {
						t.Fatalf("other metadata changed: %v", got)
					}
					return nil, nil
				})
			if err != nil {
				t.Fatal(err)
			}
			if invoked != 1 {
				t.Fatalf("invoked %d times, want one", invoked)
			}
			if test.wantGenerated {
				parsed, err := uuid.Parse(observed)
				if err != nil || parsed.Version() != 4 {
					t.Fatalf("expected generated UUIDv4, got %q (%v)", observed, err)
				}
			} else if observed != test.want {
				t.Fatalf("observed %q, want %q", observed, test.want)
			}
			md, _ := metadata.FromOutgoingContext(ctx)
			if got := md.Get(RequestIDHeader); !slices.Equal(got, test.values) {
				t.Fatalf("caller metadata changed: got %v, want %v", got, test.values)
			}
		})
	}
}
