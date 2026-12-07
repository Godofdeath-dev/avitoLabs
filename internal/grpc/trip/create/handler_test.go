package create_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/create"
)

func TestHandler(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		code codes.Code
	}{{"ok", nil, codes.OK}, {"invalid", &trip.ValidationError{Field: "price", Reason: "negative"}, codes.InvalidArgument}, {"missing", trip.ErrTripNotFound, codes.NotFound}, {"completed", trip.ErrTripCompleted, codes.FailedPrecondition}, {"position completed", trip.ErrPositionTripCompleted, codes.FailedPrecondition}, {"busy", trip.ErrDriverBusy, codes.AlreadyExists}, {"internal", errors.New("private SQL"), codes.Internal}} {
		t.Run(tc.name, func(t *testing.T) {
			uc := NewMockusecase(gomock.NewController(t))
			uc.EXPECT().Execute(gomock.Any(), gomock.Any()).Return(&trip.Trip{}, tc.err)
			id := uuid.NewString()
			_, err := create.New(uc).Handle(context.Background(), &pb.CreateTripRequest{UserId: id, DriverId: id, StartPoint: &pb.Coordinates{}, EndPoint: &pb.Coordinates{}})
			require.Equal(t, tc.code, status.Code(err))
			if tc.code == codes.Internal {
				require.NotContains(t, err.Error(), "private SQL")
			}
		})
	}
}
