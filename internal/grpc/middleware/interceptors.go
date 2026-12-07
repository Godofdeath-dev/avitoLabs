package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	grpcCodes "google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func Unary(logger *slog.Logger) (grpc.UnaryServerInterceptor, error) {
	duration, err := otel.Meter("trip-service").Float64Histogram("rpc.server.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	return func(ctx context.Context, req any, info *grpc.UnaryServerInfo, next grpc.UnaryHandler) (resp any, callErr error) {
		md, _ := metadata.FromIncomingContext(ctx)
		carrier := propagation.MapCarrier{}
		for k, v := range md {
			if len(v) > 0 {
				carrier[k] = v[0]
			}
		}
		ctx = otel.GetTextMapPropagator().Extract(ctx, carrier)
		ctx, span := otel.Tracer("trip-service").Start(ctx, info.FullMethod, trace.WithSpanKind(trace.SpanKindServer))
		defer span.End()
		start := time.Now()
		defer func() {
			if p := recover(); p != nil {
				logger.ErrorContext(ctx, "gRPC panic", "panic", fmt.Sprint(p), "stack", string(debug.Stack()))
				callErr = status.Error(grpcCodes.Internal, "internal error")
			}
			code := status.Code(callErr)
			attrs := []attribute.KeyValue{attribute.String("rpc.method", info.FullMethod), attribute.String("rpc.grpc.status_code", code.String())}
			duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attrs...))
			span.SetAttributes(attrs...)
			if callErr != nil {
				span.SetStatus(codes.Error, code.String())
			}
			logger.InfoContext(ctx, "gRPC request", "method", info.FullMethod, "code", code.String())
		}()
		return next(ctx, req)
	}, nil
}

type contextStream struct {
	grpc.ServerStream
	ctx context.Context
}

func (s *contextStream) Context() context.Context { return s.ctx }
func Stream(logger *slog.Logger) (grpc.StreamServerInterceptor, error) {
	unary, err := Unary(logger)
	if err != nil {
		return nil, err
	}
	return func(srv any, s grpc.ServerStream, info *grpc.StreamServerInfo, next grpc.StreamHandler) error {
		_, err := unary(s.Context(), nil, &grpc.UnaryServerInfo{Server: srv, FullMethod: info.FullMethod}, func(ctx context.Context, _ any) (any, error) {
			return nil, next(srv, &contextStream{ServerStream: s, ctx: ctx})
		})
		return err
	}, nil
}
