package listpositions

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/transport"
)

//go:generate go tool mockgen -source handler.go -destination mocks_test.go -package listpositions_test
type usecase interface {
	Execute(context.Context, uuid.UUID) ([]trip.Position, error)
}
type Handler struct{ uc usecase }

func New(uc usecase) *Handler { return &Handler{uc: uc} }
func (h *Handler) Handle(ctx context.Context, r *pb.ListPositionsRequest) (*pb.ListPositionsResponse, error) {
	id, err := transport.ID(r.GetTripId())
	if err != nil {
		return nil, err
	}
	if r.GetFrom() != nil || r.GetTo() != nil || r.GetLimit() != 0 {
		return nil, status.Error(codes.InvalidArgument, "route filters are not supported")
	}
	items, err := h.uc.Execute(ctx, id)
	if err != nil {
		return nil, transport.Error(ctx, err)
	}
	out := &pb.ListPositionsResponse{Positions: make([]*pb.Position, 0, len(items))}
	for i := range items {
		out.Positions = append(out.Positions, transport.Position(&items[i]))
	}
	return out, nil
}
