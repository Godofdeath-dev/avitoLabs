//go:build integration

package kafka_test

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"github.com/Godofdeath-dev/avitoLabs/internal/infra/kafka"
)

func TestConsumerCancellation(t *testing.T) {
	brokers := os.Getenv("BROKER_BROKERS")
	if brokers == "" {
		t.Skip("BROKER_BROKERS required")
	}
	consumer, err := kafka.NewConsumer(strings.Split(brokers, ","), "trip.commands.v1", "lab4-cancel-"+uuid.NewString(), 2, time.Second, func(context.Context, kafka.Message) error { return nil }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	consumer.Start(ctx)
	cancel()
	stop, finish := context.WithTimeout(context.Background(), 3*time.Second)
	defer finish()
	require.NoError(t, consumer.Stop(stop))
}
