package kafka

import (
	"context"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

type Message struct {
	Topic      string
	Key, Value []byte
	Headers    map[string]string
	Partition  int32
	Offset     int64
}
type Producer struct {
	client   *kgo.Client
	timeout  time.Duration
	duration metric.Float64Histogram
}

func NewProducer(brokers []string, timeout time.Duration) (*Producer, error) {
	duration, err := otel.Meter("trip-service").Float64Histogram("messaging.publish.duration", metric.WithUnit("s"))
	if err != nil {
		return nil, err
	}
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.RequiredAcks(kgo.AllISRAcks()), kgo.RecordRetries(0), kgo.RecordDeliveryTimeout(timeout))
	if err != nil {
		return nil, err
	}
	return &Producer{client: client, timeout: timeout, duration: duration}, nil
}

func (p *Producer) Publish(ctx context.Context, msg Message) error {
	ctx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	ctx, span := otel.Tracer("trip-service").Start(ctx, "publish", trace.WithSpanKind(trace.SpanKindProducer), trace.WithAttributes(attribute.String("messaging.destination.name", msg.Topic)))
	defer span.End()
	carrier := propagation.MapCarrier{}
	for k, v := range msg.Headers {
		carrier[k] = v
	}
	otel.GetTextMapPropagator().Inject(ctx, carrier)
	headers := make([]kgo.RecordHeader, 0, len(carrier))
	for k, v := range carrier {
		headers = append(headers, kgo.RecordHeader{Key: k, Value: []byte(v)})
	}
	start := time.Now()
	err := p.client.ProduceSync(ctx, &kgo.Record{Topic: msg.Topic, Key: msg.Key, Value: msg.Value, Headers: headers}).FirstErr()
	p.duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attribute.String("messaging.destination.name", msg.Topic)))
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "publish failed")
	}
	return err
}
func (p *Producer) Close() { p.client.Close() }
