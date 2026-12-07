package transport_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/transport"
)

func TestAbsentValues(t *testing.T) {
	require.Nil(t, transport.Trip(nil))
	require.Nil(t, transport.Position(nil))
	require.Nil(t, transport.Timestamp(time.Time{}))
	_, err := transport.Coordinates(nil)
	require.Error(t, err)
	_, err = transport.ID("bad")
	require.Error(t, err)
	zero := time.Time{}
	out := transport.Trip(&trip.Trip{FinishedAt: &zero, LastPositionAt: &zero})
	require.Nil(t, out.StartedAt)
	require.Nil(t, out.FinishedAt)
	require.Nil(t, out.LastPositionAt)
}
