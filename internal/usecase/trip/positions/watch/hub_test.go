package watch_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	"github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/positions/watch"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }
func TestBroadcastAndFinish(t *testing.T) {
	hub := watch.New(2)
	defer hub.Close()
	id := uuid.New()
	a, err := hub.Subscribe(id)
	require.NoError(t, err)
	b, err := hub.Subscribe(id)
	require.NoError(t, err)
	point := &trip.Position{TripID: id, ID: 1}
	hub.Publish(point)
	require.Equal(t, *point, <-a.Points())
	require.Equal(t, *point, <-b.Points())
	hub.Finish(id)
	<-a.Done()
	<-b.Done()
	require.NoError(t, a.Err())
	a.Close()
	b.Close()
}

func TestSlowSubscriberDoesNotBlockOthers(t *testing.T) {
	hub := watch.New(1)
	defer hub.Close()
	id := uuid.New()
	slow, err := hub.Subscribe(id)
	require.NoError(t, err)
	fast, err := hub.Subscribe(id)
	require.NoError(t, err)
	hub.Publish(&trip.Position{TripID: id, ID: 1})
	<-fast.Points()
	hub.Publish(&trip.Position{TripID: id, ID: 2})
	<-slow.Done()
	require.Error(t, slow.Err())
	require.Equal(t, int64(2), (<-fast.Points()).ID)
	fast.Close()
	<-fast.Done()
}
