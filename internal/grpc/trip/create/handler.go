package create

import (
	"context"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/transport"
	"github.com/Godofdeath-dev/avitoLabs/internal/model"
)

//go:generate go tool mockgen -source handler.go -destination mocks_test.go -package create_test
type usecase interface {
	Execute(context.Context, model.CreateTripInput) (*trip.Trip, error)
}
type Handler struct{ uc usecase }

func New(uc usecase) *Handler { return &Handler{uc: uc} }
func (h *Handler) Handle(ctx context.Context, r *pb.CreateTripRequest) (*pb.Trip, error) {
	user, err := transport.ID(r.GetUserId())
	if err != nil {
		return nil, err
	}
	driver, err := transport.ID(r.GetDriverId())
	if err != nil {
		return nil, err
	}
	start, err := transport.Coordinates(r.GetStartPoint())
	if err != nil {
		return nil, err
	}
	end, err := transport.Coordinates(r.GetEndPoint())
	if err != nil {
		return nil, err
	}
	item, err := h.uc.Execute(ctx, model.CreateTripInput{UserID: user, DriverID: driver, Price: r.GetPrice(), StartPoint: start, EndPoint: end})
	return transport.Trip(item), transport.Error(ctx, err)
}
