package kafka

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/metric"
)

type (
	Handler  func(context.Context, Message) error
	Consumer struct {
		client        *kgo.Client
		handler       Handler
		logger        *slog.Logger
		workers       int
		timeout       time.Duration
		cancel, force context.CancelFunc
		done          chan struct{}
		mu            sync.Mutex
		lag           map[int32]int64
		unregister    metric.Registration
	}
)

func NewConsumer(brokers []string, topic, group string, workers int, timeout time.Duration, handler Handler, logger *slog.Logger) (*Consumer, error) {
	if workers < 1 {
		return nil, fmt.Errorf("consumer workers must be positive")
	}
	c := &Consumer{handler: handler, logger: logger, workers: workers, timeout: timeout, done: make(chan struct{}), lag: make(map[int32]int64)}
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers...), kgo.ConsumerGroup(group), kgo.ConsumeTopics(topic), kgo.DisableAutoCommit(), kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.BlockRebalanceOnPoll(), kgo.OnPartitionsRevoked(func(_ context.Context, _ *kgo.Client, partitions map[string][]int32) {
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, ids := range partitions {
			for _, id := range ids {
				delete(c.lag, id)
			}
		}
	}))
	if err != nil {
		return nil, err
	}
	c.client = client
	gauge, err := otel.Meter("trip-service").Int64ObservableGauge("tripgo.consumer.lag")
	if err != nil {
		client.Close()
		return nil, err
	}
	c.unregister, err = otel.Meter("trip-service").RegisterCallback(func(_ context.Context, o metric.Observer) error {
		c.mu.Lock()
		defer c.mu.Unlock()
		var total int64
		for _, lag := range c.lag {
			total += lag
		}
		o.ObserveInt64(gauge, total)
		return nil
	}, gauge)
	if err != nil {
		client.Close()
		return nil, err
	}
	return c, nil
}

type partitionBatch struct {
	partition kgo.FetchTopicPartition
	wait      *sync.WaitGroup
}

func (c *Consumer) Start(ctx context.Context) {
	pollCtx, cancel := context.WithCancel(ctx)
	workCtx, force := context.WithCancel(ctx)
	c.cancel = cancel
	c.force = force
	go c.run(pollCtx, workCtx)
}

func (c *Consumer) run(pollCtx, workCtx context.Context) {
	defer close(c.done)
	c.logger.Info("trip commands consumer started")
	defer c.logger.Info("trip commands consumer stopped")
	jobs := make(chan partitionBatch)
	var workers sync.WaitGroup
	workers.Add(c.workers)
	for range c.workers {
		go func() {
			defer workers.Done()
			for batch := range jobs {
				c.process(workCtx, batch.partition)
				batch.wait.Done()
			}
		}()
	}
	defer func() {
		close(jobs)
		workers.Wait()
		c.client.AllowRebalance()
		c.client.Close()
		_ = c.unregister.Unregister()
	}()
	for pollCtx.Err() == nil {
		// Один poll ограничивает объём очередной порции, воркеры разбирают разные партиции.
		fetches := c.client.PollRecords(pollCtx, 100)
		for _, err := range fetches.Errors() {
			if pollCtx.Err() == nil {
				c.logger.Warn("fetch commands failed", "error", err.Err)
			}
		}
		var batch sync.WaitGroup
		fetches.EachPartition(func(p kgo.FetchTopicPartition) {
			if len(p.Records) == 0 {
				return
			}
			c.mu.Lock()
			c.lag[p.Partition] = max(0, p.HighWatermark-p.Records[0].Offset)
			c.mu.Unlock()
			batch.Add(1)
			jobs <- partitionBatch{partition: p, wait: &batch}
		})
		batch.Wait()
		c.client.AllowRebalance()
	}
}

func (c *Consumer) process(ctx context.Context, p kgo.FetchTopicPartition) {
	for _, record := range p.Records {
		if ctx.Err() != nil {
			return
		}
		message := Message{Topic: record.Topic, Key: record.Key, Value: record.Value, Partition: record.Partition, Offset: record.Offset, Headers: make(map[string]string, len(record.Headers))}
		for _, h := range record.Headers {
			message.Headers[h.Key] = string(h.Value)
		}
		callCtx, cancel := context.WithTimeout(ctx, c.timeout)
		err := c.handler(callCtx, message)
		if err == nil {
			// Подтверждаем только обработанное сообщение или успешно записанную DLQ.
			err = c.client.CommitRecords(callCtx, record)
		}
		cancel()
		if err != nil {
			c.logger.ErrorContext(ctx, "command processing or offset commit failed", "error", err)
			c.client.SetOffsets(map[string]map[int32]kgo.EpochOffset{record.Topic: {record.Partition: {Epoch: record.LeaderEpoch, Offset: record.Offset}}})
			return
		}
		c.mu.Lock()
		c.lag[p.Partition] = max(0, p.HighWatermark-record.Offset-1)
		c.mu.Unlock()
	}
}

func (c *Consumer) Stop(ctx context.Context) error {
	c.cancel()
	select {
	case <-c.done:
		c.force()
		return nil
	case <-ctx.Done():
		c.force()
		return ctx.Err()
	}
}
