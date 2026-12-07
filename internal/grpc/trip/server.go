package trip

import (
	"context"

	"google.golang.org/grpc"

	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/addposition"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/create"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/finish"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/get"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/listpositions"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/watchpositions"
)

type Server struct {
	pb.UnimplementedTripServiceServer
	WatchHandler         *watchpositions.Handler
	CreateTripHandler    *create.Handler
	GetTripHandler       *get.Handler
	FinishTripHandler    *finish.Handler
	AddPositionHandler   *addposition.Handler
	ListPositionsHandler *listpositions.Handler
}

func (s *Server) CreateTrip(ctx context.Context, r *pb.CreateTripRequest) (*pb.Trip, error) {
	return s.CreateTripHandler.Handle(ctx, r)
}

func (s *Server) GetTrip(ctx context.Context, r *pb.GetTripRequest) (*pb.Trip, error) {
	return s.GetTripHandler.Handle(ctx, r)
}

func (s *Server) FinishTrip(ctx context.Context, r *pb.FinishTripRequest) (*pb.Trip, error) {
	return s.FinishTripHandler.Handle(ctx, r)
}

func (s *Server) AddPosition(ctx context.Context, r *pb.AddPositionRequest) (*pb.Position, error) {
	return s.AddPositionHandler.Handle(ctx, r)
}

func (s *Server) ListPositions(ctx context.Context, r *pb.ListPositionsRequest) (*pb.ListPositionsResponse, error) {
	return s.ListPositionsHandler.Handle(ctx, r)
}

func (s *Server) WatchTripPositions(r *pb.WatchTripPositionsRequest, stream grpc.ServerStreamingServer[pb.Position]) error {
	return s.WatchHandler.Handle(r, stream)
}
