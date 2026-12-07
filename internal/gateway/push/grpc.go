package push

import (
	"context"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/push/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/model"
)

type GRPCGateway struct {
	conn     *grpc.ClientConn
	client   pb.PushServiceClient
	timeout  time.Duration
	tracer   trace.Tracer
	duration metric.Float64Histogram
}

func NewGRPC(addr string, timeout time.Duration, tracer trace.Tracer, options ...grpc.DialOption) (*GRPCGateway, error) {
	duration, err := otel.Meter("trip-service").Float64Histogram("rpc.client.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	options = append([]grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}, options...)
	conn, err := grpc.NewClient(addr, options...)
	if err != nil {
		return nil, err
	}
	return &GRPCGateway{conn: conn, client: pb.NewPushServiceClient(conn), timeout: timeout, tracer: tracer, duration: duration}, nil
}

func (g *GRPCGateway) RequestPosition(ctx context.Context, t model.StaleTrip) error {
	ctx, cancel := context.WithTimeout(ctx, g.timeout)
	defer cancel()
	ctx, span := g.tracer.Start(ctx, "push.SendPush", trace.WithSpanKind(trace.SpanKindClient))
	defer span.End()
	carrier := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	md, _ := metadata.FromOutgoingContext(ctx)
	md = md.Copy()
	for k, v := range carrier {
		md.Set(k, v)
	}
	ctx = metadata.NewOutgoingContext(ctx, md)
	start := time.Now()
	_, err := g.client.SendPush(ctx, &pb.SendPushRequest{RequestId: uuid.NewString(), RecipientId: t.DriverID.String(), Kind: pb.PushKind_PUSH_KIND_REQUEST_POSITION, Data: map[string]string{"trip_id": t.ID.String()}})
	attrs := []attribute.KeyValue{attribute.String("rpc.method", pb.PushService_SendPush_FullMethodName), attribute.String("rpc.grpc.status_code", status.Code(err).String())}
	g.duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attrs...))
	span.SetAttributes(attrs...)
	if err != nil {
		span.RecordError(err)
	}
	return err
}
func (g *GRPCGateway) Close() { _ = g.conn.Close() }
