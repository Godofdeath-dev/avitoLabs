package tripevents

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/kafka"
)

//go:generate go tool mockgen -source publisher.go -destination mocks_test.go -package tripevents_test
type broker interface {
	Publish(context.Context, kafka.Message) error
}
type Publisher struct {
	broker    broker
	topic     string
	logger    *slog.Logger
	published metric.Int64Counter
}
type CompletedEvent struct {
	EventID    string    `json:"event_id"`
	EventType  string    `json:"event_type"`
	TripID     uuid.UUID `json:"trip_id"`
	UserID     uuid.UUID `json:"user_id"`
	DriverID   uuid.UUID `json:"driver_id"`
	Price      int64     `json:"price"`
	StartedAt  time.Time `json:"started_at"`
	FinishedAt time.Time `json:"finished_at"`
	OccurredAt time.Time `json:"occurred_at"`
}

func New(b broker, topic string, logger *slog.Logger) (*Publisher, error) {
	counter, err := otel.Meter("trip-service").Int64Counter("tripgo.events.published")
	if err != nil {
		return nil, err
	}
	return &Publisher{broker: b, topic: topic, logger: logger, published: counter}, nil
}

func (p *Publisher) Completed(ctx context.Context, t *trip.Trip) {
	event := CompletedEvent{EventID: uuid.NewString(), EventType: "trip.completed", TripID: t.ID, UserID: t.UserID, DriverID: t.DriverID, Price: t.Price, StartedAt: t.StartedAt.UTC(), FinishedAt: t.FinishedAt.UTC(), OccurredAt: time.Now().UTC()}
	body, err := json.Marshal(event)
	if err == nil {
		err = p.broker.Publish(ctx, kafka.Message{Topic: p.topic, Key: []byte(t.ID.String()), Value: body, Headers: map[string]string{"event_id": event.EventID, "event_type": event.EventType, "content-type": "application/json"}})
	}
	result := "ok"
	if err != nil {
		result = "error"
		p.logger.ErrorContext(ctx, "publish trip completed failed", "trip_id", t.ID, "error", err)
	}
	p.published.Add(ctx, 1, metric.WithAttributes(attribute.String("event_type", event.EventType), attribute.String("result", result)))
}
