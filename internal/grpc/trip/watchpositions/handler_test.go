package watchpositions_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/goleak"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/watchpositions"
	"github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/positions/watch"
)

func TestMain(m *testing.M) { goleak.VerifyTestMain(m) }
func receiveResult(t *testing.T, done <-chan error) error {
	t.Helper()
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		t.Fatal("stream did not stop")
		return nil
	}
}

const (
	cancelMode = "cancel"
	slowMode   = "slow"
)

func TestWatchLifecycle(t *testing.T) {
	for _, mode := range []string{"finish", cancelMode, "shutdown", slowMode} {
		t.Run(mode, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			get := NewMockgetter(ctrl)
			stream := NewMockstream(ctrl)
			hub := watch.New(1)
			defer hub.Close()
			id := uuid.New()
			ready := make(chan struct{})
			get.EXPECT().Execute(gomock.Any(), id).DoAndReturn(func(context.Context, uuid.UUID) (*trip.Trip, error) {
				close(ready)
				return &trip.Trip{ID: id, Status: trip.StatusActive}, nil
			})
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			stream.EXPECT().Context().Return(ctx).AnyTimes()
			stream.EXPECT().SendHeader(gomock.Any()).Return(nil)
			sent := make(chan struct{})
			release := make(chan struct{})
			senderDone := make(chan struct{})
			stream.EXPECT().Send(gomock.Any()).DoAndReturn(func(point *pb.Position) error {
				defer close(senderDone)
				require.Equal(t, id.String(), point.TripId)
				close(sent)
				if mode == slowMode {
					<-release
				}
				return nil
			}).Times(1)
			done := make(chan error, 1)
			go func() {
				done <- watchpositions.New(get, hub).Handle(&pb.WatchTripPositionsRequest{TripId: id.String()}, stream)
			}()
			<-ready
			hub.Publish(&trip.Position{TripID: id, ID: 1})
			<-sent
			switch mode {
			case "finish":
				hub.Finish(id)
			case cancelMode:
				cancel()
			case "shutdown":
				hub.Close()
			case slowMode:
				hub.Publish(&trip.Position{TripID: id, ID: 2})
				hub.Publish(&trip.Position{TripID: id, ID: 3})
			}
			err := receiveResult(t, done)
			switch mode {
			case slowMode:
				require.Equal(t, codes.ResourceExhausted, status.Code(err))
				close(release)
			case cancelMode:
				require.Equal(t, codes.Canceled, status.Code(err))
			default:
				require.NoError(t, err)
			}
			<-senderDone
		})
	}
}
