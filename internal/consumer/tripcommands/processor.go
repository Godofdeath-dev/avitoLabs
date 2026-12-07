package tripcommands

import (
	"context"
	"log/slog"
	"strconv"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"github.com/Godofdeath-dev/avitoLabs/internal/infra/kafka"
)

//go:generate go tool mockgen -source processor.go -destination processor_mocks_test.go -package tripcommands_test
type commandHandler interface {
	Handle(context.Context, []byte, []byte) (string, error)
}
type publisher interface {
	Publish(context.Context, kafka.Message) error
}
type Processor struct {
	handler   commandHandler
	publisher publisher
	dlq       string
	logger    *slog.Logger
	consumed  metric.Int64Counter
}

func NewProcessor(handler commandHandler, publisher publisher, dlq string, logger *slog.Logger) (*Processor, error) {
	counter, err := otel.Meter("trip-service").Int64Counter("tripgo.commands.consumed")
	if err != nil {
		return nil, err
	}
	return &Processor{handler: handler, publisher: publisher, dlq: dlq, logger: logger, consumed: counter}, nil
}

func (p *Processor) Process(ctx context.Context, msg kafka.Message) error {
	ctx = otel.GetTextMapPropagator().Extract(ctx, propagation.MapCarrier(msg.Headers))
	ctx, span := otel.Tracer("trip-service").Start(ctx, "consume", trace.WithSpanKind(trace.SpanKindConsumer), trace.WithAttributes(attribute.String("messaging.destination.name", msg.Topic)))
	defer span.End()
	result, err := p.handler.Handle(ctx, msg.Key, msg.Value)
	if err != nil {
		span.RecordError(err)
		span.SetStatus(codes.Error, "command rejected")
		headers := make(map[string]string, len(msg.Headers)+6)
		for k, v := range msg.Headers {
			headers[k] = v
		}
		headers["dlq.reason"] = "processing_failed"
		headers["dlq.error"] = err.Error()
		headers["dlq.original_topic"] = msg.Topic
		headers["dlq.original_partition"] = strconv.FormatInt(int64(msg.Partition), 10)
		headers["dlq.original_offset"] = strconv.FormatInt(msg.Offset, 10)
		headers["dlq.occurred_at"] = time.Now().UTC().Format(time.RFC3339Nano)
		p.logger.ErrorContext(ctx, "command sent to DLQ", "reason", err, "topic", msg.Topic, "partition", msg.Partition, "offset", msg.Offset)
		if err := p.publisher.Publish(ctx, kafka.Message{Topic: p.dlq, Key: msg.Key, Value: msg.Value, Headers: headers}); err != nil {
			return err
		}
		result = "dlq"
	}
	p.consumed.Add(ctx, 1, metric.WithAttributes(attribute.String("result", result)))
	return nil
}
