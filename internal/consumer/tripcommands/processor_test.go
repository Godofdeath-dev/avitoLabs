package tripcommands_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Godofdeath-dev/avitoLabs/internal/consumer/tripcommands"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/kafka"
)

func TestDLQAndNextMessage(t *testing.T) {
	ctrl := gomock.NewController(t)
	handler := NewMockcommandHandler(ctrl)
	publisher := NewMockpublisher(ctrl)
	bad := kafka.Message{Topic: "trip.commands.v1", Partition: 2, Offset: 5, Key: []byte("driver"), Value: []byte("broken"), Headers: map[string]string{"original": "kept"}}
	gomock.InOrder(handler.EXPECT().Handle(gomock.Any(), bad.Key, bad.Value).Return("", errors.New("bad JSON")), publisher.EXPECT().Publish(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, msg kafka.Message) error {
		require.Equal(t, "trip.commands.v1.dlq", msg.Topic)
		require.Equal(t, bad.Key, msg.Key)
		require.Equal(t, bad.Value, msg.Value)
		require.Equal(t, "kept", msg.Headers["original"])
		require.Equal(t, bad.Topic, msg.Headers["dlq.original_topic"])
		require.Equal(t, "2", msg.Headers["dlq.original_partition"])
		require.Equal(t, "5", msg.Headers["dlq.original_offset"])
		require.Equal(t, "bad JSON", msg.Headers["dlq.error"])
		require.Equal(t, "processing_failed", msg.Headers["dlq.reason"])
		_, err := time.Parse(time.RFC3339Nano, msg.Headers["dlq.occurred_at"])
		require.NoError(t, err)
		return nil
	}), handler.EXPECT().Handle(gomock.Any(), bad.Key, []byte("valid")).Return("ok", nil))
	processor, err := tripcommands.NewProcessor(handler, publisher, "trip.commands.v1.dlq", slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	require.NoError(t, processor.Process(context.Background(), bad))
	bad.Value = []byte("valid")
	require.NoError(t, processor.Process(context.Background(), bad))
}

func TestDLQFailureDoesNotAcknowledge(t *testing.T) {
	ctrl := gomock.NewController(t)
	handler := NewMockcommandHandler(ctrl)
	publisher := NewMockpublisher(ctrl)
	handler.EXPECT().Handle(gomock.Any(), gomock.Any(), gomock.Any()).Return("", errors.New("bad command"))
	offline := errors.New("broker offline")
	publisher.EXPECT().Publish(gomock.Any(), gomock.Any()).Return(offline)
	processor, err := tripcommands.NewProcessor(handler, publisher, "dlq", slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	require.ErrorIs(t, processor.Process(context.Background(), kafka.Message{}), offline)
}
