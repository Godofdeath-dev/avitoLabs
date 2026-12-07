package addposition

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/transport"
	"github.com/Godofdeath-dev/avitoLabs/internal/model"
)

//go:generate go tool mockgen -source handler.go -destination mocks_test.go -package addposition_test
type usecase interface {
	Execute(context.Context, model.SavePositionInput) (*trip.Position, error)
}
type Handler struct{ uc usecase }

func New(uc usecase) *Handler { return &Handler{uc: uc} }
func (h *Handler) Handle(ctx context.Context, r *pb.AddPositionRequest) (*pb.Position, error) {
	id, err := transport.ID(r.GetTripId())
	if err != nil {
		return nil, err
	}
	coords, err := transport.Coordinates(r.GetCoordinates())
	if err != nil {
		return nil, err
	}
	if r.GetRecordedAt() == nil || r.GetRecordedAt().CheckValid() != nil {
		return nil, status.Error(codes.InvalidArgument, "invalid recorded_at")
	}
	item, err := h.uc.Execute(ctx, model.SavePositionInput{TripID: id, Coordinates: coords, RecordedAt: r.GetRecordedAt().AsTime()})
	return transport.Position(item), transport.Error(ctx, err)
}
