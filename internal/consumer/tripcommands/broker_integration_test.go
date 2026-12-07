//go:build integration

package tripcommands_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kadm"
	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/Godofdeath-dev/avitoLabs/internal/consumer/tripcommands"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/kafka"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/postgres/transaction"
	repo "github.com/Godofdeath-dev/avitoLabs/internal/repository/trip"
	"github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/create"
)

func TestBrokerCommandCreatesTrip(t *testing.T) {
	dsn, brokers := os.Getenv("DATABASE_URL"), os.Getenv("BROKER_BROKERS")
	if dsn == "" || brokers == "" {
		t.Skip("DATABASE_URL and BROKER_BROKERS required")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	require.NoError(t, err)
	defer pool.Close()
	client, err := kgo.NewClient(kgo.SeedBrokers(strings.Split(brokers, ",")...))
	require.NoError(t, err)
	defer client.Close()
	admin := kadm.NewClient(client)
	topic := "lab4-test-" + uuid.NewString()
	dlq := topic + "-dlq"
	responses, err := admin.CreateTopics(ctx, 1, 1, nil, topic, dlq)
	require.NoError(t, err)
	for _, response := range responses {
		require.NoError(t, response.Err)
	}
	defer func() { _, _ = admin.DeleteTopics(context.WithoutCancel(ctx), topic, dlq) }()
	r := repo.New(pool, 3*time.Second)
	uc := create.New(r, transaction.NewManager(pool, 3*time.Second), nil, nil).WithCommands(r)
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	producer, err := kafka.NewProducer(strings.Split(brokers, ","), 5*time.Second)
	require.NoError(t, err)
	defer producer.Close()
	processor, err := tripcommands.NewProcessor(tripcommands.New(uc), producer, dlq, logger)
	require.NoError(t, err)
	processed := make(chan struct{}, 4)
	consumer, err := kafka.NewConsumer(strings.Split(brokers, ","), topic, topic, 2, 10*time.Second, func(ctx context.Context, msg kafka.Message) error {
		err := processor.Process(ctx, msg)
		if err == nil {
			processed <- struct{}{}
		}
		return err
	}, logger)
	require.NoError(t, err)
	consumer.Start(context.Background())
	defer func() {
		stop, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		require.NoError(t, consumer.Stop(stop))
	}()
	command := validCommand()
	command2 := validCommand()
	command["user_id"] = command2["user_id"]
	userID := command["user_id"].(string)
	defer func() { _, _ = pool.Exec(context.WithoutCancel(ctx), "DELETE FROM trips WHERE user_id=$1", userID) }()
	body, err := json.Marshal(command)
	require.NoError(t, err)
	body2, err := json.Marshal(command2)
	require.NoError(t, err)
	key := []byte(command["driver_id"].(string))
	messages := []kafka.Message{{Topic: topic, Key: key, Value: body}, {Topic: topic, Key: key, Value: body}, {Topic: topic, Key: key, Value: []byte("broken")}, {Topic: topic, Key: []byte(command2["driver_id"].(string)), Value: body2}}
	for _, msg := range messages {
		require.NoError(t, producer.Publish(ctx, msg))
	}
	for range messages {
		select {
		case <-processed:
		case <-ctx.Done():
			t.Fatal("commands not processed")
		}
	}
	var count int
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM trips WHERE user_id=$1", userID).Scan(&count))
	require.Equal(t, 2, count)
	require.NoError(t, pool.QueryRow(ctx, "SELECT count(*) FROM processed_commands WHERE command_id=$1", command["command_id"]).Scan(&count))
	require.Equal(t, 1, count)
	reader, err := kgo.NewClient(kgo.SeedBrokers(strings.Split(brokers, ",")...), kgo.ConsumePartitions(map[string]map[int32]kgo.Offset{dlq: {0: kgo.NewOffset().AtStart()}}))
	require.NoError(t, err)
	defer reader.Close()
	records := reader.PollRecords(ctx, 1).Records()
	require.Len(t, records, 1)
	require.Equal(t, []byte("broken"), records[0].Value)
}
