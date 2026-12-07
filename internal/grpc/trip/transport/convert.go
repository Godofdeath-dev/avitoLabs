package transport

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
)

func Error(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var validation *trip.ValidationError
	switch {
	case errors.As(err, &validation):
		return status.Error(codes.InvalidArgument, validation.Error())
	case errors.Is(err, trip.ErrTripNotFound):
		return status.Error(codes.NotFound, "trip not found")
	case errors.Is(err, trip.ErrTripCompleted), errors.Is(err, trip.ErrPositionTripCompleted):
		return status.Error(codes.FailedPrecondition, "trip completed")
	case errors.Is(err, trip.ErrDriverBusy):
		return status.Error(codes.AlreadyExists, "driver busy")
	default:
		slog.ErrorContext(ctx, "gRPC operation failed", "error", err)
		return status.Error(codes.Internal, "internal error")
	}
}

func ID(s string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, status.Error(codes.InvalidArgument, "invalid UUID")
	}
	return id, nil
}

func Coordinates(c *pb.Coordinates) (trip.Coordinates, error) {
	if c == nil {
		return trip.Coordinates{}, status.Error(codes.InvalidArgument, "coordinates required")
	}
	return trip.Coordinates{Latitude: c.Latitude, Longitude: c.Longitude}, nil
}

func Timestamp(t time.Time) *timestamppb.Timestamp {
	if t.IsZero() {
		return nil
	}
	return timestamppb.New(t)
}

func Trip(t *trip.Trip) *pb.Trip {
	if t == nil {
		return nil
	}
	result := &pb.Trip{Id: t.ID.String(), UserId: t.UserID.String(), DriverId: t.DriverID.String(), Price: t.Price, StartPoint: &pb.Coordinates{Latitude: t.StartPoint.Latitude, Longitude: t.StartPoint.Longitude}, EndPoint: &pb.Coordinates{Latitude: t.EndPoint.Latitude, Longitude: t.EndPoint.Longitude}, StartedAt: Timestamp(t.StartedAt)}
	switch t.Status {
	case trip.StatusActive:
		result.Status = pb.TripStatus_TRIP_STATUS_ACTIVE
	case trip.StatusCompleted:
		result.Status = pb.TripStatus_TRIP_STATUS_COMPLETED
	}
	if t.FinishedAt != nil {
		result.FinishedAt = Timestamp(*t.FinishedAt)
	}
	if t.LastPositionAt != nil {
		result.LastPositionAt = Timestamp(*t.LastPositionAt)
	}
	return result
}

func Position(p *trip.Position) *pb.Position {
	if p == nil {
		return nil
	}
	return &pb.Position{Id: p.ID, TripId: p.TripID.String(), Coordinates: &pb.Coordinates{Latitude: p.Coordinates.Latitude, Longitude: p.Coordinates.Longitude}, RecordedAt: Timestamp(p.RecordedAt)}
}
