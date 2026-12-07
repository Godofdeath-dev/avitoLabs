package tripcommands

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	"github.com/Godofdeath-dev/avitoLabs/internal/model"
)

//go:generate go tool mockgen -source handler.go -destination mocks_test.go -package tripcommands_test
type creator interface {
	ExecuteCommand(context.Context, uuid.UUID, model.CreateTripInput) (bool, error)
}
type Handler struct{ creator creator }

func New(uc creator) *Handler { return &Handler{creator: uc} }

type point struct {
	Latitude  *float64 `json:"latitude"`
	Longitude *float64 `json:"longitude"`
}
type command struct {
	CommandID  string    `json:"command_id"`
	UserID     string    `json:"user_id"`
	DriverID   string    `json:"driver_id"`
	StartPoint *point    `json:"start_point"`
	EndPoint   *point    `json:"end_point"`
	Price      *int64    `json:"price"`
	IssuedAt   time.Time `json:"issued_at"`
}

func (h *Handler) Handle(ctx context.Context, key, value []byte) (string, error) {
	var c command
	if err := json.Unmarshal(value, &c); err != nil {
		return "", fmt.Errorf("decode command: %w", err)
	}
	commandID, err := uuid.Parse(c.CommandID)
	if err != nil || commandID == uuid.Nil {
		return "", fmt.Errorf("invalid command_id")
	}
	userID, err := uuid.Parse(c.UserID)
	if err != nil || userID == uuid.Nil {
		return "", fmt.Errorf("invalid user_id")
	}
	driverID, err := uuid.Parse(c.DriverID)
	if err != nil || driverID == uuid.Nil || string(key) != driverID.String() {
		return "", fmt.Errorf("invalid driver_id or message key")
	}
	if c.Price == nil || c.IssuedAt.IsZero() || c.StartPoint == nil || c.EndPoint == nil || c.StartPoint.Latitude == nil || c.StartPoint.Longitude == nil || c.EndPoint.Latitude == nil || c.EndPoint.Longitude == nil {
		return "", fmt.Errorf("required command fields missing")
	}
	input := model.CreateTripInput{UserID: userID, DriverID: driverID, Price: *c.Price, StartPoint: trip.Coordinates{Latitude: *c.StartPoint.Latitude, Longitude: *c.StartPoint.Longitude}, EndPoint: trip.Coordinates{Latitude: *c.EndPoint.Latitude, Longitude: *c.EndPoint.Longitude}}
	duplicate, err := h.creator.ExecuteCommand(ctx, commandID, input)
	if err != nil {
		return "", err
	}
	if duplicate {
		return "duplicate", nil
	}
	return "ok", nil
}
