package tripevents_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	"github.com/Godofdeath-dev/avitoLabs/internal/gateway/tripevents"
	"github.com/Godofdeath-dev/avitoLabs/internal/infra/kafka"
)

func TestCompletedEvent(t *testing.T) {
	for _, publishErr := range []error{nil, errors.New("offline")} {
		t.Run(publishErrName(publishErr), func(t *testing.T) {
			broker := NewMockbroker(gomock.NewController(t))
			now := time.Now().UTC()
			item := &trip.Trip{ID: uuid.New(), UserID: uuid.New(), DriverID: uuid.New(), StartedAt: now, FinishedAt: &now, Price: 100}
			broker.EXPECT().Publish(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, msg kafka.Message) error {
				require.Equal(t, "trip.events.v1", msg.Topic)
				require.Equal(t, item.ID.String(), string(msg.Key))
				var event tripevents.CompletedEvent
				require.NoError(t, json.Unmarshal(msg.Value, &event))
				require.Equal(t, item.ID, event.TripID)
				require.Equal(t, item.UserID, event.UserID)
				require.Equal(t, item.DriverID, event.DriverID)
				require.Equal(t, item.Price, event.Price)
				require.Equal(t, "trip.completed", event.EventType)
				require.Equal(t, event.EventID, msg.Headers["event_id"])
				require.Equal(t, event.EventType, msg.Headers["event_type"])
				require.Equal(t, "application/json", msg.Headers["content-type"])
				_, err := uuid.Parse(event.EventID)
				require.NoError(t, err)
				return publishErr
			})
			publisher, err := tripevents.New(broker, "trip.events.v1", slog.New(slog.NewTextHandler(io.Discard, nil)))
			require.NoError(t, err)
			publisher.Completed(context.Background(), item)
		})
	}
}

func publishErrName(err error) string {
	if err != nil {
		return "error"
	}
	return "ok"
}
