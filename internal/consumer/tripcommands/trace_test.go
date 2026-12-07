package tripcommands_test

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
	"go.uber.org/mock/gomock"

	"github.com/Godofdeath-dev/avitoLabs/internal/consumer/tripcommands"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/kafka"
)

func TestConsumeContinuesPublishTrace(t *testing.T) {
	recorder := tracetest.NewSpanRecorder()
	provider := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(recorder))
	oldProvider := otel.GetTracerProvider()
	oldPropagator := otel.GetTextMapPropagator()
	otel.SetTracerProvider(provider)
	otel.SetTextMapPropagator(propagation.TraceContext{})
	defer func() {
		otel.SetTracerProvider(oldProvider)
		otel.SetTextMapPropagator(oldPropagator)
		_ = provider.Shutdown(context.Background())
	}()
	ctx, publish := provider.Tracer("test").Start(context.Background(), "publish")
	headers := propagation.MapCarrier{}
	otel.GetTextMapPropagator().Inject(ctx, headers)
	publish.End()
	ctrl := gomock.NewController(t)
	handler := NewMockcommandHandler(ctrl)
	publisher := NewMockpublisher(ctrl)
	handler.EXPECT().Handle(gomock.Any(), gomock.Any(), gomock.Any()).DoAndReturn(func(ctx context.Context, _, _ []byte) (string, error) {
		_, span := provider.Tracer("test").Start(ctx, "create trip")
		span.End()
		return "ok", nil
	})
	processor, err := tripcommands.NewProcessor(handler, publisher, "dlq", slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	require.NoError(t, processor.Process(context.Background(), kafka.Message{Headers: headers}))
	spans := recorder.Ended()
	require.Len(t, spans, 3)
	for _, span := range spans {
		require.Equal(t, publish.SpanContext().TraceID(), span.SpanContext().TraceID())
		if span.Name() == "consume" {
			require.Equal(t, publish.SpanContext().SpanID(), span.Parent().SpanID())
		}
	}
}
