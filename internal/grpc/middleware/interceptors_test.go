package middleware_test

import (
	"context"
	"io"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/middleware"
)

func TestUnaryTraceAndRecovery(t *testing.T) {
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(tracetest.NewSpanRecorder()))
	old := otel.GetTracerProvider()
	prop := otel.GetTextMapPropagator()
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	defer func() {
		otel.SetTracerProvider(old)
		otel.SetTextMapPropagator(prop)
		_ = provider.Shutdown(context.Background())
	}()
	parentCtx, parent := provider.Tracer("test").Start(context.Background(), "client")
	defer parent.End()
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(parentCtx, carrier)
	md := metadata.MD{}
	for k, v := range carrier {
		md.Set(k, v)
	}
	interceptor, err := middleware.Unary(slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	ctx := metadata.NewIncomingContext(context.Background(), md)
	_, err = interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/trip/GetTrip"}, func(ctx context.Context, _ any) (any, error) {
		require.Equal(t, parent.SpanContext().TraceID(), trace.SpanContextFromContext(ctx).TraceID())
		return "ok", nil
	})
	require.NoError(t, err)
	_, err = interceptor(ctx, nil, &grpc.UnaryServerInfo{FullMethod: "/trip/GetTrip"}, func(context.Context, any) (any, error) { panic("private panic") })
	require.Equal(t, codes.Internal, status.Code(err))
	require.NotContains(t, err.Error(), "private panic")
}
