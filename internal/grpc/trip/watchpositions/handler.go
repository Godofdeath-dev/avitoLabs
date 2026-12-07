package watchpositions

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	pb "github.com/Godofdeath-dev/avitoLabs/internal/generated/trip/v1"
	"github.com/Godofdeath-dev/avitoLabs/internal/grpc/trip/transport"
	"github.com/Godofdeath-dev/avitoLabs/internal/usecase/trip/positions/watch"
)

//go:generate go tool mockgen -source handler.go -destination mocks_test.go -package watchpositions_test
type getter interface {
	Execute(context.Context, uuid.UUID) (*trip.Trip, error)
}
type stream interface {
	Context() context.Context
	Send(*pb.Position) error
	SendHeader(metadata.MD) error
}
type Handler struct {
	get getter
	hub *watch.Hub
}

func New(get getter, hub *watch.Hub) *Handler { return &Handler{get: get, hub: hub} }
func (h *Handler) Handle(r *pb.WatchTripPositionsRequest, s stream) error {
	id, err := transport.ID(r.GetTripId())
	if err != nil {
		return err
	}
	subscription, err := h.hub.Subscribe(id)
	if err != nil {
		return status.Error(codes.Unavailable, "service stopped")
	}
	defer subscription.Close()
	item, err := h.get.Execute(s.Context(), id)
	if err != nil {
		return transport.Error(s.Context(), err)
	}
	if item.Status == trip.StatusCompleted {
		return nil
	}
	if err := s.SendHeader(metadata.Pairs("subscription", "ready")); err != nil {
		return err
	}
	sendCtx, cancel := context.WithCancel(s.Context())
	defer cancel()
	sent := make(chan error, 1)
	go func() {
		for {
			select {
			case <-sendCtx.Done():
				return
			case point := <-subscription.Points():
				if sendCtx.Err() != nil {
					return
				}
				select {
				case <-subscription.Done():
					return
				default:
				}
				if err := s.Send(transport.Position(&point)); err != nil {
					sent <- err
					return
				}
			}
		}
	}()
	for {
		select {
		case <-subscription.Done():
			if err := subscription.Err(); err != nil {
				return status.Error(codes.ResourceExhausted, err.Error())
			}
			return nil
		default:
		}
		select {
		case <-s.Context().Done():
			return status.FromContextError(s.Context().Err()).Err()
		case <-subscription.Done():
			if err := subscription.Err(); err != nil {
				return status.Error(codes.ResourceExhausted, err.Error())
			}
			return nil
		case err := <-sent:
			return err
		}
	}
}
