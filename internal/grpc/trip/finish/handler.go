package finish

import (
	"context"

	"github.com/google/uuid"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/transport"
)

//go:generate go tool mockgen -source handler.go -destination mocks_test.go -package finish_test
type usecase interface {
	Execute(context.Context, uuid.UUID) (*trip.Trip, error)
}
type Handler struct{ uc usecase }

func New(uc usecase) *Handler { return &Handler{uc: uc} }
func (h *Handler) Handle(ctx context.Context, r *pb.FinishTripRequest) (*pb.Trip, error) {
	id, err := transport.ID(r.GetTripId())
	if err != nil {
		return nil, err
	}
	item, err := h.uc.Execute(ctx, id)
	return transport.Trip(item), transport.Error(ctx, err)
}
