package create

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/Godofdeath-dev/avitoLabs/internal/domain/trip"
	"github.com/Godofdeath-dev/avitoLabs/internal/model"
)

type Usecase struct {
	commands  commandRepository
	repo      tripRepository
	txManager txManager
	metrics   metrics
	logger    *slog.Logger
}

func New(repo tripRepository, tx txManager, m metrics, l *slog.Logger) *Usecase {
	return &Usecase{
		repo:      repo,
		txManager: tx,
		metrics:   m,
		logger:    l,
	}
}

func (u *Usecase) Execute(ctx context.Context, in model.CreateTripInput) (*trip.Trip, error) {
	item, _, err := u.execute(ctx, in, nil)
	return item, err
}

func (u *Usecase) execute(ctx context.Context, in model.CreateTripInput, commandID *uuid.UUID) (*trip.Trip, bool, error) {
	duplicate := false
	now := time.Now().UTC()
	newTrip, err := trip.NewTrip(in.UserID, in.DriverID, in.Price, in.StartPoint, in.EndPoint, now)
	if err != nil {
		return nil, false, err
	}

	err = u.txManager.Do(ctx, func(txCtx context.Context) error {
		if commandID != nil {
			if u.commands == nil {
				return fmt.Errorf("command repository not configured")
			}
			if err := u.commands.LockCommand(txCtx, *commandID); err != nil {
				return err
			}
			var err error
			duplicate, err = u.commands.CommandProcessed(txCtx, *commandID)
			if err != nil || duplicate {
				return err
			}
		}
		if err := u.repo.InsertTrip(txCtx, newTrip); err != nil {
			return err
		}
		if err := u.repo.AddStatusHistory(txCtx, newTrip.ID, nil, newTrip.Status, newTrip.StartedAt); err != nil {
			return err
		}
		if commandID != nil {
			return u.commands.SaveCommand(txCtx, *commandID, newTrip.ID)
		}
		return nil
	})
	if err != nil {
		return nil, false, err
	}

	if duplicate {
		return nil, true, nil
	}
	if u.metrics != nil {
		u.metrics.IncTripsCreated(ctx)
	}
	if u.logger != nil {
		u.logger.InfoContext(ctx, "trip created", slog.String("trip_id", newTrip.ID.String()))
	}
	return newTrip, false, nil
}
